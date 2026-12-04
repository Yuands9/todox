//go:build windows || darwin

package main

import (
	"fmt"
	"slices"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

func (m *model) toggleFocus() {
	if m.restoring {
		return
	}
	now := time.Now()
	settings := m.settings
	message := "专注计时已结束"
	if settings.FocusEnd > now.Unix() {
		settings.FocusEnd = 0
	} else {
		settings.FocusEnd = now.Add(time.Duration(max(1, min(720, settings.FocusMinutes))) * time.Minute).Unix()
		message = "已开始专注"
	}
	if m.report(m.store.SaveSettings(settings), message) {
		m.settings = settings
		if m.ball != nil {
			m.ball.Focus(settings.FocusEnd != 0)
		}
		m.reschedule()
	}
}

func (m *model) tick() {
	now := time.Now()
	if m.restoring {
		m.reschedule()
		return
	}
	if m.settings.FocusEnd > 0 && m.settings.FocusEnd <= now.Unix() {
		settings := m.settings
		settings.FocusEnd = 0
		if m.report(m.store.SaveSettings(settings), "专注时间已到") {
			m.settings = settings
			if m.ball != nil {
				m.ball.Focus(false)
			}
			if quietEnd(m.settings, now).IsZero() {
				_, _ = m.application.ShowNotification(app.Notification{Title: "TodoX 专注", Body: "本次专注时间已到。"}, app.NotificationEvents{})
			}
		}
	}
	if !now.Before(m.nextReminderAttempt) && quietEnd(m.settings, now).IsZero() {
		for _, task := range m.tasks {
			if canRemind(task) && task.ReminderAt <= now.Unix() {
				m.notifyTask(task, now)
				break
			}
		}
	}
	if next := backupDue(m.settings, now); !m.backupBusy && !next.IsZero() && !next.After(now) {
		m.startAutoBackup(now)
	}
	if check := m.updateCheck; check != nil && !check.next.IsZero() && !now.Before(check.next) {
		m.checkForUpdates()
	}
	m.repaint()
	m.reschedule()
}

func canRemind(task todo.Task) bool {
	return task.ReminderAt != 0 && !task.Notified && !task.Archived && task.State != todo.Done && task.State != todo.Paused
}

func (m *model) reschedule() {
	if m.stopTimer != nil {
		m.stopTimer()
	}
	if m.restoring {
		m.stopTimer = m.application.PostAfter(5*time.Second, m.tick)
		return
	}
	now := time.Now()
	next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 0, 0, now.Location())
	consider := func(value time.Time) {
		if !value.IsZero() && value.Before(next) {
			next = value
		}
	}
	if m.settings.FocusEnd > 0 {
		consider(time.Unix(m.settings.FocusEnd, 0))
		if m.workbench != nil && !m.workbench.Hidden() || m.panel != nil && !m.panel.Hidden() {
			consider(now.Add(time.Second))
		}
	}
	quiet := quietEnd(m.settings, now)
	for _, task := range m.tasks {
		if canRemind(task) {
			at := time.Unix(task.ReminderAt, 0)
			if at.Before(quiet) {
				at = quiet
			}
			if at.Before(m.nextReminderAttempt) {
				at = m.nextReminderAttempt
			}
			consider(at)
		}
	}
	if !m.backupBusy {
		consider(backupDue(m.settings, now))
	}
	if m.updateCheck != nil {
		consider(m.updateCheck.next)
	}
	m.stopTimer = m.application.PostAfter(max(time.Second, time.Until(next)), m.tick)
}

func quietEnd(settings todo.Settings, now time.Time) time.Time {
	start, end := settings.QuietStart, settings.QuietEnd
	if start == "" || end == "" || start == end {
		return time.Time{}
	}
	current := now.Format("15:04")
	if start < end && (current < start || current >= end) || start > end && current < start && current >= end {
		return time.Time{}
	}
	endAt, err := time.ParseInLocation(todo.TimestampLayout, now.Format(todo.DateLayout)+" "+end, now.Location())
	if err != nil {
		return time.Time{}
	}
	if endAt.Before(now) {
		endAt = endAt.AddDate(0, 0, 1)
	}
	return endAt
}

