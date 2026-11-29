package main

import (
	"fmt"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

func TestPreviewGlidesAfterRemovalAndKeepsScrollAnchor(t *testing.T) {
	m := &model{theme: seriesTheme(false)}
	m.settings.BallAnimations = true
	for index := range 12 {
		m.tasks = append(m.tasks, todo.Task{
			ID: 1<<35 + int64(index), Title: fmt.Sprintf("滚动任务 %d", index+1), CreatedAt: int64(12 - index),
		})
	}
	session := openPreviewAnimationTest(t, m)
	if err := session.Scroll(gfx.ScrollEvent{X: 90, Y: 100, DeltaY: 3*previewRowHeight + 7, Precise: true}); err != nil {
		t.Fatal(err)
	}
	taskTop := func(index int) float32 {
		t.Helper()
		title := m.tasks[index].Title
		for _, hit := range session.Snapshot().Hits {
			if hit.Label == title {
				return hit.Bounds.Y
			}
		}
		t.Fatalf("missing hit for %q", title)
		return 0
	}
	anchor := taskTop(3)
	if anchor < previewPadding || anchor >= previewPadding+previewRowHeight || m.previewList.AtEnd() {
		t.Fatalf("fixture did not scroll to the middle: top row at %f", anchor)
	}
	m.tasks[0].State = todo.Done
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if at := taskTop(3); at != anchor {
		t.Fatalf("completing a task above the viewport moved the scrolled anchor from %f to %f", anchor, at)
	}
	advancePreviewTime(t, session, previewRowGlide.Duration)
	start := taskTop(6)
	m.tasks[5].State = todo.Paused
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	if at := taskTop(6); at != start {
		t.Fatalf("row jumped on the first frame: %f to %f", start, at)
	}
	advancePreviewTime(t, session, previewRowGlide.Duration/2)
	end := start - previewRowHeight
	if at := taskTop(6); at <= end || at >= start {
		t.Fatalf("expected a moving row between %f and %f, got %f", end, start, at)
	}
	advancePreviewTime(t, session, previewRowGlide.Duration)
	if at := taskTop(6); at != end || taskTop(3) != anchor {
		t.Fatalf("row did not settle while keeping the visible anchor: %f", at)
	}
	for _, hit := range session.Snapshot().Hits {
		if hit.Label == m.tasks[5].Title {
			t.Fatal("removed row remains interactive")
		}
	}
}

func TestPreviewCrossfadesTheLastTaskIntoEmptyState(t *testing.T) {
	const title = "最后一条测试任务"
	const empty = "暂无待处理任务"
	m := &model{theme: seriesTheme(false), tasks: []todo.Task{{ID: 1, Title: title}}}
	m.settings.BallAnimations = true
	session := openPreviewAnimationTest(t, m)
	m.tasks[0].State = todo.Done
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	advancePreviewTime(t, session, previewContentFade.Duration/2)
	alpha := func(text string) float32 {
		for _, label := range session.Snapshot().Labels {
			if label.Value == text {
				return label.Color.Alpha
			}
		}
		return 0
	}
	if old, next := alpha(title), alpha(empty); old <= 0 || old >= 1 || next <= 0 || next >= 1 {
		t.Fatalf("no crossfade between last task and empty message: %f and %f", old, next)
	}
	for _, hit := range session.Snapshot().Hits {
		if hit.Label == title {
			t.Fatal("fading task can still receive clicks")
		}
	}
	advancePreviewTime(t, session, previewContentFade.Duration)
	if alpha(title) != 0 || alpha(empty) != 1 {
		t.Fatal("empty view did not settle")
	}
}

func TestPreviewSwitchOffSkipsTheEmptyStateTransition(t *testing.T) {
	const title = "最后一条测试任务"
	m := &model{theme: seriesTheme(false), tasks: []todo.Task{{ID: 1, Title: title}}}
	m.settings.BallAnimations = true
	session := openPreviewAnimationTest(t, m)
	m.settings.BallAnimations = false
	m.tasks[0].State = todo.Done
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	emptyVisible := false
	for _, label := range session.Snapshot().Labels {
		if label.Value == title {
			t.Fatal("removing a task still animates when ball animations are off")
		}
		if label.Value == "暂无待处理任务" && label.Color.Alpha == 1 {
			emptyVisible = true
		}
	}
	if !emptyVisible {
		t.Fatal("empty state did not appear immediately")
	}
}

func openPreviewAnimationTest(t *testing.T, m *model) *headless.Session {
	t.Helper()
	size := m.previewDimensions(desktop.Anchor{})
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: m.previewView})
	canvas := new(gfx.Canvas)
	canvas.SetReduceMotion(true)
	session, err := headless.Open(m.configurePreview(page, app.Config{Width: int(size.Width), Height: int(size.Height)}), canvas, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(session.Close)
	advancePreviewTime(t, session, previewContentFade.Duration+time.Millisecond)
	return session
}

func advancePreviewTime(t *testing.T, session *headless.Session, duration time.Duration) {
	t.Helper()
	if err := session.Advance(duration); err != nil {
		t.Fatal(err)
	}
}
