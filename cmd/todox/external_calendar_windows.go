package main

import (
	"path/filepath"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

func (m *model) externalCalendar(c ui.C, day string) {
	ui.Row(c.Part("header")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
		ui.Text(c, "外部日历").Bold().Grow(1)
		if m.calendarFile != "" {
			if ui.Button(c.Part("refresh"), "重新读取").Ghost().Small().Clicked() {
				m.calendarEventDay = ""
			}
			if ui.Button(c.Part("remove"), "移除").Ghost().Small().Clicked() {
				c.After(func() { m.selectCalendarFile("") })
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
	})
	if m.calendarFile == "" {
		return
	}
	ui.Text(c, filepath.Base(m.calendarFile)+" · 只读").Muted().Ellipsis()
	if m.calendarEventDay != day && m.store != nil {
		m.calendarEventDay = day
		events, err := m.store.ExternalEvents(day, time.Local)
		m.calendarEvents, m.calendarEventError = events, ""
		if err != nil {
			m.calendarEventError = err.Error()
		}
	}
	if m.calendarEventError != "" {
		ui.Text(c, m.calendarEventError).Color(m.theme.Danger)
		return
	}
	if len(m.calendarEvents) == 0 {
		ui.Text(c, "当天没有外部日程").Muted()
	}
	for index, event := range m.calendarEvents {
		ui.Row(c.KeyInt(index)).FillWidth().Gap(12).Children(func() {
			ui.Text(c, event.Time).Width(52).Muted()
			ui.Text(c, event.Title).Grow(1).MinWidth(0).Ellipsis()
		})
	}
}

func (m *model) selectCalendarFile(path string) {
	if m.report(m.store.SetCalendarFile(path), "已更新外部日历") {
		m.calendarFile, m.calendarEventDay = path, ""
		m.repaint()
	}
}
