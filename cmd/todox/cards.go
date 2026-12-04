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

const (
	workbenchCards = iota
	panelCards
	previewCards
)

type taskCardState struct {
	drop                ui.FileDropState
	more, due, reminder bool
}

func (m *model) taskCard(c ui.C, task todo.Task, window int, narrow bool, selected *bool) {
	cards := m.cards[window]
	if cards == nil {
		cards = make(map[int64]*taskCardState)
		m.cards[window] = cards
	}
	state := cards[task.ID]
	if state == nil {
		state = new(taskCardState)
		cards[task.ID] = state
	}
	border := m.theme.Border
	if state.drop.Over() {
		border = m.theme.Ring
	}
	card := ui.Column(c).FillWidth().MinWidth(0).PadX(9).PadY(6).Gap(2).Radius(10).
		Border(1, border).Background(m.theme.Card).DropFiles(&state.drop)
	category := m.category(task.CategoryID)
	if category.ID != 0 {
		card.PadLeft(15)
	}
	card.Children(func() {
		if category.ID != 0 {
			ui.Column(c.Part("category-color")).Absolute().Left(6).Top(9).Bottom(9).Width(3).Radius(2).Background(gfx.RGB24(category.Color))
		}
		ui.Row(c.Key("title")).FillWidth().Gap(5).Items(ui.Center).Children(func() {
			if selected != nil {
				if ui.Checkbox(c.Part("batch"), selected, "").Label("选择 " + task.Title).Changed() {
					c.After(m.repaint)
				}
				ui.Text(c.Part("name"), task.Title).Grow(1).MinWidth(0).Height(27).PadX(4).Bold().Ellipsis().EllipsisTooltip(true)
				return
			}
			m.cardCheck(c.Key("check"), task)
			title := ui.Text(c.Key("name"), task.Title).Grow(1).MinWidth(0).Height(27).PadX(4).
				Radius(6).Bold().Ellipsis().EllipsisTooltip(true).
				Hit(ui.ID(c.Key("open")), task.Title).Hover(ui.Look{}.Background(m.theme.Hover))
			if task.State == todo.Done {
				title.Muted()
			}
			if title.Clicked() {
				c.After(func() { m.openCardTask(task.ID, window, "内容") })
			}
			if window == panelCards && task.Source != "" {
				ui.Text(c.Key("source"), task.Source).FontSize(12).Muted().MaxWidth(64).
					Ellipsis().EllipsisTooltip(true)
			}
			drawMenu := func(menu *ui.MenuItems) { m.cardMenu(c, menu, task, window) }
			ui.ContextMenu(c.Key("context"), title, drawMenu)
			more := ui.Button(c.Key("more"), "任务操作").Icon(moreIcon).IconOnly().Ghost().Size(26, 26).
				Tooltip("任务操作")
			if more.Clicked() {
				state.more = !state.more
			}
			ui.Menu(c.Key("actions"), more, &state.more, drawMenu)
		})
		metadata := ui.Row
		if narrow {
			metadata = ui.Flow
		}
		metadata(c.Key("meta")).FillWidth().PadLeft(3).Gap(4).Items(ui.Center).Children(func() {
			m.cardMetadata(c, task, state, window, narrow, category.Name, selected != nil)
		})
	})
	if _, paths := state.drop.Dropped(); len(paths) != 0 {
		m.openCardTask(task.ID, window, "附件")
		if m.draft != nil && m.draft.task.ID == task.ID {
			m.addPaths(m.draft, paths, false)
		}
	}
}

func (m *model) cardCheck(c ui.C, task todo.Task) {
	switch {
	case task.State == todo.Done:
		ui.Button(c, "已完成").Icon(checkIcon).IconOnly().Ghost().Disabled(true).Size(25, 26)
	case task.Archived:
		ui.Row(c).Size(25, 26)
	default:
		if ui.Button(c, "完成任务").Icon(taskCircleIcon).IconOnly().Ghost().Size(25, 26).
			Tooltip("完成任务").Clicked() {
			c.After(func() { m.setState(task, todo.Done, 0) })
		}
	}
}

var taskBadgeColors = [...]struct{ lightText, lightFill, darkText, darkFill uint32 }{
	todo.Pending: {0x475569, 0xE8EDF2, 0xD0D8E2, 0x323943},
	todo.Active:  {0x194F88, 0xDCECFB, 0xA9D1FF, 0x19354F},
	todo.Done:    {0x185C39, 0xDCF2E4, 0x9DE4B6, 0x203D30},
	todo.Paused:  {0x774607, 0xFBECCF, 0xF2CD89, 0x483921},
}

func (m *model) taskStateBadge(c ui.C, state todo.State) {
	if state < 0 || int(state) >= len(taskBadgeColors) {
		state = todo.Pending
	}
	colors := taskBadgeColors[state]
	text, fill := colors.darkText, colors.darkFill
	if m.light {
		text, fill = colors.lightText, colors.lightFill
	}
	ui.Row(c).Shrink(0).Height(17).PadX(6).Center().Radius(8).Background(gfx.RGB24(fill)).Children(func() {
		ui.Text(c.Part("label"), stateLabel(state)).FontSize(11).LineHeight(14).Color(gfx.RGB24(text))
	})
}

