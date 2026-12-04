//go:build windows || darwin

package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

type taskDialog struct {
	open        bool
	task        todo.Task
	draft       *taskForm
	title       string
	date, month time.Time
	isReminder  bool
	isTimeBlock bool
	clock       string
	dateText    string
	problem     string
	onDate      func(string)
	onTime      func(time.Time)
}

func (m *model) dueMenu(c ui.C, menu *ui.MenuItems, task todo.Task, window int) {
	menu.WidthRange(142, 180)
	for days, label := range []string{"今天交付", "明天交付", "后天交付"} {
		if menu.Item(label).Clicked() {
			c.After(func() { m.setDue(task.ID, time.Now().AddDate(0, 0, days).Format(todo.DateLayout)) })
		}
	}
	if menu.Item("自选日期…").Clicked() {
		c.After(func() { m.openDateDialog(task, window, false) })
	}
	if task.Due != "" && task.Repeat == todo.NoRepeat && menu.Item("清除交付日期").Clicked() {
		c.After(func() { m.setDue(task.ID, "") })
	}
}

func (m *model) reminderMenu(c ui.C, menu *ui.MenuItems, task todo.Task, window int) {
	menu.WidthRange(148, 190)
	for _, minutes := range []int{15, 60} {
		label := fmt.Sprintf("%d 分钟后", minutes)
		if minutes == 60 {
			label = "1 小时后"
		}
		if menu.Item(label).Clicked() {
			c.After(func() {
				at := time.Now().Add(time.Duration(minutes) * time.Minute)
				m.setReminder(task.ID, at, label+"提醒")
			})
		}
	}
	if menu.Item("明天 09:00").Clicked() {
		c.After(func() {
			tomorrow := time.Now().AddDate(0, 0, 1)
			at := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 9, 0, 0, 0, tomorrow.Location())
			m.setReminder(task.ID, at, "已设置明早提醒")
		})
	}
	if menu.Item("自选时间…").Clicked() {
		c.After(func() { m.openDateDialog(task, window, true) })
	}
	if !task.ProjectFollowUp && task.ReminderAt != 0 && menu.Item("清除提醒").Clicked() {
		c.After(func() { m.setReminder(task.ID, time.Time{}, "已清除提醒") })
	}
}

func (m *model) openDateDialog(task todo.Task, window int, reminder bool) {
	if window == previewCards {
		m.switchWindow(true, nil)
	}
	m.quick = newDateDialog(task, reminder)
	m.repaint()
}

func newDateDialog(task todo.Task, reminder bool) *taskDialog {
	now := time.Now()
	dialog := &taskDialog{open: true, task: task, title: "交付日期", date: now, isReminder: reminder}
	if reminder {
		dialog.title = "提醒时间"
		at := time.Unix(task.ReminderAt, 0).In(now.Location())
		if !at.After(now) {
			at = now.Add(time.Hour)
		}
		dialog.date, dialog.clock = at, at.Format("15:04")
	} else if at, err := time.ParseInLocation(todo.DateLayout, task.Due, now.Location()); err == nil {
		dialog.date = at
	}
	dialog.month = monthStart(dialog.date)
	dialog.dateText = dialog.date.Format(todo.DateLayout)
	return dialog
}

func (m *model) openStepDialog(id int64) {
	task, err := m.store.Task(id)
	if !m.report(err, "") {
		return
	}
	m.quick = &taskDialog{open: true, task: task, title: "任务步骤"}
	m.repaint()
}

