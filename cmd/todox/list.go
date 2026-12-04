//go:build windows || darwin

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
	case "收件箱":
		return task.IsInbox()
	case "未开始", "进行中", "已完成", "已搁置":
		return filter == stateLabel(task.State)
	default:
		return true
	}
}

func (m *model) listFilters(c ui.C, now time.Time) {
	collapsed := m.listSidebarCollapsed
	width, padding := float32(176), float32(10)
	toggleIcon, toggleLabel := collapseSidebarIcon, "收起侧栏"
	if collapsed {
		width, padding = 56, 6
		toggleIcon, toggleLabel = expandSidebarIcon, "展开侧栏"
	}
	ui.Column(c).Width(width).MinHeight(0).Shrink(0).Pad(padding).Gap(6).Radius(12).
		Border(1, m.theme.Border).Background(m.theme.Card).Children(func() {
		m.listFilterCategories(c.Part("filters"), now, collapsed)
		ui.Row(c.Part("controls")).FillWidth().Height(34).Shrink(0).Center().Children(func() {
			if ui.Button(c.Part("toggle"), toggleLabel).Icon(toggleIcon).IconOnly().Ghost().Size(38, 34).Tooltip(toggleLabel).Clicked() {
				c.After(func() {
					m.listSidebarCollapsed = !collapsed
					m.repaint()
				})
			}
		})
	})
}

func (m *model) listFilterCategories(c ui.C, now time.Time, collapsed bool) {
	ui.Scroll(c).FillWidth().Grow(1).MinHeight(0).Gap(4).Scrollbars().Children(func() {
		for index, status := range []struct {
			name string
			icon gfx.Icon
		}{
			{"今日", calendarIcon}, {"全部", stepsIcon}, {"收件箱", storageIcon}, {"未开始", taskCircleIcon},
			{"进行中", playIcon}, {"已完成", checkIcon}, {"已搁置", pauseTaskIcon}, {"归档", storageIcon},
		} {
			name := status.name
			if !collapsed && index == 3 {
				ui.Text(c.Part("status-heading"), "状态").PadLeft(9).FontSize(12).Muted()
			}
			var count int
			for _, task := range m.tasks {
				if (m.categoryFilter == 0 || m.categoryFilter == task.CategoryID) && matchesFilter(task, name, now) {
					count++
				}
			}
			description := fmt.Sprintf("%s %d 项", name, count)
			if m.sidebarFilterRow(c.Key(name), name, description, count, status.icon, 0, 42, collapsed, m.filter == name) {
				m.filter = name
				if name == "收件箱" {
					m.categoryFilter = 0
					m.advancedTaskFilter = todo.TaskFilter{}
				}
				m.repaint()
			}
		}
		if m.sidebarFilterRow(c.Part("trash"), "回收站", "回收站", len(m.trash), trashIcon, 0, 42, collapsed, m.filter == "回收站") {
			c.After(func() {
				m.filter, m.tab = "回收站", "列表"
				m.reloadTrash()
			})
		}
		ui.Row(c.Part("divider")).FillWidth().Height(1).MarginY(4).Background(m.theme.Border)
		if !collapsed {
			ui.Text(c.Part("category-heading"), "分类").PadLeft(9).FontSize(12).Muted()
		}
		counts := make(map[int64]int, len(m.categories))
		var total int
		for _, task := range m.tasks {
			if matchesFilter(task, m.filter, now) {
				counts[task.CategoryID]++
				total++
			}
		}
		for _, category := range append([]todo.Category{{Name: "全部分类"}}, m.categories...) {
			if category.Hidden {
				continue
			}
			count := counts[category.ID]
			if category.ID == 0 {
				count = total
			}
			row := c.Part("category").KeyInt(int(category.ID))
			description := fmt.Sprintf("分类 %s %d 项", category.Name, count)
			if m.sidebarFilterRow(row, category.Name, description, count, categoryIcon, category.Color, 38, collapsed, m.categoryFilter == category.ID) {
				m.categoryFilter = category.ID
				m.repaint()
			}
		}
		if len(m.savedTaskFilters) > 0 && !collapsed {
			ui.Text(c.Part("saved-heading"), "已保存筛选").PadLeft(9).FontSize(12).Muted()
		}
		for _, filter := range m.savedTaskFilters {
			row := c.Part("saved").Key(filter.Name)
			button := ui.Button(row, filter.Name).Icon(settingsSearchIcon).Ghost().FillWidth().Height(34).Tooltip(filter.Name)
			if collapsed {
				button.IconOnly()
			}
			if button.Clicked() {
				c.After(func() {
					m.advancedTaskFilter, m.advancedTaskFilterOpen = filter, true
					m.namingTaskFilter = false
					m.categoryFilter, m.filter, m.tab = filter.CategoryID, filter.Status, "列表"
					m.batchSelection = nil
					m.repaint()
				})
			}
		}
	})
}

