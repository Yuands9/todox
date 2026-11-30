package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

var filters = []string{"全部", "今日", "未开始", "进行中", "已完成", "已搁置", "归档"}

func (m *model) page(c ui.C, compact bool) {
	ui.Column(c).Fill().Background(m.theme.Card).Children(func() {
		m.titlebar(c.Part("titlebar"), compact)
		body := ui.Row(c.Part("body")).FillWidth().Grow(1).MinHeight(0).PadLeft(workspaceInset).PadBottom(workspaceInset)
		if compact {
			body.PadRight(workspaceInset)
		}
		body.Children(func() {
			ui.Column(c.Part("workspace")).Grow(1).FillHeight().MinWidth(0).MinHeight(0).
				Radius(m.theme.Metrics.RadiusSurface).Background(m.theme.Background).Clip().Children(func() {
				switch {
				case m.restoring:
					ui.Column(c).Grow(1).FillWidth().Center().Children(func() { ui.Text(c, "正在恢复本地备份…") })
				case m.settingsDraft != nil:
					m.settingsView(c.Key("settings"), compact)
				case m.draft != nil:
					m.taskView(c.Key("task"), compact)
				default:
					m.taskList(c.Key("browse"), compact)
				}
			})
			if !compact {
				m.toolRail(c.Part("tools"), false)
			}
		})
		if !compact || m.problem != "" || m.status != "" || m.undoSchedule != nil {
			m.statusBar(c.Part("status"))
		}
		if m.quick != nil {
			m.taskDialogView(c.Key("quick"))
		}
		m.updateDialog(c.Key("update-dialog"), compact)
	})
}

func (m *model) titlebar(c ui.C, compact bool) {
	leading, trailing := c.TitlebarInsets()
	ui.Row(c).FillWidth().Height(titlebarHeight).PadLeft(leading + workspaceInset).PadRight(trailing + 8).
		Gap(7).Items(ui.Center).MovesWindow().Children(func() {
		icon := m.windowIcon()
		ui.Image(c, gfx.Bitmap{Pix: icon.RGBA, Width: icon.Size, Height: icon.Size, Stride: icon.Size * 4}).Size(17, 17)
		ui.Text(c, todoAppName()).FontSize(13).Bold()
		label := "工作台"
		if compact {
			label = ""
		}
		if label != "" {
			ui.Text(c, label).Muted().FontSize(12)
		}
		if compact {
			ui.Row(c).Grow(1)
			menu := ui.Button(c.Part("settings"), "设置").Icon(settingsIcon).IconOnly().Ghost().Size(26, 27).Tooltip("设置")
			if menu.Clicked() {
				c.After(func() {
					if m.settingsDraft != nil {
						m.requestCloseSettings()
					} else {
						m.openSettings()
					}
					m.repaint()
				})
			}
			if ui.Button(c.Part("workbench"), "打开工作台").Icon(workbenchIcon).IconOnly().Ghost().Size(26, 27).Tooltip("打开工作台").Clicked() {
				c.After(func() { m.switchWindow(false, nil) })
			}
			if m.panel != nil {
				pin := ui.Button(c.Part("pin"), "置顶快捷面板").Icon(pinIcon).IconOnly().Ghost().Size(26, 27).Tooltip("切换置顶")
				if m.panel.AlwaysOnTop() {
					pin.Secondary()
				}
				if pin.Clicked() {
					c.After(func() { m.report(m.panel.SetAlwaysOnTop(!m.panel.AlwaysOnTop()), ""); m.repaint() })
				}
			}
		}
	})
}

func railButton(c ui.C, icon gfx.Icon, label string) ui.Box {
	return ui.Button(c, label).Icon(icon).IconOnly().Ghost().Size(32, 34).Radius(11).
		Tooltip(label).TooltipOn(ui.TooltipLeft)
}

