//go:build windows || darwin

package main

import (
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func TestCompactScheduleKeepsOneTimeSlotEditor(t *testing.T) {
	now := time.Now()
	form := &taskForm{task: todo.Task{Title: "整理会议记录", Due: now.Format(todo.DateLayout)}, section: "内容"}
	form.slotOpen, form.task.ScheduledAt, form.slotDuration = true, now.Format(todo.DateLayout)+" 09:15", "45"
	m := &model{draft: form, theme: seriesTheme(false)}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, true) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 410, Height: 920}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	checkSlot := func() {
		t.Helper()
		var starts int
		for _, hit := range session.Snapshot().Hits {
			if hit.Label == "时段开始时间" {
				starts++
			}
		}
		if starts != 1 || !session.HasText("09:15–10:00") {
			t.Fatalf("time slot editors visible: %d", starts)
		}
	}
	checkSlot()
	if err := session.ClickLabel("button:日期与提醒"); err != nil {
		t.Fatal(err)
	}
	checkSlot()
	if err := session.ClickLabel("button:收起日期与提醒"); err != nil {
		t.Fatal(err)
	}
	checkSlot()
}

func TestScheduleDateEntryAndReminderList(t *testing.T) {
	form := &taskForm{task: todo.Task{Title: "排期测试"}}
	m := &model{theme: seriesTheme(false), draft: form}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) {
		ui.Column(c).Fill().Pad(12).Gap(10).Children(func() {
			m.taskSchedule(c.Part("schedule"), form)
			if m.quick != nil {
				m.taskDialogView(c.Part("picker"))
			}
		})
	}})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 435, Height: 620}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	replace := func(field, value string) {
		t.Helper()
		check(session.ClickLabel("textfield:" + field))
		check(session.Driver().Key(gfx.KeyHome, 0))
		check(session.Driver().Key(gfx.KeyEnd, gfx.ModifierShift))
		check(session.Type(value))
	}
	tomorrow := time.Now().AddDate(0, 0, 1).Format(todo.DateLayout)
	future := time.Now().AddDate(0, 0, 9).Format(todo.DateLayout)
	check(session.ClickLabel("button:YYYY-MM-DD"))
	replace("日期", future)
	check(session.ClickLabel("button:保存"))
	if form.task.Due != future {
		t.Fatalf("manually entered delivery date = %q, want %q", form.task.Due, future)
	}
	check(session.ClickLabel("button:明天 09:00"))
	check(session.ClickLabel("button:添加提醒"))
	replace("日期", future)
	replace("手动输入时间", "11:25")
	check(session.ClickLabel("button:保存"))
	if form.remindAt != tomorrow+" 09:00" || len(form.otherReminders) != 1 || form.otherReminders[0] != future+" 11:25" || form.task.Due != future {
		t.Fatalf("delivery or reminders changed unexpectedly: %q, %q, %v", form.task.Due, form.remindAt, form.otherReminders)
	}
	check(session.ClickLabel("button:移除提醒 1"))
	if form.remindAt != future+" 11:25" || len(form.otherReminders) != 0 {
		t.Fatalf("removal did not preserve the other reminder: %q, %v", form.remindAt, form.otherReminders)
	}
}
