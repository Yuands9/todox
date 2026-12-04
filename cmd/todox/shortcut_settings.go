//go:build windows || darwin

package main

import (
	"errors"
	"runtime"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

const (
	noShortcut = iota
	quickTaskShortcut
	captureTaskShortcut
)

var shortcutLabels = [...]string{quickTaskShortcut: "快速新增", captureTaskShortcut: "整理选中文字"}

type shortcutRecorder struct {
	action  int
	focus   bool
	input   ui.Handlers
	inputID gfx.ID
	problem string
}

func shortcutValue(settings *todo.Settings, action int) *string {
	if action == quickTaskShortcut {
		return &settings.Hotkey
	}
	return &settings.CaptureHotkey
}

func parseShortcut(value string) (app.GlobalShortcut, error) {
	parts := strings.Split(strings.ToUpper(strings.TrimSpace(value)), "+")
	binding := app.GlobalShortcut{Key: strings.TrimSpace(parts[len(parts)-1])}
	if binding.Key == "ESC" {
		binding.Key = "ESCAPE"
	}
	for _, modifier := range parts[:len(parts)-1] {
		switch strings.TrimSpace(modifier) {
		case "CTRL", "CONTROL":
			binding.Modifiers |= gfx.ModifierControl
		case "ALT", "OPTION":
			binding.Modifiers |= gfx.ModifierAlt
		case "SHIFT":
			binding.Modifiers |= gfx.ModifierShift
		case "CMD", "COMMAND":
			if runtime.GOOS != "darwin" {
				return app.GlobalShortcut{}, errors.New("当前平台不支持 Command 快捷键")
			}
			binding.Modifiers |= gfx.ModifierMeta
		default:
			return app.GlobalShortcut{}, errors.New("快捷键格式示例为 Ctrl+Alt+T")
		}
	}
	return binding, nil
}

func (m *model) shortcutSettings(c ui.C, form *settingsForm) {
	defaults := todoSettingsDefaults()
	m.settingsCard(c.Part("bindings")).Children(func() {
		ui.Row(c.Part("heading")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			settingsCardHeading(c.Part("label"), "全局快捷键", "")
			atDefaults := m.settings.Hotkey == defaults.Hotkey && m.settings.CaptureHotkey == defaults.CaptureHotkey
			if settingsAction(c.Part("reset-all"), "恢复默认快捷键").Icon(refreshIcon).Disabled(atDefaults || m.restoring).Clicked() {
				c.After(func() { m.resetShortcuts(form, defaults) })
			}
		})
		ui.Wrap(c.Part("hint"), "点击右侧按键以录入新的组合键。").FillWidth().FontSize(12).Muted()
		for action := quickTaskShortcut; action <= captureTaskShortcut; action++ {
			if action != quickTaskShortcut {
				ui.Slot(c).FillWidth().Height(1).Background(m.theme.Border)
			}
			row := c.Key(shortcutLabels[action])
			ui.Row(row).FillWidth().Height(38).Gap(7).Items(ui.Center).Children(func() {
				ui.Text(row, shortcutLabels[action]).Grow(1).MinWidth(0).Ellipsis()
				if form.shortcut.action == action {
					m.shortcutCaptureControls(row, form)
					return
				}
				label := *shortcutValue(&m.settings, action)
				if label == "" {
					label = "未绑定"
				}
				if settingsAction(row.Part("change"), label).Height(32).MinWidth(88).FontSize(12).
					Tooltip("修改快捷键 · " + shortcutLabels[action]).Clicked() {
					c.After(func() { m.startShortcutRecording(form, action) })
				}
			})
			if form.shortcut.action == action && form.shortcut.problem != "" {
				ui.Wrap(row.Part("error"), form.shortcut.problem).FillWidth().Color(m.theme.Danger).FontSize(12)
			}
		}
	})
}

func (m *model) resetShortcuts(form *settingsForm, defaults todo.Settings) {
	recording := form.shortcut.action != noShortcut
	form.shortcut = shortcutRecorder{}
	settings := m.settings
	quick := recording || !strings.EqualFold(settings.Hotkey, defaults.Hotkey)
	capture := recording || !strings.EqualFold(settings.CaptureHotkey, defaults.CaptureHotkey)
	settings.Hotkey, settings.CaptureHotkey = defaults.Hotkey, defaults.CaptureHotkey
	if !m.report(m.updateBindings(settings, quick, capture), "") {
		return
	}
	if !m.report(m.store.SaveSettings(settings), "已恢复默认快捷键") {
		m.restoreBindings(quick, capture)
		return
	}
	m.settings = settings
}

