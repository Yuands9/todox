package main

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"golang.org/x/sys/windows"
	"todox/internal/desktop"
	"todox/internal/todo"
)

func TestDesktopBallPreview(t *testing.T) {
	if os.Getenv("TODOX_PREVIEW_DESKTOP_TEST") != "1" {
		t.Skip("requires real pointer input on an unlocked Windows desktop")
	}
	if os.Getenv("VIVA_SOFTWARE_RENDERING") == "" {
		t.Setenv("VIVA_SOFTWARE_RENDERING", "1")
	}
	t.Logf("Windows reduced motion: %t", app.ReduceMotion())
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	steps := []todo.Step{{Title: "检查结果"}}
	id, err := store.Save(todo.Task{Title: "预览快捷操作验收", Due: now.AddDate(0, 0, -10).Format(todo.DateLayout),
		Steps: []todo.Step{{Title: "整理材料"}, {Title: "检查结果"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	secondID, err := store.Save(todo.Task{Title: "预览直接完成验收", Due: now.AddDate(0, 0, 1).Format(todo.DateLayout)}, now)
	if err != nil {
		t.Fatal(err)
	}
	deleteID, err := store.Save(todo.Task{Title: "预览测试删除", Due: now.AddDate(0, 0, 2).Format(todo.DateLayout)}, now)
	if err != nil {
		t.Fatal(err)
	}
	pauseID, err := store.Save(todo.Task{Title: "预览测试搁置", Due: now.AddDate(0, 0, 3).Format(todo.DateLayout)}, now)
	if err != nil {
		t.Fatal(err)
	}
	stepsID, err := store.Save(todo.Task{Title: "预览测试步骤", Due: now.AddDate(0, 0, 4).Format(todo.DateLayout), Steps: steps}, now)
	if err != nil {
		t.Fatal(err)
	}
	const totalTasks = 8
	for i := 5; i < totalTasks; i++ {
		if _, err := store.Save(todo.Task{Title: fmt.Sprintf("滚动任务 %d", i+1), Due: now.AddDate(0, 0, i).Format(todo.DateLayout)}, now); err != nil {
			t.Fatal(err)
		}
	}
	settings := todo.DefaultSettings()
	settings.SortByDue = true
	stages, err := store.Stages()
	if err != nil || len(stages) == 0 {
		t.Fatalf("read initial stages: %v %v", stages, err)
	}
	if err := store.SaveConfiguration(settings, append(stages, todo.Stage{Name: "待验收"})); err != nil {
		t.Fatal(err)
	}
	m := &model{store: store, settings: settings, theme: seriesTheme(false)}
	result := make(chan error, 1)
	err = app.RunApplication(func(application *app.Application) error {
		m.application = application
		m.reload()
		if err := m.open(true, nil); err != nil {
			return err
		}
		ball, err := desktop.NewBall("TodoX 桌面浮球", true, false, m.ballAppearance(), desktop.Placement{X: 380, Y: 220, Saved: true}, desktop.DockOptions{Opacity: 100},
			func(action desktop.Action, anchor desktop.Anchor) {
				application.Post(func() { m.ballAction(action, anchor) })
			}, func(desktop.Placement) {})
		if err != nil {
			return err
		}
		m.ball = ball
		// Use the actual preview layout to locate the button without depending on DPI or fonts.
		captureButtons := func(view func(ui.C), width, height float32, buttons map[string]gfx.Rect) {
			canvas := new(gfx.Canvas)
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: view})
			canvas.BeginFrame()
			page.Draw(canvas, gfx.Rect{Width: width, Height: height}, view)
			canvas.EndFrame()
			for _, hit := range canvas.Hits() {
				if _, exists := buttons[hit.Label]; !exists {
					buttons[hit.Label] = hit.Bounds
				}
			}
		}
		buttons := make(map[string]gfx.Rect)
		captureButtons(m.previewView, previewWidth, float32(previewWindowHeight(len(m.tasks), desktop.Anchor{})), buttons)
		menu := &previewMenu{taskID: id}
		menuView := func(c ui.C) { m.previewMenuView(c, menu) }
		captureButtons(menuView, previewMenuWidth, previewMenuHeight, buttons)
		menu.confirmDelete = true
		captureButtons(menuView, previewMenuWidth, previewMenuHeight, buttons)
		captureButtons(func(c ui.C) { m.ballMenuView(c, desktop.Anchor{}) }, ballMenuWidth, ballMenuHeight, buttons)
		for _, label := range []string{"开始任务", "更多任务操作", "加急", "完成", "搁置", "删除", "取消", "确认删除", "查看步骤", "开始专注", "新建项目…"} {
			if buttons[label].Width == 0 {
				return fmt.Errorf("悬浮界面没有按钮 %s", label)
			}
		}
		firstStage, nextStage := m.stages[0].ID, m.stages[1].ID
		atEnd := func() bool {
			result := make(chan bool, 1)
			application.Post(func() {
				result <- m.previewList != nil && m.previewList.AtEnd()
			})
			select {
			case end := <-result:
				return end
			case <-time.After(time.Second):
				return false
			}
		}
		go func() {
			configure := func(light, animate bool) {
				applied := make(chan struct{})
				application.Post(func() {
					if m.light != light {
						m.toggleTheme()
					}
					form := &settingsForm{value: m.settings}
					form.value.BallAnimations = animate
					m.saveBallSettings(form)
					close(applied)
				})
				<-applied
			}
			result <- exerciseDesktopPreview(store, []int64{id, secondID, deleteID, pauseID, stepsID}, firstStage, nextStage, buttons, atEnd, configure)
			application.Post(application.Quit)
		}()
		return nil
	})
	if m.ball != nil {
		m.ball.Close()
	}
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
		if m.tab != "项目" || m.projectPage.edit == nil || m.projectPage.edit.project.ID != 0 {
			t.Fatal("浮球的新建项目未打开新项目表单")
		}
	default:
		t.Fatal("应用在预览测试完成前退出")
	}
}

func exerciseDesktopPreview(store *todo.Store, tasks []int64, firstStage, nextStage int64, buttons map[string]gfx.Rect,
	atEnd func() bool, configure func(bool, bool)) error {
	panelTitle := workspaceTitle(true)
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	user := windows.NewLazySystemDLL("user32.dll")
	dpiContext := user.NewProc("SetThreadDpiAwarenessContext")
	if prev, _, _ := dpiContext.Call(^uintptr(3)); prev != 0 {
		defer dpiContext.Call(prev)
	}
	getCursor, setCursor := user.NewProc("GetCursorPos"), user.NewProc("SetCursorPos")
	var original, aimed desktop.Point
	getCursor.Call(uintptr(unsafe.Pointer(&original)))
	move := func(x, y int32) bool {
		aimed = desktop.Point{X: x, Y: y}
		ok, _, _ := setCursor.Call(uintptr(x), uintptr(y))
		return ok != 0
	}
	defer func() {
		var actual desktop.Point
		getCursor.Call(uintptr(unsafe.Pointer(&actual)))
		if actual == aimed {
			setCursor.Call(uintptr(original.X), uintptr(original.Y))
		}
	}()

	lookup := user.NewProc("FindWindowExW")
	visible := user.NewProc("IsWindowVisible")
	find := func(title string) uintptr {
		var after uintptr
		for {
			hwnd, _, _ := lookup.Call(0, after, 0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(title))))
			if hwnd == 0 {
				return 0
			}
			var pid uint32
			windows.GetWindowThreadProcessId(windows.HWND(hwnd), &pid)
			if shown, _, _ := visible.Call(hwnd); pid == uint32(os.Getpid()) && shown != 0 {
				return hwnd
			}
			after = hwnd
		}
	}
	getRect := user.NewProc("GetWindowRect")
	rect := func(hwnd uintptr) desktop.Rect {
		var bounds desktop.Rect
		getRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds)))
		return bounds
	}
	getAlpha := user.NewProc("GetLayeredWindowAttributes")
	opacity := func(window uintptr) uint8 {
		alpha, flags := uint8(255), uint32(0)
		ok, _, _ := getAlpha.Call(window, 0, uintptr(unsafe.Pointer(&alpha)), uintptr(unsafe.Pointer(&flags)))
		if ok == 0 || flags&2 == 0 {
			return 255
		}
		return alpha
	}
	getPixel := windows.NewLazySystemDLL("gdi32.dll").NewProc("GetPixel")
	backgroundPixel := func(window uintptr) uintptr {
		bounds := rect(window)
		dc, _, _ := user.NewProc("GetDC").Call(0)
		defer user.NewProc("ReleaseDC").Call(0, dc)
		pixel, _, _ := getPixel.Call(dc, uintptr((bounds.Left+bounds.Right)/2), uintptr(bounds.Top+5))
		return pixel
	}
	ballWindow := find("TodoX 桌面浮球")
	ball := rect(ballWindow)
	if ball.Left >= ball.Right {
		return fmt.Errorf("没有找到本次测试实例的浮球")
	}
	foreground := user.NewProc("GetForegroundWindow")
	before, _, _ := foreground.Call()
	ballCenter := desktop.Point{X: (ball.Left + ball.Right) / 2, Y: (ball.Top + ball.Bottom) / 2}
	move(ball.Left-40, ball.Top-40)
	time.Sleep(70 * time.Millisecond)
	if !move(ballCenter.X, ballCenter.Y) {
		return fmt.Errorf("系统鼠标不可用")
	}
	windowAt := user.NewProc("WindowFromPoint")
	if hit, _, _ := windowAt.Call(uintptr(uint64(uint32(aimed.X)) | uint64(uint32(aimed.Y))<<32)); hit != ballWindow {
		return fmt.Errorf("本次测试的浮球中心被遮挡")
	}
	var popup uintptr
	if !waitPreviewTest(func() bool { popup = find(previewTitle); return popup != 0 }) {
		var actual desktop.Point
		getCursor.Call(uintptr(unsafe.Pointer(&actual)))
		return fmt.Errorf("鼠标悬停未打开预览，目标 %+v，光标 %+v", aimed, actual)
	}
	if !waitPreviewTest(func() bool { return opacity(popup) < 255 }) ||
		!waitPreviewTest(func() bool { return opacity(popup) == 255 }) {
		return fmt.Errorf("开启浮球动画后，预览未从淡入过渡到完全显示")
	}
	// COLORREF stores the red channel first.
	if !waitPreviewTest(func() bool { return backgroundPixel(popup)&0xffffff == 0x201e1d }) {
		return fmt.Errorf("淡入完成后的预览卡片颜色不正确，背景像素 %#x", backgroundPixel(popup))
	}
	frame := rect(popup)
	if !waitPreviewTest(func() bool {
		corner, _, _ := windowAt.Call(uintptr(uint64(uint32(frame.Left+1)) | uint64(uint32(frame.Top+1))<<32))
		return corner != popup
	}) {
		return fmt.Errorf("预览圆角仍遮挡桌面")
	}
	gap := ballCenter
	switch {
	case frame.Top >= ball.Bottom:
		gap.Y = (ball.Bottom + frame.Top) / 2
	case frame.Bottom <= ball.Top:
		gap.Y = (frame.Bottom + ball.Top) / 2
	case frame.Right <= ball.Left:
		gap.X = (frame.Right + ball.Left) / 2
	default:
		gap.X = (ball.Right + frame.Left) / 2
	}
	move(gap.X, gap.Y)
	time.Sleep(420 * time.Millisecond)
	if find(previewTitle) != popup {
		return fmt.Errorf("鼠标缓慢经过浮球与预览的间隙时，预览提前关闭")
	}
	move(frame.Left+25, frame.Top+39)
	time.Sleep(320 * time.Millisecond)
	left, err := ballEyeCenter(ball)
	if err != nil {
		return err
	}
	move(frame.Right-25, frame.Top+39)
	time.Sleep(320 * time.Millisecond)
	right, err := ballEyeCenter(ball)
	if err != nil {
		return err
	}
	if right.X-left.X < float32(ball.Right-ball.Left)*.06 {
		return fmt.Errorf("指针在预览内横移时，屏幕上的浮球视线未跟随，眼部中心 %.2f → %.2f", left.X, right.X)
	}
	dpi, _, _ := user.NewProc("GetDpiForWindow").Call(popup)
	scale := float32(max(dpi, 96)) / 96
	buttonPoint := func(target gfx.Rect) (int32, int32) {
		return int32((target.X + target.Width/2) * scale), int32((target.Y + target.Height/2) * scale)
	}
	x, y := buttonPoint(buttons["开始任务"])
	move(frame.Left+x, frame.Top+y)
	time.Sleep(750 * time.Millisecond)
	if find(previewTitle) != popup {
		var actual desktop.Point
		getCursor.Call(uintptr(unsafe.Pointer(&actual)))
		return fmt.Errorf("鼠标移入预览后窗口仍然关闭，目标 %+v，光标 %+v，窗口 %+v", aimed, actual, frame)
	}
	move(ballCenter.X, ballCenter.Y)
	time.Sleep(previewCloseDelay + 100*time.Millisecond)
	if find(previewTitle) != popup {
		return fmt.Errorf("鼠标从预览返回浮球时，预览被关闭")
	}
	type mouseInput struct {
		kind uint32
		data struct {
			x, y              int32
			button, flags, ms uint32
			extra             uintptr
		}
	}
	send := user.NewProc("SendInput")
	var input [2]mouseInput
	input[0].data.flags, input[1].data.flags = 0x0002, 0x0004
	move((frame.Left+frame.Right)/2, (frame.Top+frame.Bottom)/2)
	wheel := func(delta int32) bool {
		var event mouseInput
		event.data.flags, event.data.button = 0x0800, uint32(delta)
		count, _, _ := send.Call(1, uintptr(unsafe.Pointer(&event)), unsafe.Sizeof(event))
		return count == 1
	}
	if atEnd() {
		return fmt.Errorf("预览没有保留可向下滚动的任务")
	}
	if !wheel(-960) || !waitPreviewTest(atEnd) {
		return fmt.Errorf("用鼠标滚轮未能看到最下方的待办")
	}
	if !wheel(960) || !waitPreviewTest(func() bool {
		return find(previewTitle) == popup && !atEnd()
	}) {
		return fmt.Errorf("用鼠标滚轮未能返回预览列表顶部")
	}
	click := func(window uintptr, target gfx.Rect) bool {
		if window == popup {
			// These coordinates come from the settled layout.
			time.Sleep(previewRowGlide.Duration)
		}
		bounds := rect(window)
		if window == popup {
			target.X += float32(bounds.Right-bounds.Left)/scale - previewWidth
		}
		x, y := buttonPoint(target)
		move(bounds.Left+x, bounds.Top+y)
		time.Sleep(120 * time.Millisecond)
		if hit, _, _ := windowAt.Call(uintptr(uint64(uint32(aimed.X)) | uint64(uint32(aimed.Y))<<32)); hit != window {
			return false
		}
		count, _, _ := send.Call(2, uintptr(unsafe.Pointer(&input[0])), unsafe.Sizeof(input[0]))
		return count == 2
	}
	var menu uintptr
	openMenu := func() bool {
		return click(popup, buttons["更多任务操作"]) && waitPreviewTest(func() bool {
			menu = find(previewMenuTitle)
			return menu != 0 && rect(menu).Top >= rect(popup).Bottom && find(previewTitle) == popup
		})
	}
	if !openMenu() {
		return fmt.Errorf("竖排菜单未在任务卡下打开")
	}
	menuFrame := rect(menu)
	menuX := (menuFrame.Left + menuFrame.Right) / 2
	move(menuX, menuFrame.Top+16)
	time.Sleep(380 * time.Millisecond)
	upper, err := ballEyeCenter(ball)
	if err != nil {
		return err
	}
	move(menuX, menuFrame.Bottom-14)
	time.Sleep(380 * time.Millisecond)
	lower, err := ballEyeCenter(ball)
	if err != nil {
		return err
	}
	if lower.Y-upper.Y < float32(ball.Bottom-ball.Top)*.026 {
		return fmt.Errorf("指针在菜单内纵移时，浮球视线停止跟随，眼部中心 %.2f → %.2f", upper.Y, lower.Y)
	}
	if find(previewTitle) != popup || find(previewMenuTitle) != menu || !click(menu, buttons["加急"]) || !waitPreviewTest(func() bool {
		task, err := store.Task(tasks[0])
		return err == nil && task.Urgent && find(previewMenuTitle) == 0
	}) {
		return fmt.Errorf("竖排菜单未保留任务卡，或无法标记加急")
	}
	for _, expected := range []struct {
		label string
		state todo.State
		stage int64
		steps int
	}{
		{"开始", todo.Active, firstStage, 0},
		{"第一步", todo.Active, firstStage, 1},
		{"第二步", todo.Active, firstStage, 2},
		{"推进阶段", todo.Active, nextStage, 2},
		{"完成", todo.Done, nextStage, 2},
	} {
		if !click(popup, buttons["开始任务"]) {
			return fmt.Errorf("预览%s按钮的屏幕位置不可点击", expected.label)
		}
		if !waitPreviewTest(func() bool {
			task, err := store.Task(tasks[0])
			return err == nil && task.State == expected.state && task.StageID == expected.stage && task.DoneStepCount == expected.steps &&
				(expected.state != todo.Done || task.CompletedAt > 0)
		}) {
			return fmt.Errorf("点击预览中的%s按钮后，任务状态没有更新", expected.label)
		}
	}
	if !openMenu() || !click(menu, buttons["完成"]) || !waitPreviewTest(func() bool {
		task, err := store.Task(tasks[1])
		return err == nil && task.State == todo.Done && task.StageID == 0 && task.CompletedAt > 0
	}) {
		return fmt.Errorf("通过更多任务操作无法直接完成下一项待办")
	}
	if !openMenu() || !click(menu, buttons["删除"]) {
		return fmt.Errorf("无法打开预览删除确认")
	}
	if _, err := store.Task(tasks[2]); err != nil || !click(menu, buttons["取消"]) {
		return fmt.Errorf("删除确认前数据变化或取消按钮无效")
	}
	if _, err := store.Task(tasks[2]); err != nil || !click(menu, buttons["删除"]) || !click(menu, buttons["确认删除"]) ||
		!waitPreviewTest(func() bool {
			_, err := store.Task(tasks[2])
			return errors.Is(err, sql.ErrNoRows)
		}) {
		return fmt.Errorf("取消删除未保留任务，或确认删除未生效")
	}
	if !openMenu() {
		return fmt.Errorf("无法打开搁置菜单")
	}
	beforePause := rect(popup)
	if !click(menu, buttons["搁置"]) || !waitPreviewTest(func() bool {
		task, err := store.Task(tasks[3])
		return err == nil && task.State == todo.Paused
	}) {
		return fmt.Errorf("浮球菜单无法搁置任务")
	}
	pauseHeight := int32(float32(4*previewRowHeight+2*previewPadding)*scale + .5)
	pauseIntermediate, pauseMoved := false, false
	if !waitPreviewTest(func() bool {
		bounds := rect(popup)
		height := bounds.Bottom - bounds.Top
		pauseIntermediate = pauseIntermediate || height > pauseHeight && height < beforePause.Bottom-beforePause.Top
		pauseMoved = pauseMoved || bounds.Left != beforePause.Left || bounds.Top != beforePause.Top
		return find(previewTitle) == popup && height == pauseHeight
	}) {
		return fmt.Errorf("搁置后预览没有收紧至四条任务，窗口为 %+v", rect(popup))
	}
	if !pauseIntermediate || pauseMoved {
		return fmt.Errorf("搁置后的高度变化没有沿浮球平滑过渡，中间帧 %v，位置移动 %v", pauseIntermediate, pauseMoved)
	}
	time.Sleep(previewCloseDelay + 180*time.Millisecond)
	if find(previewTitle) != popup {
		var actual desktop.Point
		getCursor.Call(uintptr(unsafe.Pointer(&actual)))
		return fmt.Errorf("搁置后鼠标仍停在菜单操作位置时预览被关闭，目标 %+v，光标 %+v", aimed, actual)
	}
	if after, _, _ := foreground.Call(); after != before {
		return fmt.Errorf("预览操作抢占了原前台窗口")
	}
	move(ball.Left-40, ball.Top-40)
	if !waitPreviewTest(func() bool { return find(previewTitle) == popup && opacity(popup) < 255 }) ||
		!waitPreviewTest(func() bool { return find(previewTitle) == 0 }) {
		return fmt.Errorf("鼠标离开浮球与预览后，预览未淡出收起")
	}
	move(ballCenter.X, ballCenter.Y)
	if !waitPreviewTest(func() bool { popup = find(previewTitle); return popup != 0 }) ||
		!openMenu() || !click(menu, buttons["查看步骤"]) ||
		!waitPreviewTest(func() bool { return find(panelTitle) != 0 && find(previewTitle) == 0 }) {
		return fmt.Errorf("浮球菜单未打开任务步骤面板")
	}
	if task, err := store.Task(tasks[4]); err != nil || len(task.Steps) != 1 {
		return fmt.Errorf("未能保留被查看任务的步骤")
	}
	panel := find(panelTitle)
	user.NewProc("PostMessageW").Call(panel, 0x0010, 0, 0) // WM_CLOSE
	if !waitPreviewTest(func() bool { return find(panelTitle) == 0 }) {
		return fmt.Errorf("快捷面板未收起到托盘")
	}
	move(ballCenter.X, ballCenter.Y)
	if !waitPreviewTest(func() bool { popup = find(previewTitle); return popup != 0 }) {
		return fmt.Errorf("收起快捷面板后，浮球悬停没有重新打开预览")
	}
	for remaining := 4; remaining > 0; remaining-- {
		if remaining == 1 {
			entries, err := store.Tasks()
			if err != nil {
				return err
			}
			var lastID int64
			for _, task := range entries {
				if taskInPreview(task) {
					lastID = task.ID
					break
				}
			}
			for _, stage := range []int64{firstStage, nextStage} {
				if !click(popup, buttons["开始任务"]) || !waitPreviewTest(func() bool {
					task, err := store.Task(lastID)
					return err == nil && task.State == todo.Active && task.StageID == stage
				}) {
					return fmt.Errorf("无法推进最后一条任务到阶段 %d", stage)
				}
			}
			if !click(popup, buttons["开始任务"]) {
				return fmt.Errorf("无法在弹框内直接完成最后一条任务")
			}
		} else if !openMenu() || !click(menu, buttons["完成"]) {
			return fmt.Errorf("缩小后的弹框无法完成剩余任务，处理前有 %d 条", remaining)
		}
		width := previewWidth
		if remaining <= 2 {
			width = previewSingleWidth
		}
		height := max(1, remaining-1)*previewRowHeight + 2*previewPadding
		if !waitPreviewTest(func() bool {
			bounds := rect(popup)
			entries, err := store.Tasks()
			openTasks := 0
			for _, task := range entries {
				if taskInPreview(task) {
					openTasks++
				}
			}
			return err == nil && openTasks == remaining-1 && find(previewTitle) == popup &&
				bounds.Right-bounds.Left == int32(float32(width)*scale+.5) &&
				bounds.Bottom-bounds.Top == int32(float32(height)*scale+.5)
		}) {
			return fmt.Errorf("完成后弹框没有缩至适合 %d 条任务的尺寸，窗口为 %+v", remaining-1, rect(popup))
		}
	}
	emptyFrame := rect(popup)
	time.Sleep(previewCloseDelay + previewContentFade.Duration)
	actual := desktop.Point{}
	getCursor.Call(uintptr(unsafe.Pointer(&actual)))
	if find(previewTitle) != popup || actual != aimed || actual.X < emptyFrame.Left ||
		actual.X >= emptyFrame.Right || actual.Y < emptyFrame.Top || actual.Y >= emptyFrame.Bottom {
		return fmt.Errorf("完成最后一条任务后鼠标没有留在原弹框，目标 %+v，光标 %+v，窗体 %+v", aimed, actual, emptyFrame)
	}
	move(emptyFrame.Left+(emptyFrame.Right-emptyFrame.Left)/2, emptyFrame.Top+(emptyFrame.Bottom-emptyFrame.Top)/2)
	time.Sleep(previewCloseDelay + 120*time.Millisecond)
	if find(previewTitle) != popup {
		return fmt.Errorf("空状态内移动鼠标后弹框被提前关闭")
	}
	corner, _, _ := windowAt.Call(uintptr(uint64(uint32(emptyFrame.Right-1)) | uint64(uint32(emptyFrame.Bottom-1))<<32))
	if corner == popup {
		return fmt.Errorf("弹框缩小后没有更新右下圆角")
	}
	center := gfx.Rect{X: 19, Y: 19, Width: 10, Height: 10}
	if !click(ballWindow, center) || !waitPreviewTest(func() bool { return find(panelTitle) != 0 }) {
		return fmt.Errorf("收起后无法点击浮球恢复快捷面板")
	}
	monitor, _, _ := user.NewProc("MonitorFromWindow").Call(ballWindow, 2)
	monitorInfo := struct {
		size         uint32
		screen, work desktop.Rect
		flags        uint32
	}{size: 40}
	if ok, _, _ := user.NewProc("GetMonitorInfoW").Call(monitor, uintptr(unsafe.Pointer(&monitorInfo))); ok == 0 {
		return fmt.Errorf("无法读取本次测试屏幕的工作区")
	}
	expectedMenuFrame, _ := previewFrame(desktop.Anchor{Bounds: ball, Work: monitorInfo.work, DPI: int32(dpi)},
		gfx.Size{Width: ballMenuWidth, Height: ballMenuHeight}, previewUnplaced)
	openBallMenu := func(animated bool) (uintptr, error) {
		move(ballCenter.X, ballCenter.Y)
		time.Sleep(60 * time.Millisecond)
		right := [2]mouseInput{}
		right[0].data.flags, right[1].data.flags = 0x0008, 0x0010
		if count, _, _ := send.Call(2, uintptr(unsafe.Pointer(&right[0])), unsafe.Sizeof(right[0])); count != 2 {
			return 0, fmt.Errorf("未能右击浮球")
		}
		deadline := time.Now().Add(3 * time.Second)
		var contextMenu uintptr
		for time.Now().Before(deadline) {
			contextMenu = find(ballMenuTitle)
			if contextMenu != 0 {
				break
			}
			time.Sleep(time.Millisecond)
		}
		if contextMenu == 0 {
			return 0, fmt.Errorf("右键菜单未显示")
		}
		firstFrame := rect(contextMenu)
		if firstFrame.Left != expectedMenuFrame.Left || firstFrame.Top != expectedMenuFrame.Top {
			return 0, fmt.Errorf("右键菜单首帧未贴着浮球，实际 %+v，预期 %+v", firstFrame, expectedMenuFrame)
		}
		first := opacity(contextMenu)
		if animated && first > 40 || !animated && first != 255 {
			return 0, fmt.Errorf("右键菜单首帧透明度 %d，动画 %t", first, animated)
		}
		var intermediate bool
		if !waitPreviewTest(func() bool {
			alpha := opacity(contextMenu)
			intermediate = intermediate || alpha > first && alpha < 255
			return alpha == 255
		}) || intermediate != animated {
			return 0, fmt.Errorf("右键菜单淡入中间帧 %t，动画 %t", intermediate, animated)
		}
		if rect(contextMenu) != firstFrame || find(previewTitle) != 0 {
			return 0, fmt.Errorf("右键菜单淡入时发生位移或保留了待办预览")
		}
		if !waitPreviewTest(func() bool {
			active, _, _ := foreground.Call()
			return active == contextMenu
		}) {
			return 0, fmt.Errorf("右键菜单未获得键盘焦点")
		}
		return contextMenu, nil
	}
	for _, trial := range []struct {
		label           string
		light, animated bool
	}{
		{"Esc", false, true},
		{"点击外部", true, true},
		{"Esc", true, false},
		{"点击外部", false, false},
		{"开始专注", false, true},
		{"点击浮球", false, true},
	} {
		configure(trial.light, trial.animated)
		contextMenu, err := openBallMenu(trial.animated)
		if err != nil {
			return err
		}
		if !waitPreviewTest(func() bool {
			pixel := backgroundPixel(contextMenu)
			return pixel != 0xffffffff && ((pixel&255) >= 200) == trial.light
		}) {
			return fmt.Errorf("菜单背景未配合主题，浅色 %v，背景像素 %#x", trial.light, backgroundPixel(contextMenu))
		}
		switch trial.label {
		case "Esc":
			keyboard := user.NewProc("keybd_event")
			keyboard.Call(0x1b, 0, 0, 0)
			keyboard.Call(0x1b, 0, 2, 0)
		case "点击外部":
			if !click(find(panelTitle), gfx.Rect{X: 26, Y: 13, Width: 16, Height: 5}) {
				return fmt.Errorf("未能点到菜单外部的快捷面板")
			}
		case "开始专注":
			if !click(contextMenu, buttons["开始专注"]) {
				return fmt.Errorf("无法点击右键菜单中的专注")
			}
		case "点击浮球":
			if !click(ballWindow, center) {
				return fmt.Errorf("未能点到菜单外部的浮球")
			}
		}
		var intermediate bool
		if !waitPreviewTest(func() bool {
			if find(ballMenuTitle) == 0 {
				return true
			}
			intermediate = intermediate || opacity(contextMenu) < 255
			return false
		}) || intermediate != trial.animated {
			return fmt.Errorf("%s关闭右键菜单，淡出中间帧 %t，动画 %t", trial.label, intermediate, trial.animated)
		}
	}
	if settings, err := store.Settings(); err != nil || settings.FocusEnd <= time.Now().Unix() {
		return fmt.Errorf("点击右键菜单中的开始专注后未生效，%v", err)
	}
	if !waitPreviewTest(func() bool { return find(panelTitle) == 0 }) {
		return fmt.Errorf("右键菜单打开时点击浮球没有继续处理快捷面板")
	}
	configure(false, false)
	move(ball.Left-40, ball.Top-40)
	time.Sleep(120 * time.Millisecond)
	move(ballCenter.X, ballCenter.Y)
	if !waitPreviewTest(func() bool { popup = find(previewTitle); return popup != 0 }) || opacity(popup) != 255 {
		return fmt.Errorf("关闭浮球动画后预览未直接显示")
	}

	configure(false, true)
	move(ballCenter.X, ballCenter.Y)
	leftDown, leftUp := input[0], input[1]
	if count, _, _ := send.Call(1, uintptr(unsafe.Pointer(&leftDown)), unsafe.Sizeof(leftDown)); count != 1 {
		return fmt.Errorf("未能按住浮球")
	}
	time.Sleep(60 * time.Millisecond)
	work := monitorInfo.work
	move(work.Right-4, work.Bottom-4)
	time.Sleep(180 * time.Millisecond)
	if count, _, _ := send.Call(1, uintptr(unsafe.Pointer(&leftUp)), unsafe.Sizeof(leftUp)); count != 1 {
		return fmt.Errorf("未能在右下角放下浮球")
	}
	if !waitPreviewTest(func() bool {
		bounds := rect(ballWindow)
		return bounds.Right == work.Right && bounds.Bottom == work.Bottom
	}) {
		return fmt.Errorf("浮球未贴到工作区右下角，浮球 %+v，工作区 %+v", rect(ballWindow), work)
	}
	ball = rect(ballWindow)
	ballCenter = desktop.Point{X: (ball.Left + ball.Right) / 2, Y: (ball.Top + ball.Bottom) / 2}
	ballIsExpanded := func() bool {
		hit, _, _ := windowAt.Call(uintptr(uint64(uint32(ballCenter.X)) | uint64(uint32(ballCenter.Y))<<32))
		return hit == ballWindow
	}
	move(ball.Left-40, ball.Top-40)
	if !waitPreviewTest(func() bool { return !ballIsExpanded() && find(previewTitle) == 0 }) {
		return fmt.Errorf("贴边浮球移开鼠标后未收起")
	}
	// Let the native pointer timer observe that the cursor left the dock edge.
	time.Sleep(150 * time.Millisecond)
	move(ball.Right-max(2, int32(3*scale)), ballCenter.Y)
	if !waitPreviewTest(func() bool { return ballIsExpanded() && find(previewTitle) != 0 }) {
		var actual desktop.Point
		getCursor.Call(uintptr(unsafe.Pointer(&actual)))
		return fmt.Errorf("鼠标移到右下角贴边标记后，浮球展开 %t，预览打开 %t，目标 %+v，光标 %+v，浮球 %+v",
			ballIsExpanded(), find(previewTitle) != 0, aimed, actual, ball)
	}
	expectedMenuFrame, _ = previewFrame(desktop.Anchor{Bounds: ball, Work: work, DPI: int32(dpi)},
		gfx.Size{Width: ballMenuWidth, Height: ballMenuHeight}, previewUnplaced)
	contextMenu, err := openBallMenu(true)
	if err != nil {
		return err
	}
	menuBounds := rect(contextMenu)
	if menuBounds.Bottom > ball.Top || menuBounds.Left < work.Left || menuBounds.Right > work.Right ||
		menuBounds.Top < work.Top || menuBounds.Bottom > work.Bottom {
		return fmt.Errorf("右下角菜单未完整向上弹出，菜单 %+v，浮球 %+v，工作区 %+v", menuBounds, ball, work)
	}
	menuX = (menuBounds.Left + menuBounds.Right) / 2
	move(menuX, menuBounds.Top+24)
	time.Sleep(850 * time.Millisecond)
	upper, err = ballEyeCenter(ball)
	if err != nil || find(ballMenuTitle) != contextMenu || !ballIsExpanded() {
		return fmt.Errorf("鼠标停在菜单内时，贴边浮球或菜单未保持展开，%v", err)
	}
	move(menuX, menuBounds.Bottom-24)
	time.Sleep(400 * time.Millisecond)
	lower, err = ballEyeCenter(ball)
	if err != nil || lower.Y-upper.Y < float32(ball.Bottom-ball.Top)*.026 {
		return fmt.Errorf("贴边浮球的眼睛未继续跟随，眼部中心 %.2f → %.2f，%v", upper.Y, lower.Y, err)
	}
	keyboard := user.NewProc("keybd_event")
	keyboard.Call(0x1b, 0, 0, 0)
	keyboard.Call(0x1b, 0, 2, 0)
	if !waitPreviewTest(func() bool { return find(ballMenuTitle) == 0 && !ballIsExpanded() }) {
		return fmt.Errorf("Esc 关闭右下角菜单后，浮球未恢复贴边收起")
	}
	move(ball.Right-max(2, int32(3*scale)), ballCenter.Y)
	if !waitPreviewTest(ballIsExpanded) {
		return fmt.Errorf("浮球无法展开以新建项目")
	}
	contextMenu, err = openBallMenu(true)
	if err != nil {
		return err
	}
	if !click(contextMenu, buttons["新建项目…"]) || !waitPreviewTest(func() bool { return find(workspaceTitle(false)) != 0 && find(ballMenuTitle) == 0 }) {
		return fmt.Errorf("点击浮球的新建项目后未打开工作台")
	}
	if projects, err := store.Projects(); err != nil || len(projects) != 0 {
		return fmt.Errorf("打开新建项目表单时项目列表变化: %v, %v", projects, err)
	}
	return nil
}