func (m *model) notifyTask(task todo.Task, now time.Time) {
	m.reminderTaskID = task.ID
	m.reminderOccurrence = task.ReminderAt
	m.nextReminderAttempt = now.Add(30 * time.Second)
	if m.notification != nil {
		m.notification.Close()
	}
	title := "TodoX 待办提醒"
	if task.ProjectFollowUp {
		title = m.project(task.ProjectID).Name + " · 跟进提醒"
	}
	handle, err := m.application.ShowNotification(app.Notification{Title: title, Body: task.Title}, app.NotificationEvents{
		OnActivate: func() { m.openTask(task.ID); m.switchWindow(true, nil) },
		OnError:    func(error) { m.report(nil, "系统通知不可用，可在待办面板查看提醒") },
	})
	if err == nil {
		m.notification = handle
	}
	if m.report(m.store.MarkNotified(task.ID, task.ReminderAt), "") {
		if m.ball != nil {
			m.ball.React(desktop.BallReminder)
		}
		m.refreshTask(task.ID)
	}
}

func (m *model) reminderBanner(c ui.C) {
	for _, task := range m.tasks {
		if task.ID == m.reminderTaskID && task.State != todo.Done && task.State != todo.Paused && !task.Archived {
			ui.Row(c).FillWidth().Pad(6).Gap(6).Radius(8).Items(ui.Center).Background(m.theme.Muted).Children(func() {
				ui.Text(c, "提醒  "+task.Title).Grow(1).Ellipsis()
				if ui.Button(c, "查看").Small().Ghost().Clicked() {
					m.openTask(task.ID)
				}
				if ui.Button(c, "稍后").Small().Outline().Clicked() {
					m.snooze(task.ID)
				}
				if ui.Button(c, "关闭").Small().Ghost().Clicked() {
					m.reminderTaskID = 0
				}
			})
			return
		}
	}
}

func (m *model) snooze(id int64) {
	minutes := max(10, min(180, m.settings.SnoozeMinutes))
	now := time.Now().Add(time.Duration(minutes) * time.Minute).Truncate(time.Minute)
	if m.reminderTaskID == id && m.reminderOccurrence != 0 {
		if m.report(m.store.SnoozeReminder(id, m.reminderOccurrence, now.Unix()), fmt.Sprintf("%d 分钟后再提醒", minutes)) {
			m.refreshReminderTask(id)
		}
		return
	}
	m.setReminder(id, now, fmt.Sprintf("%d 分钟后再提醒", minutes))
}

func (m *model) setReminder(id int64, at time.Time, message string) bool {
	var timestamp int64
	if !at.IsZero() {
		timestamp = at.Unix()
	}
	if !m.report(m.store.SetReminder(id, timestamp), message) {
		return false
	}
	m.refreshReminderTask(id)
	return true
}

func (m *model) refreshReminderTask(id int64) {
	if m.reminderTaskID == id {
		m.reminderTaskID, m.reminderOccurrence = 0, 0
		if m.notification != nil {
			m.notification.Close()
		}
	}
	if form := m.draft; form != nil && form.task.ID == id && form.remindAt == form.originalReminder &&
		slices.Equal(form.otherReminders, form.originalOtherReminders) {
		if task, err := m.store.Task(id); m.report(err, "") {
			form.task.ReminderAt = task.ReminderAt
			form.loadReminders(task)
		}
	}
	m.refreshTask(id)
	m.reschedule()
}

func backupDue(settings todo.Settings, now time.Time) time.Time {
	days := 0
	switch settings.AutoBackup {
	case "daily":
		days = 1
	case "weekly":
		days = 7
	default:
		return time.Time{}
	}
	if settings.LastBackup == 0 {
		return now
	}
	return time.Unix(settings.LastBackup, 0).In(now.Location()).AddDate(0, 0, days)
}

func (m *model) startAutoBackup(now time.Time) {
	m.backupBusy = true
	keep := m.settings.BackupKeep
	m.workers.Go(func() {
		err := m.store.AutomaticBackup(m.ctx, now, keep)
		m.application.Post(func() {
			m.backupBusy = false
			if m.report(err, "") {
				m.settings.LastBackup = now.Unix()
				m.report(m.store.SaveSettings(m.settings), "")
				m.refreshOpenStorage()
				m.reschedule()
			} else {
				if m.stopTimer != nil {
					m.stopTimer()
				}
				m.stopTimer = m.application.PostAfter(5*time.Minute, m.tick)
			}
		})
	})
}
