//go:build windows || darwin

package main

import (
	"slices"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

const (
	previewMenuTitle  = "TodoX 待办操作"
	previewMenuWidth  = 182
	previewMenuHeight = 181
	previewMenuRadius = 14
)

type previewMenu struct {
	window        *app.Window
	paint         app.Invalidator
	taskID        int64
	confirmDelete bool
}

func (m *model) togglePreviewMenu(id int64) {
	if m.preview == nil {
		return
	}
	if m.previewMenu != nil {
		current := m.previewMenu.taskID
		m.closePreviewMenu()
		if current == id {
			return
		}
	}
	frame, ok := desktop.CurrentThreadWindowBounds(previewTitle)
	if !ok {
		return
	}
	origin, card := previewMenuPosition(frame, m.previewAnchor)
	menu := &previewMenu{taskID: id}
	config := app.Config{Title: previewMenuTitle, Width: previewMenuWidth, Height: previewMenuHeight,
		WindowMode: app.WindowNotification, Origin: &origin, Invalidator: &menu.paint,
	}
	window, err := ui.OpenWindow(m.application, config, ui.PageConfig{Theme: &m.theme, Styles: &controlStyles,
		View: func(c ui.C) { m.previewMenuView(c, menu) }})
	if !m.report(err, "") {
		return
	}
	m.cancelPreviewResize()
	m.previewMenu, menu.window = menu, window
	m.previewLastInside = time.Now()
	desktop.RoundCurrentThreadWindow(previewMenuTitle, previewMenuRadius)
	if card.Y != frame.Top {
		desktop.MoveCurrentThreadWindow(previewTitle, card)
		m.previewSize = gfx.Size{}
	}
	m.repaint()
}

func previewMenuPosition(frame desktop.Rect, anchor desktop.Anchor) (gfx.Point, desktop.Point) {
	scale := float32(max(anchor.DPI, 96)) / 96
	width, height := float32(previewMenuWidth)*scale, float32(previewMenuHeight)*scale
	cardHeight := float32(frame.Bottom - frame.Top)
	gap := float32(5) * scale
	work := anchor.Work
	card := desktop.Point{X: frame.Left, Y: frame.Top}
	y := float32(frame.Bottom) + gap
	if bottom := float32(work.Bottom) - gap; y+height > bottom {
		above := float32(frame.Top) - gap - height
		if above >= float32(work.Top)+gap {
			y = above
		} else {
			y = max(float32(work.Top)+gap, bottom-height)
			card.Y = int32(max(float32(work.Top)+gap, y-cardHeight-gap))
		}
	}
	x := max(float32(work.Left)+gap, min(float32(frame.Right)-width-7*scale, float32(work.Right)-width-gap))
	return gfx.Point{X: x, Y: y}, card
}

func (m *model) closePreviewMenu() {
	if menu := m.previewMenu; menu != nil {
		if m.preview != nil {
			m.holdPreviewCursor(previewMenuTitle)
		}
		m.previewMenu = nil
		menu.window.Close()
		m.resizePreview()
		m.repaint()
	}
}

func (m *model) previewMenuView(c ui.C, menu *previewMenu) {
	index := slices.IndexFunc(m.tasks, func(task todo.Task) bool { return task.ID == menu.taskID })
	if index < 0 || m.tasks[index].Archived || m.tasks[index].State == todo.Done || m.tasks[index].State == todo.Paused {
		c.After(func() {
			if m.previewMenu == menu {
				m.closePreviewMenu()
			}
		})
		return
	}
	task := m.tasks[index]
	ui.Column(c).Fill().Pad(7).Gap(2).Radius(previewMenuRadius).Border(1, m.theme.Border).
		Background(m.theme.Card).Children(func() {
		if menu.confirmDelete {
			m.previewDeleteView(c.Key("confirm"), menu, task)
			return
		}
		if m.popupMenuRow(c.Key("done"), "完成", checkIcon, m.theme.Foreground, false).Clicked() {
			c.After(func() { m.closePreviewMenu(); m.setState(task, todo.Done, 0) })
		}
		urgentLabel, urgentColor := "加急", m.theme.Foreground
		if task.Urgent {
			urgentLabel, urgentColor = "取消加急", m.theme.Danger
		}
		if m.popupMenuRow(c.Key("urgent"), urgentLabel, urgentIcon, urgentColor, false).Clicked() {
			c.After(func() {
				if m.report(m.store.SetUrgent(task.ID, !task.Urgent), "") {
					m.closePreviewMenu()
					m.refreshTask(task.ID)
				}
			})
		}
		if m.popupMenuRow(c.Key("steps"), "查看步骤", stepsIcon, m.theme.Foreground, task.StepCount == 0).Clicked() {
			c.After(func() { m.switchWindow(true, nil); m.openStepDialog(task.ID) })
		}
		if m.popupMenuRow(c.Key("pause"), "搁置", pauseTaskIcon, m.theme.Foreground, false).Clicked() {
			c.After(func() { m.closePreviewMenu(); m.setState(task, todo.Paused, 0) })
		}
		ui.Row(c).FillWidth().Height(1).MarginX(4).Background(m.theme.Card.Mix(m.theme.Border, .80))
		if m.popupMenuRow(c.Key("delete"), "删除", trashIcon, m.theme.Danger, false).Clicked() {
			menu.confirmDelete = true
			m.repaint()
		}
	})
}

func (m *model) popupMenuRow(c ui.C, label string, icon gfx.Icon, color gfx.Color, disabled bool) ui.Box {
	row := ui.Row(c).FillWidth().Height(31).PadX(9).Gap(9).Radius(7).Items(ui.Center).
		HitWith(ui.ID(c.Key("hit-"+label)), label, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
	if disabled {
		color = m.theme.MutedForeground
	} else {
		row.Hover(ui.Look{}.Background(m.theme.Hover))
	}
	return row.Children(func() {
		ui.Icon(c, icon).Size(15, 15).Color(color)
		ui.Text(c, label).FontSize(12).Color(color)
	})
}

func (m *model) previewDeleteView(c ui.C, menu *previewMenu, task todo.Task) {
	ui.Column(c).FillWidth().Pad(6).Gap(9).Children(func() {
		ui.Text(c, "删除此任务？").FontSize(15).Bold()
		ui.Text(c, task.Title).FillWidth().Ellipsis().EllipsisTooltip(true)
		ui.Wrap(c, "任务、步骤和附件将永久删除。").FontSize(12).Muted().FillWidth()
	})
	ui.Row(c).Grow(1)
	ui.Row(c).FillWidth().Gap(5).Pad(4).Children(func() {
		if ui.Button(c.Key("cancel"), "取消").Ghost().Small().Grow(1).Clicked() {
			menu.confirmDelete = false
			m.repaint()
		}
		if ui.Button(c.Key("confirm"), "确认删除").Destructive().Small().Grow(1).Clicked() {
			c.After(func() {
				if m.deleteTask(task.ID) {
					m.closePreviewMenu()
				}
			})
		}
	})
}
