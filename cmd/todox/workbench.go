//go:build windows || darwin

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

var filters = []string{"全部", "今日", "收件箱", "未开始", "进行中", "已完成", "已搁置", "归档"}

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
	counts := m.taskCounts(now)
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
			if m.undoSchedule.CanShift && !m.undoSchedule.Shifted && ui.Button(c.Part("shift-reminders"), "提醒一起顺延").Ghost().Small().Height(25).Clicked() {
				c.After(m.shiftScheduleReminders)
			}
			if ui.Button(c, "撤销排期").Ghost().Small().Height(25).Clicked() {
				m.undoScheduling()
			}
		}
		if m.lastTrashedTask != 0 && m.problem == "" && m.settingsDraft == nil && !m.restoring {
			if ui.Button(c.Part("undo-delete"), "撤销删除").Ghost().Small().Height(25).Clicked() {
				c.After(func() { m.restoreTrashTask(m.lastTrashedTask) })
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
		ui.Text(c, fmt.Sprintf("今日 %d   已完成 %d", counts.today, counts.done)).Muted().FontSize(12)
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
		ui.Row(c.Part("toolbar")).FillWidth().Height(taskHeaderHeight).Gap(12).Items(ui.Center).Children(func() {
			m.workbenchTabs(c.Part("views"))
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
		if m.reminderTaskID != 0 {
			m.reminderBanner(c)
		}
		ui.Row(c.Part("workspace")).FillWidth().Grow(1).MinHeight(0).Gap(12).Items(ui.Stretch).Children(func() {
			if view == "列表" || view == "看板" {
				m.listFilters(c.Key("filters"), now)
			}
			ui.Column(c.Part("results")).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Gap(8).Children(func() {
				if filter == "回收站" {
					m.trashList(c.Part("trash-list"))
					return
				}
				m.workbenchTaskFilters(c.Part("task-filters"), view, filter, len(tasks))
				if view == "列表" {
					m.listManagementActions(c.Part("list-actions"))
				}
				if view == "列表" && m.advancedTaskFilterOpen {
					m.advancedFilterPanel(c.Part("advanced-filters"))
				}
				if view == "列表" && !m.advancedTaskFilterOpen {
					m.activeTaskFilters(c.Part("active-filters"))
				}
				if view == "列表" && m.batchSelection != nil {
					m.batchTaskPanel(c.Part("batch"), tasks)
				}
				if view == "列表" && filter == "今日" && m.batchSelection == nil && m.hasNoTaskFilters() {
					m.todaySuggestions(c.Part("suggestions"), now)
				}
				content := c.Key(view).Key(filter).KeyInt(int(m.categoryFilter))
				if view == "列表" || view == "记录" {
					m.workspaceTaskRows(content, tasks, filter, view, now, false)
					return
				}
				ui.Scroll(content).FillWidth().Grow(1).MinHeight(0).Gap(8).Children(func() {
					switch view {
					case "看板":
						m.board(content, tasks)
					case "日历":
						m.calendar(content, tasks)
					}
				})
			})
		})
	})
}

func (m *model) workbenchTaskFilters(c ui.C, view, filter string, count int) {
	ui.Row(c).FillWidth().Height(42).Gap(12).Items(ui.Center).Children(func() {
		switch view {
		case "日历":
			ui.Select(c.Part("category"), &m.filter, filters, func(value string) string { return value }).
				Width(94).Height(38).Shrink(0).Label("状态")
		case "记录":
			m.listHeading(c.Part("heading"), "完成记录", count)
		default:
			title := filter
			if category := m.category(m.categoryFilter); category.ID != 0 && filter == "全部" {
				title = category.Name
			}
			m.listHeading(c.Part("heading"), title, count)
		}
		if (view == "日历" || view == "记录") && len(m.categories) > 0 {
			m.categorySelect(c.Part("category-filter"), &m.categoryFilter, "全部分类").Width(116).Height(38).Shrink(0)
		}
		search := ui.TextField(c.Part("search"), &m.search, "搜索待办", "搜索待办…").Icon(settingsSearchIcon).
			Grow(1).MinWidth(136).Height(40).FontSize(15).Radius(9).
			Tooltip("搜索标题、备注、来源或拼音 · " + workspaceShortcut('f'))
		if m.focusTaskSearch {
			search.RequestFocus()
			m.focusTaskSearch = false
		}
		if m.search != "" && search.Action(closeIcon, "清除搜索").ActionClicked() {
			c.After(func() {
				m.search = ""
				m.repaint()
			})
		}
		m.sourceSelector(c.Part("source"), 110).Height(38).Shrink(0)
	})
}

func (m *model) workbenchTabs(c ui.C) {
	ui.Row(c).Grow(1).MinWidth(0).Height(48).Pad(4).Gap(4).Items(ui.Center).Radius(11).Background(m.theme.Card).
		Border(1, m.theme.Border).Children(func() {
		for _, view := range []struct {
			label string
			icon  gfx.Icon
		}{{"列表", stepsIcon}, {"看板", workbenchIcon}, {"日历", calendarIcon}, {"记录", clockIcon}, {"项目", storageIcon}} {
			selected := m.tab == view.label
			textColor, iconColor := m.theme.MutedForeground, m.theme.MutedForeground
			item := c.Key(view.label)
			id := ui.ID(item)
			tab := ui.Row(item).Width(88).Grow(1).MinWidth(0).Height(38).Center().Gap(7).Radius(8).
				HitWith(id, view.label, gfx.HitOptions{Role: gfx.RoleTab, Selected: selected}).
				Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring))
			if selected {
				tab.Background(m.theme.Secondary)
				textColor, iconColor = m.theme.SecondaryForeground, m.theme.Ring
			}
			tab.Children(func() {
				ui.Icon(item, view.icon).Size(16, 16).Color(iconColor)
				ui.Text(item, view.label).FontSize(15).Bold().Color(textColor)
			})
			if tab.Clicked() && !selected {
				c.After(func() {
					m.cards[workbenchCards] = nil
					if m.tab == "看板" {
						m.boardTasks, m.boardLists = boardTaskView{}, nil
					}
					if m.tab == "日历" {
						m.clearCalendarTaskView()
					}
					m.tab = view.label
					if view.label != "列表" && m.filter == "回收站" {
						m.filter = "全部"
						m.trash = nil
					}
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
	query := strings.ToLower(strings.TrimSpace(m.search))
	key := taskViewKey{tasks: taskStamp(m.tasks, m.taskRevision), day: now.Format(todo.DateLayout),
		view: m.tab, filter: filter, query: query, source: m.source, category: m.categoryFilter, sortByDue: m.settings.SortByDue}
	if m.tab == "列表" {
		key.project, key.due = m.advancedTaskFilter.ProjectID, m.advancedTaskFilter.Due
	}
	if filter == "今日" {
		key.todayCount = m.taskCounts(now).today
	}
	if key == m.filteredTasks.key {
		return m.filteredTasks.tasks
	}
	capacity := len(m.tasks)
	if query != "" || key.category != 0 || key.project != 0 || filter != "全部" {
		capacity = min(capacity, 128)
	}
	result := make([]todo.Task, 0, capacity)
	phoneticQuery := strings.Join(strings.Fields(query), "")
	for _, task := range m.tasks {
		if !matchesFilter(task, filter, now) || (m.source != "" && m.source != "全部来源" && m.source != task.Source) ||
			(m.categoryFilter != 0 && task.CategoryID != m.categoryFilter) {
			continue
		}
		if m.tab == "列表" && !m.advancedTaskFilter.Matches(task, now) {
			continue
		}
		if query != "" && !matchesTaskText(task, query) {
			phonetic, cached := m.phonetic[task.ID]
			if !cached {
				if m.phonetic == nil {
					m.phonetic = make(map[int64]string)
				}
				phonetic = taskPhonetics(task)
				m.phonetic[task.ID] = phonetic
			}
			if !strings.Contains(phonetic, phoneticQuery) {
				continue
			}
		}
		result = append(result, task)
	}
	slices.SortStableFunc(result, m.compareTaskOrder)
	m.filteredTasks = taskViewCache{key: key, tasks: result}
	return result
}

func (m *model) compareTaskOrder(a, b todo.Task) int {
	return compareTaskOrder(a, b, m.settings.SortByDue)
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

type boardTaskView struct {
	stamp   taskSetStamp
	stages  []todo.Stage
	columns [][]*todo.Task
}

func (m *model) board(c ui.C, tasks []todo.Task) {
	stages := m.stages
	if len(stages) == 0 {
		stages = []todo.Stage{{Name: "进行中"}}
	}
	done, paused := len(stages)+1, len(stages)+2
	stamp := taskStamp(tasks, m.taskRevision)
	if m.boardTasks.columns == nil || stamp != m.boardTasks.stamp || !slices.Equal(stages, m.boardTasks.stages) {
		stageColumns := make(map[int64]int, len(stages))
		for i, stage := range stages {
			stageColumns[stage.ID] = i + 1
		}
		columns := make([][]*todo.Task, len(stages)+3)
		for i := range tasks {
			task := &tasks[i]
			column := 0
			switch task.State {
			case todo.Active:
				column = max(1, stageColumns[task.StageID])
			case todo.Done:
				column = done
			case todo.Paused:
				column = paused
			}
			columns[column] = append(columns[column], task)
		}
		m.boardTasks = boardTaskView{stamp: stamp, stages: slices.Clone(stages), columns: columns}
	}
	columns := m.boardTasks.columns
	ui.Flow(c).FillWidth().Gap(10).Children(func() {
		m.boardColumn(c, "pending", "未开始", columns[0])
		for i, stage := range stages {
			m.boardColumn(c, fmt.Sprint(stage.ID), stage.Name, columns[i+1])
		}
		m.boardColumn(c, "done", "已完成", columns[done])
		m.boardColumn(c, "paused", "已搁置", columns[paused])
	})
}

func (m *model) boardColumn(c ui.C, key, title string, tasks []*todo.Task) {
	c = c.Key(key)
	ui.Column(c).Basis(190).Grow(1).MinWidth(0).Pad(8).Gap(6).Radius(10).Background(m.theme.Card).Children(func() {
		ui.Text(c, fmt.Sprintf("%s  %d", title, len(tasks))).Bold().Pad(4)
		if len(tasks) == 0 {
			return
		}
		if m.boardLists == nil {
			m.boardLists = make(map[string]*workspaceTaskList)
		}
		list := m.boardLists[key]
		if list == nil {
			list = new(workspaceTaskList)
			m.boardLists[key] = list
		}
		if task := virtualTasks(c.Part("cards"), list, tasks, min(370, float32(len(tasks))*94), title+"任务", func(row ui.C, task *todo.Task) {
			m.taskCard(row, *task, workbenchCards, true, nil)
		}); task != nil {
			c.After(func() { m.openCardTask(task.ID, workbenchCards, "内容") })
		}
	})
}

type scheduleChange struct {
	ID            int64
	Before, After string
	CanShift      bool
	Shifted       bool
}

var calendarWeekdays = []string{"一", "二", "三", "四", "五", "六", "日"}

func monthStart(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), 1, 0, 0, 0, 0, date.Location())
}

func calendarFirstDay(month time.Time) time.Time {
	return month.AddDate(0, 0, -((int(month.Weekday()) + 6) % 7))
}

type calendarTaskView struct {
	stamp    taskSetStamp
	days     map[string][]*todo.Task
	queue    []*todo.Task
	day      string
	selected []*todo.Task
}

func (m *model) clearCalendarTaskView() {
	m.calendarTaskView = calendarTaskView{}
	m.calendarQueueList, m.calendarDayList = workspaceTaskList{}, workspaceTaskList{}
	m.dragTaskIDs, m.calendarTargets = nil, nil
}

func (m *model) calendar(c ui.C, tasks []todo.Task) {
	stamp := taskStamp(tasks, m.taskRevision)
	if m.calendarTaskView.days == nil || stamp != m.calendarTaskView.stamp {
		view := calendarTaskView{stamp: stamp, days: make(map[string][]*todo.Task)}
		for i := range tasks {
			task := &tasks[i]
			if task.Due != "" {
				view.days[task.Due] = append(view.days[task.Due], task)
			}
			if day := task.ScheduledDay(); day != "" && day != task.Due {
				view.days[day] = append(view.days[day], task)
			}
			if task.State != todo.Done && !task.Archived {
				view.queue = append(view.queue, task)
			}
		}
		m.calendarTaskView = view
		clear(m.dragTaskIDs)
	}
	if m.dragTaskIDs == nil {
		m.dragTaskIDs = make(map[gfx.ID]int64)
		m.calendarTargets = make(map[gfx.ID]time.Time)
	}
	clear(m.calendarTargets)
	ui.Column(c).FillWidth().Gap(12).Children(func() {
		ui.Row(c.Part("panels")).FillWidth().Gap(12).Items(ui.Stretch).Children(func() {
			ui.Column(c.Part("month")).Grow(1).MinWidth(0).Gap(8).Pad(12).Radius(12).
				Border(1, m.theme.Border).Background(m.theme.Card).Children(func() {
				m.monthCalendar(c.Part("month-grid"))
			})
			ui.Column(c.Part("queue")).Width(215).Shrink(0).Gap(8).Pad(12).Radius(12).
				Border(1, m.theme.Border).Background(m.theme.Card).Children(func() {
				m.scheduleQueue(c.Part("schedule"), m.calendarTaskView.queue)
			})
		})
		m.calendarTasks(c.Part("day-tasks"))
	})
}

func (m *model) monthCalendar(c ui.C) {
	month := monthStart(m.calendarMonth)
	first, weeks := calendarFirstDay(month), 6
	title := month.Format("2006 年 01 月")
	previous, next, toggle := "上月", "下月", "周视图"
	if m.calendarWeek {
		first, weeks = calendarFirstDay(m.calendarDay), 1
		title = first.Format("2006-01-02") + " 至 " + first.AddDate(0, 0, 6).Format("01-02")
		previous, next, toggle = "上周", "下周", "月视图"
	}
	ui.Row(c.Part("month-header")).FillWidth().Height(36).Gap(8).Items(ui.Center).Children(func() {
		if ui.Button(c.Part("previous"), previous).Icon(backIcon).IconOnly().Outline().Size(36, 36).Tooltip(previous).Clicked() {
			m.moveCalendar(-1)
		}
		ui.Text(c, title).Grow(1).MinWidth(0).TextCenter().Bold().FontSize(17)
		if ui.Button(c.Part("next"), next).Icon(nextIcon).IconOnly().Outline().Size(36, 36).Tooltip(next).Clicked() {
			m.moveCalendar(1)
		}
		if ui.Button(c.Part("period"), toggle).Outline().Small().Clicked() {
			if !m.calendarWeek && monthStart(m.calendarDay) != month {
				m.calendarDay = month
			}
			m.calendarMonth = monthStart(m.calendarDay)
			m.calendarWeek = !m.calendarWeek
		}
	})
	const cellGap = 4
	today := time.Now().In(month.Location()).Format(todo.DateLayout)
	selected := m.calendarDay.Format(todo.DateLayout)
	ui.Column(c.Part("weeks")).FillWidth().Gap(cellGap).Children(func() {
		ui.Row(c.Part("weekdays")).FillWidth().Gap(cellGap).Items(ui.Center).Height(26).Children(func() {
			for _, label := range calendarWeekdays {
				ui.Text(c.Key(label), label).Basis(0).Grow(1).MinWidth(0).TextCenter().Muted().FontSize(13)
			}
		})
		for week := range weeks {
			ui.Row(c.KeyInt(week)).FillWidth().Gap(cellGap).Children(func() {
				for day := range 7 {
					date := first.AddDate(0, 0, week*7+day)
					key := date.Format(todo.DateLayout)
					dayContext := c.Key(key)
					id := ui.ID(dayContext)
					m.calendarTargets[id] = date
					color, countColor, countFill := m.theme.Foreground, m.theme.MutedForeground, m.theme.Muted
					cell := ui.Column(dayContext).Basis(0).Grow(1).MinWidth(0).Height(38).Items(ui.Center).Justify(ui.Center).
						Gap(1).Radius(8).HitWith(id, key, gfx.HitOptions{Role: gfx.RoleButton, Selected: key == selected}).
						Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring)).
						DropTarget(&m.calendarDrag, nil, m.dropOnCalendar)
					switch {
					case key == selected:
						cell.Background(m.theme.Secondary)
						color, countColor, countFill = m.theme.SecondaryForeground, m.theme.SelectionForeground, m.theme.Selection
					case key == today:
						cell.Border(1, m.theme.Ring)
						color = m.theme.Ring
					case !m.calendarWeek && date.Month() != month.Month():
						color = m.theme.MutedForeground
					}
					count, tooltip := len(m.calendarTaskView.days[key]), key
					if count > 0 {
						tooltip = fmt.Sprintf("%s · %d 项待办", key, count)
					}
					cell.Tooltip(tooltip)
					cell.Children(func() {
						ui.Text(dayContext, fmt.Sprint(date.Day())).FillWidth().TextCenter().FontSize(14).Bold().Color(color)
						badge := ui.Row(dayContext.Part("count")).Height(14).Center()
						if count > 0 {
							badge.MinWidth(20).PadX(4).Radius(6).Background(countFill).Children(func() {
								ui.Text(dayContext, fmt.Sprint(count)).FontSize(11).Color(countColor)
							})
						}
					})
					if cell.Clicked() {
						c.After(func() {
							m.calendarDay = date
							if m.schedulingTaskID != 0 {
								m.scheduleTask(m.schedulingTaskID, date)
							}
							m.repaint()
						})
					}
				}
			})
		}
	})
}

func (m *model) moveCalendar(direction int) {
	if m.calendarWeek {
		m.calendarDay = m.calendarDay.AddDate(0, 0, direction*7)
		m.calendarMonth = monthStart(m.calendarDay)
		return
	}
	m.calendarMonth = monthStart(m.calendarMonth).AddDate(0, direction, 0)
}

func (m *model) calendarTasks(c ui.C) {
	ui.Column(c).FillWidth().Gap(8).Pad(12).Radius(12).
		Border(1, m.theme.Border).Background(m.theme.Card).Children(func() {
		if m.schedulingTaskID != 0 {
			ui.Row(c).FillWidth().Items(ui.Center).Gap(8).Children(func() {
				ui.Text(c, "点击日期，为选中的任务排期").Grow(1).Color(m.theme.Primary)
				if ui.Button(c, "取消").Small().Ghost().Clicked() {
					m.schedulingTaskID = 0
				}
			})
		}
		day := m.calendarDay.Format(todo.DateLayout)
		ui.Row(c.Part("day-heading")).FillWidth().Items(ui.Center).Gap(8).Children(func() {
			ui.Text(c, day+" 的待办").Bold().Grow(1)
			if ui.Button(c.Part("add-slot"), "新增时段任务").Icon(addIcon).Outline().Small().Clicked() {
				c.After(func() {
					if m.draft != nil {
						return
					}
					m.newTask()
					if m.draft != nil {
						m.draft.section, m.draft.slotOpen = "排期", true
						m.draft.task.ScheduledAt, m.draft.slotDuration = day+" 09:00", "30"
						m.draft.original.ScheduledAt, m.draft.original.DurationMinutes = m.draft.task.ScheduledAt, 30
					}
				})
			}
		})
		view := &m.calendarTaskView
		if view.day != day {
			view.day = day
			view.selected = slices.Clone(view.days[day])
			slices.SortStableFunc(view.selected, func(a, b *todo.Task) int {
				aScheduled, bScheduled := a.ScheduledDay() == day, b.ScheduledDay() == day
				if aScheduled != bScheduled {
					if aScheduled {
						return -1
					}
					return 1
				}
				if aScheduled {
					return cmp.Compare(a.ScheduledAt, b.ScheduledAt)
				}
				return 0
			})
			m.calendarDayList = workspaceTaskList{}
		}
		selected := view.selected
		if len(selected) == 0 {
			ui.Text(c, "当天没有排期").Muted()
		} else {
			if task := virtualTasks(c.Part("scheduled"), &m.calendarDayList, selected, min(320, float32(len(selected))*94), "当日待办", func(row ui.C, task *todo.Task) {
				m.taskCard(row, *task, workbenchCards, true, nil)
			}); task != nil {
				c.After(func() { m.openCardTask(task.ID, workbenchCards, "内容") })
			}
		}
		m.externalCalendar(c.Part("external"), day)
	})
}

func (m *model) scheduleQueue(c ui.C, tasks []*todo.Task) {
	ui.Row(c.Part("heading")).FillWidth().Height(36).Items(ui.Center).Children(func() {
		ui.Text(c, "安排交付日期").Bold().FontSize(16)
	})
	if len(tasks) == 0 {
		ui.Text(c.Part("empty"), "暂无可排期的任务").Muted().FontSize(13)
		return
	}
	ui.Text(c.Part("hint"), "拖到日期，或先选任务再点日期").Muted().FontSize(12)
	if task := virtualTasks(c.Part("tasks"), &m.calendarQueueList, tasks, min(250, float32(len(tasks))*44), "待安排交付日期", func(row ui.C, task *todo.Task) {
		id := ui.ID(row)
		m.dragTaskIDs[id] = task.ID
		color := m.theme.Muted
		if m.schedulingTaskID == task.ID {
			color = m.theme.Primary
		}
		box := ui.Row(row).FillWidth().Pad(8).Gap(7).Items(ui.Center).Radius(8).
			Background(color).Hit(id, "安排 "+task.Title).DragSource(&m.calendarDrag)
		if box.Clicked() {
			m.schedulingTaskID = task.ID
		}
		box.Children(func() {
			if category := m.category(task.CategoryID); category.ID != 0 {
				categoryDot(row, category.Color, 7)
			}
			label := ui.Text(row, task.Title).Grow(1).Ellipsis()
			if m.schedulingTaskID == task.ID {
				label.Color(m.theme.PrimaryForeground)
			}
		})
	}); task != nil {
		m.schedulingTaskID = task.ID
	}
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
			if task.ReminderAt > 0 && !task.Notified {
				message += " · 原提醒已保留，下一次 " + time.Unix(task.ReminderAt, 0).Local().Format(todo.TimestampLayout)
			}
			if !m.report(m.store.Schedule(id, key), message) {
				return false
			}
			m.undoSchedule = &scheduleChange{ID: id, Before: task.Due, After: key, CanShift: task.ReminderAt != 0 && task.Due != "" && key != ""}
			m.syncDraftDue(id, key)
			m.refreshTask(id)
			return true
		}
	}
	return false
}