func (m *model) toolRail(c ui.C, compact bool) {
	ui.Column(c).Width(toolRailWidth).Shrink(0).FillHeight().PadX(6).PadY(4).Gap(6).Children(func() {
		target, icon := "切换到快捷面板", panelIcon
		if compact {
			target, icon = "切换到工作台", workbenchIcon
		}
		if railButton(c.Key("mode"), icon, target).Clicked() {
			c.After(func() { m.switchWindow(!compact, nil) })
		}
		if !compact && m.workbench != nil {
			pinned := m.workbench.AlwaysOnTop()
			label := "置顶工作台"
			if pinned {
				label = "取消置顶"
			}
			button := railButton(c.Key("pin"), pinIcon, label)
			if pinned {
				button.Secondary()
			}
			if button.Clicked() {
				c.After(func() { m.report(m.workbench.SetAlwaysOnTop(!pinned), ""); m.repaint() })
			}
		}
		active := m.settings.FocusEnd > time.Now().Unix()
		label := "开始专注"
		if active {
			label = "结束专注"
		}
		focus := railButton(c.Key("focus"), focusIcon, label).Disabled(m.restoring)
		if active {
			focus.Secondary()
		}
		if focus.Clicked() {
			c.After(m.toggleFocus)
		}
		ui.Column(c).Grow(1)
		if _, available := m.updateCheck.availableRelease(); (available || m.updateCheck != nil &&
			(m.updateCheck.download != nil || m.updateCheck.staged != nil)) &&
			railButton(c.Key("update"), updateAvailableIcon, "发现新版本").Color(m.theme.Success).Disabled(m.restoring).Clicked() {
			c.After(func() { m.updateCheck.dialog = true; m.repaint() })
		}
		if railButton(c.Key("theme"), themeIcon, "切换颜色主题").Disabled(m.restoring).Clicked() {
			c.After(m.toggleTheme)
		}
		settings := railButton(c.Key("settings"), settingsIcon, "设置").Disabled(m.restoring)
		if m.settingsDraft != nil {
			settings.Secondary()
		}
		if settings.Clicked() {
			c.After(func() {
				if m.settingsDraft != nil {
					m.requestCloseSettings()
				} else {
					m.openSettings()
				}
			})
		}
	})
}

func (m *model) statusBar(c ui.C) {
	now := time.Now()
	var today, done int
	for _, task := range m.tasks {
		if task.IsToday(now) {
			today++
		}
		if task.State == todo.Done && !task.Archived {
			done++
		}
	}
	value, color := m.status, m.theme.MutedForeground
	if m.problem != "" {
		value, color = m.problem, m.theme.Danger
	}
	if value == "" {
		value = "就绪"
	}
	ui.Row(c.Key("divider")).FillWidth().Height(1).Background(m.theme.Border)
	ui.Row(c).FillWidth().Height(28).PadLeft(12).PadRight(12).Gap(9).Items(ui.Center).Children(func() {
		ui.Row(c).Size(4, 4).Radius(2).Background(m.theme.Ring)
		ui.Text(c, value).Grow(1).MinWidth(0).FontSize(12).Ellipsis().EllipsisTooltip(true).Color(color)
		if m.undoSchedule != nil && m.problem == "" && m.draft == nil && m.settingsDraft == nil && !m.restoring {
			if ui.Button(c, "撤销排期").Ghost().Small().Height(25).Clicked() {
				m.undoScheduling()
			}
		}
		if m.problem != "" || m.status != "" {
			if ui.Button(c, "关闭提示").Icon(closeIcon).IconOnly().Ghost().Size(24, 24).Tooltip("关闭提示").Clicked() {
				m.problem, m.status = "", ""
			}
		}
		if left := m.settings.FocusEnd - now.Unix(); left > 0 {
			ui.Text(c, fmt.Sprintf("专注 %02d:%02d", left/60, left%60)).Color(m.theme.Ring).FontSize(12)
		}
		ui.Text(c, fmt.Sprintf("今日 %d   已完成 %d", today, done)).Muted().FontSize(12)
	})
}

