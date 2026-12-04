//go:build windows || darwin

package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (form *taskForm) loadReminders(task todo.Task) {
	form.task.Reminders = task.Reminders
	values := task.Reminders
	if values == nil && task.ReminderAt > 0 {
		values = []int64{task.ReminderAt}
	}
	form.remindAt, form.otherReminders = "", nil
	if len(values) > 0 {
		form.remindAt = time.Unix(values[0], 0).Local().Format(todo.TimestampLayout)
		for _, at := range values[1:] {
			form.otherReminders = append(form.otherReminders, time.Unix(at, 0).Local().Format(todo.TimestampLayout))
		}
	}
	form.originalReminder = form.remindAt
	form.originalOtherReminders = slices.Clone(form.otherReminders)
}

func (m *model) taskSchedule(c ui.C, form *taskForm) {
	if form.task.ProjectFollowUp {
		m.formSection(c.Part("follow-up"), "项目跟进", func() { m.formDateField(c.Part("time"), form, true) })
		return
	}
	m.formSection(c.Part("due-section"), "交付日期", func() {
		m.formDateField(c.Part("due"), form, false)
		now := time.Now()
		ui.Grid(c.Part("quick-dates"), 77).FillWidth().Gap(6).Children(func() {
			for _, option := range []struct {
				label string
				days  int
			}{{"今天", 0}, {"明天", 1}, {"后天", 2}, {"一周后", 7}, {"两周后", 14}} {
				value := now.AddDate(0, 0, option.days).Format(todo.DateLayout)
				button := ui.Button(c.Key(option.label), option.label).Outline().Height(32)
				if form.task.Due == value {
					button.Secondary()
				}
				if button.Clicked() {
					form.task.Due = value
				}
			}
			if ui.Button(c.Part("clear"), "清除日期").Outline().Height(32).Disabled(form.task.Due == "" || form.task.Repeat != todo.NoRepeat).Clicked() {
				form.task.Due = ""
			}
		})
		ui.Text(c.Part("repeat-label"), "任务重复").FontSize(12).Muted()
		ui.Select(c.Part("repeat"), &form.task.Repeat, []todo.Repeat{todo.NoRepeat, todo.Daily, todo.Weekly, todo.Weekdays, todo.SelectedWeekdays, todo.Monthly, todo.EveryNDays}, repeatLabel).
			FillWidth().MaxWidth(430).Height(35).Label("任务重复")
		if form.task.Repeat == todo.SelectedWeekdays {
			ui.Grid(c.Part("weekdays"), 65).FillWidth().Gap(4).Children(func() {
				for index, day := range calendarWeekdays {
					bit := 1 << index
					button := ui.Button(c.Key(day), "周"+day).Outline().Height(32)
					if form.task.RepeatDays&bit != 0 {
						button.Secondary()
					}
					if button.Clicked() {
						form.task.RepeatDays ^= bit
					}
				}
			})
		}
		if form.task.Repeat == todo.EveryNDays {
			ui.TextField(c.Part("repeat-interval"), &form.repeatInterval, "每隔多少天", "天数（1–365）").MaxWidth(180)
		}
	})
	m.taskTimeSlot(c.Part("task-slot"), form)
	m.formSection(c.Part("reminder-section"), "提醒时间", func() {
		if form.remindAt == "" {
			ui.Text(c.Part("empty"), "暂无提醒").Muted().FontSize(13)
		} else {
			for index, value := range append([]string{form.remindAt}, form.otherReminders...) {
				row := c.KeyInt(index)
				ui.Row(row).FillWidth().MaxWidth(430).Gap(6).Items(ui.Center).Children(func() {
					if ui.Button(row.Part("edit"), value).Icon(clockIcon).Outline().Height(36).Grow(1).MinWidth(0).Clicked() {
						c.After(func() { m.editScheduleReminder(form, index, value) })
					}
					if ui.Button(row.Part("remove"), fmt.Sprintf("移除提醒 %d", index+1)).Icon(closeIcon).IconOnly().
						Outline().Size(36, 36).Tooltip("移除提醒").Clicked() {
						c.After(func() {
							values := append([]string{form.remindAt}, form.otherReminders...)
							form.setScheduleReminders(slices.Delete(values, index, index+1))
							m.repaint()
						})
					}
				})
			}
		}
		if ui.Button(c.Part("add"), "添加提醒").Icon(addIcon).Secondary().Height(36).Clicked() {
			c.After(func() { m.editScheduleReminder(form, -1, "") })
		}
		ui.Grid(c.Part("quick-reminders"), 95).FillWidth().Gap(6).Children(func() {
			now := time.Now()
			for index, label := range []string{"15 分钟后", "1 小时后", "明天 09:00", "后天 09:00"} {
				if ui.Button(c.Key(label), label).Outline().Height(32).Clicked() {
					at := now.Add(15 * time.Minute)
					if index == 1 {
						at = now.Add(time.Hour)
					}
					if index >= 2 {
						day := now.AddDate(0, 0, index-1)
						at = time.Date(day.Year(), day.Month(), day.Day(), 9, 0, 0, 0, day.Location())
					}
					form.updateScheduleReminder(-1, at.Format(todo.TimestampLayout))
				}
			}
		})
	})
}