func (m *model) sidebarFilterRow(c ui.C, name, description string, count int, icon gfx.Icon, color uint32, height float32, collapsed, selected bool) bool {
	fill, iconColor := m.theme.Card, m.theme.MutedForeground
	labelColor, countColor, countFill := m.theme.Foreground, m.theme.MutedForeground, m.theme.Muted
	if selected {
		fill, iconColor = m.theme.Secondary, m.theme.Ring
		labelColor, countColor, countFill = m.theme.SecondaryForeground, m.theme.SelectionForeground, m.theme.Selection
	}
	button := ui.Row(c).FillWidth().Height(height).PadX(9).Items(ui.Center).Gap(8).Radius(8).
		Background(fill).HitWith(ui.ID(c), description, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).
		Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring))
	if collapsed {
		button.Justify(ui.Center)
	}
	if collapsed || color != 0 {
		button.Tooltip(description).TooltipOn(ui.TooltipRight)
	}
	button.Children(func() {
		if color != 0 {
			ui.Row(c.Part("dot-slot")).Size(17, 17).Shrink(0).Center().Children(func() { categoryDot(c, color, 9) })
		} else {
			ui.Icon(c, icon).Size(17, 17).Shrink(0).Color(iconColor)
		}
		if collapsed {
			return
		}
		label := ui.Text(c, name).Grow(1).MinWidth(0).FontSize(15).Color(labelColor).Ellipsis()
		if selected {
			label.Bold()
		}
		ui.Row(c).MinWidth(24).Height(22).PadX(5).Center().Radius(7).Background(countFill).Shrink(0).Children(func() {
			ui.Text(c, fmt.Sprint(count)).FontSize(12).Color(countColor)
		})
	})
	return button.Clicked()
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
				if m.panelSearchOpen {
					m.focusTaskSearch = true
				} else {
					m.search = ""
				}
				m.repaint()
			}
			filterButton := ui.Button(c.Part("filter"), "筛选待办").Icon(filterIcon).IconOnly().Outline().Size(36, 36).Radius(9).Tooltip("筛选")
			if m.panelFiltersOpen || m.source != "" && m.source != "全部来源" || filter == "归档" || m.categoryFilter != 0 {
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
			field := ui.TextField(c.Part("search-entry"), &m.search, "搜索待办", "搜索标题、备注或来源").FillWidth().Height(32)
			if m.focusTaskSearch {
				field.RequestFocus()
				m.focusTaskSearch = false
			}
		}
		if m.panelFiltersOpen {
			ui.Row(c.Part("filter-options")).FillWidth().PadX(6).Gap(7).Items(ui.Center).Radius(9).Background(m.theme.Muted).Children(func() {
				m.sourceSelector(c.Part("source"), 132)
				if len(m.categories) > 0 {
					m.categorySelect(c.Part("category-filter"), &m.categoryFilter, "全部分类").Grow(1).MinWidth(0).Height(32)
				}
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
		if filter == "今日" && m.hasNoTaskFilters() {
			m.todaySuggestions(c.Part("suggestions"), now)
		}
		content := c.Part("tasks").Key(filter)
		m.workspaceTaskRows(content, tasks, filter, "列表", now, true)
	})
}

func (m *model) sourceSelector(c ui.C, width float32) ui.Box {
	sources := []string{"全部来源"}
	seen := map[string]bool{"全部来源": true, "": true}
	for _, task := range m.tasks {
		if !seen[task.Source] {
			seen[task.Source] = true
			sources = append(sources, task.Source)
		}
	}
	if !slices.Contains(sources, m.source) {
		m.source = sources[0]
	}
	return ui.Select(c, &m.source, sources, func(value string) string { return value }).Width(width).Label("来源")
}

func (m *model) compactFilters(c ui.C) {
	ui.Row(c).FillWidth().Gap(3).Items(ui.Center).Children(func() {
		for _, name := range []string{"全部", "今日", "收件箱", "未开始", "进行中", "已完成", "已搁置"} {
			button := ui.Button(c.Key(name), name).Ghost().Small().Grow(1).MinWidth(0).Height(30).PadX(5).Radius(8)
			if m.filter == name {
				button.Secondary()
			}
			if button.Clicked() {
				m.filter = name
				if name == "收件箱" {
					m.categoryFilter = 0
					m.advancedTaskFilter = todo.TaskFilter{}
				}
				m.repaint()
			}
		}
	})
}

func (m *model) listHeading(c ui.C, name string, count int) {
	ui.Row(c).Shrink(0).Height(29).PadX(4).Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c.Part("heading"), name).Bold().FontSize(18).MaxWidth(90).Ellipsis().EllipsisTooltip(true)
		ui.Text(c.Part("count"), fmt.Sprintf("%d 项", count)).Muted().FontSize(12)
	})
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
