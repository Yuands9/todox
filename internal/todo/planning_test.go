package todo

import (
	"context"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

const removeTimeBlocksForLegacyFixture = `
DROP INDEX task_children;
ALTER TABLE tasks DROP COLUMN parent_id;
ALTER TABLE tasks DROP COLUMN duration_minutes;
ALTER TABLE tasks DROP COLUMN scheduled_at;
`

const removePlanningForLegacyFixture = removeTimeBlocksForLegacyFixture + `
ALTER TABLE tasks DROP COLUMN repeat_days;
ALTER TABLE tasks DROP COLUMN repeat_interval;
ALTER TABLE tasks DROP COLUMN repeat_month_day;
ALTER TABLE tasks DROP COLUMN planned_on;
ALTER TABLE tasks DROP COLUMN deleted_at;
`

func TestVersionSevenTaskKeepsPlanStepsAndSyncFingerprint(t *testing.T) {
	ctx, root := context.Background(), t.TempDir()
	store, err := Open(root)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	id, err := store.Save(Task{Title: "旧任务", Steps: []Step{{Title: "保留的步骤", Done: true}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PlanToday(id, true, now); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec(removeTimeBlocksForLegacyFixture + `PRAGMA user_version=7;`); err != nil {
		t.Fatal(err)
	}
	oldHash, err := store.localSyncFingerprint(ctx)
	if err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(t.TempDir(), "v7.zip")
	if err := store.Backup(ctx, backup); err != nil {
		t.Fatal(err)
	}
	store.Close()
	store, err = Open(root)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if hash, err := store.localSyncFingerprint(ctx); err != nil || hash != oldHash {
		t.Fatalf("schema migration changed unmodified sync content: %q, %v", hash, err)
	}
	old, err := store.PrepareRestore(ctx, backup)
	if err != nil {
		t.Fatal(err)
	}
	defer old.Close()
	if err := store.applyRestore(ctx, old, false); err != nil {
		t.Fatal(err)
	}
	task, err := store.Task(id)
	if err != nil || task.PlannedOn != "2026-12-03" || task.DoneStepCount != 1 || task.ScheduledAt != "" || task.ParentID != 0 {
		t.Fatalf("legacy task: %+v; %v", task, err)
	}
}

func TestIndependentSubtaskTimeBlockAndTodaySuggestions(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	save := func(task Task) int64 {
		t.Helper()
		id, err := store.Save(task, now)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	parent := save(Task{Title: "父任务", Steps: []Step{{Title: "保留勾选"}}})
	yesterday := save(Task{Title: "昨天的计划"})
	if err := store.PlanToday(yesterday, true, now.AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}
	child := save(Task{Title: "可单独完成", ParentID: parent, ScheduledAt: "2026-12-03 10:00", DurationMinutes: 45, Due: "2026-12-06"})
	upcoming := save(Task{Title: "即将交付", Due: "2026-12-08"})
	if _, err := store.Save(Task{Title: "不支持嵌套", ParentID: child}, now); err == nil {
		t.Fatal("created a nested subtask")
	}
	if _, err := store.Save(Task{Title: "超出当天", ScheduledAt: "2026-12-03 23:50", DurationMinutes: 20}, now); err == nil {
		t.Fatal("accepted a duration overflowing the scheduled day")
	}
	items, err := store.Subtasks(parent)
	if err != nil || len(items) != 1 || items[0].ID != child || items[0].TimeBlock() != "10:00–10:45" || !items[0].IsToday(now) || items[0].IsInbox() {
		t.Fatalf("child scheduling: %+v; %v", items, err)
	}
	tasks, err := store.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	suggestions := TodaySuggestions(tasks, now)
	if len(suggestions) != 2 || suggestions[0].ID != yesterday || suggestions[1].ID != upcoming {
		t.Fatalf("suggestions: %+v", suggestions)
	}
	if err := store.SetState(child, Done, 0, now); err != nil {
		t.Fatal(err)
	}
	if task, err := store.Task(parent); err != nil || task.State != Pending || !task.IsInbox() || task.StepCount != 1 {
		t.Fatalf("subtask changed parent: %+v; %v", task, err)
	}
	if err := store.TrashTask(parent, now); err != nil {
		t.Fatal(err)
	}
	if err := store.PurgeTask(parent); err != nil {
		t.Fatal(err)
	}
	if task, err := store.Task(child); err != nil || task.ParentID != 0 || task.State != Done || task.Due != "2026-12-06" {
		t.Fatalf("subtask lost on parent deletion: %+v; %v", task, err)
	}
}

func TestMonthlyOccurrenceKeepsAnchorAndPriority(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 1, 31, 9, 0, 0, 0, time.Local)
	id, err := store.Save(Task{Title: "月末结算", Due: "2026-01-31", Repeat: Monthly, Urgent: true}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Schedule(id, "2026-02-02"); err != nil {
		t.Fatal(err)
	}
	if err := store.SkipOccurrence(id, now); err != nil {
		t.Fatal(err)
	}
	list, err := store.Tasks()
	if err != nil || len(list) != 2 || list[0].Due != "2026-02-28" || !list[0].Urgent || !list[1].Archived || list[1].State == Done {
		t.Fatalf("skipped occurrence: %+v, %v", list, err)
	}
	if err := store.SetState(list[0].ID, Done, 0, now); err != nil {
		t.Fatal(err)
	}
	list, err = store.Tasks()
	if err != nil || len(list) != 3 || list[0].Due != "2026-03-31" || !list[0].Urgent {
		t.Fatalf("next occurrence: %+v, %v", list, err)
	}
}

func TestPlanTodayAndRestoreTask(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 1, 1, 9, 0, 0, 0, time.Local)
	id, err := store.Save(Task{Title: "周报", Due: "2026-01-08", Reminders: []int64{now.Unix()}, Steps: []Step{{Title: "核对"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PlanToday(id, true, now); err != nil {
		t.Fatal(err)
	}
	if task, err := store.Task(id); err != nil || !task.IsToday(now) || task.IsToday(now.AddDate(0, 0, 1)) || task.Due != "2026-01-08" {
		t.Fatalf("planned task: %+v, %v", task, err)
	}
	if err := store.TrashTask(id, now); err != nil {
		t.Fatal(err)
	}
	if reminder, err := store.NextReminder(0); err != nil || reminder.ID != 0 {
		t.Fatalf("trash reminder: %+v, %v", reminder, err)
	}
	if list, err := store.TrashedTasks(); err != nil || len(list) != 1 || list[0].ID != id {
		t.Fatalf("trash list: %+v, %v", list, err)
	}
	if err := store.RestoreTask(id); err != nil {
		t.Fatal(err)
	}
	if task, err := store.Task(id); err != nil || !task.IsToday(now) || len(task.Steps) != 1 || len(task.Reminders) != 1 {
		t.Fatalf("restored task: %+v, %v", task, err)
	}
}

func TestShiftAndUndoScheduleWithMultipleReminders(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Date(2026, 12, 3, 9, 0, 0, 0, time.Local)
	before, after := "2026-12-03", "2026-12-06"
	times := []int64{now.Unix(), now.Add(time.Hour).Unix()}
	id, err := store.Save(Task{Title: "提交报告", Due: before, Reminders: times}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.MarkNotified(id, times[0]); err != nil {
		t.Fatal(err)
	}
	if err := store.Reschedule(id, before, before, after, now.Location()); err != nil {
		t.Fatal(err)
	}
	shifted := []int64{now.AddDate(0, 0, 3).Unix(), now.Add(time.Hour).AddDate(0, 0, 3).Unix()}
	if task, err := store.Task(id); err != nil || task.Due != after || !slices.Equal(task.Reminders, shifted) || task.ReminderAt != shifted[1] {
		t.Fatalf("shifted schedule: %+v, %v", task, err)
	}
	if err := store.Reschedule(id, after, after, before, now.Location()); err != nil {
		t.Fatal(err)
	}
	if task, err := store.Task(id); err != nil || task.Due != before || !slices.Equal(task.Reminders, times) || task.ReminderAt != times[1] {
		t.Fatalf("restored schedule: %+v, %v", task, err)
	}
}

func TestBatchScheduleRollsBackWhenASelectedTaskIsArchived(t *testing.T) {
	store, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	a, err := store.Save(Task{Title: "待处理"}, now)
	if err != nil {
		t.Fatal(err)
	}
	b, err := store.Save(Task{Title: "已归档"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Archive(b, true); err != nil {
		t.Fatal(err)
	}
	if err := store.ApplyTaskBatch([]int64{a, b}, "schedule", "2026-12-03", 0); err == nil {
		t.Fatal("included an archived task")
	}
	if task, err := store.Task(a); err != nil || task.Due != "" {
		t.Fatalf("partial update: %+v, %v", task, err)
	}
}