func slotDurationText(minutes int) string {
	if minutes == 0 {
		return ""
	}
	return strconv.Itoa(minutes)
}

func (m *model) taskTimeSlot(c ui.C, form *taskForm) {
	if !form.slotOpen && form.task.ScheduledAt == "" {
		if ui.Button(c.Part("add"), "安排时段…").Icon(clockIcon).Outline().Small().
			Tooltip("在日历上预留做这项任务的时间").Clicked() {
			day := form.task.Due
			if day == "" {
				day = time.Now().Format(todo.DateLayout)
			}
			form.slotOpen, form.task.ScheduledAt, form.slotDuration = true, day+" 09:00", "30"
		}
		return
	}
	m.formSection(c, "安排时段", func() {
		ui.Flow(c.Part("fields")).FillWidth().Gap(8).Children(func() {
			ui.Column(c.Part("start-group")).Gap(4).Children(func() {
				ui.Text(c, "开始日期和时间").FontSize(12).Muted()
				ui.Row(c).Gap(6).Items(ui.Center).Children(func() {
					ui.TextField(c.Part("start"), &form.task.ScheduledAt, "时段开始时间", "YYYY-MM-DD HH:MM").Width(160)
					if ui.Button(c.Part("picker"), "选择开始时间").Icon(calendarIcon).IconOnly().Outline().Size(32, 32).Tooltip("选择开始时间").Clicked() {
						start, err := time.ParseInLocation(todo.TimestampLayout, form.task.ScheduledAt, time.Local)
						if err != nil {
							start = time.Now().Truncate(time.Minute)
						}
						m.quick = &taskDialog{open: true, task: form.task, title: "时段开始时间", date: start, month: monthStart(start),
							isTimeBlock: true, dateText: start.Format(todo.DateLayout), clock: start.Format("15:04"),
							onTime: func(at time.Time) { form.task.ScheduledAt = at.Format(todo.TimestampLayout) }}
					}
				})
			})
			ui.Column(c.Part("duration-group")).Gap(4).Children(func() {
				ui.Text(c, "时长（分钟）").FontSize(12).Muted()
				ui.TextField(c.Part("minutes"), &form.slotDuration, "时长（分钟）", "30").Width(76)
			})
		})
		ui.Row(c.Part("actions")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.Row(c).Grow(1).Children(func() {
				start, err := time.Parse(todo.TimestampLayout, strings.TrimSpace(form.task.ScheduledAt))
				minutes, _ := strconv.Atoi(strings.TrimSpace(form.slotDuration))
				if err == nil && minutes > 0 && minutes <= 1440-start.Hour()*60-start.Minute() {
					slot := todo.Task{ScheduledAt: start.Format(todo.TimestampLayout), DurationMinutes: minutes}
					ui.Text(c.Part("range"), slot.TimeBlock()).Muted().FontSize(12)
				}
			})
			if ui.Button(c.Part("clear"), "清除时段").Ghost().Small().Clicked() {
				form.slotOpen, form.task.ScheduledAt, form.slotDuration = false, "", ""
			}
		})
	})
}

func (form *taskForm) setScheduleReminders(values []string) {
	form.remindAt, form.otherReminders = "", nil
	if len(values) > 0 {
		slices.Sort(values)
		values = slices.Compact(values)
		form.remindAt, form.otherReminders = values[0], values[1:]
	}
}

func (m *model) editScheduleReminder(form *taskForm, index int, value string) {
	task := form.task
	task.ReminderAt = 0
	if at, err := time.ParseInLocation(todo.TimestampLayout, value, time.Local); err == nil {
		task.ReminderAt = at.Unix()
	}
	dialog := newDateDialog(task, true)
	dialog.onTime = func(at time.Time) { form.updateScheduleReminder(index, at.Format(todo.TimestampLayout)) }
	m.quick = dialog
	m.repaint()
}

func (form *taskForm) updateScheduleReminder(index int, value string) {
	var values []string
	if form.remindAt != "" {
		values = append([]string{form.remindAt}, form.otherReminders...)
	}
	if index >= 0 {
		values[index] = value
	} else {
		values = append(values, value)
	}
	form.setScheduleReminders(values)
}