func ballEyeCenter(bounds desktop.Rect) (gfx.Point, error) {
	// Capture only the test ball's bounds, including the layered window.
	user := windows.NewLazySystemDLL("user32.dll")
	gdi := windows.NewLazySystemDLL("gdi32.dll")
	screen, _, _ := user.NewProc("GetDC").Call(0)
	if screen == 0 {
		return gfx.Point{}, fmt.Errorf("无法读取浮球屏幕像素")
	}
	defer user.NewProc("ReleaseDC").Call(0, screen)
	dc, _, _ := gdi.NewProc("CreateCompatibleDC").Call(screen)
	if dc == 0 {
		return gfx.Point{}, fmt.Errorf("无法创建浮球像素缓冲区")
	}
	defer gdi.NewProc("DeleteDC").Call(dc)
	width, height := bounds.Right-bounds.Left, bounds.Bottom-bounds.Top
	info := struct {
		size          uint32
		width, height int32
		planes, bits  uint16
		remaining     [6]uint32
	}{size: 40, width: width, height: -height, planes: 1, bits: 32}
	var pixels unsafe.Pointer
	bitmap, _, _ := gdi.NewProc("CreateDIBSection").Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&pixels)), 0, 0)
	if bitmap == 0 || pixels == nil {
		return gfx.Point{}, fmt.Errorf("无法创建浮球验收位图")
	}
	defer gdi.NewProc("DeleteObject").Call(bitmap)
	selectObject := gdi.NewProc("SelectObject")
	previous, _, _ := selectObject.Call(dc, bitmap)
	defer selectObject.Call(dc, previous)
	if ok, _, _ := gdi.NewProc("BitBlt").Call(dc, 0, 0, uintptr(width), uintptr(height), screen,
		uintptr(bounds.Left), uintptr(bounds.Top), 0x40cc0020); ok == 0 {
		return gfx.Point{}, fmt.Errorf("无法截取浮球像素")
	}
	var sumX, sumY, count int
	sample := unsafe.Slice((*uint32)(pixels), width*height)
	for y := range height {
		for x := range width {
			dx, dy := 2*x-width, 2*y-height+height*8/100
			if 100*(dx*dx+dy*dy) < 59*width*width && sample[y*width+x]&255 > 170 {
				sumX += int(x)
				sumY += int(y)
				count++
			}
		}
	}
	if count < 8 {
		return gfx.Point{}, fmt.Errorf("屏幕截图中的浮球眼部像素不足")
	}
	return gfx.Point{X: float32(sumX) / float32(count), Y: float32(sumY) / float32(count)}, nil
}

