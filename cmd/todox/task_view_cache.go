//go:build windows || darwin

package main

import (
	"time"

	"github.com/vivaui/viva/gfx"
	"todox/internal/todo"
)

type taskSetStamp struct {
	first    *todo.Task
	count    int
	revision uint64
}

func taskStamp(tasks []todo.Task, revision uint64) taskSetStamp {
	stamp := taskSetStamp{count: len(tasks), revision: revision}
	if len(tasks) != 0 {
		stamp.first = &tasks[0]
	}
	return stamp
}

type taskViewKey struct {
	tasks                    taskSetStamp
	day, view, filter, query string
	source, due              string
	project, category        int64
	sortByDue                bool
	todayCount               int
}

type taskViewCache struct {
	key   taskViewKey
	tasks []todo.Task
}

var sidebarStatuses = [...]struct {
	name string
	icon gfx.Icon
}{
	{"今日", calendarIcon}, {"全部", stepsIcon}, {"收件箱", storageIcon},
	{"未开始", taskCircleIcon}, {"进行中", playIcon}, {"已完成", checkIcon},
	{"已搁置", pauseTaskIcon}, {"归档", storageIcon},
}

type sidebarTaskCounts struct {
	stamp                       taskSetStamp
	filter, day                 string
	category                    int64
	status                      [len(sidebarStatuses)]int
	categories                  map[int64]int
	total                       int
	today, done                 int
	measuredAt, nextTodayChange int64
}

func (m *model) taskCounts(now time.Time) *sidebarTaskCounts {
	stamp, day := taskStamp(m.tasks, m.taskRevision), now.Format(todo.DateLayout)
	instant := now.Unix()
	old := &m.sidebarCounts
	if old.categories != nil && old.stamp == stamp && old.day == day && old.filter == m.filter && old.category == m.categoryFilter &&
		instant >= old.measuredAt && (old.nextTodayChange == 0 || instant < old.nextTodayChange) {
		return old
	}
	counts := sidebarTaskCounts{stamp: stamp, day: day, filter: m.filter, category: m.categoryFilter,
		categories: make(map[int64]int, len(m.categories)), measuredAt: instant}
	for _, task := range m.tasks {
		today := task.IsToday(now)
		if task.ProjectFollowUp && task.ReminderAt > instant && (counts.nextTodayChange == 0 || task.ReminderAt < counts.nextTodayChange) {
			counts.nextTodayChange = task.ReminderAt
		}
		if today {
			counts.today++
		}
		if task.State == todo.Done && !task.Archived {
			counts.done++
		}
		if matchesFilter(task, m.filter, now) {
			counts.categories[task.CategoryID]++
			counts.total++
		}
		if m.categoryFilter != 0 && task.CategoryID != m.categoryFilter {
			continue
		}
		if task.Archived {
			counts.status[7]++
			continue
		}
		if today {
			counts.status[0]++
		}
		counts.status[1]++
		if task.IsInbox() {
			counts.status[2]++
		}
		switch task.State {
		case todo.Pending:
			counts.status[3]++
		case todo.Active:
			counts.status[4]++
		case todo.Done:
			counts.status[5]++
		case todo.Paused:
			counts.status[6]++
		}
	}
	m.sidebarCounts = counts
	return &m.sidebarCounts
}
