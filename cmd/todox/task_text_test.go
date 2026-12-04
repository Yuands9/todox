//go:build windows || darwin

package main

import (
	"slices"
	"testing"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
)

func TestTaskFieldsRightDragAndMenu(t *testing.T) {
	for _, variant := range []struct {
		name    string
		compact bool
		width   int
	}{{"快捷面板", true, panelWidth}, {"工作台", false, 900}} {
		t.Run(variant.name, func(t *testing.T) {
			m := &model{theme: seriesTheme(false)}
			m.newTask()
			const value = "第一个词 TodoX 最后"
			m.draft.task.Title, m.draft.task.Source, m.draft.task.Notes = value, value, value
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, variant.compact) }})
			canvas := new(gfx.Canvas)
			config := m.configureTaskWorkspace(page, canvas, app.Config{Width: variant.width, Height: 650})
			session, err := headless.Open(config, canvas, headless.Options{Scale: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			for _, id := range m.draft.textFields {
				hits := session.Snapshot().Hits
				index := slices.IndexFunc(hits, func(hit gfx.Hit) bool { return hit.ID == id && hit.Role == gfx.RoleTextField })
				if index < 0 {
					t.Fatal("task text field is missing")
				}
				hit := hits[index]
				left, right, y := hit.Bounds.X+3, hit.Bounds.X+200, hit.Bounds.Y+15
				const secondary = gfx.PointerButtonSecondary
				if err := session.Driver().Press(right, y, secondary); err != nil {
					t.Fatal(err)
				}
				if err := session.Move(left, y); err != nil {
					t.Fatal(err)
				}
				if err := session.Driver().Release(left, y, secondary); err != nil {
					t.Fatal(err)
				}
				editor := page.TextInput(app.TextInputContext{ID: id}).Editor
				if selection := editor.Selection(); selection != (text.Range{End: utf8.RuneCountInString(value)}) || editor.Caret() != 0 {
					t.Fatalf("%s right drag selected %+v at %d", hit.Label, selection, editor.Caret())
				}
				if err := session.RightClick(right, y); err != nil {
					t.Fatal(err)
				}
				if err := session.ClickLabel("复制"); err != nil || session.Driver().Clipboard() != value {
					t.Fatalf("%s menu did not copy the selected text: %v", hit.Label, err)
				}
			}
		})
	}
}