func TestPreviewDueLabel(t *testing.T) {
	now := time.Date(2026, 11, 28, 1, 30, 0, 0, time.FixedZone("UTC+8", 8*3600))
	for _, test := range []struct {
		due, label string
		pastDue    bool
	}{
		{"", "", false},
		{"2026-11-18", "逾期 10 天", true},
		{"2026-11-28", "今天交付", false},
		{"2026-11-29", "明天交付", false},
		{"2027-01-02", "2027-01-02", false},
	} {
		if label, pastDue := previewDueLabel(test.due, now); label != test.label || pastDue != test.pastDue {
			t.Errorf("due %q: got %q, overdue=%v", test.due, label, pastDue)
		}
	}
}

func TestPreviewPosition(t *testing.T) {
	anchor := desktop.Anchor{DPI: 96, Work: desktop.Rect{Right: 1000, Bottom: 600},
		Bounds: desktop.Rect{Left: 930, Top: 60, Right: 978, Bottom: 108}}
	size := gfx.Size{Width: previewWidth, Height: 104}
	if at, edge := previewFrame(anchor, size, previewUnplaced); at.Left != 692 || at.Top != 114 || edge != previewBelow {
		t.Fatalf("expected preview under the right-edge ball, got %+v", at)
	}
	anchor.Bounds.Top, anchor.Bounds.Bottom = 522, 570
	if at, edge := previewFrame(anchor, size, previewUnplaced); at.Left != 692 || at.Top != 412 || edge != previewAbove {
		t.Fatalf("expected preview above the ball near the bottom, got %+v", at)
	}
	anchor.DPI = 144
	anchor.Work = desktop.Rect{Left: -1200, Top: -60, Right: 0, Bottom: 720}
	anchor.Bounds = desktop.Rect{Left: -1170, Top: 0, Right: -1098, Bottom: 72}
	size.Width = previewSingleWidth
	if at, edge := previewFrame(anchor, size, previewUnplaced); at.Left != -1170 || at.Top != 81 || edge != previewBelow {
		t.Fatalf("expected scaled preview on the secondary display, got %+v", at)
	}
}