func (m *model) shiftScheduleReminders() {
	change := m.undoSchedule
	if change == nil || !change.CanShift || change.Shifted {
		return
	}
	if !m.report(m.store.Reschedule(change.ID, change.After, change.Before, change.After, time.Local), "已顺延提醒") {
		return
	}
	change.Shifted = true
	m.refreshTask(change.ID)
	m.reschedule()
	if task, err := m.store.TaskSummary(change.ID); err == nil && task.ReminderAt > 0 && !task.Notified {
		m.report(nil, "下一次提醒 "+time.Unix(task.ReminderAt, 0).Local().Format(todo.TimestampLayout))
	}
}

func (m *model) undoScheduling() {
	change := m.undoSchedule
	m.undoSchedule = nil
	for _, task := range m.tasks {
		if task.ID == change.ID && task.Due == change.After {
			var err error
			if change.Shifted {
				err = m.store.Reschedule(change.ID, change.After, change.After, change.Before, time.Local)
			} else {
				err = m.store.Schedule(change.ID, change.Before)
			}
			if m.report(err, "已撤销这次排期") {
				m.syncDraftDue(change.ID, change.Before)
				m.refreshTask(change.ID)
				m.reschedule()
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

func (m *model) reactToAction(reaction desktop.BallReaction) {
	if reaction != 0 && m.ball != nil {
		m.ball.React(reaction)
	}
}

func (m *model) setState(task todo.Task, state todo.State, stageID int64) {
	if m.report(m.store.SetState(task.ID, state, stageID, time.Now()), "已更新任务状态") {
		reaction := taskStateReaction(task.State, state)
		if state == todo.Active && state == task.State && task.StageID != stageID {
			reaction = desktop.BallProgress
		}
		m.reactToAction(reaction)
		if m.draft != nil && m.draft.task.ID == task.ID {
			m.draft.task.State, m.draft.original.State = state, state
			if state == todo.Active || state == todo.Pending {
				m.draft.task.StageID, m.draft.original.StageID = stageID, stageID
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
