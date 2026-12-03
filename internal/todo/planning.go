package todo

import (
	"cmp"
	"errors"
	"slices"
	"time"
)

// TodaySuggestions favors unfinished earlier plans, then near-term deadlines.
func TodaySuggestions(tasks []Task, now time.Time) []Task {
	today, horizon := now.Format(DateLayout), now.AddDate(0, 0, 7).Format(DateLayout)
	priority := func(task Task) string {
		day := task.ScheduledDay()
		if day > today {
			return ""
		}
		if task.PlannedOn != "" && task.PlannedOn < today {
			return "0" + task.PlannedOn
		}
		if day != "" && day < today {
			return "0" + day
		}
		if task.Due > today && task.Due <= horizon {
			return "1" + task.Due
		}
		return ""
	}
	var suggestions []Task
	for _, task := range tasks {
		if task.State != Pending && task.State != Active || task.DeletedAt != 0 || task.Archived || task.ProjectFollowUp || task.IsToday(now) || priority(task) == "" {
			continue
		}
		suggestions = append(suggestions, task)
		slices.SortStableFunc(suggestions, func(a, b Task) int { return cmp.Compare(priority(a), priority(b)) })
		if len(suggestions) > 4 {
			suggestions[4] = Task{}
			suggestions = suggestions[:4]
		}
	}
	return suggestions
}

func (task Task) nextDue(date time.Time) time.Time {
	switch task.Repeat {
	case Weekly:
		return date.AddDate(0, 0, 7)
	case EveryNDays:
		return date.AddDate(0, 0, max(1, task.RepeatInterval))
	case Monthly:
		first := time.Date(date.Year(), date.Month()+1, 1, 0, 0, 0, 0, time.UTC)
		last := first.AddDate(0, 1, -1)
		return first.AddDate(0, 0, min(max(1, task.repeatMonthDay), last.Day())-1)
	case Weekdays, SelectedWeekdays:
		mask := task.RepeatDays
		if task.Repeat == Weekdays {
			mask = 31
		}
		for days := 1; days < 7; days++ {
			candidate := date.AddDate(0, 0, days)
			weekday := (int(candidate.Weekday()) + 6) % 7
			if mask&(1<<weekday) != 0 {
				return candidate
			}
		}
		return date.AddDate(0, 0, 7)
	default:
		return date.AddDate(0, 0, 1)
	}
}

func (store *Store) PlanToday(id int64, planned bool, now time.Time) error {
	date := ""
	if planned {
		date = now.Format(DateLayout)
	}
	result, err := store.db.Exec(`UPDATE tasks SET planned_on=?
		WHERE id=? AND deleted_at=0 AND archived=0 AND state IN (0,1) AND project_follow_up=0`, date, id)
	if err != nil {
		return err
	}
	if changed, err := result.RowsAffected(); err != nil || changed == 0 {
		return errors.New("该任务当前无法加入今日计划")
	}
	return nil
}

func (store *Store) SkipOccurrence(id int64, now time.Time) error {
	tx, err := store.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	task, err := readTask(tx.QueryRow(`SELECT `+taskFields+` FROM tasks WHERE id=? AND deleted_at=0`, id), false)
	if err != nil {
		return err
	}
	if task.Archived || task.State == Done || task.Repeat == NoRepeat {
		return errors.New("该任务没有可以跳过的重复排期")
	}
	if err := nextOccurrence(tx, task, now); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE tasks SET archived=1,planned_on='' WHERE id=?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

func (store *Store) TrashTask(id int64, now time.Time) error {
	_, err := store.db.Exec(`UPDATE tasks SET deleted_at=? WHERE id=? AND deleted_at=0`, now.Unix(), id)
	return err
}

func (store *Store) RestoreTask(id int64) error {
	_, err := store.db.Exec(`UPDATE tasks SET deleted_at=0 WHERE id=? AND deleted_at>0`, id)
	return err
}

func (store *Store) PurgeTask(id int64) error {
	_, err := store.db.Exec(`DELETE FROM tasks WHERE id=? AND deleted_at>0`, id)
	return err
}

// Reschedule moves reminders by calendar days and keeps their notification state.
func (store *Store) Reschedule(id int64, expected, from, to string, location *time.Location) error {
	before, beforeErr := time.Parse(DateLayout, from)
	after, afterErr := time.Parse(DateLayout, to)
	if beforeErr != nil || afterErr != nil {
		return errors.New("顺延提醒需要原交付日期和新交付日期")
	}
	days := int((after.Unix() - before.Unix()) / 86400)
	tx, err := store.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	result, err := tx.Exec(`UPDATE tasks SET occurrence=CASE WHEN repeat_rule<>0 AND occurrence='' THEN ? ELSE occurrence END,
		due=? WHERE id=? AND due=? AND deleted_at=0 AND project_follow_up=0`, from, to, id, expected)
	if err != nil {
		return err
	}
	if count, err := result.RowsAffected(); err != nil || count != 1 {
		return errors.New("该任务的排期已变更")
	}
	rows, err := tx.Query(`SELECT due,notified FROM task_reminders WHERE task_id=?`, id)
	if err != nil {
		return err
	}
	type reminder struct {
		due      int64
		notified bool
	}
	var reminders []reminder
	for rows.Next() {
		var item reminder
		if err := rows.Scan(&item.due, &item.notified); err != nil {
			rows.Close()
			return err
		}
		item.due = time.Unix(item.due, 0).In(location).AddDate(0, 0, days).Unix()
		reminders = append(reminders, item)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM task_reminders WHERE task_id=?`, id); err != nil {
		return err
	}
	for _, item := range reminders {
		if _, err := tx.Exec(`INSERT INTO task_reminders(task_id,due,notified) VALUES (?,?,?)`, id, item.due, item.notified); err != nil {
			return err
		}
	}
	if err := refreshTaskReminder(tx, id); err != nil {
		return err
	}
	return tx.Commit()
}
