//go:build windows || darwin

package main

import (
	"fmt"
	"math"
	"slices"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

var previewRowGlide = gfx.Motion{Duration: previewResizeTime, Easing: gfx.EaseInOut}
var previewContentFade = gfx.Motion{Duration: 160 * time.Millisecond, Easing: gfx.EaseInOut}

type previewTaskList struct {
	ui.ListState
	tasks      []todo.Task
	keys       map[int64]int
	scrollID   gfx.ID
	glideShift float32
}

func (list *previewTaskList) prepare(c ui.C, tasks []todo.Task, height float32) *ui.ScrollState {
	if list.Key == nil {
		list.keys = make(map[int64]int)
		list.Key = list.rowKey
	}
	previous := list.tasks
	list.tasks = tasks
	if list.scrollID.IsZero() {
		list.Glide = previewRowGlide
		return nil
	}
	list.Glide = gfx.Motion{}
	view := ui.View{Frame: c.GetF()}
	scroll := view.ScrollState(list.scrollID)
	if !slices.EqualFunc(previous, tasks, func(a, b todo.Task) bool { return a.ID == b.ID }) {
		offset := previewTaskScrollOffset(previous, tasks, scroll.Offset, height)
		// A scroll adjustment caused by a removal belongs to the row motion.
		// Ordinary wheel scrolling continues to move the rows directly.
		list.glideShift += roundPreviewOffset(scroll.Offset) - roundPreviewOffset(offset)
		if offset != scroll.Offset {
			scroll.ScrollTo(offset)
		}
	}
	return scroll
}

func (list *previewTaskList) rowKey(index int) int {
	taskID := list.tasks[index].ID
	key, ok := list.keys[taskID]
	if !ok {
		// Viva's row key has a 31-bit range, while stored task IDs are int64.
		key = len(list.keys)
		list.keys[taskID] = key
	}
	return key
}

func roundPreviewOffset(offset float32) float32 {
	return float32(math.Round(float64(offset)))
}

func previewTaskScrollOffset(previous, tasks []todo.Task, offset, height float32) float32 {
	if offset <= 0 || len(previous) == 0 {
		return 0
	}
	first := min(int(offset/previewRowHeight), len(previous)-1)
	for _, visible := range previous[first:] {
		if next := slices.IndexFunc(tasks, func(task todo.Task) bool { return task.ID == visible.ID }); next >= 0 {
			offset += float32((next - first) * previewRowHeight)
			break
		}
	}
	return max(0, min(offset, float32(len(tasks)*previewRowHeight)-height))
}

func (m *model) previewEmptyView(c ui.C, focusMinutes int64) {
	m.previewList = nil
	id := ui.ID(c.Part("empty-motion"))
	ui.Row(c.Part("empty")).Fill().PadX(8).Gap(8).Items(ui.Center).
		HitWith(id, "待办预览空状态", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).
		Presence(gfx.Presence{Motion: previewContentFade, Fade: true, SlideIn: gfx.Point{Y: 4}}).
		Children(func() {
			label, color := "暂无待处理任务", m.theme.MutedForeground
			if focusMinutes > 0 {
				label, color = fmt.Sprintf("专注剩余 %d 分钟", focusMinutes), m.theme.Ring
			}
			ui.Text(c, label).Grow(1).FontSize(12).Color(color)
			if ui.Button(c.Part("panel"), "打开快捷面板").Ghost().Small().Height(26).Clicked() {
				c.After(func() { m.switchWindow(true, nil) })
			}
		})
}

func (m *model) previewListView(c ui.C, tasks []todo.Task, now time.Time, focusMinutes int64) {
	if m.previewList == nil {
		m.previewList = new(previewTaskList)
	}
	listHeight := max(previewRowHeight, c.Bounds().Height-2*previewPadding)
	overflow := float32(len(tasks)*previewRowHeight) > listHeight
	divider := m.theme.Card.Mix(m.theme.Border, .80)
	id := ui.ID(c.Part("tasks-motion"))
	ui.Column(c.Part("task-list")).Fill().
		HitWith(id, "", gfx.HitOptions{Role: gfx.RoleGroup, SkipFocus: true}).
		Presence(gfx.Presence{Motion: previewContentFade, Fade: true, SlideOut: gfx.Point{Y: -3}}).
		Children(func() {
			listState := m.previewList
			scroll := listState.prepare(c, tasks, listHeight)
			list := ui.List(c.Part("tasks"), &listState.ListState, len(tasks), func(row ui.ListRow) {
				element := row.Element.Height(previewRowHeight)
				if scroll != nil {
					element.Glide(previewRowGlide, gfx.Point{Y: roundPreviewOffset(scroll.Offset) + listState.glideShift})
				}
				if overflow {
					element.PadRight(5)
				}
				element.Children(func() {
					ui.Column(row.C.Part("details")).Fill().Children(func() {
						var focus int64
						if row.Index == 0 {
							focus = focusMinutes
						}
						m.previewTaskCard(row.C.Part("task"), tasks[row.Index], now, focus)
						if row.Index+1 < len(tasks) {
							ui.Row(row.C.Part("divider")).FillWidth().Height(1).MarginX(8).Background(divider)
						}
					})
				})
			}).Label(fmt.Sprintf("待办预览 · %d 项", len(tasks))).FillWidth().Height(listHeight)
			listState.scrollID = list.ScrollState().ID
			if overflow {
				list.AlwaysScrollbars()
			}
		})
}
