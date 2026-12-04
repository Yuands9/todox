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

func TestShortcutSettingsRecordsAndAppliesBindings(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, settings: todo.DefaultSettings(), theme: seriesTheme(false)}
	m.openSettings()
	form := m.settingsDraft
	form.section = settingsShortcuts
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.settingsView(c, false) }})
	config := ui.Configure(page, app.Config{Width: 950, Height: 660, OnShortcut: func(event gfx.KeyEvent) gfx.EventResult {
		return m.handleWorkspaceShortcut(false, event)
	}})
	session, err := headless.Open(config, nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	defer m.stopShortcutBindings()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	check(m.registerShortcut(m.settings.Hotkey))
	check(m.registerCapture(m.settings.CaptureHotkey))
	check(session.ClickLabel("button:Ctrl+Alt+T"))
	if focused := session.Driver().Snapshot().Focused; focused.IsZero() || focused != form.shortcut.inputID {
		t.Fatalf("recorder did not receive focus: focused=%v, recorder=%v", focused, form.shortcut.inputID)
	}
	if m.stopShortcut != nil || m.stopCapture != nil {
		t.Fatal("existing global shortcuts were not released while recording")
	}
	handled, err := session.Driver().ShortcutChord(gfx.ModifierControl|gfx.ModifierAlt, 'y')
	check(err)
	if !handled || !session.HasText("Ctrl+Alt+Y 已用于「整理选中文字」。") {
		t.Fatalf("duplicate binding was not detected: handled=%t, problem=%q", handled, form.shortcut.problem)
	}
	check(session.Driver().Key(gfx.KeyF8, gfx.ModifierControl|gfx.ModifierShift))
	saved, err := store.Settings()
	check(err)
	if saved.Hotkey != "Ctrl+Shift+F8" || saved.CaptureHotkey != "Ctrl+Alt+Y" || m.stopShortcut == nil || m.stopCapture == nil {
		t.Fatal("the new binding was not saved and activated")
	}
	check(session.ClickLabel("button:Ctrl+Alt+Y"))
	check(session.ClickLabel("button:清除"))
	if m.settings.CaptureHotkey != "" || m.stopCapture != nil {
		t.Fatal("clearing did not release the shortcut")
	}
	check(session.ClickLabel("button:未绑定"))
	check(session.ClickLabel("button:恢复默认"))
	check(session.ClickLabel("button:Ctrl+Shift+F8"))
	check(session.Driver().Key(gfx.KeyEscape, 0))
	if m.settingsDraft != form || form.shortcut.action != noShortcut || m.settings.Hotkey != saved.Hotkey ||
		m.settings.CaptureHotkey != "Ctrl+Alt+Y" || m.stopShortcut == nil || m.stopCapture == nil {
		t.Fatal("canceling did not keep the saved shortcuts available")
	}

	check(session.ClickLabel("button:Ctrl+Alt+Y"))
	check(session.ClickLabel("button:清除"))
	defaults := todoSettingsDefaults()
	captureDefault, err := parseShortcut(defaults.CaptureHotkey)
	check(err)
	releaseDefault, err := app.RegisterGlobalShortcut(captureDefault, func() {})
	check(err)
	defer releaseDefault()
	check(session.ClickLabel("button:恢复默认快捷键"))
	current, err := store.Settings()
	check(err)
	if m.problem == "" || current.Hotkey != saved.Hotkey || current.CaptureHotkey != "" ||
		m.settings.Hotkey != saved.Hotkey || m.settings.CaptureHotkey != "" || m.stopShortcut == nil || m.stopCapture != nil {
		t.Fatalf("a blocked default shortcut did not roll back the reset: %+v, %q", current, m.problem)
	}
	releaseDefault()
	check(session.ClickLabel("button:恢复默认快捷键"))
	current, err = store.Settings()
	check(err)
	if current.Hotkey != defaults.Hotkey || current.CaptureHotkey != defaults.CaptureHotkey ||
		m.stopShortcut == nil || m.stopCapture == nil {
		t.Fatalf("the page action did not restore and activate both defaults: %+v", current)
	}

	previewBefore := todoPreview
	defer func() { todoPreview = previewBefore }()
	todoPreview = "1"
	check(session.Frame())
	check(session.ClickLabel("button:恢复默认快捷键"))
	current, err = store.Settings()
	check(err)
	if current.Hotkey != "" || current.CaptureHotkey != "" || m.stopShortcut != nil || m.stopCapture != nil {
		t.Fatalf("restoring preview defaults did not release the global shortcuts: %+v", current)
	}
}

