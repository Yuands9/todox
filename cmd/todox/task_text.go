//go:build windows || darwin

package main

import (
	"slices"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

const (
	taskTitleField = iota
	taskSourceField
	taskNotesField
)

type taskTextGesture struct {
	target                  gfx.ID
	start                   gfx.Point
	anchor                  int
	pressed, dragging, menu bool
}

func (m *model) configureTaskWorkspace(page *ui.Page, canvas *gfx.Canvas, config app.Config) app.Config {
	config = ui.Configure(page, config)
	config.TextInput = m.pasteTaskTextInput(config.TextInput)
	key := config.OnKey
	config.OnKey = func(event gfx.KeyEvent) gfx.EventResult {
		if result, handled := m.settingsListArrowKey(page, canvas, event); handled {
			return result
		}
		return key(event)
	}
	pointer := config.OnPointer
	config.OnPointer = func(event gfx.PointerEvent) gfx.EventResult {
		if result := m.handleTaskTextPointer(page, canvas, event); result.Handled {
			return result
		}
		return pointer(event)
	}
	return config
}

func (m *model) handleTaskTextPointer(page *ui.Page, canvas *gfx.Canvas, event gfx.PointerEvent) gfx.EventResult {
	form := m.draft
	if form == nil || m.settingsDraft != nil || m.quick != nil || form.aiSetup || form.imageViewer != nil {
		return gfx.EventResult{}
	}
	gesture := &form.textGesture
	point := gfx.Point{X: event.X, Y: event.Y}
	switch event.Kind {
	case gfx.PointerDown:
		gesture.pressed = false
		if event.Button != gfx.PointerButtonSecondary || event.Device == gfx.PointerTouch ||
			event.Target.IsZero() || !slices.Contains(form.textFields[:], event.Target) {
			return gfx.EventResult{}
		}
		*gesture = taskTextGesture{target: event.Target, start: point, pressed: true}
		selectTaskText(page, canvas, gesture, point)
	case gfx.PointerMove, gfx.PointerUp:
		if !gesture.pressed {
			return gfx.EventResult{}
		}
		dx, dy := point.X-gesture.start.X, point.Y-gesture.start.Y
		gesture.dragging = gesture.dragging || dx*dx+dy*dy >= 16
		if gesture.dragging {
			selectTaskText(page, canvas, gesture, point)
		}
		if event.Kind == gfx.PointerUp {
			gesture.pressed = false
			gesture.menu = !gesture.dragging
		}
	case gfx.PointerExit:
		gesture.pressed = false
		return gfx.EventResult{}
	default:
		return gfx.EventResult{}
	}
	return gfx.EventResult{Handled: true, Repaint: true}
}

func selectTaskText(page *ui.Page, canvas *gfx.Canvas, gesture *taskTextGesture, point gfx.Point) {
	for _, hit := range canvas.Hits() {
		if hit.ID != gesture.target || hit.Role != gfx.RoleTextField {
			continue
		}
		geometry, ok := canvas.HitText(&hit)
		if !ok || geometry.Placement == nil {
			return
		}
		input := page.TextInput(app.TextInputContext{ID: hit.ID, Multiline: true})
		if input == nil || input.Editor == nil {
			return
		}
		offset, _ := geometry.Placement.OffsetAt(point)
		value := input.Editor.String()
		index := utf8.RuneCountInString(value[:max(0, min(offset, len(value)))])
		if !gesture.dragging {
			gesture.anchor = index
		} else {
			input.Editor.SetSelection(text.Range{Start: gesture.anchor, End: index})
		}
		return
	}
}

func (m *model) taskTextArea(c ui.C, form *taskForm, field int, label, placeholder string, height float32) {
	value := &form.task.Title
	switch field {
	case taskSourceField:
		value = &form.task.Source
	case taskNotesField:
		value = &form.task.Notes
	}
	id := ui.ID(c)
	form.textFields[field] = id
	area := ui.TextArea(c, value, label, placeholder, ui.WithID(id), ui.WithoutEditMenu()).FillWidth().MinHeight(height).Height(height)
	gesture := &form.textGesture
	if !gesture.menu || gesture.target != id {
		return
	}
	ui.ContextMenuAt(c, area, &gesture.menu, gesture.start, func(menu *ui.MenuItems) {
		input := c.GetPage().TextInput(app.TextInputContext{ID: id, Multiline: true})
		if input == nil || input.Editor == nil {
			return
		}
		editor := input.Editor
		selection := editor.Selection()
		selected := selection.Start != selection.End
		copySelection := func() bool {
			from, to := editor.ByteOffset(selection.Start), editor.ByteOffset(selection.End)
			return m.report(app.SetClipboardText(editor.String()[from:to]), "")
		}
		if menu.Item("剪切").Disabled(!selected).Clicked() && copySelection() {
			editor.Paste("")
		}
		if menu.Item("复制").Disabled(!selected).Clicked() {
			copySelection()
		}
		if menu.Item("粘贴").Clicked() && !m.pasteTaskAttachments(form) {
			if value, err := app.ClipboardText(); err == nil {
				if field != taskNotesField {
					value = text.SingleLine(value)
				}
				if value != "" {
					editor.Paste(value)
				}
			}
		}
		menu.Separator()
		if menu.Item("全选").Disabled(editor.RuneCount() == 0).Clicked() {
			editor.SetSelection(text.Range{Start: 0, End: editor.RuneCount()})
		}
	})
}