func TestPreviewResizeKeepsTheBallFacingCorner(t *testing.T) {
	anchor := desktop.Anchor{DPI: 144, Work: desktop.Rect{Left: -40, Top: 0, Right: 1000, Bottom: 680},
		Bounds: desktop.Rect{Left: 860, Top: 490, Right: 940, Bottom: 570}}
	from, side := previewFrame(anchor, gfx.Size{Width: previewWidth, Height: 148}, previewUnplaced)
	if side != previewAbove {
		t.Fatalf("tall preview should open above the ball, got %+v", from)
	}
	small := gfx.Size{Width: previewSingleWidth, Height: previewRowHeight + 2*previewPadding}
	if _, shortSide := previewFrame(anchor, small, previewUnplaced); shortSide != previewBelow {
		t.Fatal("the short preview should be able to fit below if opening fresh")
	}
	to, nextSide := previewFrame(anchor, small, side)
	if nextSide != previewAbove || to.Right != from.Right || to.Bottom != from.Bottom {
		t.Fatalf("resize lost the corner facing the ball: %+v to %+v", from, to)
	}
	middle := interpolatePreviewFrame(from, to, .5)
	if middle.Right != to.Right || middle.Bottom != to.Bottom ||
		middle.Left <= from.Left || middle.Left >= to.Left || middle.Top <= from.Top || middle.Top >= to.Top {
		t.Fatalf("animation skipped or shifted the anchored edges: %+v", middle)
	}
	if interpolatePreviewFrame(from, to, 0) != from || interpolatePreviewFrame(from, to, 1) != to {
		t.Fatal("animation should start at the actual frame and finish at the exact target")
	}
}

