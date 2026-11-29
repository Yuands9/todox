package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func matchesFilter(task todo.Task, filter string, now time.Time) bool {
	if filter == "记录" {
		return task.State == todo.Done
	}
	if task.Archived || filter == "归档" {
		return task.Archived && filter == "归档"
	}
	switch filter {
	case "今日":
		return task.IsToday(now)
	case "未开始", "进行中", "已完成", "已搁置":
		return filter == stateLabel(task.State)
	default:
		return true
	}
}

func (m *model) listFilters(c ui.C, now time.Time) {
	ui.Column(c).Width(128).FillHeight().Shrink(0).Pad(7).Gap(4).Radius(12).
		Background(m.theme.Card).Children(func() {
		ui.Text(c, "待办分类").Muted().FontSize(12).PadX(8).PadY(5)
		for _, name := range []string{"今日", "全部", "未开始", "进行中", "已完成", "已搁置", "归档"} {
			var count int
			for _, task := range m.tasks {
				if matchesFilter(task, name, now) {
					count++
				}
			}
			row := c.Key(name)
			fill, color := m.theme.Card, m.theme.MutedForeground
			if m.filter == name {
				fill, color = m.theme.Secondary, m.theme.SecondaryForeground
			}
			button := ui.Row(row).FillWidth().Height(32).PadX(8).Items(ui.Center).Gap(5).Radius(8).
				Background(fill).Hit(ui.ID(c.Key("filter-"+name)), fmt.Sprintf("%s %d 项", name, count)).
				Hover(ui.Look{}.Background(m.theme.Hover))
			button.Children(func() {
				ui.Text(row, name).Grow(1).Color(color)
				ui.Text(row, fmt.Sprint(count)).FontSize(12).Color(color)
			})
			if button.Clicked() {
				m.filter = name
				m.repaint()
			}
		}
	})
}

func (m *model) compactTaskList(c ui.C, now time.Time) {
	filter := m.filter
	tasks := m.visibleTasks(filter, now)
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Pad(12).Gap(11).Children(func() {
		ui.Row(c.Part("actions")).FillWidth().Height(taskHeaderHeight).Gap(7).Items(ui.Center).Children(func() {
			search := ui.Button(c.Part("search"), "搜索待办").Icon(settingsSearchIcon).IconOnly().Outline().Size(36, 36).Radius(9).Tooltip("搜索")
			if m.panelSearchOpen {
				search.Secondary()
			}
			if search.Clicked() {
				m.panelSearchOpen = !m.panelSearchOpen
				if !m.panelSearchOpen {
					m.search = ""
				}
				m.repaint()
			}
			filterButton := ui.Button(c.Part("filter"), "筛选待办").Icon(filterIcon).IconOnly().Outline().Size(36, 36).Radius(9).Tooltip("筛选")
			if m.panelFiltersOpen || m.source != "" && m.source != "全部来源" || filter == "归档" {
				filterButton.Secondary()
			}
			if filterButton.Clicked() {
				m.panelFiltersOpen = !m.panelFiltersOpen
				m.repaint()
			}
			ui.Row(c).Grow(1)
			if taskPrimaryButton(c.Part("new"), "新建任务", addIcon).Clicked() {
				c.After(m.newTask)
			}
		})
		if m.panelSearchOpen || m.search != "" {
			ui.TextField(c.Part("search-entry"), &m.search, "搜索待办", "搜索标题、备注或来源").FillWidth().Height(32)
		}
		if m.panelFiltersOpen {
			ui.Row(c.Part("filter-options")).FillWidth().PadX(6).Gap(7).Items(ui.Center).Radius(9).Background(m.theme.Muted).Children(func() {
				m.sourceSelector(c.Part("source"), 132)
				ui.Row(c).Grow(1)
				label := "归档任务"
				button := ui.Button(c.Part("archive"), label).Ghost().Small().Height(32)
				if filter == "归档" {
					button.Secondary()
				}
				if button.Clicked() {
					if filter == "归档" {
						m.filter = "全部"
					} else {
						m.filter = "归档"
					}
					m.repaint()
				}
			})
		}
		m.compactFilters(c.Part("filters"))
		if m.reminderTaskID != 0 {
			m.reminderBanner(c.Part("reminder"))
		}
		content := c.Part("tasks").Key(filter)
		ui.Scroll(content).FillWidth().Grow(1).MinHeight(0).Gap(8).Scrollbars().Children(func() {
			if filter == "今日" && len(tasks) > 0 {
				m.todayCards(content, tasks, now, true)
				return
			}
			m.listCards(content, tasks, true)
		})
	})
}