func (m *model) taskDialogView(c ui.C) {
	dialog := m.quick
	ui.Modal(c, &dialog.open, dialog.title, ui.ModalSpec{Width: 388}, func() {
		ui.Column(c.Key("contents")).FillWidth().Gap(10).Children(func() {
			if dialog.task.Title != "" {
				ui.Text(c, dialog.task.Title).FillWidth().MinWidth(0).Ellipsis().EllipsisTooltip(true).Muted()
			}
			if dialog.date.IsZero() {
				m.quickSteps(c.Key("steps"), dialog)
			} else {
				if dialog.isReminder || dialog.isTimeBlock {
					ui.Row(c.Part("input")).FillWidth().Gap(10).Children(func() {
						ui.Column(c.Part("date-column")).Grow(2).MinWidth(0).Children(func() {
							m.formField(c.Part("date-input"), "日期", &dialog.dateText, "YYYY-MM-DD")
						})
						ui.Column(c.Part("time-column")).Grow(1).MinWidth(0).Children(func() {
							m.formField(c.Part("time-input"), "手动输入时间", &dialog.clock, "HH:MM")
						})
					})
				} else {
					m.formField(c.Part("date-input"), "日期", &dialog.dateText, "YYYY-MM-DD")
				}
				if date, err := time.ParseInLocation(todo.DateLayout, dialog.dateText, time.Local); err == nil && !date.Equal(dialog.date) {
					dialog.date, dialog.month = date, monthStart(date)
				}
				m.dialogCalendar(c.Key("dates"), dialog)
				if dialog.isReminder || dialog.isTimeBlock {
					m.clockPicker(c.Part("clock"), dialog.title, &dialog.clock, true)
				}
			}
			if dialog.problem != "" {
				ui.Text(c, dialog.problem).FontSize(12).Color(m.theme.Danger)
			}
		})
	}, func() {
		if dialog.date.IsZero() {
			if ui.Button(c, "编辑步骤").Ghost().Small().Clicked() {
				c.After(func() { m.openCardTask(dialog.task.ID, workbenchCards, "步骤") })
				dialog.open = false
			}
			if ui.Button(c, "完成").Small().Clicked() {
				dialog.open = false
			}
			return
		}
		if ui.Button(c, "取消").Outline().Height(34).Clicked() {
			dialog.open = false
		}
		if ui.Button(c, "保存").Height(34).Clicked() {
			c.After(func() { m.saveDateDialog(dialog) })
		}
	})
	if !dialog.open {
		m.quick = nil
		m.repaint()
	}
}

func (m *model) dialogCalendar(c ui.C, dialog *taskDialog) {
	month := dialog.month
	now := time.Now()
	today, selected := now.Format(todo.DateLayout), dialog.date.Format(todo.DateLayout)
	ui.Column(c).FillWidth().Pad(6).Gap(3).Radius(10).Background(m.theme.Background).Children(func() {
		ui.Row(c.Key("month")).FillWidth().Items(ui.Center).Gap(8).Children(func() {
			if ui.Button(c.Key("previous"), "上个月").Icon(backIcon).IconOnly().Outline().Size(32, 30).
				Tooltip("上个月").Clicked() {
				dialog.month = month.AddDate(0, -1, 0)
			}
			monthLabel := month.Format("2006 年 01 月")
			ui.Control(c.Part("wheel-month"), monthLabel, &ui.Handlers{Scroll: func(event gfx.ScrollEvent) gfx.EventResult {
				return wheelStep(event, func(direction int) { dialog.month = dialog.month.AddDate(0, -direction, 0) })
			}}).Grow(1).Height(26).Tooltip("滚动切换月份").Draw(func(d *ui.DrawContext) {
				d.Canvas.LabelCenter(monthLabel, d.Rect, gfx.TextStyle{Size: 14, Color: m.theme.Foreground})
			})
			if ui.Button(c.Key("next"), "下个月").Icon(nextIcon).IconOnly().Outline().Size(32, 30).
				Tooltip("下个月").Clicked() {
				dialog.month = month.AddDate(0, 1, 0)
			}
		})
		first := calendarFirstDay(month)
		ui.Row(c.Part("weeks")).FillWidth().Gap(3).Children(func() {
			for weekday, name := range calendarWeekdays {
				ui.Column(c.KeyInt(weekday)).Width(38).Grow(1).MinWidth(0).Gap(3).Children(func() {
					ui.Text(c.Key(name), name).FillWidth().TextCenter().Muted().FontSize(12)
					for week := range 6 {
						date := first.AddDate(0, 0, week*7+weekday)
						key := date.Format(todo.DateLayout)
						button := ui.Button(c.Key(key), fmt.Sprint(date.Day())).FillWidth().MinWidth(0).Height(27).
							PadX(0).Small().Ghost().Radius(6).Tooltip(key).
							Disabled(dialog.isReminder && key < today)
						switch {
						case key == selected:
							button.Secondary().Bold()
						case key == today:
							button.Outline().Color(m.theme.Ring)
						case date.Month() != month.Month():
							button.Color(m.theme.MutedForeground)
						}
						if button.Clicked() {
							dialog.date, dialog.month, dialog.problem = date, monthStart(date), ""
							dialog.dateText = key
						}
					}
				})
			}
		})
	})
}

