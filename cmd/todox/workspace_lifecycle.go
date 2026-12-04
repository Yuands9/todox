//go:build windows || darwin

package main

import (
	"runtime/debug"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"todox/internal/desktop"
)

type workspaceLayout struct {
	position          desktop.Point
	width, height     int
	maximized, pinned bool
}

func (m *model) workspaceWindow(compact bool) **app.Window {
	if compact {
		return &m.panel
	}
	return &m.workbench
}

func (m *model) workspaceLayout(compact bool) *workspaceLayout {
	if compact {
		return &m.windowLayouts[1]
	}
	return &m.windowLayouts[0]
}

func (m *model) releaseWorkspace(compact bool) {
	target := m.workspaceWindow(compact)
	window := *target
	if window == nil {
		return
	}
	layout := m.workspaceLayout(compact)
	layout.maximized, layout.pinned = window.Maximized(), window.AlwaysOnTop()
	if frame, ok := window.Frame(); ok && !window.Maximized() {
		if bounds, found := desktop.CurrentThreadWindowBounds(workspaceTitle(compact)); found {
			layout.position = desktop.Point{X: bounds.Left, Y: bounds.Top}
			layout.width, layout.height = int(frame.Width), int(frame.Height)
		}
	}
	*target = nil
	window.Close()
	if compact {
		m.cards[panelCards] = nil
		m.taskLists[panelCards] = nil
	} else {
		m.cards[workbenchCards] = nil
		m.taskLists[workbenchCards] = nil
		m.boardTasks, m.boardLists = boardTaskView{}, nil
		m.clearCalendarTaskView()
		m.projectPage.tasks = nil
		m.projectPage.history = nil
	}
}

func (m *model) hideWorkspace(compact bool) {
	window := *m.workspaceWindow(compact)
	if window == nil {
		return
	}
	m.cancelShortcutRecording(m.settingsDraft)
	// Viva's Windows loop requires a window. A hidden 1 px notification
	// keeps tray callbacks and timers running without keeping a workspace alive.
	if *m.workspaceWindow(!compact) == nil && m.background == nil {
		background, err := m.application.OpenWindow(app.Config{
			Title: todoAppName() + " 后台", Width: 1, Height: 1, WindowMode: app.WindowNotification,
		}, new(gfx.Canvas))
		if err != nil {
			window.Hide()
			m.fail(err)
			return
		}
		background.Hide()
		m.background = background
	}
	m.releaseWorkspace(compact)
	if m.draft != nil {
		m.closeAttachmentImage(m.draft)
		m.draft.attachmentImages = nil
	}
	m.reschedule()
	if m.background != nil {
		m.application.PostAfter(2*time.Second, func() {
			if m.panel == nil && m.workbench == nil {
				m.phonetic = nil
				m.filteredTasks = taskViewCache{}
				m.sidebarCounts = sidebarTaskCounts{}
				m.taskSources = nil
				debug.FreeOSMemory()
			}
		})
	}
}
