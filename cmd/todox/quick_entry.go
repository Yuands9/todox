//go:build windows || darwin

package main

import (
	"strings"
	"time"

	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (form *taskForm) quickEntry(now time.Time) (todo.QuickEntry, bool) {
	if form.task.ID != 0 || form.task.ProjectFollowUp || form.task.Title == form.literalTitle {
		return todo.QuickEntry{}, false
	}
	entry, ok := todo.ParseQuickEntry(form.task.Title, now)
	if form.task.Due != "" {
		entry.Due = ""
	}
	if strings.TrimSpace(form.remindAt) != "" {
		entry.Reminder = time.Time{}
	}
	return entry, ok && (entry.Due != "" || !entry.Reminder.IsZero())
}

func applyQuickEntry(task *todo.Task, reminder *string, entry todo.QuickEntry) {
	task.Title = entry.Title
	if entry.Due != "" {
		task.Due = entry.Due
	}
	if !entry.Reminder.IsZero() {
		*reminder = entry.Reminder.Format(todo.TimestampLayout)
	}
}

func (m *model) quickEntryView(c ui.C, form *taskForm) {
	entry, ok := form.quickEntry(time.Now())
	if !ok {
		return
	}
	ui.Column(c).FillWidth().PadX(8).PadY(4).Gap(2).Radius(8).Background(m.theme.Card).Children(func() {
		ui.Row(c.Part("actions")).FillWidth().Gap(4).Items(ui.Center).Children(func() {
			ui.Text(c.Part("title"), "识别到排期").Muted().FontSize(12).Grow(1)
			if ui.Button(c.Part("literal"), "保留原文").Ghost().Small().Clicked() {
				form.literalTitle = form.task.Title
				m.repaint()
			}
			if ui.Button(c.Part("apply"), "应用排期").Secondary().Small().Clicked() {
				applyQuickEntry(&form.task, &form.remindAt, entry)
				form.showSchedule = true
				m.repaint()
			}
		})
		if entry.Due != "" {
			ui.Text(c.Part("due"), "交付 "+entry.Due).Muted().FontSize(12)
		}
		if !entry.Reminder.IsZero() {
			ui.Text(c.Part("reminder"), "提醒 "+entry.Reminder.Format(todo.TimestampLayout)).Muted().FontSize(12)
		}
	})
}