func (m *model) sourceSelector(c ui.C, width float32) {
	sources := []string{"全部来源"}
	for _, task := range m.tasks {
		if task.Source != "" && !slices.Contains(sources, task.Source) {
			sources = append(sources, task.Source)
		}
	}
	if !slices.Contains(sources, m.source) {
		m.source = sources[0]
	}
	ui.Select(c, &m.source, sources, func(value string) string { return value }).Width(width).Label("来源")
}

func (m *model) compactFilters(c ui.C) {
	ui.Row(c).FillWidth().Gap(3).Items(ui.Center).Children(func() {
		for _, name := range []string{"全部", "今日", "未开始", "进行中", "已完成", "已搁置"} {
			button := ui.Button(c.Key(name), name).Ghost().Small().Grow(1).MinWidth(0).Height(30).PadX(5).Radius(8)
			if m.filter == name {
				button.Secondary()
			}
			if button.Clicked() {
				m.filter = name
				m.repaint()
			}
		}
	})
}

func (m *model) listHeading(c ui.C, name string, count int) {
	ui.Row(c).FillWidth().Height(29).PadX(4).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c.Part("heading"), name).Bold().FontSize(18)
		ui.Text(c.Part("count"), fmt.Sprintf("%d 项", count)).Muted().FontSize(12)
	})
}

func (m *model) todayCards(c ui.C, tasks []todo.Task, now time.Time, compact bool) {
	day := now.Format(todo.DateLayout)
	var urgent, overdue, dueToday, startedToday []todo.Task
	for _, task := range tasks {
		switch {
		case task.Urgent:
			urgent = append(urgent, task)
		case task.Due != "" && task.Due < day:
			overdue = append(overdue, task)
		case task.Due == day:
			dueToday = append(dueToday, task)
		default:
			startedToday = append(startedToday, task)
		}
	}
	for _, group := range []struct {
		name  string
		tasks []todo.Task
		color gfx.Color
	}{
		{"加急", urgent, m.theme.Danger},
		{"已逾期", overdue, m.theme.Danger},
		{"今日交付", dueToday, m.theme.MutedForeground},
		{"今日开始", startedToday, m.theme.MutedForeground},
	} {
		if len(group.tasks) != 0 {
			m.groupLabel(c.Key(group.name), group.name, len(group.tasks), group.color)
			m.listCards(c.Key(group.name), group.tasks, compact)
		}
	}
}

func (m *model) historyCards(c ui.C, tasks []todo.Task, now time.Time) {
	if len(tasks) == 0 {
		m.listCards(c, tasks, false)
		return
	}
	day, yesterday := now.Format(todo.DateLayout), now.AddDate(0, 0, -1).Format(todo.DateLayout)
	for start := 0; start < len(tasks); {
		date := completionDay(tasks[start], now.Location())
		end := start + 1
		for end < len(tasks) && completionDay(tasks[end], now.Location()) == date {
			end++
		}
		title := date
		switch date {
		case day:
			title = "今天"
		case yesterday:
			title = "昨天"
		case "":
			title = "完成日期未记录"
		}
		m.groupLabel(c.Key(date), title, end-start, m.theme.MutedForeground)
		m.listCards(c.Key(date), tasks[start:end], false)
		start = end
	}
}

func completionDay(task todo.Task, location *time.Location) string {
	if task.CompletedAt == 0 {
		return ""
	}
	return time.Unix(task.CompletedAt, 0).In(location).Format(todo.DateLayout)
}

func (m *model) groupLabel(c ui.C, name string, count int, color gfx.Color) {
	ui.Row(c).FillWidth().PadX(4).PadTop(5).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c, name).Bold().FontSize(12).Color(color)
		ui.Text(c, fmt.Sprint(count)).Muted().FontSize(12)
		ui.Row(c).Grow(1).Height(1).Background(m.theme.Border)
	})
}
