//go:build windows || darwin

package main

import (
	"fmt"
	"math"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

const (
	previewTitle       = "TodoX 待办预览"
	previewWidth       = 286
	previewSingleWidth = 236
	previewWideWidth   = 342
	previewRowHeight   = 44
	previewPadding     = 6
	previewMaxRows     = 5
	previewRadius      = 15
	previewCloseDelay  = 600 * time.Millisecond
	previewResizeTime  = 190 * time.Millisecond
	previewResizeFrame = 16 * time.Millisecond
)

type previewEdge uint8

const (
	previewBelow previewEdge = iota
	previewAbove
	previewRight
	previewLeft
	previewUnplaced
)

func (m *model) showPreview(anchor desktop.Anchor) {
	m.previewLastInside = time.Now()
	if m.ballMenu != nil || m.restoring || !m.settings.ShowBall {
		return
	}
	if m.preview != nil {
		if m.previewClosing {
			m.fadePreview(255)
		}
		return
	}
	size := m.previewDimensions(anchor)
	width, height := int(size.Width), int(size.Height)
	frame, edge := previewFrame(anchor, size, previewUnplaced)
	var origin *gfx.Point
	if anchor.DPI != 0 {
		origin = &gfx.Point{X: float32(frame.Left), Y: float32(frame.Top)}
	}
	m.previewList = new(previewTaskList)
	invalid := new(app.Invalidator)
	config := app.Config{Title: previewTitle, Width: width, Height: height, WindowMode: app.WindowNotification,
		Origin: origin, Invalidator: invalid, Icon: m.windowIcon(),
		OnResize: func(gfx.Size) { desktop.RoundCurrentThreadWindow(previewTitle, previewRadius) },
	}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: m.previewView})
	window, err := m.application.OpenWindow(m.configurePreview(page, config), new(gfx.Canvas))
	if err != nil {
		page.Close()
		m.previewList = nil
		m.fail(err)
		return
	}
	m.preview, m.previewPaint = window, invalid
	m.previewAnchor, m.previewSize, m.previewEdge = anchor, size, edge
	desktop.RoundCurrentThreadWindow(previewTitle, previewRadius)
	m.previewFade.opacity = 255
	if m.settings.BallAnimations && desktop.SetCurrentThreadWindowOpacity(previewTitle, 32) {
		m.previewFade.opacity = 32
		m.fadePreview(255)
	}
	if m.ball != nil {
		m.ball.TrackPreview(true)
	}
	m.watchPreviewPointer()
}

func (m *model) configurePreview(page *ui.Page, config app.Config) app.Config {
	config = ui.Configure(page, config)
	paint := config.Paint
	config.Paint = func(canvas *gfx.Canvas, size gfx.Size) {
		canvas.SetReduceMotion(!m.settings.BallAnimations)
		paint(canvas, size)
	}
	return config
}

func (m *model) previewDimensions(anchor desktop.Anchor) gfx.Size {
	count, width := 0, previewWidth
	for _, task := range m.tasks {
		if !taskInPreview(task) {
			continue
		}
		count++
		if task.State == todo.Active && utf8.RuneCountInString(m.taskStateLabel(task)) > 16 {
			// Leave enough room for the date and a two-line custom stage name.
			width = previewWideWidth
		}
	}
	if count <= 1 && width != previewWideWidth {
		width = previewSingleWidth
	}
	return gfx.Size{Width: float32(width), Height: float32(previewWindowHeight(count, anchor))}
}

func (m *model) resizePreview() {
	if m.preview == nil || m.previewMenu != nil {
		return
	}
	size := m.previewDimensions(m.previewAnchor)
	if size == m.previewSize {
		return
	}
	current, ok := desktop.CurrentThreadWindowBounds(previewTitle)
	if !ok {
		return
	}
	m.cancelPreviewResize()
	target, edge := previewFrame(m.previewAnchor, size, m.previewEdge)
	m.previewSize, m.previewEdge = size, edge
	if target == current {
		return
	}
	m.holdPreviewCursor(previewTitle)
	if !m.settings.BallAnimations {
		if !m.report(desktop.SetCurrentThreadWindowBounds(previewTitle, target), "") {
			m.previewSize = gfx.Size{}
		}
		return
	}
	started := time.Now()
	last := current
	var update func()
	update = func() {
		m.stopPreviewResize = nil
		progress := min(1, float64(time.Since(started))/float64(previewResizeTime))
		if !m.settings.BallAnimations {
			progress = 1
		}
		frame := interpolatePreviewFrame(current, target, progress)
		if frame != last {
			if err := desktop.SetCurrentThreadWindowBounds(previewTitle, frame); err != nil {
				m.previewSize = gfx.Size{}
				m.fail(err)
				return
			}
			last = frame
		}
		if progress < 1 {
			m.stopPreviewResize = m.application.PostAfter(previewResizeFrame, update)
		}
	}
	m.stopPreviewResize = m.application.PostAfter(previewResizeFrame, update)
}

