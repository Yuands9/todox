//go:build windows || darwin

package main

import (
	"slices"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
)

const ballSamplePixels = 176
const ballThumbnailPixels = 64
const ballPreviewFrame = 16 * time.Millisecond
const basicBallStyles = 2

var ballMaterials = [...]struct{ key, label string }{
	{"classic", "经典"}, {"pearl", "月白"},
	{"white-satin", "白帆"}, {"ice-mist", "冰雾"}, {"folded-ear", "猫猫"},
	{"jelly-ghost", "果冻"}, {"layered-mochi", "夹心麻薯"}, {"ceramic-key", "青瓷键"},
}
var collapseBallStylesIcon = toolbarIcon(gfx.MoveTo(6, 15), gfx.LineTo(12, 9), gfx.LineTo(18, 15))

var ballEyes = [...]struct{ key, label string }{
	{"a", "A 豆眼"}, {"b", "B 弧线眼"}, {"c", "C 星屑眼"}, {"d", "D 像素眼"},
}

type ballAppearancePreview struct {
	targets       []gfx.ID
	target        gfx.ID
	pointer       gfx.Point
	entered, left time.Time
	scale         desktop.BallScaleMotion
	cancel        func()
	appearance    desktop.BallAppearance
	light         bool
	sample        gfx.Bitmap
	materials     [len(ballMaterials)]gfx.Bitmap
	eyes          [len(ballEyes)]gfx.Bitmap
}

func (m *model) ballAppearance() desktop.BallAppearance {
	return desktop.ParseBallAppearance(m.settings.BallAppearanceKeys())
}

func (form *settingsForm) ballPreview(compact bool) *ballAppearancePreview {
	if compact {
		return &form.ballPreviews[1]
	}
	return &form.ballPreviews[0]
}

func (form *settingsForm) stopBallPreviews() {
	for i := range form.ballPreviews {
		form.ballPreviews[i].stop()
	}
}

func (preview *ballAppearancePreview) stopTimer() {
	if preview.cancel != nil {
		preview.cancel()
		preview.cancel = nil
	}
}

func (preview *ballAppearancePreview) stop() {
	preview.stopTimer()
	preview.target = gfx.ID{}
	preview.entered = time.Time{}
	preview.left = time.Time{}
	preview.scale = desktop.BallScaleMotion{}
}

func ballBitmap(size int, pixels []byte) gfx.Bitmap {
	return gfx.Bitmap{Pix: pixels, Width: size, Height: size, Stride: size * 4}
}

func (preview *ballAppearancePreview) prepare(light bool, material, eyes string) {
	appearance := desktop.ParseBallAppearance(material, eyes)
	if preview.sample.Width != 0 && preview.appearance == appearance && preview.light == light {
		return
	}
	if preview.appearance.Eyes != appearance.Eyes || preview.light != light {
		clear(preview.materials[:])
	}
	preview.light, preview.appearance = light, appearance
	preview.sample = ballBitmap(ballSamplePixels, desktop.BallPreview(ballSamplePixels, light, appearance))
	for i, option := range ballEyes {
		look := desktop.ParseBallAppearance(material, option.key)
		preview.eyes[i] = ballBitmap(ballThumbnailPixels, desktop.BallPreview(ballThumbnailPixels, light, look))
	}
}

func (preview *ballAppearancePreview) draw(c ui.C, id gfx.ID, size float32, idle gfx.Bitmap, look desktop.BallAppearance) {
	ui.Row(c).Size(size, size).Draw(func(d *ui.DrawContext) {
		bitmap := idle
		if preview.target == id {
			now := time.Now()
			elapsed, strength := now.Sub(preview.entered), preview.scale.Value(now)
			width := idle.Width
			x := float64(2*(preview.pointer.X-d.Rect.X)/d.Rect.Width - 1)
			y := float64(2*(preview.pointer.Y-d.Rect.Y)/d.Rect.Height - 1)
			bitmap = ballBitmap(width, desktop.BallMotionPreview(width, preview.light, look, x, y, elapsed, strength))
		}
		d.Canvas.DrawBitmap(bitmap, d.Rect)
	})
}