func TestPreviewMenuCanOpenAboveWithoutMovingList(t *testing.T) {
	anchor := desktop.Anchor{DPI: 96, Work: desktop.Rect{Right: 1000, Bottom: 600}}
	frame := desktop.Rect{Left: 600, Top: 350, Right: 942, Bottom: 540}
	menu, list := previewMenuPosition(frame, anchor)
	if menu.Y+previewMenuHeight >= float32(frame.Top) || list.Y != frame.Top {
		t.Fatalf("menu should fit above the list without shifting it: menu %+v, list %+v", menu, list)
	}
}

func TestPreviewShowsSeveralTasksAndScrollsForTheRest(t *testing.T) {
	m := &model{theme: seriesTheme(false), stages: []todo.Stage{{ID: 1, Name: "进行中"}}}
	now := time.Now()
	for i := range 9 {
		m.tasks = append(m.tasks, todo.Task{ID: int64(i + 1), Title: fmt.Sprintf("待办任务 %d", i+1)})
	}
	m.tasks[0].Due = now.AddDate(0, 0, -2).Format(todo.DateLayout)
	tall := desktop.Anchor{DPI: 192, Work: desktop.Rect{Right: 1920, Bottom: 1080}}
	height := previewWindowHeight(len(m.tasks), tall)
	if height != previewMaxRows*previewRowHeight+2*previewPadding {
		t.Fatalf("invalid maximum list height: %d", height)
	}
	short := desktop.Anchor{DPI: 192, Work: desktop.Rect{Right: 1280, Bottom: 720}}
	if h := previewWindowHeight(len(m.tasks), short); h >= height || h <= previewRowHeight+2*previewPadding {
		t.Fatalf("the preview did not reduce the number of rows on a short display: %d", h)
	}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: m.previewView})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: previewWidth, Height: height}), nil, headless.Options{Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if m.previewList.AtEnd() {
		t.Fatal("the viewport showed the end of an overflowing list")
	}
	starts, actions := 0, 0
	buttonIDs := make(map[gfx.ID]bool)
	for _, hit := range session.Snapshot().Hits {
		if y := hit.Bounds.Y + hit.Bounds.Height/2; y < previewPadding || y >= float32(height-previewPadding) {
			continue
		}
		switch hit.Label {
		case "开始任务":
			starts++
			if hit.Bounds.Width > 27 || hit.Bounds.Height > 27 {
				t.Fatalf("start button is larger than its compact row: %+v", hit.Bounds)
			}
		case "更多任务操作":
			actions++
		default:
			continue
		}
		if hit.ID.IsZero() || buttonIDs[hit.ID] {
			t.Fatalf("task rows share a button target: %q", hit.Label)
		}
		buttonIDs[hit.ID] = true
	}
	if starts != previewMaxRows || actions != previewMaxRows {
		t.Fatalf("expected five independently actionable rows, got %d start and %d menu buttons", starts, actions)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: 120, Y: 90, DeltaY: 200}); err != nil {
		t.Fatal(err)
	}
	if !m.previewList.AtEnd() {
		t.Fatal("wheel did not reach the additional tasks")
	}
}