func (m *model) cardMetadata(c ui.C, task todo.Task, state *taskCardState, window int, narrow bool, category string, selecting bool) {
	m.taskStateBadge(c.Key("state"), task.State)
	if category != "" {
		ui.Text(c.Part("category-name"), category).MaxWidth(76).MinWidth(0).FontSize(12).Muted().
			Ellipsis().EllipsisTooltip(true)
	}
	if detail := m.taskStateLabel(task); detail != stateLabel(task.State) {
		ui.Text(c.Key("detail"), detail).FontSize(12).Muted().MinWidth(0).MaxWidth(96).Ellipsis().EllipsisTooltip(true)
	}
	if task.State == todo.Done && task.CompletedAt != 0 {
		at := time.Unix(task.CompletedAt, 0).Local()
		if m.tab == "记录" && window == workbenchCards {
			ui.Text(c.Key("date"), at.Format("15:04")).PadX(4).FontSize(12).Muted()
		} else {
			ui.Text(c.Key("date"), at.Format("01-02 15:04")).PadX(4).FontSize(12).Muted()
		}
	} else if task.ProjectFollowUp {
		ui.Text(c.Key("follow-up"), "项目跟进").PadX(4).FontSize(12).Color(m.theme.Ring)
	} else if task.Due != "" {
		due := task.Due
		if narrow || window == panelCards {
			if date, err := time.Parse(todo.DateLayout, due); err == nil {
				due = date.Format("01-02")
			}
		}
		if task.Archived || task.State == todo.Done || selecting {
			ui.Text(c.Key("date"), due).PadX(4).FontSize(12).Muted()
		} else {
			chip := m.cardChip(c.Key("due"), due, calendarIcon, "交付日期 "+task.Due)
			now := time.Now()
			if task.IsToday(now) && task.Due < now.Format(todo.DateLayout) {
				chip.Color(m.theme.Danger)
			}
			if chip.Clicked() {
				state.due = !state.due
			}
			ui.Menu(c.Key("dueMenu"), chip, &state.due, func(menu *ui.MenuItems) {
				m.dueMenu(c, menu, task, window)
			})
		}
	}
	if selecting {
		if task.Source != "" {
			ui.Text(c.Part("source"), task.Source).MinWidth(0).FontSize(12).Muted().Ellipsis()
		}
		return
	}
	if label := task.TimeBlock(); label != "" && task.State != todo.Done {
		if m.tab != "日历" || task.ScheduledDay() != m.calendarDay.Format(todo.DateLayout) {
			label = task.ScheduledDay()[5:] + " " + label
		}
		if m.cardChip(c.Part("slot"), label, clockIcon, "安排时段 "+task.ScheduledAt).Clicked() {
			c.After(func() { m.openCardTask(task.ID, window, "排期") })
		}
	}
	if narrow {
		return
	}
	if task.ReminderAt != 0 && !task.Archived && task.State != todo.Done {
		at := time.Unix(task.ReminderAt, 0).Local()
		chip := m.cardChip(c.Key("reminder"), at.Format("01-02 15:04"), clockIcon, "提醒 "+at.Format(todo.TimestampLayout))
		if chip.Clicked() {
			state.reminder = !state.reminder
		}
		ui.Menu(c.Key("reminderMenu"), chip, &state.reminder, func(menu *ui.MenuItems) {
			m.reminderMenu(c, menu, task, window)
		})
	}
	if task.StepCount > 0 {
		label := fmt.Sprintf("%d/%d", task.DoneStepCount, task.StepCount)
		if m.cardChip(c.Key("steps"), label, stepsIcon, "步骤 "+label).Clicked() {
			c.After(func() { m.openStepDialog(task.ID) })
		}
	}
	if task.AttachmentCount > 0 {
		if m.cardChip(c.Key("files"), fmt.Sprint(task.AttachmentCount), attachmentIcon,
			fmt.Sprintf("%d 个附件", task.AttachmentCount)).Clicked() {
			c.After(func() { m.openCardTask(task.ID, window, "附件") })
		}
	}
	if project := m.project(task.ProjectID); project.ID != 0 {
		ui.Text(c.Key("project"), project.Name).MinWidth(0).MaxWidth(140).FontSize(12).Muted().Ellipsis()
	}
	if task.Source != "" && window != panelCards {
		ui.Text(c.Key("source"), task.Source).Grow(1).MinWidth(0).FontSize(12).Muted().
			PadLeft(3).Ellipsis().EllipsisTooltip(true)
	}
}

func (m *model) cardChip(c ui.C, text string, icon gfx.Icon, tooltip string) ui.Box {
	return ui.Button(c, text).Icon(icon).Ghost().Small().FontSize(12).Height(23).PadX(5).
		Radius(6).Background(m.theme.Muted).Tooltip(tooltip)
}