func (m *model) taskList(c ui.C, compact bool) {
	now := time.Now()
	view := m.tab
	if compact {
		m.compactTaskList(c, now)
		return
	}
	filter := m.filter
	if view == "记录" {
		filter = "记录"
	}
	var tasks []todo.Task
	if view != "项目" {
		tasks = m.visibleTasks(filter, now)
	}
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Pad(12).Gap(10).Children(func() {
		ui.Row(c.Part("toolbar")).FillWidth().Height(taskHeaderHeight).Gap(5).Items(ui.Center).Children(func() {
			m.workbenchTabs(c.Part("views"))
			ui.Row(c).Grow(1)
			if view == "项目" {
				page := &m.projectPage
				editing := page.edit != nil || page.phase != nil || page.advance || page.note
				if !editing && taskPrimaryButton(c.Part("project-new"), "新建项目", addIcon).Clicked() {
					c.After(m.newProject)
				}
			} else if taskPrimaryButton(c.Part("new"), "新建任务", addIcon).Clicked() {
				c.After(m.newTask)
			}
		})
		if view == "项目" {
			if m.reminderTaskID != 0 {
				m.reminderBanner(c)
			}
			m.projectContent(c.Part("projects"), now)
			return
		}
		ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.TextField(c, &m.search, "搜索待办", "搜索标题、备注或来源").Grow(1).MinWidth(80)
			m.sourceSelector(c.Key("source"), 104)
			if view == "看板" || view == "日历" {
				ui.Select(c.Key("filter"), &m.filter, filters, func(value string) string { return value }).Width(80).Label("状态")
			}
		})
		if m.reminderTaskID != 0 {
			m.reminderBanner(c)
		}
		ui.Row(c.Key(view)).FillWidth().Grow(1).MinHeight(0).Gap(12).Children(func() {
			if view == "列表" {
				m.listFilters(c.Key("filters"), now)
			}
			content := c.Key(view).Key(filter)
			if view == "列表" || view == "记录" {
				m.workspaceTaskRows(content, tasks, filter, view, now, false)
				return
			}
			ui.Scroll(content).Grow(1).MinWidth(0).FillHeight().Gap(8).Children(func() {
				switch view {
				case "看板":
					m.board(content, tasks)
				case "日历":
					m.calendar(content, tasks)
				}
			})
		})
	})
}

func (m *model) workbenchTabs(c ui.C) {
	ui.Row(c).Height(34).Pad(3).Gap(3).Items(ui.Center).Radius(9).Background(m.theme.Card).
		Border(1, m.theme.Border).Children(func() {
		for _, view := range []struct {
			label string
			icon  gfx.Icon
		}{{"列表", stepsIcon}, {"看板", workbenchIcon}, {"日历", calendarIcon}, {"记录", clockIcon}, {"项目", storageIcon}} {
			selected := m.tab == view.label
			textColor, iconColor := m.theme.MutedForeground, m.theme.MutedForeground
			item := c.Key(view.label)
			id := ui.ID(item)
			tab := ui.Row(item).Size(64, 28).Center().Gap(5).Radius(6).
				HitWith(id, view.label, gfx.HitOptions{Role: gfx.RoleTab, Selected: selected}).
				Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring))
			if selected {
				tab.Background(m.theme.Secondary)
				textColor, iconColor = m.theme.SecondaryForeground, m.theme.Ring
			}
			tab.Children(func() {
				ui.Icon(item, view.icon).Size(14, 14).Color(iconColor)
				ui.Text(item, view.label).FontSize(13).Color(textColor)
			})
			if tab.Clicked() && !selected {
				c.After(func() {
					m.tab = view.label
					if view.label != "项目" {
						m.projectPage.history = nil
					}
					m.repaint()
				})
			}
		}
	})
}