func TestPreviewOffersUnfinishedStepsInTheDefaultStage(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	stages, err := store.Stages()
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	id, err := store.Save(todo.Task{Title: "检查任务流程",
		Steps: []todo.Step{{Title: "准备"}, {Title: "确认", Done: true}, {Title: "复核"}}}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SetState(id, todo.Active, stages[0].ID, now); err != nil {
		t.Fatal(err)
	}
	tasks, err := store.Tasks()
	if err != nil {
		t.Fatal(err)
	}
	m := &model{store: store, theme: seriesTheme(false), stages: stages, tasks: tasks}
	if !m.openTask(id) {
		t.Fatal(m.problem)
	}
	form := m.draft
	form.task.Title = "未保存的任务名称"
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: m.previewView})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: previewSingleWidth, Height: previewRowHeight + 2*previewPadding}),
		nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	for _, expected := range []int{2, 3} {
		if _, err := session.Locate("button:完成任务"); err == nil {
			t.Fatal("the primary action offered completion with unfinished steps")
		}
		if err := session.ClickLabel("button:下一步"); err != nil {
			t.Fatal(err)
		}
		item, err := store.Task(id)
		if err != nil || item.State != todo.Active || item.StageID != stages[0].ID ||
			item.DoneStepCount != expected || !item.Steps[0].Done || item.Steps[2].Done != (expected == 3) {
			t.Fatalf("step progress or sequence was lost: steps=%v status=%v error=%v", item.Steps, item.State, err)
		}
	}
	if _, err := session.Locate("button:完成任务"); err != nil {
		t.Fatal(err)
	}
	if form.task.Title != "未保存的任务名称" || !form.task.Steps[0].Done || !form.task.Steps[2].Done ||
		!form.original.Steps[0].Done || !form.original.Steps[2].Done {
		t.Fatal("step completion did not update the open draft while keeping its edits")
	}
}