func (m *model) cancelPreviewResize() {
	if m.stopPreviewResize != nil {
		m.stopPreviewResize()
		m.stopPreviewResize = nil
		m.previewSize = gfx.Size{}
	}
}

func previewWindowHeight(count int, anchor desktop.Anchor) int {
	rows := previewMaxRows
	if anchor.Work.Bottom > anchor.Work.Top {
		workHeight := int(anchor.Work.Bottom-anchor.Work.Top) * 96 / int(max(anchor.DPI, 96))
		rows = max(1, min(rows, (workHeight-previewMenuHeight-2*previewPadding-22)/previewRowHeight))
	}
	return max(1, min(count, rows))*previewRowHeight + 2*previewPadding
}

func previewFrame(anchor desktop.Anchor, size gfx.Size, preferred previewEdge) (desktop.Rect, previewEdge) {
	dpi := anchor.DPI
	if dpi == 0 {
		dpi = 96
	}
	width := (int32(size.Width)*dpi + 48) / 96
	height := (int32(size.Height)*dpi + 48) / 96
	gap := (6*dpi + 48) / 96
	work, ball := anchor.Work, anchor.Bounds
	if work.Right > work.Left && work.Bottom > work.Top {
		width = min(width, max(1, work.Right-work.Left-2*gap))
		height = min(height, max(1, work.Bottom-work.Top-2*gap))
	}
	fits := [4]bool{
		ball.Bottom+gap+height <= work.Bottom-gap,
		ball.Top-gap-height >= work.Top+gap,
		ball.Right+gap+width <= work.Right-gap,
		ball.Left-gap-width >= work.Left+gap,
	}
	edge := preferred
	if edge == previewUnplaced || !fits[edge] {
		edge = previewLeft
		for candidate := previewBelow; candidate <= previewLeft; candidate++ {
			if fits[candidate] {
				edge = candidate
				break
			}
		}
	}
	x := ball.Right - width
	if (ball.Left+ball.Right)/2 < (work.Left+work.Right)/2 {
		x = ball.Left
	}
	y := ball.Bottom + gap
	switch edge {
	case previewAbove:
		y = ball.Top - height - gap
	case previewRight:
		x, y = ball.Right+gap, ball.Top
	case previewLeft:
		x, y = ball.Left-gap-width, ball.Top
	}
	x = max(work.Left+gap, min(x, work.Right-width-gap))
	y = max(work.Top+gap, min(y, work.Bottom-height-gap))
	return desktop.Rect{Left: x, Top: y, Right: x + width, Bottom: y + height}, edge
}

func interpolatePreviewFrame(from, to desktop.Rect, progress float64) desktop.Rect {
	eased := progress * progress * (3 - 2*progress)
	edge := func(start, end int32) int32 {
		return int32(math.Round(float64(start) + float64(end-start)*eased))
	}
	return desktop.Rect{Left: edge(from.Left, to.Left), Top: edge(from.Top, to.Top),
		Right: edge(from.Right, to.Right), Bottom: edge(from.Bottom, to.Bottom)}
}

func taskInPreview(task todo.Task) bool {
	return !task.Archived && (task.State == todo.Pending || task.State == todo.Active)
}

func (m *model) previewTasks() []todo.Task {
	now := time.Now()
	var tasks []todo.Task
	for _, task := range m.tasks {
		if taskInPreview(task) && (!task.ProjectFollowUp || task.IsToday(now)) {
			tasks = append(tasks, task)
		}
	}
	slices.SortStableFunc(tasks, func(a, b todo.Task) int {
		if a.ProjectFollowUp && !b.ProjectFollowUp {
			return -1
		}
		if b.ProjectFollowUp && !a.ProjectFollowUp {
			return 1
		}
		return m.compareTaskOrder(a, b)
	})
	return tasks
}