func (m *model) visibleTasks(filter string, now time.Time) []todo.Task {
	var result []todo.Task
	query := strings.ToLower(strings.TrimSpace(m.search))
	if query != "" && m.phonetic == nil {
		m.phonetic = phoneticIndex(m.tasks)
	}
	phoneticQuery := strings.Join(strings.Fields(query), "")
	for _, task := range m.tasks {
		if !matchesFilter(task, filter, now) || (m.source != "" && m.source != "全部来源" && m.source != task.Source) {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(task.Title+"\n"+task.Notes+"\n"+task.Source), query) && !strings.Contains(m.phonetic[task.ID], phoneticQuery) {
			continue
		}
		result = append(result, task)
	}
	slices.SortStableFunc(result, m.compareTaskOrder)
	return result
}

func (m *model) compareTaskOrder(a, b todo.Task) int {
	aDone, bDone := a.State == todo.Done, b.State == todo.Done
	if aDone != bDone {
		if aDone {
			return 1
		}
		return -1
	}
	if aDone {
		if order := cmp.Compare(b.CompletedAt, a.CompletedAt); order != 0 {
			return order
		}
	} else {
		if a.Urgent != b.Urgent {
			if a.Urgent {
				return -1
			}
			return 1
		}
		if m.settings.SortByDue {
			if order := compareDue(a, b); order != 0 {
				return order
			}
		}
	}
	if order := cmp.Compare(b.CreatedAt, a.CreatedAt); order != 0 {
		return order
	}
	return cmp.Compare(b.ID, a.ID)
}

func compareDue(a, b todo.Task) int {
	if a.Due == "" && b.Due != "" {
		return 1
	}
	if b.Due == "" && a.Due != "" {
		return -1
	}
	return cmp.Compare(a.Due, b.Due)
}

func stateLabel(state todo.State) string {
	switch state {
	case todo.Active:
		return "进行中"
	case todo.Done:
		return "已完成"
	case todo.Paused:
		return "已搁置"
	default:
		return "未开始"
	}
}

func (m *model) taskStateLabel(task todo.Task) string {
	if task.Archived {
		return "已归档"
	}
	if task.State == todo.Active {
		for _, stage := range m.stages {
			if stage.ID == task.StageID {
				return stage.Name
			}
		}
	}
	return stateLabel(task.State)
}

func (m *model) board(c ui.C, tasks []todo.Task) {
	ui.Grid(c, 190).FillWidth().Gap(10).Children(func() {
		m.boardColumn(c.Key("pending"), "未开始", tasks, func(task todo.Task) bool { return task.State == todo.Pending })
		for i, stage := range m.stages {
			m.boardColumn(c.KeyInt(int(stage.ID)), stage.Name, tasks, func(task todo.Task) bool {
				return task.State == todo.Active && (task.StageID == stage.ID || i == 0 && task.StageID == 0)
			})
		}
		m.boardColumn(c.Key("done"), "已完成", tasks, func(task todo.Task) bool { return task.State == todo.Done })
		m.boardColumn(c.Key("paused"), "已搁置", tasks, func(task todo.Task) bool { return task.State == todo.Paused })
	})
}

func (m *model) boardColumn(c ui.C, title string, tasks []todo.Task, accept func(todo.Task) bool) {
	ui.Column(c).FillWidth().Pad(8).Gap(6).Radius(10).Background(m.theme.Card).Children(func() {
		filtered := slices.DeleteFunc(slices.Clone(tasks), func(task todo.Task) bool { return !accept(task) })
		ui.Text(c, fmt.Sprintf("%s  %d", title, len(filtered))).Bold().Pad(4)
		for _, task := range filtered {
			m.taskCard(c.KeyInt(int(task.ID)), task, workbenchCards, true)
		}
	})
}

type scheduleChange struct {
	ID            int64
	Before, After string
}

var calendarWeekdays = []string{"一", "二", "三", "四", "五", "六", "日"}

func monthStart(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, date.Location())
}