func TestCompactPreviewShowsLongStageAndDueDate(t *testing.T) {
	stage := "客户资料复核与跨部门协同处理等待主管确认最终验收和交付结果"
	due := time.Now().AddDate(0, 0, -2)
	task := todo.Task{ID: 1, Title: strings.Repeat("准备交付资料", 10), StageID: 1, State: todo.Active, Due: due.Format(todo.DateLayout)}
	m := &model{theme: seriesTheme(false), tasks: []todo.Task{task}, stages: []todo.Stage{{ID: 1, Name: stage}}}
	size := m.previewDimensions(desktop.Anchor{})
	if size.Width != previewWideWidth {
		t.Fatalf("long stage did not get enough space: %+v", size)
	}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: m.previewView})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: int(size.Width), Height: int(size.Height)}), nil, headless.Options{Scale: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	dueLabel, _ := previewDueLabel(task.Due, time.Now())
	var status strings.Builder
	var hasDue bool
	for _, label := range session.Snapshot().Labels {
		if label.Value == dueLabel {
			hasDue = true
		}
		if label.Value != "" && strings.Contains(stage, label.Value) {
			status.WriteString(label.Value)
		}
	}
	if !hasDue || status.String() != stage {
		t.Fatalf("metadata was clipped: due=%v, stage=%q", hasDue, status.String())
	}
}

func TestPanelPopupUsesSavedDimensions(t *testing.T) {
	anchor := desktop.Anchor{DPI: 144, Work: desktop.Rect{Left: -1920, Top: -30, Right: 0, Bottom: 1040},
		Bounds: desktop.Rect{Left: -65, Top: 900, Right: -10, Bottom: 955}}
	m := &model{}
	m.windowLayouts[1] = workspaceLayout{width: 600, height: 650}
	origin := m.panelPopupPosition(anchor)
	if origin == nil || *origin != (gfx.Point{X: -980, Y: 50}) {
		t.Fatalf("saved panel does not fit the floating ball's display: %+v", origin)
	}
}

func waitPreviewTest(condition func() bool) bool {
	deadline := time.Now().Add(3 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			return false
		}
		time.Sleep(15 * time.Millisecond)
	}
	return true
}
