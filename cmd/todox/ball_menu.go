//go:build windows || darwin

package main

import (
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
)

const (
	ballMenuTitle  = "TodoX 浮球菜单"
	ballMenuWidth  = 166
	ballMenuHeight = 217
)

type ballContextMenu struct {
	window  *app.Window
	paint   app.Invalidator
	fade    popupFade
	closing bool
}

func (m *model) toggleBallMenu(anchor desktop.Anchor) {
	if m.ballMenu != nil {
		m.dismissBallMenu(nil)
		return
	}
	if m.restoring || !m.settings.ShowBall {
		return
	}
	m.closePreview()
	frame, _ := previewFrame(anchor, gfx.Size{Width: ballMenuWidth, Height: ballMenuHeight}, previewUnplaced)
	origin := gfx.Point{X: float32(frame.Left), Y: float32(frame.Top)}
	menu := &ballContextMenu{fade: popupFade{opacity: 255}}
	prepared := false
	prepare := func() {
		if prepared {
			return
		}
		prepared = true
		if m.settings.BallAnimations && desktop.SetCurrentThreadWindowOpacity(ballMenuTitle, 1) {
			menu.fade.opacity = 1
		}
		desktop.RoundCurrentThreadWindow(ballMenuTitle, previewMenuRadius)
	}
	config := app.Config{
		Title: ballMenuTitle, Width: ballMenuWidth, Height: ballMenuHeight,
		WindowMode: app.WindowNotification, Origin: &origin, Invalidator: &menu.paint,
		ClearColor: app.Color{Red: float64(m.theme.Card.Red), Green: float64(m.theme.Card.Green), Blue: float64(m.theme.Card.Blue), Alpha: 1},
		// Viva positions the notification while hidden. Set its initial opacity
		// and shape as that first frame arrives, before Windows shows it.
		OnFrameChange: func(gfx.Rect) { prepare() },
		OnKey: func(event gfx.KeyEvent) gfx.EventResult {
			if event.Key == gfx.KeyEscape {
				m.dismissBallMenu(nil)
				return gfx.EventResult{Handled: true}
			}
			return gfx.EventResult{}
		},
		OnDeactivate: func() gfx.EventResult {
			if m.ballMenu == menu {
				m.dismissBallMenu(nil)
			}
			return gfx.EventResult{}
		},
		OnClosed: func() {
			menu.fade.stop()
			if m.ballMenu == menu {
				m.ballMenu = nil
				if m.ball != nil {
					m.ball.TrackPreview(false)
				}
			}
		},
	}
	window, err := ui.OpenWindow(m.application, config, ui.PageConfig{Theme: &m.theme, Styles: &controlStyles,
		View: func(c ui.C) { m.ballMenuView(c, anchor) }})
	if !m.report(err, "") {
		return
	}
	menu.window, m.ballMenu = window, menu
	prepare()
	desktop.ActivateCurrentThreadWindow(ballMenuTitle)
	menu.fade.start(m, ballMenuTitle, 255, nil)
	if m.ball != nil {
		m.ball.TrackPreview(true)
	}
}

func (m *model) dismissBallMenu(after func()) {
	menu := m.ballMenu
	if menu == nil || menu.closing {
		return
	}
	menu.closing = true
	menu.fade.start(m, ballMenuTitle, 0, func() {
		m.closeBallMenu()
		if after != nil {
			after()
		}
	})
}

func (m *model) closeBallMenu() {
	if menu := m.ballMenu; menu != nil {
		menu.closing = true
		menu.fade.stop()
		menu.window.Close()
	}
}

func (m *model) ballMenuView(c ui.C, anchor desktop.Anchor) {
	panelLabel := "打开快捷面板"
	if m.panel != nil && !m.panel.Hidden() {
		panelLabel = "收起快捷面板"
	}
	focusLabel := "开始专注"
	if m.settings.FocusEnd > time.Now().Unix() {
		focusLabel = "结束专注"
	}
	items := [...]struct {
		action desktop.Action
		label  string
		icon   gfx.Icon
	}{
		{desktop.TogglePanel, panelLabel, panelIcon},
		{desktop.NewTask, "新建任务", addIcon},
		{desktop.NewProject, "新建项目…", storageIcon},
		{desktop.OpenWorkbench, "打开工作台", workbenchIcon},
		{desktop.ToggleFocus, focusLabel, focusIcon},
		{desktop.HideBall, "隐藏浮球", eyeOffIcon},
	}
	ui.Column(c).Fill().Pad(7).Gap(2).Radius(previewMenuRadius).Border(1, m.theme.Border).
		Background(m.theme.Card).Children(func() {
		for index, item := range items {
			color := m.theme.Foreground
			if item.action == desktop.HideBall {
				ui.Row(c.Part("divider")).FillWidth().Height(1).MarginX(4).Background(m.theme.Border)
				color = m.theme.MutedForeground
			}
			if m.popupMenuRow(c.KeyInt(index), item.label, item.icon, color, false).Clicked() {
				c.After(func() { m.dismissBallMenu(func() { m.ballAction(item.action, anchor) }) })
			}
		}
	})
}