func calendarFirstDay(month time.Time) time.Time {
	return month.AddDate(0, 0, -((int(month.Weekday()) + 6) % 7))
}

func (m *model) calendar(c ui.C, tasks []todo.Task) {
	m.dragTaskIDs = make(map[gfx.ID]int64)
	m.calendarTargets = make(map[gfx.ID]time.Time)
	ui.Row(c).FillWidth().Gap(12).Items(ui.Start).Children(func() {
		ui.Column(c.Key("month")).Grow(1).MinWidth(300).Gap(8).Children(func() {
			m.monthCalendar(c.Key("month"), tasks)
		})
		ui.Column(c.Key("queue")).Width(215).Gap(7).Pad(9).Radius(12).Background(m.theme.Card).Children(func() {
			m.scheduleQueue(c.Key("queue"), tasks)
		})
	})
}

func (m *model) monthCalendar(c ui.C, tasks []todo.Task) {
	month := monthStart(m.calendarMonth)
	ui.Row(c).FillWidth().Gap(8).Items(ui.Center).Children(func() {
		if ui.Button(c, "上月").Outline().Small().Clicked() {
			m.calendarMonth = month.AddDate(0, -1, 0)
		}
		ui.Text(c, month.Format("2006 年 01 月")).Grow(1).Bold().FontSize(16)
		if ui.Button(c, "下月").Outline().Small().Clicked() {
			m.calendarMonth = month.AddDate(0, 1, 0)
		}
	})
	counts := make(map[string]int)
	for _, task := range tasks {
		counts[task.Due]++
	}
	ui.Column(c).FillWidth().Gap(4).Pad(8).Radius(12).Background(m.theme.Card).Children(func() {
		ui.Row(c).FillWidth().Gap(4).Children(func() {
			for _, label := range calendarWeekdays {
				ui.Text(c, label).Grow(1).TextCenter().Muted()
			}
		})
		first := calendarFirstDay(month)
		for week := range 6 {
			ui.Row(c.KeyInt(week)).FillWidth().Gap(4).Children(func() {
				for day := range 7 {
					date := first.AddDate(0, 0, week*7+day)
					key := date.Format(todo.DateLayout)
					dayContext := c.Key(key)
					label := fmt.Sprint(date.Day())
					if count := counts[key]; count != 0 {
						label = fmt.Sprintf("%s · %d", label, count)
					}
					id := ui.ID(dayContext)
					m.calendarTargets[id] = date
					ui.Row(dayContext).Grow(1).MinWidth(28).Hit(id, key).DropTarget(&m.calendarDrag, nil, m.dropOnCalendar).Children(func() {
						button := ui.Button(dayContext, label).FillWidth().Ghost().Small().Radius(gfx.RadiusFull)
						if key == m.calendarDay.Format(todo.DateLayout) {
							button.Secondary()
						}
						if button.Clicked() {
							m.calendarDay = date
							if m.schedulingTaskID != 0 {
								m.scheduleTask(m.schedulingTaskID, date)
							}
						}
					})
				}
			})
		}
	})
	if m.schedulingTaskID != 0 {
		ui.Row(c).FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "点击日期，为选中的任务排期").Grow(1).Color(m.theme.Primary)
			if ui.Button(c, "取消").Small().Ghost().Clicked() {
				m.schedulingTaskID = 0
			}
		})
	}
	day := m.calendarDay.Format(todo.DateLayout)
	ui.Text(c, day+" 的待办").Bold()
	selected := slices.DeleteFunc(slices.Clone(tasks), func(task todo.Task) bool { return task.Due != day })
	if len(selected) == 0 {
		ui.Text(c, "当天没有排期").Muted()
	} else {
		for _, task := range selected {
			m.taskCard(c.Key("scheduled").KeyInt(int(task.ID)), task, workbenchCards, true)
		}
	}
}