func (m *model) quickSteps(c ui.C, dialog *taskDialog) {
	height := min(204, max(1, float32(len(dialog.task.Steps))*32))
	ui.Scroll(c).FillWidth().Height(height).Gap(3).Children(func() {
		for i := range dialog.task.Steps {
			step := &dialog.task.Steps[i]
			row := c.KeyInt(step.Position)
			icon := taskCircleIcon
			if step.Done {
				icon = checkIcon
			}
			label := "完成步骤 "
			if step.Done {
				label = "取消完成步骤 "
			}
			button := ui.Row(row).FillWidth().Height(29).Gap(7).PadX(6).Radius(6).Items(ui.Center).
				Hit(ui.ID(c.Key("toggle-"+fmt.Sprint(step.Position))), label+step.Title).
				Hover(ui.Look{}.Background(m.theme.Hover))
			button.Children(func() {
				ui.Icon(row, icon).Size(16, 16).Color(m.theme.Ring)
				ui.Text(row, step.Title).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
			})
			if button.Clicked() {
				c.After(func() {
					if m.report(m.store.SetStepDone(dialog.task.ID, step.Position, !step.Done), "") {
						step.Done = !step.Done
						m.syncDraftStep(dialog.task.ID, step.Position, step.Done)
						if step.Done {
							m.reactToAction(desktop.BallStepCompleted)
						}
						m.refreshTask(dialog.task.ID)
					} else {
						dialog.problem = m.problem
					}
				})
			}
		}
	})
}

func (m *model) saveDateDialog(dialog *taskDialog) {
	var saved bool
	date := strings.TrimSpace(dialog.dateText)
	if date == "" {
		date = dialog.date.Format(todo.DateLayout)
	}
	if _, err := time.Parse(todo.DateLayout, date); err != nil {
		dialog.problem = "请输入 YYYY-MM-DD 格式的日期"
		m.repaint()
		return
	}
	if dialog.isReminder || dialog.isTimeBlock {
		at, err := time.ParseInLocation(todo.TimestampLayout, date+" "+strings.TrimSpace(dialog.clock), time.Local)
		if err != nil {
			dialog.problem = "请输入 HH:MM 格式的时间"
		} else if dialog.isReminder && !at.After(time.Now()) {
			dialog.problem = "提醒时间须晚于现在"
		} else if dialog.onTime != nil {
			dialog.onTime(at)
			saved = true
		} else if dialog.draft != nil {
			dialog.draft.remindAt = at.Format(todo.TimestampLayout)
			saved = true
		} else {
			saved = m.setReminder(dialog.task.ID, at, "已设置提醒")
		}
	} else if dialog.draft != nil {
		dialog.draft.task.Due = date
		saved = true
	} else if dialog.onDate != nil {
		dialog.onDate(date)
		saved = true
	} else {
		saved = m.setDue(dialog.task.ID, date)
	}
	if saved {
		m.quick = nil
	} else if dialog.problem == "" {
		dialog.problem = "无法更新任务，请返回后重试"
	}
	m.repaint()
}
