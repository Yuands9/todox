//go:build windows || darwin

package main

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

const settingsListRowHeight = 48
const settingsListDialogWidth = 382

func (m *model) settingsListRows(c ui.C, list *ui.ListState, count int, label string, draw func(ui.ListRow)) {
	ui.List(c, list, count, func(item ui.ListRow) {
		item.Element.Height(settingsListRowHeight).MinHeight(settingsListRowHeight).PadX(2).Gap(8).Items(ui.Center).Children(func() {
			if item.Index+1 < count {
				ui.Row(item.C.Part("divider")).Absolute().Left(0).Right(0).Bottom(0).Height(1).Background(m.theme.Border)
			}
			draw(item)
		})
	}).Label(label).FillWidth().Height(float32(count * settingsListRowHeight)).MinHeight(0).Shrink(1).Scrollbars()
}

func settingsListAction(c ui.C, label, tooltip string, icon gfx.Icon) ui.Box {
	return ui.Button(c, label).Icon(icon).IconOnly().Outline().Size(34, 32).Tooltip(tooltip)
}

func (m *model) settingsListGrip(c ui.C, id gfx.ID, name string, disabled bool) {
	grip := ui.Row(c).Size(34, 32).Shrink(0).Center().Radius(8).
		HitWith(id, "排序 "+name, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
	color := m.theme.MutedForeground
	if !disabled {
		active := ui.Look{}.Background(m.theme.Hover)
		grip.Tooltip("拖动排序，或按 ↑ ↓ 移动").Hover(active).Focused(active).Focus(ui.Look{}.Ring(1, m.theme.Ring))
	} else {
		color = color.Mix(m.theme.Card, .5)
	}
	grip.Children(func() { ui.Icon(c, settingsGripIcon).Size(16, 16).Color(color) })
}

func (m *model) settingsListArrowKey(page *ui.Page, canvas *gfx.Canvas, event gfx.KeyEvent) (gfx.EventResult, bool) {
	form := m.settingsDraft
	if form == nil || m.restoring || event.Release || event.Modifiers != 0 || (event.Key != gfx.KeyUp && event.Key != gfx.KeyDown) {
		return gfx.EventResult{}, false
	}
	var list *ui.ListState
	switch form.section {
	case settingsStages:
		list = &form.stageList
	case settingsCategories:
		list = &form.categoryList
	default:
		return gfx.EventResult{}, false
	}
	if list.Handle.IsZero() || form.stageEditor.open || form.categoryDialog {
		return gfx.EventResult{}, false
	}
	if _, focused := event.Target.In(list.Handle); focused {
		return gfx.EventResult{}, false
	}
	hovered := canvas.Hovered()
	if _, overGrip := hovered.In(list.Handle); !overGrip {
		return gfx.EventResult{}, false
	}
	for _, hit := range canvas.Hits() {
		if hit.ID == event.Target && hit.Role == gfx.RoleTextField {
			return gfx.EventResult{}, false
		}
	}
	event.Target = hovered
	return page.ListKey(event)
}