func (m *model) scheduleQueue(c ui.C, tasks []todo.Task) {
	ui.Text(c, "安排交付日期").Bold()
	ui.Text(c, "拖到日期，或依次点选").Muted().FontSize(12)
	ui.Scroll(c).FillWidth().Height(250).Gap(5).Children(func() {
		for _, task := range tasks {
			if task.State == todo.Done || task.Archived {
				continue
			}
			row := c.KeyInt(int(task.ID))
			id := ui.ID(row)
			m.dragTaskIDs[id] = task.ID
			color := m.theme.Muted
			if m.schedulingTaskID == task.ID {
				color = m.theme.Primary
			}
			box := ui.Row(row).FillWidth().Pad(8).Radius(8).Background(color).Hit(id, "安排 "+task.Title).DragSource(&m.calendarDrag)
			if box.Clicked() {
				m.schedulingTaskID = task.ID
			}
			box.Children(func() {
				label := ui.Text(row, task.Title).Grow(1).Ellipsis()
				if m.schedulingTaskID == task.ID {
					label.Color(m.theme.PrimaryForeground)
				}
			})
		}
	})
}

func (m *model) dropOnCalendar(source, target gfx.ID) {
	id, date := m.dragTaskIDs[source], m.calendarTargets[target]
	if id != 0 && !date.IsZero() {
		m.scheduleTask(id, date)
	}
}

func (m *model) scheduleTask(id int64, date time.Time) {
	if m.setDue(id, date.Format(todo.DateLayout)) {
		m.schedulingTaskID, m.calendarDay = 0, date
	}
}

func (m *model) setDue(id int64, key string) bool {
	for _, task := range m.tasks {
		if task.ID == id {
			if task.Archived || task.State == todo.Done || key == "" && task.Repeat != todo.NoRepeat {
				return false
			}
			if task.Due == key {
				return true
			}
			message := "已安排到 " + key
			if key == "" {
				message = "已清除交付日期"
			}
			if !m.report(m.store.Schedule(id, key), message) {
				return false
			}
			m.undoSchedule = &scheduleChange{ID: id, Before: task.Due, After: key}
			m.syncDraftDue(id, key)
			m.refreshTask(id)
			return true
		}
	}
	return false
}

func (m *model) undoScheduling() {
	change := m.undoSchedule
	m.undoSchedule = nil
	for _, task := range m.tasks {
		if task.ID == change.ID && task.Due == change.After {
			if m.report(m.store.Schedule(change.ID, change.Before), "已撤销这次排期") {
				m.syncDraftDue(change.ID, change.Before)
				m.refreshTask(change.ID)
			}
			return
		}
	}
	m.fail(errors.New("该任务的排期已经变化"))
}

func (m *model) syncDraftDue(id int64, due string) {
	form := m.draft
	if form == nil || form.task.ID != id {
		return
	}
	if form.task.Due == form.original.Due {
		form.task.Due = due
	}
	form.original.Due = due
}

func (m *model) setState(task todo.Task, state todo.State, stageID int64) {
	if m.report(m.store.SetState(task.ID, state, stageID, time.Now()), "已更新任务状态") {
		if m.ball != nil {
			switch {
			case state == todo.Done && task.State != todo.Done:
				m.ball.React(desktop.BallCompleted)
			case state == todo.Active && (task.State != todo.Active || task.StageID != stageID):
				m.ball.React(desktop.BallProgress)
			}
		}
		if m.draft != nil && m.draft.task.ID == task.ID {
			m.draft.task.State = state
			if state == todo.Active || state == todo.Pending {
				m.draft.task.StageID = stageID
			}
		}
		if task.Repeat != todo.NoRepeat && state == todo.Done {
			m.reload()
		} else {
			m.refreshTask(task.ID)
			if task.ProjectFollowUp && state == todo.Done && m.projectPage.id == task.ProjectID {
				m.reloadProjectEvents()
			}
		}
		m.reschedule()
	}
}
