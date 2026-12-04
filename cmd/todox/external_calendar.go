//go:build windows || darwin

package main

import (
	"context"
	"path/filepath"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (m *model) externalCalendar(c ui.C, day string) {
	ui.Text(c.Part("heading"), "外部日历").Bold()
	ui.Flow(c.Part("header")).FillWidth().Gap(8).Children(func() {
		if m.calendarFile != "" || m.calendarSubscription != "" {
			if ui.Button(c.Part("refresh"), "重新读取").Ghost().Small().Clicked() {
				m.calendarForceRefresh = true
				m.resetCalendarEvents()
			}
		}
		if ui.Button(c.Part("browse"), "选择 .ics 文件").Outline().Small().Clicked() {
			c.After(func() {
				paths, err := app.OpenFiles(app.OpenFileOptions{Title: "选择 .ics 日历文件", Filters: []app.FileFilter{{Name: "iCalendar", Pattern: "*.ics"}}})
				if m.report(err, "") && len(paths) > 0 {
					m.selectCalendarFile(paths[0])
				}
			})
		}
		label := "订阅日历…"
		if m.calendarSubscription != "" {
			label = "编辑订阅…"
		}
		if ui.Button(c.Part("subscribe"), label).Outline().Small().Clicked() {
			m.calendarDraft, m.calendarEditing = m.calendarSubscription, true
		}
	})
	if m.calendarEditing {
		ui.TextField(c.Part("address"), &m.calendarDraft, "日历订阅链接", "https:// 或 webcal://").FillWidth().MaxWidth(520)
		ui.Flow(c.Part("subscription-actions")).FillWidth().Gap(8).Children(func() {
			if ui.Button(c.Part("save"), "保存订阅").Secondary().Small().Clicked() {
				c.After(func() { m.saveCalendarSubscription(m.calendarDraft) })
			}
			if m.calendarSubscription != "" && ui.Button(c.Part("unsubscribe"), "取消订阅").Ghost().Small().Clicked() {
				c.After(func() { m.saveCalendarSubscription("") })
			}
			if ui.Button(c.Part("cancel"), "关闭").Ghost().Small().Clicked() {
				m.calendarEditing, m.calendarDraft = false, ""
			}
		})
	}
	if m.calendarFile == "" && m.calendarSubscription == "" {
		return
	}
	if m.calendarFile != "" {
		ui.Row(c.Part("file")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, filepath.Base(m.calendarFile)+" · 只读").Grow(1).MinWidth(0).Muted().Ellipsis()
			if ui.Button(c.Part("remove-file"), "移除文件").Ghost().Small().Clicked() {
				c.After(func() { m.selectCalendarFile("") })
			}
		})
	}
	if m.calendarSubscription != "" {
		ui.Text(c, "订阅日历 · 只读").Muted()
	}
	if m.store != nil && !m.calendarLoading && (m.calendarEventDay != day || time.Since(m.calendarEventsAt) >= 30*time.Minute) {
		c.After(func() { m.loadCalendarEvents(day) })
	}
	if m.calendarEventDay != day || m.calendarLoading {
		ui.Text(c, "正在读取外部日程…").Muted()
		return
	}
	if m.calendarEventError != "" {
		ui.Text(c, m.calendarEventError).Color(m.theme.Danger)
	}
	if len(m.calendarEvents) == 0 && m.calendarEventError == "" {
		ui.Text(c, "当天没有外部日程").Muted()
	}
	for index, event := range m.calendarEvents {
		ui.Row(c.KeyInt(index)).FillWidth().Gap(12).Children(func() {
			ui.Text(c, event.Time).Width(52).Muted()
			ui.Text(c, event.Title).Grow(1).MinWidth(0).Ellipsis()
		})
	}
}

func (m *model) resetCalendarEvents() {
	m.calendarEventDay = ""
	m.calendarEvents = nil
	m.calendarGeneration++
}

func (m *model) loadCalendarEvents(day string) {
	generation, refresh := m.calendarGeneration, m.calendarForceRefresh
	m.calendarLoading, m.calendarForceRefresh = true, false
	finish := func(agenda todo.CalendarAgenda) {
		m.calendarLoading = false
		if generation == m.calendarGeneration {
			m.calendarEventDay, m.calendarEventsAt = day, time.Now()
			m.calendarEvents, m.calendarEventError = agenda.Events, agenda.Problem
		}
		m.repaint()
	}
	if m.application == nil {
		finish(m.store.CalendarAgenda(context.Background(), day, time.Local, refresh))
		return
	}
	go func() {
		agenda := m.store.CalendarAgenda(m.ctx, day, time.Local, refresh)
		m.application.Post(func() { finish(agenda) })
	}()
}

func (m *model) saveCalendarSubscription(address string) {
	if m.report(m.store.SetCalendarSubscription(address), "已更新日历订阅") {
		m.calendarSubscription, _ = m.store.CalendarSubscription()
		m.calendarEditing, m.calendarDraft = false, ""
		m.resetCalendarEvents()
		m.repaint()
	}
}

func (m *model) selectCalendarFile(path string) {
	if m.report(m.store.SetCalendarFile(path), "已更新外部日历") {
		m.calendarFile = path
		m.resetCalendarEvents()
		m.repaint()
	}
}