func (m *model) previewView(c ui.C) {
	now := time.Now()
	tasks := m.previewTasks()
	focusMinutes := max(0, (m.settings.FocusEnd-now.Unix()+59)/60)
	ui.Column(c).Fill().Pad(previewPadding).Radius(previewRadius).Border(1, m.theme.Border).
		Background(m.theme.Card).Children(func() {
		if len(tasks) == 0 {
			m.previewEmptyView(c, focusMinutes)
			return
		}
		m.previewListView(c, tasks, now, focusMinutes)
	})
}

func (m *model) previewTaskCard(c ui.C, task todo.Task, now time.Time, focusMinutes int64) {
	category := m.category(task.CategoryID)
	selected := m.previewMenu != nil && m.previewMenu.taskID == task.ID
	row := ui.Column(c).FillWidth().Grow(1).MinWidth(0).PadX(8).Justify(ui.Center).Radius(7)
	if selected {
		row.Background(m.theme.Card.Mix(m.theme.Selection, .48))
	}
	row.Children(func() {
		ui.Row(c.Part("title-line")).FillWidth().Height(20).Gap(4).Items(ui.Center).Children(func() {
			if category.ID != 0 {
				categoryDot(c.Part("category"), category.Color, 8)
			}
			if task.Urgent {
				ui.Icon(c.Part("urgent"), urgentIcon).Size(11, 11).Color(m.theme.Danger)
			}
			title := ui.Text(c.Part("title"), task.Title).Grow(1).MinWidth(0).FontSize(13).Ellipsis().EllipsisTooltip(true).
				Hit(ui.ID(c.Part("open")), task.Title).Hover(ui.Look{}.Color(m.theme.Ring))
			if category.ID != 0 {
				title.Tooltip(task.Title + " · " + category.Name)
			}
			if title.Clicked() {
				c.After(func() { m.openCardTask(task.ID, previewCards, "内容") })
			}
			if focusMinutes > 0 {
				ui.Text(c.Part("focus"), fmt.Sprintf("专注 %d 分钟", focusMinutes)).FontSize(10).Shrink(0).Color(m.theme.Ring)
			}
			hasSteps := !task.ProjectFollowUp && task.StepCount > 0
			if hasSteps {
				ui.Text(c.Part("steps"), fmt.Sprintf("%d/%d", task.DoneStepCount, task.StepCount)).FontSize(10).Shrink(0).Muted()
			}
			stage, action, advances := m.nextTaskStage(task)
			advances = advances && !task.ProjectFollowUp
			advanceStep := hasSteps && task.State == todo.Active && task.DoneStepCount < task.StepCount
			icon := checkIcon
			switch {
			case advanceStep:
				action, icon = "下一步", nextIcon
			case advances && task.State == todo.Pending:
				icon = playIcon
			case advances:
				icon = nextIcon
			default:
				action = "完成任务"
				if task.ProjectFollowUp {
					action = "完成跟进"
				}
			}
			if m.previewAction(c.Part("primary"), action, icon, false).Clicked() {
				c.After(func() {
					m.closePreviewMenu()
					switch {
					case advanceStep:
						m.completePreviewStep(task.ID)
					case advances:
						m.setState(task, todo.Active, stage.ID)
					default:
						m.setState(task, todo.Done, 0)
					}
				})
			}
			if m.previewAction(c.Part("more"), "更多任务操作", moreIcon, selected).Clicked() {
				c.After(func() { m.togglePreviewMenu(task.ID) })
			}
		})
		m.previewTaskMetadata(c.Part("metadata"), task, now)
	})
}

func (m *model) completePreviewStep(id int64) {
	position, completed, err := m.store.CompleteNextStep(id)
	if !m.report(err, "") {
		return
	}
	if completed {
		m.syncDraftStep(id, position, true)
		m.reactToAction(desktop.BallStepCompleted)
	}
	m.refreshTask(id)
}

func (m *model) syncDraftStep(id int64, position int, done bool) {
	if form := m.draft; form != nil && form.task.ID == id {
		for _, steps := range [][]todo.Step{form.original.Steps, form.task.Steps} {
			if index := slices.IndexFunc(steps, func(step todo.Step) bool { return step.Position == position }); index >= 0 {
				steps[index].Done = done
			}
		}
	}
}