func (m *model) shortcutCaptureControls(c ui.C, form *settingsForm) {
	const prompt = "按下新快捷键"
	input := ui.Control(c.Part("record"), prompt, &form.shortcut.input).Width(104).Height(28).
		Radius(7).Background(m.theme.Secondary).Focus(ui.Look{}.Border(m.theme.Ring)).Draw(func(d *ui.DrawContext) {
		d.Canvas.LabelCenter(prompt, d.Rect, gfx.TextStyle{Size: 12, Color: m.theme.Foreground})
	})
	form.shortcut.inputID = input.N().ID
	if form.shortcut.focus {
		input.AutoFocus()
		form.shortcut.focus = false
	}
	if ui.Button(c.Part("clear"), "清除").Ghost().Height(28).PadX(6).FontSize(12).Clicked() {
		c.After(func() { m.changeShortcut(form, "") })
	}
	if ui.Button(c.Part("reset"), "恢复默认").Ghost().Height(28).PadX(6).FontSize(12).Clicked() {
		c.After(func() {
			defaults := todoSettingsDefaults()
			m.changeShortcut(form, *shortcutValue(&defaults, form.shortcut.action))
		})
	}
	if ui.Button(c.Part("cancel"), "取消录入快捷键").Icon(closeIcon).IconOnly().Ghost().Size(26, 28).Clicked() {
		c.After(func() { m.cancelShortcutRecording(form) })
	}
}

func (m *model) startShortcutRecording(form *settingsForm, action int) {
	// Windows intercepts registered shortcuts before the recorder can compare them.
	m.stopShortcutBindings()
	form.shortcut = shortcutRecorder{action: action, focus: true,
		input: ui.Handlers{Role: gfx.RoleButton, Key: m.recordShortcut}}
	m.repaint()
}

func (m *model) recordShortcut(event gfx.KeyEvent) gfx.EventResult {
	form := m.settingsDraft
	if form == nil || form.shortcut.action == noShortcut || form.shortcut.inputID != event.Target ||
		event.Release || event.Key == gfx.KeyTab && event.Modifiers&^gfx.ModifierShift == 0 {
		return gfx.EventResult{}
	}
	if event.Repeat {
		return gfx.EventResult{Handled: true}
	}
	chord, ok := keymap.FromEvent(event)
	switch {
	case event.Key == gfx.KeyEscape && event.Modifiers == 0:
		m.cancelShortcutRecording(form)
	case ok && recordableShortcut(chord):
		m.changeShortcut(form, chord.Label())
	case ok:
		form.shortcut.problem = "请按下受支持的组合键，例如 Ctrl+Alt+T。"
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func recordableShortcut(chord keymap.Chord) bool {
	if chord.Modifiers == 0 || runtime.GOOS != "darwin" && chord.Modifiers&gfx.ModifierMeta != 0 {
		return false
	}
	if key := chord.Char; key != 0 {
		return key == ' ' || key >= 'a' && key <= 'z' || key >= '0' && key <= '9'
	}
	return chord.Key == gfx.KeyEnter || chord.Key == gfx.KeyTab || chord.Key == gfx.KeyEscape ||
		chord.Key >= gfx.KeyF1 && chord.Key <= gfx.KeyF12
}

func (m *model) changeShortcut(form *settingsForm, value string) {
	action := form.shortcut.action
	if action == noShortcut {
		return
	}
	settings := m.settings
	other := quickTaskShortcut
	if action == quickTaskShortcut {
		other = captureTaskShortcut
	}
	binding, _ := parseShortcut(value)
	previous, _ := parseShortcut(*shortcutValue(&settings, other))
	if value != "" && binding == previous {
		form.shortcut.problem, form.shortcut.focus = value+" 已用于「"+shortcutLabels[other]+"」。", true
		m.repaint()
		return
	}
	*shortcutValue(&settings, action) = value
	err := m.registerShortcut(settings.Hotkey)
	if err == nil {
		err = m.registerCapture(settings.CaptureHotkey)
	}
	if err == nil {
		err = m.store.SaveSettings(settings)
	}
	if err != nil {
		m.stopShortcutBindings()
		form.shortcut.problem, form.shortcut.focus = err.Error(), true
		m.repaint()
		return
	}
	m.settings = settings
	form.shortcut = shortcutRecorder{}
	m.report(nil, "已保存快捷键")
}

func (m *model) cancelShortcutRecording(form *settingsForm) {
	if form == nil || form.shortcut.action == noShortcut {
		return
	}
	form.shortcut = shortcutRecorder{}
	m.report(errors.Join(m.registerShortcut(m.settings.Hotkey), m.registerCapture(m.settings.CaptureHotkey)), "")
	m.repaint()
}

func (m *model) stopShortcutBindings() {
	_ = m.registerShortcut("")
	_ = m.registerCapture("")
}
