//go:build windows || darwin

package main

import (
	"time"

	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

type workspaceRow struct {
	task  *todo.Task
	label string
	count int
	alert bool
}

type workspaceRowKey struct {
	id    int64
	label string
}

type workspaceTaskList struct {
	state        ui.ListState
	view, filter string
	category     int64
	keys         map[workspaceRowKey]int
	nextKey      int
	stamp        taskSetStamp
	day          string
	rows         []workspaceRow
}

func (list *workspaceTaskList) rowKey(key workspaceRowKey) int {
	if list.keys == nil {
		list.keys = make(map[workspaceRowKey]int)
	}
	if number, found := list.keys[key]; found {
		return number
	}
	number := list.nextKey
	list.nextKey++
	list.keys[key] = number
	return number
}

func virtualTasks(c ui.C, list *workspaceTaskList, tasks []*todo.Task, height float32, label string, draw func(ui.C, *todo.Task)) *todo.Task {
	list.state.Key = func(index int) int {
		return list.rowKey(workspaceRowKey{id: tasks[index].ID})
	}
	list.state.Label = func(index int) string { return tasks[index].Title }
	ui.List(c, &list.state, len(tasks), func(row ui.ListRow) {
		row.Element.PadBottom(5).Children(func() { draw(row.C, tasks[row.Index]) })
	}).Label(label).FillWidth().MinWidth(0).Height(height).Scrollbars()
	if index, ok := list.state.Submitted(); ok && index >= 0 && index < len(tasks) {
		return tasks[index]
	}
	return nil
}

func (m *model) workspaceTaskRows(c ui.C, tasks []todo.Task, filter, view string, now time.Time, compact bool) {
	window := workbenchCards
	if compact {
		window = panelCards
	}
	list := m.taskLists[window]
	if list == nil || list.view != view || list.filter != filter || list.category != m.categoryFilter {
		list = &workspaceTaskList{view: view, filter: filter, category: m.categoryFilter, keys: make(map[workspaceRowKey]int)}
		m.taskLists[window] = list
	}
	m.drawWorkspaceRows(c, list, tasks, now, window)
}

func (m *model) drawWorkspaceRows(c ui.C, list *workspaceTaskList, tasks []todo.Task, now time.Time, window int) {
	if len(tasks) == 0 {
		list.state.Key, list.state.Label = nil, nil
		ui.Column(c).FillWidth().MinHeight(144).Center().Gap(6).Children(func() {
			if list.filter == "收件箱" && m.hasNoTaskFilters() {
				ui.Text(c, "收件箱为空").Bold().FontSize(14)
				ui.Text(c, "只填标题的新任务会出现在这里。").Muted().FontSize(12)
				return
			}
			ui.Text(c, "没有符合条件的待办").Bold().FontSize(14)
			if len(m.tasks) == 0 {
				ui.Text(c, "新建任务，或直接拖入文件和截图。").Muted()
			}
		})
		return
	}
	stamp, day := taskStamp(tasks, m.taskRevision), now.Format(todo.DateLayout)
	if list.stamp != stamp || list.day != day {
		list.stamp, list.day = stamp, day
		list.rows = workspaceRows(tasks, list.filter, list.view, now)
	}
	rows := list.rows
	list.state.Key = func(index int) int {
		row := rows[index]
		key := workspaceRowKey{label: row.label}
		if row.task != nil {
			key.id = row.task.ID
		}
		return list.rowKey(key)
	}
	list.state.Label = func(index int) string {
		row := rows[index]
		if row.task != nil {
			return row.task.Title
		}
		return row.label
	}
	ui.List(c, &list.state, len(rows), func(row ui.ListRow) {
		content := rows[row.Index]
		row.Element.PadBottom(8).Children(func() {
			if content.task != nil {
				var checked *bool
				if window == workbenchCards && list.view == "列表" && m.batchSelection != nil {
					id := content.task.ID
					checked = m.batchSelection[id]
					if checked == nil {
						checked = new(bool)
						m.batchSelection[id] = checked
					}
				}
				m.taskCard(row.C, *content.task, window, false, checked)
				return
			}
			color := m.theme.MutedForeground
			if content.alert {
				color = m.theme.Danger
			}
			m.groupLabel(row.C, content.label, content.count, color)
		})
	}).Label("待办任务").FillWidth().Grow(1).MinWidth(0).MinHeight(0).Scrollbars()
	if index, ok := list.state.Submitted(); ok && index >= 0 && index < len(rows) && rows[index].task != nil {
		id := rows[index].task.ID
		c.After(func() { m.openCardTask(id, window, "内容") })
	}
}

func (m *model) hasNoTaskFilters() bool {
	return m.categoryFilter == 0 && m.search == "" && (m.source == "" || m.source == "全部来源") &&
		m.advancedTaskFilter.ProjectID == 0 && (m.advancedTaskFilter.Due == "" || m.advancedTaskFilter.Due == todo.DueFilters[0])
}

func workspaceRows(tasks []todo.Task, filter, view string, now time.Time) []workspaceRow {
	rows := make([]workspaceRow, 0, len(tasks)+4)
	day := now.Format(todo.DateLayout)
	if view == "记录" {
		yesterday := now.AddDate(0, 0, -1).Format(todo.DateLayout)
		for start := 0; start < len(tasks); {
			date := completionDay(tasks[start], now.Location())
			end := start + 1
			for end < len(tasks) && completionDay(tasks[end], now.Location()) == date {
				end++
			}
			label := date
			switch date {
			case day:
				label = "今天"
			case yesterday:
				label = "昨天"
			case "":
				label = "完成日期未记录"
			}
			rows = append(rows, workspaceRow{label: label, count: end - start})
			for index := start; index < end; index++ {
				rows = append(rows, workspaceRow{task: &tasks[index]})
			}
			start = end
		}
		return rows
	}
	if filter != "今日" {
		for index := range tasks {
			rows = append(rows, workspaceRow{task: &tasks[index]})
		}
		return rows
	}
	var groups [7][]workspaceRow
	for index := range tasks {
		task := &tasks[index]
		group := 6
		switch {
		case task.ProjectFollowUp:
			group = 0
		case task.Urgent:
			group = 1
		case task.Due != "" && task.Due < day:
			group = 2
		case task.Due == day:
			group = 3
		case task.ScheduledDay() == day:
			group = 4
		case task.PlannedOn == day:
			group = 5
		}
		groups[group] = append(groups[group], workspaceRow{task: task})
	}
	for index, name := range []string{"待跟进", "加急", "已逾期", "今日交付", "今日时段", "计划今天做", "今日开始"} {
		if len(groups[index]) > 0 {
			rows = append(rows, workspaceRow{label: name, count: len(groups[index]), alert: index == 1 || index == 2})
			rows = append(rows, groups[index]...)
		}
	}
	return rows
}

func (m *model) todaySuggestions(c ui.C, now time.Time) {
	suggestions := todo.TodaySuggestions(m.tasks, now)
	if len(suggestions) == 0 {
		return
	}
	ui.Column(c).FillWidth().Shrink(0).Gap(5).PadX(8).Radius(8).Border(1, m.theme.Border).Children(func() {
		if ui.Button(c.Part("toggle"), "今日建议").Icon(calendarIcon).Ghost().Small().Clicked() {
			m.todaySuggestionsOpen = !m.todaySuggestionsOpen
		}
		if !m.todaySuggestionsOpen {
			return
		}
		for _, task := range suggestions {
			row := c.KeyInt(int(task.ID))
			ui.Row(row).FillWidth().Gap(8).Items(ui.Center).Children(func() {
				ui.Text(row.Part("title"), task.Title).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
				if ui.Button(row.Part("add"), "加入今天").Outline().Small().Tooltip("加入今天 · " + task.Title).Clicked() {
					c.After(func() {
						if m.report(m.store.PlanToday(task.ID, true, now), "已加入今日计划") {
							m.refreshTask(task.ID)
						}
					})
				}
			})
		}
	})
}
