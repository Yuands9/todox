//go:build windows || darwin

package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const (
	minFocusMinutes   = 1
	maxFocusMinutes   = 720
	minSnoozeMinutes  = 10
	maxSnoozeMinutes  = 180
	minBackupCopies   = 1
	maxBackupCopies   = 100
	quietStartDefault = "22:00"
	quietEndDefault   = "07:00"
)

var subtractIcon = toolbarIcon(gfx.MoveTo(5, 12), gfx.LineTo(19, 12))
var clockHours, clockMinutes = clockChoices(24), clockChoices(60)

func clockChoices(count int) []string {
	choices := make([]string, count)
	for i := range choices {
		choices[i] = fmt.Sprintf("%02d", i)
	}
	return choices
}

func wheelStep(event gfx.ScrollEvent, adjust func(int)) gfx.EventResult {
	if event.Phase != gfx.ScrollPhaseWheel || event.DeltaY == 0 {
		return gfx.EventResult{}
	}
	direction := 1
	if event.DeltaY > 0 {
		direction = -1
	}
	adjust(direction)
	return gfx.EventResult{Handled: true, Repaint: true}
}

func (m *model) stepperButton(c ui.C, label string, icon gfx.Icon, step int, adjust func(int)) {
	handlers := &ui.Handlers{Role: gfx.RoleButton, Scroll: func(event gfx.ScrollEvent) gfx.EventResult {
		return wheelStep(event, adjust)
	}}
	button := ui.Control(c, label, handlers).Size(26, 32).Shrink(0).Radius(7).Background(m.theme.Card).
		Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Border(m.theme.Ring)).
		Draw(func(d *ui.DrawContext) {
			d.Canvas.DrawIcon(icon, gfx.Rect{X: d.Rect.X + (d.Rect.Width-13)/2, Y: d.Rect.Y + (d.Rect.Height-13)/2, Width: 13, Height: 13}, m.theme.Foreground)
		})
	if button.Clicked() {
		c.After(func() { adjust(step); m.repaint() })
	}
}

func (m *model) numberPicker(c ui.C, label string, value *string, low, high int) {
	adjust := func(step int) {
		number, err := strconv.Atoi(strings.TrimSpace(*value))
		if err != nil {
			number = low
		} else {
			number = max(low, min(high, number)) + step
		}
		*value = strconv.Itoa(max(low, min(high, number)))
	}
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, label).Muted().FontSize(12)
		ui.Row(c.Part("number")).FillWidth().Gap(4).Items(ui.Center).Children(func() {
			m.stepperButton(c.Part("decrease"), "减少"+label, subtractIcon, -1, adjust)
			ui.TextField(c.Part("entry"), value, label, fmt.Sprintf("%d 到 %d", low, high)).Grow(1).MinWidth(0).Height(32)
			m.stepperButton(c.Part("increase"), "增加"+label, addIcon, 1, adjust)
		})
	})
}

func (m *model) clockPicker(c ui.C, label string, value *string, steppers bool) {
	at, _ := time.Parse("15:04", *value)
	hour, minute := clockHours[at.Hour()], clockMinutes[at.Minute()]
	update := func() { *value = hour + ":" + minute }
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, label).Muted().FontSize(12)
		ui.Row(c.Part("clock")).FillWidth().Gap(6).Items(ui.Center).Children(func() {
			m.clockPart(c.Part("hours"), label+"小时", &hour, clockHours, steppers, update)
			ui.Text(c.Part("colon"), ":").Shrink(0).Muted()
			m.clockPart(c.Part("minutes"), label+"分钟", &minute, clockMinutes, steppers, update)
		})
	})
}

func (m *model) clockPart(c ui.C, label string, value *string, choices []string, steppers bool, changed func()) {
	adjust := func(step int) {
		number, _ := strconv.Atoi(*value)
		*value = choices[(number+step+len(choices))%len(choices)]
		changed()
	}
	ui.Row(c).Grow(1).MinWidth(0).Gap(3).Items(ui.Center).Children(func() {
		if steppers {
			m.stepperButton(c.Part("decrease"), "减少"+label, subtractIcon, -1, adjust)
		}
		if ui.Select(c.Part("value"), value, choices, func(value string) string { return value }).
			Label(label).Grow(1).MinWidth(40).Height(32).Changed() {
			changed()
		}
		if steppers {
			m.stepperButton(c.Part("increase"), "增加"+label, addIcon, 1, adjust)
		}
	})
}

func (m *model) reminderSettings(c ui.C, form *settingsForm) {
	m.settingRow(c.Part("timers"), "提醒与专注", "设置专注计时和稍后提醒的默认时长。", true, func() {
		ui.Grid(c.Part("duration"), 145).FillWidth().MaxWidth(430).Gap(12).Children(func() {
			m.numberPicker(c.Part("focus"), "专注分钟数", &form.focusMinutes, minFocusMinutes, maxFocusMinutes)
			m.numberPicker(c.Part("snooze"), "稍后提醒分钟数", &form.snoozeMinutes, minSnoozeMinutes, maxSnoozeMinutes)
		})
	})
	m.settingsCard(c.Part("quiet-mode")).Children(func() {
		ui.Row(c.Part("quiet-heading")).FillWidth().Gap(16).Items(ui.Center).Children(func() {
			settingsCardHeading(c.Part("heading"), "免打扰", "在指定时段暂停提醒。")
			ui.Switch(c.Part("switch"), &form.quietEnabled, "").Label("免打扰").Shrink(0)
		})
		if !form.quietEnabled {
			return
		}
		if _, err := time.Parse("15:04", form.value.QuietStart); err != nil {
			form.value.QuietStart = quietStartDefault
		}
		if _, err := time.Parse("15:04", form.value.QuietEnd); err != nil {
			form.value.QuietEnd = quietEndDefault
		}
		ui.Grid(c.Part("quiet-hours"), 155).FillWidth().MaxWidth(430).Gap(24).Children(func() {
			m.clockPicker(c.Part("start"), "免打扰开始", &form.value.QuietStart, false)
			m.clockPicker(c.Part("end"), "免打扰结束", &form.value.QuietEnd, false)
		})
	})
}