func (m *model) ballAppearancePicker(c ui.C, form *settingsForm, compact bool) {
	material, eyes := m.settings.BallAppearanceKeys()
	preview := form.ballPreview(compact)
	preview.prepare(m.light, material, eyes)
	sample := c.Part("sample")
	id := ui.ID(sample)
	preview.targets = append(preview.targets[:0], id)
	ui.Row(sample).FillWidth().Height(120).Center().Radius(10).Background(m.theme.Card).
		HitWith(id, "浮球搭配预览", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).Children(func() {
		preview.draw(sample.Part("ball"), id, 108, preview.sample, preview.appearance)
	})
	chooseMaterial := func(i int) {
		option := ballMaterials[i]
		look := desktop.ParseBallAppearance(option.key, eyes)
		if preview.materials[i].Width == 0 {
			preview.materials[i] = ballBitmap(ballThumbnailPixels, desktop.BallPreview(ballThumbnailPixels, m.light, look))
		}
		if m.ballAppearanceChoice(c.Key(option.key), preview, option.label, preview.materials[i], look) {
			c.After(func() { m.selectBallAppearance(form, option.key, eyes) })
		}
	}
	ui.Row(c.Part("material-heading")).FillWidth().Items(ui.Center).Children(func() {
		ui.Text(c.Part("material-label"), "外形").Grow(1).FontSize(12).Muted()
		label, icon := "查看更多", downIcon
		if form.showMoreBallStyles {
			label, icon = "收起", collapseBallStylesIcon
		}
		if ui.Button(c.Part("more-styles"), label).Icon(icon).Ghost().Height(25).PadX(6).FontSize(12).Clicked() {
			c.After(func() {
				form.showMoreBallStyles = !form.showMoreBallStyles
				preview.stop()
				m.repaint()
			})
		}
	})
	ui.Row(c.Part("materials")).FillWidth().Gap(6).Children(func() {
		for i := range basicBallStyles {
			chooseMaterial(i)
		}
	})
	if form.showMoreBallStyles {
		ui.Grid(c.Part("more-materials"), 100).FillWidth().Gap(6).Children(func() {
			for i := basicBallStyles; i < len(ballMaterials); i++ {
				chooseMaterial(i)
			}
		})
	}
	ui.Text(c.Part("eye-label"), "眼睛").FontSize(12).Muted()
	ui.Row(c.Part("eyes")).FillWidth().Gap(6).Children(func() {
		for i, option := range ballEyes {
			look := desktop.ParseBallAppearance(material, option.key)
			if m.ballAppearanceChoice(c.Key(option.key), preview, option.label, preview.eyes[i], look) {
				c.After(func() { m.selectBallAppearance(form, material, option.key) })
			}
		}
	})
}

func (m *model) ballAppearanceChoice(c ui.C, preview *ballAppearancePreview, label string, thumbnail gfx.Bitmap, look desktop.BallAppearance) bool {
	selected := look == preview.appearance
	fill, border := m.theme.Card, m.theme.Border
	if selected {
		fill, border = m.theme.Secondary, m.theme.Ring
	}
	id := ui.ID(c)
	preview.targets = append(preview.targets, id)
	choice := ui.Column(c).Grow(1).MinWidth(0).Height(70).Center().Gap(2).Radius(9).
		Border(1, border).Background(fill).Hover(ui.Look{}.Background(m.theme.Hover)).
		HitWith(id, label, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected})
	choice.Children(func() {
		preview.draw(c.Part("thumbnail"), id, 44, thumbnail, look)
		ui.Text(c.Part("label"), label).FontSize(12).TextCenter().MinWidth(0).Ellipsis()
	})
	return choice.Clicked() && !selected
}

func (m *model) selectBallAppearance(form *settingsForm, material, eyes string) {
	settings := m.settings
	settings.BallMaterial, settings.BallEyes = material, eyes
	if !m.report(m.store.SaveSettings(settings), "已切换浮球外观") {
		return
	}
	m.settings = settings
	form.value.BallMaterial, form.value.BallEyes = material, eyes
	if m.ball != nil {
		m.ball.SetAppearance(m.light, m.ballAppearance())
	}
}

func (m *model) trackBallPreview(window *app.Window, compact bool, event gfx.PointerEvent) gfx.EventResult {
	form := m.settingsDraft
	if form == nil || form.section != settingsBall || form.query.Text() != "" ||
		event.Kind != gfx.PointerMove && event.Kind != gfx.PointerExit {
		return gfx.EventResult{}
	}
	preview := form.ballPreview(compact)
	if event.Kind == gfx.PointerExit || event.Device == gfx.PointerTouch || !slices.Contains(preview.targets, event.Target) {
		if preview.target.IsZero() || !preview.left.IsZero() {
			return gfx.EventResult{}
		}
		preview.stopTimer()
		preview.left = time.Now()
		preview.scale.Set(preview.left, 0)
		m.scheduleBallPreview(window, form, preview, ballPreviewFrame)
		return gfx.EventResult{Repaint: true}
	}
	if event.Target != preview.target || !preview.left.IsZero() {
		if event.Target != preview.target {
			preview.stop()
		}
		preview.stopTimer()
		preview.target, preview.entered, preview.left = event.Target, time.Now(), time.Time{}
		preview.scale.Set(preview.entered, 1)
		m.scheduleBallPreview(window, form, preview, ballPreviewFrame)
	}
	preview.pointer = gfx.Point{X: event.X, Y: event.Y}
	return gfx.EventResult{Repaint: true}
}

func (m *model) scheduleBallPreview(window *app.Window, form *settingsForm, preview *ballAppearancePreview, delay time.Duration) {
	if m.application == nil {
		return
	}
	preview.cancel = m.application.PostAfter(delay, func() {
		preview.cancel = nil
		if m.settingsDraft != form || form.section != settingsBall || form.query.Text() != "" ||
			window == nil || window.Hidden() || window.Minimized() {
			preview.stop()
			return
		}
		m.repaint()
		if !preview.left.IsZero() {
			remaining := desktop.BallScaleDuration - time.Since(preview.left)
			if remaining > 0 {
				m.scheduleBallPreview(window, form, preview, min(remaining, ballPreviewFrame))
			} else {
				preview.stop()
			}
			return
		}
		elapsed := time.Since(preview.entered)
		if remaining := desktop.BallPreviewDuration - elapsed; remaining > 0 {
			delay := min(remaining, ballPreviewFrame)
			if elapsed >= desktop.BallScaleDuration && elapsed < desktop.BallPreviewFollowTime {
				delay = desktop.BallPreviewFollowTime - elapsed
			}
			m.scheduleBallPreview(window, form, preview, delay)
		}
	})
}