func TestReminderValuePickersUseClicksAndWheel(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, settings: todo.DefaultSettings(), theme: seriesTheme(false)}
	m.openSettings()
	form := m.settingsDraft
	form.section = settingsReminders
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.settingsView(c, false) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 990, Height: 690}), nil, headless.Options{})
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
	scroll := func(label string, delta float32) {
		t.Helper()
		hit, err := session.Locate(label)
		check(err)
		check(session.Scroll(gfx.ScrollEvent{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2, DeltaY: delta}))
	}
	check(session.ClickLabel("button:增加专注分钟数"))
	scroll("button:增加专注分钟数", -120)
	check(session.ClickLabel("button:减少稍后提醒分钟数"))
	check(session.ClickLabel("switch:免打扰"))
	startMinute, err := session.Locate("combobox:免打扰开始分钟")
	check(err)
	endHour, err := session.Locate("combobox:免打扰结束小时")
	check(err)
	if gap := endHour.Bounds.X - (startMinute.Bounds.X + startMinute.Bounds.Width); gap < 20 {
		t.Fatalf("quiet-hour start and end are too close: gap=%g", gap)
	}
	for _, label := range []string{"button:增加免打扰开始分钟", "button:减少免打扰结束小时"} {
		if _, err := session.Locate(label); err == nil {
			t.Fatalf("quiet hours still show a stepper: %s", label)
		}
	}
	check(session.ClickLabel("combobox:免打扰开始小时"))
	check(session.ClickLabel("option:23"))
	check(session.ClickLabel("combobox:免打扰开始分钟"))
	check(session.ClickLabel("option:01"))
	check(session.ClickLabel("combobox:免打扰结束小时"))
	check(session.ClickLabel("option:08"))
	check(session.ClickLabel("button:保存设置"))
	saved, err := store.Settings()
	check(err)
	if saved.FocusMinutes != 27 || saved.SnoozeMinutes != minSnoozeMinutes ||
		saved.QuietStart != "23:01" || saved.QuietEnd != "08:00" {
		t.Fatalf("incorrect reminder settings after click and wheel: focus=%d snooze=%d quiet=%q–%q",
			saved.FocusMinutes, saved.SnoozeMinutes, saved.QuietStart, saved.QuietEnd)
	}
	check(session.ClickLabel("switch:免打扰"))
	check(session.ClickLabel("button:保存设置"))
	if m.settings.QuietStart != "" || m.settings.QuietEnd != "" {
		t.Fatal("turning off quiet mode did not clear the active time range")
	}
}

func TestTaskReminderScrollsCalendarAndClock(t *testing.T) {
	date := time.Date(time.Now().Year()+1, 1, 5, 12, 34, 0, 0, time.Local)
	m := &model{theme: seriesTheme(false), quick: newDateDialog(todo.Task{ReminderAt: date.Unix()}, true)}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: m.taskDialogView})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 440, Height: 600}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	hit, err := session.Locate(date.Format("2006 年 01 月"))
	if err != nil {
		t.Fatal(err)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: hit.Bounds.X + hit.Bounds.Width/2, Y: hit.Bounds.Y + hit.Bounds.Height/2, DeltaY: 120}); err != nil {
		t.Fatal(err)
	}
	if err := session.ClickLabel("button:增加提醒时间分钟"); err != nil {
		t.Fatal(err)
	}
	if m.quick.month.Month() != time.February || m.quick.clock != "12:35" {
		t.Fatalf("wrong date or time after adjustment: %v, %q", m.quick.month, m.quick.clock)
	}
}