func (m *model) openCardTask(id int64, window int, section string) {
	if !m.openTask(id) {
		return
	}
	m.draft.section = section
	if window == previewCards {
		m.switchWindow(true, nil)
	}
}

type taskAction struct {
	label string
	run   func()
}

func (m *model) nextTaskStage(task todo.Task) (todo.Stage, string, bool) {
	index, label := 0, "开始任务"
	switch task.State {
	case todo.Active:
		index, label = slices.IndexFunc(m.stages, func(stage todo.Stage) bool { return stage.ID == task.StageID })+1, "下一阶段"
	case todo.Paused:
		index, label = max(0, slices.IndexFunc(m.stages, func(stage todo.Stage) bool { return stage.ID == task.StageID })), "恢复进行"
	case todo.Done:
		return todo.Stage{}, "", false
	}
	if index >= len(m.stages) {
		return todo.Stage{}, "", false
	}
	return m.stages[index], label, true
}

func (m *model) taskActions(task todo.Task) []taskAction {
	if task.Archived {
		return []taskAction{{"恢复归档", func() { m.archiveTask(task, false) }}}
	}
	var actions []taskAction
	if !task.ProjectFollowUp && (task.State == todo.Pending || task.State == todo.Active) {
		planned := task.PlannedOn == time.Now().Format(todo.DateLayout)
		label := "加入今天"
		if planned {
			label = "移出今日计划"
		}
		actions = append(actions, taskAction{label, func() {
			if m.report(m.store.PlanToday(task.ID, !planned, time.Now()), "已更新今日计划") {
				m.refreshTask(task.ID)
			}
		}})
	}
	stageIndex := slices.IndexFunc(m.stages, func(stage todo.Stage) bool { return stage.ID == task.StageID })
	if task.State != todo.Done {
		if task.Repeat != todo.NoRepeat {
			actions = append(actions, taskAction{"跳过本次", func() {
				if m.report(m.store.SkipOccurrence(task.ID, time.Now()), "已跳过本次，保留下次排期") {
					m.dismissDraft()
					m.reload()
					m.reschedule()
				}
			}})
		}
		if next, label, ok := m.nextTaskStage(task); ok {
			actions = append(actions, taskAction{label, func() { m.setState(task, todo.Active, next.ID) }})
		}
		actions = append(actions, taskAction{"完成任务", func() { m.setState(task, todo.Done, 0) }})
	}
	if task.State == todo.Active || task.State == todo.Done {
		actions = append(actions, taskAction{"退回一步", func() {
			switch {
			case task.State == todo.Done && stageIndex >= 0:
				m.setState(task, todo.Active, m.stages[stageIndex].ID)
			case task.State == todo.Active && stageIndex > 0:
				m.setState(task, todo.Active, m.stages[stageIndex-1].ID)
			default:
				m.setState(task, todo.Pending, 0)
			}
		}})
	}
	if task.State == todo.Pending || task.State == todo.Active {
		actions = append(actions, taskAction{"搁置任务", func() { m.setState(task, todo.Paused, 0) }})
	}
	return append(actions, taskAction{"归档任务", func() { m.archiveTask(task, true) }})
}

func (m *model) cardMenu(c ui.C, menu *ui.MenuItems, task todo.Task, window int) {
	menu.WidthRange(154, 210)
	menu.RowHeight(27)
	if menu.Item("编辑任务").Clicked() {
		c.After(func() { m.openCardTask(task.ID, window, "内容") })
	}
	if task.StepCount > 0 && menu.Item("查看步骤").Clicked() {
		c.After(func() { m.openStepDialog(task.ID) })
	}
	if !task.ProjectFollowUp && menu.Item("子任务").Clicked() {
		c.After(func() { m.openCardTask(task.ID, window, "子任务") })
	}
	if !task.ProjectFollowUp && menu.Item("安排时段…").Clicked() {
		c.After(func() { m.openCardTask(task.ID, window, "排期") })
	}
	if task.AttachmentCount > 0 && menu.Item("查看附件").Clicked() {
		c.After(func() { m.openCardTask(task.ID, window, "附件") })
	}
	if !task.Archived && task.State != todo.Done {
		if task.ProjectFollowUp {
			menu.Sub("跟进时间", func(sub *ui.MenuItems) { m.reminderMenu(c, sub, task, window) })
		} else {
			menu.Sub("交付日期", func(sub *ui.MenuItems) { m.dueMenu(c, sub, task, window) })
			menu.Sub("提醒时间", func(sub *ui.MenuItems) { m.reminderMenu(c, sub, task, window) })
		}
	}
	menu.Separator()
	for _, action := range m.taskActions(task) {
		if menu.Item(action.label).Clicked() {
			c.After(action.run)
		}
	}
	menu.Separator()
	if menu.Item("删除任务…").Destructive().Clicked() {
		c.After(func() {
			if m.openTask(task.ID) {
				m.draft.section, m.confirmDelete = "状态", true
			}
		})
	}
}