func (m *model) previewTaskMetadata(c ui.C, task todo.Task, now time.Time) {
	ui.Row(c).FillWidth().MinHeight(14).Gap(6).Items(ui.Center).Children(func() {
		m.taskStateBadge(c.Part("state"), task.State)
		if task.ProjectFollowUp {
			at := time.Unix(task.ReminderAt, 0).Local().Format("01-02 15:04")
			ui.Text(c.Part("follow-up"), "待跟进 "+at).FontSize(11).Shrink(0).Color(m.theme.Ring)
			ui.Text(c.Part("project"), m.project(task.ProjectID).Name).Grow(1).MinWidth(0).Ellipsis().Muted().FontSize(11)
			return
		} else if label, pastDue := previewDueLabel(task.Due, now); label != "" {
			color := m.theme.MutedForeground
			if pastDue {
				color = m.theme.Foreground.Mix(m.theme.Danger, .76)
			}
			due := c.Part("due")
			chip := ui.Row(due).Height(14).PadRight(2).Gap(3).Shrink(0).Items(ui.Center).
				Radius(4).Hit(ui.ID(due), "交付日期 "+task.Due).Hover(ui.Look{}.Background(m.theme.Hover))
			chip.Children(func() {
				ui.Icon(due, calendarIcon).Size(10, 10).Color(color)
				ui.Text(due, label).FontSize(11).LineHeight(13).Color(color)
			})
			if chip.Clicked() {
				c.After(func() { m.openDateDialog(task, previewCards, false) })
			}
		}
		if detail := m.taskStateLabel(task); detail != stateLabel(task.State) {
			ui.Wrap(c.Part("stage"), detail).Grow(1).MinWidth(0).FontSize(11).LineHeight(11.5).Muted()
		}
	})
}

func (m *model) previewAction(c ui.C, label string, icon gfx.Icon, filled bool) ui.Box {
	button := ui.Row(c).Size(24, 20).Shrink(0).Center().Radius(6).
		HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleButton}).
		Hover(ui.Look{}.Background(m.theme.Hover))
	if filled {
		button.Background(m.theme.Secondary)
	}
	return button.Children(func() {
		ui.Icon(c, icon).Size(14, 14).Color(m.theme.Foreground)
	})
}

func previewDueLabel(due string, now time.Time) (string, bool) {
	date, err := time.Parse(todo.DateLayout, due)
	if err != nil {
		return "", false
	}
	// Compare calendar dates in UTC so DST changes don't affect the number of days.
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	days := (date.Unix() - today.Unix()) / 86400
	switch {
	case days < 0:
		return fmt.Sprintf("逾期 %d 天", -days), true
	case days == 0:
		return "今天交付", false
	case days == 1:
		return "明天交付", false
	case date.Year() != today.Year():
		return date.Format(todo.DateLayout), false
	default:
		return date.Format("1 月 2 日"), false
	}
}

// A resize or a closing menu can leave the pointer outside the new bounds.
// Keep the preview open until the pointer actually moves again.
func (m *model) holdPreviewCursor(title string) {
	if point, inside := desktop.CursorInCurrentThreadWindows(title); inside {
		m.previewHeldCursor = &point
		m.previewLastInside = time.Now()
	}
}

func (m *model) watchPreviewPointer() {
	m.stopPreviewClose = m.application.PostAfter(75*time.Millisecond, func() {
		now := time.Now()
		point, inside := desktop.CursorInCurrentThreadWindows(previewTitle, previewMenuTitle)
		if m.previewHeldCursor != nil && point != *m.previewHeldCursor {
			m.previewHeldCursor = nil
		}
		if inside || m.previewHeldCursor != nil || m.ball != nil && m.ball.ContainsCursor() {
			m.previewLastInside = now
			if m.previewClosing {
				m.fadePreview(255)
			}
		} else if !m.previewClosing && now.Sub(m.previewLastInside) >= previewCloseDelay {
			if !m.settings.BallAnimations {
				m.closePreview()
				return
			}
			m.fadePreview(0)
		}
		m.watchPreviewPointer()
	})
}

func (m *model) fadePreview(target uint8) {
	m.previewClosing = target == 0
	var done func()
	if m.previewClosing {
		done = m.closePreview
	}
	m.previewFade.start(m, previewTitle, target, done)
}

func (m *model) closePreview() {
	window := m.preview
	m.preview, m.previewPaint = nil, nil
	m.cancelPreviewResize()
	m.previewFade.stop()
	m.previewClosing = false
	m.previewHeldCursor = nil
	if m.stopPreviewClose != nil {
		m.stopPreviewClose()
		m.stopPreviewClose = nil
	}
	m.closePreviewMenu()
	m.previewList = nil
	if window != nil {
		if m.ball != nil {
			m.ball.TrackPreview(false)
		}
		window.Close()
	}
}
