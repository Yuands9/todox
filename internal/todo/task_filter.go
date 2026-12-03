package todo

import (
	"errors"
	"slices"
	"strings"
	"time"
)

type TaskFilter struct {
	Name       string
	Status     string
	CategoryID int64
	ProjectID  int64
	Due        string
}

var DueFilters = []string{"全部日期", "未来 7 天", "已逾期", "无交付日期"}

func (filter TaskFilter) Matches(task Task, now time.Time) bool {
	if filter.ProjectID != 0 && task.ProjectID != filter.ProjectID {
		return false
	}
	today := now.Format(DateLayout)
	switch filter.Due {
	case "未来 7 天":
		return task.Due >= today && task.Due < now.AddDate(0, 0, 7).Format(DateLayout)
	case "已逾期":
		return task.State != Done && !task.Archived && task.Due != "" && task.Due < today
	case "无交付日期":
		return task.Due == ""
	}
	return true
}

func (store *Store) SavedTaskFilters() ([]TaskFilter, error) {
	var filters []TaskFilter
	err := store.GetJSON("task_filters", &filters)
	return filters, err
}

func (store *Store) SaveTaskFilter(filter TaskFilter) error {
	filter.Name = strings.TrimSpace(filter.Name)
	if filter.Name == "" || len([]rune(filter.Name)) > 40 {
		return errors.New("请输入 1 到 40 个字符的筛选名称")
	}
	filters, err := store.SavedTaskFilters()
	if err != nil {
		return err
	}
	index := slices.IndexFunc(filters, func(saved TaskFilter) bool { return saved.Name == filter.Name })
	if index < 0 {
		filters = append(filters, filter)
	} else {
		filters[index] = filter
	}
	return store.SetJSON("task_filters", filters)
}

func (store *Store) RemoveTaskFilter(name string) error {
	filters, err := store.SavedTaskFilters()
	if err != nil {
		return err
	}
	return store.SetJSON("task_filters", slices.DeleteFunc(filters, func(filter TaskFilter) bool { return filter.Name == name }))
}

func (store *Store) ApplyTaskBatch(ids []int64, action, date string, category int64) error {
	if len(ids) == 0 {
		return errors.New("请选择要操作的任务")
	}
	var query string
	var value any
	switch action {
	case "schedule":
		if _, err := time.Parse(DateLayout, date); err != nil {
			return errors.New("请输入 YYYY-MM-DD 格式的交付日期")
		}
		query = `UPDATE tasks SET due=?, occurrence=CASE WHEN repeat_rule<>0 AND occurrence='' THEN due ELSE occurrence END
			WHERE id=? AND deleted_at=0 AND archived=0 AND state<>2 AND project_follow_up=0`
		value = date
	case "category":
		query, value = `UPDATE tasks SET category_id=NULLIF(?,0) WHERE id=? AND deleted_at=0`, category
	case "archive":
		query, value = `UPDATE tasks SET archived=? WHERE id=? AND deleted_at=0`, true
	default:
		return errors.New("不支持的批量操作")
	}
	tx, err := store.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, id := range ids {
		result, err := tx.Exec(query, value, id)
		if err != nil {
			return err
		}
		if count, err := result.RowsAffected(); err != nil || count != 1 {
			return errors.New("部分任务已移除或不支持此操作，批量修改未生效")
		}
	}
	return tx.Commit()
}
