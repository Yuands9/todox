package main

import (
	"context"
	"crypto/sha256"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"golang.org/x/sys/windows"

	"todox/internal/desktop"
	"todox/internal/todo"
)

type model struct {
	projects                                []todo.Project
	projectPage                             projectPage
	application                             *app.Application
	workbench, panel, preview               *app.Window
	background                              *app.Window
	windowLayouts                           [2]workspaceLayout
	workbenchPaint, panelPaint              app.Invalidator
	previewPaint                            *app.Invalidator
	stopPreviewClose                        func()
	previewFade                             popupFade
	previewClosing                          bool
	previewLastInside                       time.Time
	previewHeldCursor                       *desktop.Point
	previewSize                             gfx.Size
	previewEdge                             previewEdge
	stopPreviewResize                       func()
	previewList                             *previewTaskList
	previewAnchor                           desktop.Anchor
	previewMenu                             *previewMenu
	ballMenu                                *ballContextMenu
	ball                                    *desktop.Ball
	tray                                    *app.StatusItem
	store                                   *todo.Store
	settings                                todo.Settings
	settingsDraft                           *settingsForm
	theme                                   gfx.Theme
	light                                   bool
	tasks                                   []todo.Task
	phonetic                                map[int64]string
	cards                                   [2]map[int64]*taskCardState
	taskLists                               [2]*workspaceTaskList
	listSidebarCollapsed                    bool
	categories                              []todo.Category
	categoryFilter                          int64
	savedTaskFilters                        []todo.TaskFilter
	advancedTaskFilter                      todo.TaskFilter
	advancedTaskFilterOpen                  bool
	namingTaskFilter                        bool
	batchSelection                          map[int64]*bool
	batchDue                                string
	batchCategory                           int64
	panelFiltersOpen                        bool
	panelSearchOpen                         bool
	focusTaskSearch                         bool
	todaySuggestionsOpen                    bool
	quick                                   *taskDialog
	stages                                  []todo.Stage
	search, source, filter, tab             string
	calendarMonth, calendarDay              time.Time
	calendarWeek                            bool
	calendarFile                            string
	calendarSubscription, calendarDraft     string
	calendarEditing, calendarLoading        bool
	calendarForceRefresh                    bool
	calendarGeneration                      int
	calendarEventsAt                        time.Time
	calendarEventDay                        string
	calendarEvents                          []todo.ExternalEvent
	calendarEventError                      string
	calendarDrag                            ui.DragState
	dragTaskIDs                             map[gfx.ID]int64
	calendarTargets                         map[gfx.ID]time.Time
	draft                                   *taskForm
	attachmentDecoding                      bool
	stopAttachmentTrim                      func()
	schedulingTaskID                        int64
	undoSchedule                            *scheduleChange
	lastTrashedTask                         int64
	purgeTaskID                             int64
	trash                                   []todo.Task
	syncFolder                              string
	syncResult                              todo.SyncResult
	syncChoice, syncConfirm                 string
	confirmDelete                           bool
	confirmDiscard, quitPending             bool
	status, problem                         string
	stopTimer, stopShortcut, stopAppearance func()
	stopCapture                             func()
	captureBusy                             bool
	notification                            *app.NotificationHandle
	reminderTaskID                          int64
	reminderOccurrence                      int64
	nextReminderAttempt                     time.Time
	backupBusy, restoring                   bool
	restore                                 *todo.Restore
	updateCheck                             *todoUpdateCheck
	restartUpdate                           *installedTodoUpdate
	ctx                                     context.Context
	workers                                 sync.WaitGroup
}

func main() {
	dir := flag.String("data-dir", defaultTodoDataDir(), "独立数据目录")
	previous := flag.String("update-previous", "", "更新前的程序文件")
	flag.Parse()
	if err := run(*dir, *previous); err != nil {
		log.Print(err)
		box := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")
		box.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(err.Error()))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(todoAppName()))), 0x10)
	}
}

func absoluteDataDir(dir string) (string, error) {
	dir, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return resolved, nil
	}
	return dir, nil
}

func run(dir, previous string) (result error) {
	// WARP uses less resident memory for TodoX's mostly static Windows UI.
	// VIVA_SOFTWARE_RENDERING=0 opts back into GPU rendering.
	if os.Getenv("VIVA_SOFTWARE_RENDERING") == "" {
		if err := os.Setenv("VIVA_SOFTWARE_RENDERING", "1"); err != nil {
			return err
		}
	}
	dir, err := absoluteDataDir(dir)
	if err != nil {
		return err
	}
	var state *model
	// The replacement starts after the database and its single-instance mutex are closed.
	defer func() {
		if state == nil || state.restartUpdate == nil {
			return
		}
		if result != nil {
			update := state.restartUpdate
			result = errors.Join(result, os.Rename(update.previous, update.executable))
			return
		}
		result = state.restartUpdate.restart(dir)
	}()
	mutexID := sha256.Sum256([]byte(strings.ToLower(dir)))
	mutex, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(fmt.Sprintf(`Local\TodoX-%x`, mutexID[:12])))
	if mutex != 0 {
		defer windows.CloseHandle(mutex)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return errors.New(todoAppName() + " 已在使用这个数据目录，请从系统托盘打开。")
	}
	if err != nil {
		return err
	}
	var activation *workbenchActivation
	defaultDir, defaultDirErr := absoluteDataDir(defaultTodoDataDir())
	defaultReleaseInstance := !isPreviewBuild() && defaultDirErr == nil && strings.EqualFold(dir, defaultDir)
	if defaultReleaseInstance {
		activation, err = newWorkbenchActivation()
		if err != nil {
			log.Printf("无法注册工作台唤起事件：%v", err)
		} else {
			defer activation.close()
		}
	}
	store, err := todo.Open(dir)
	if err != nil {
		return fmt.Errorf("打开任务数据：%w", err)
	}
	defer store.Close()
	settings, err := store.SettingsWithDefaults(todoSettingsDefaults())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(context.Background())
	now := time.Now()
	state = &model{store: store, settings: settings, filter: "全部", tab: "列表", calendarDay: now, calendarMonth: now, ctx: ctx}
	err = app.RunApplication(func(application *app.Application) error {
		if err := state.start(application); err != nil {
			return err
		}
		if activation != nil {
			activation.listen(application, func() { state.switchWindow(false, nil) })
		}
		if defaultReleaseInstance {
			state.workers.Go(registerCurrentTodoXCommand)
		}
		if previous != "" {
			state.workers.Go(func() { cleanPreviousTodoExecutable(previous) })
		}
		return nil
	})
	if activation != nil {
		activation.close()
	}
	cancel()
	state.workers.Wait()
	if state.updateCheck != nil {
		state.updateCheck.close()
	}
	if state.stopTimer != nil {
		state.stopTimer()
	}
	if state.stopShortcut != nil {
		state.stopShortcut()
	}
	if state.stopCapture != nil {
		state.stopCapture()
	}
	if state.stopAppearance != nil {
		state.stopAppearance()
	}
	if state.restore != nil {
		state.restore.Close()
	}
	if state.ball != nil {
		state.ball.Close()
	}
	return err
}

func (m *model) start(application *app.Application) error {
	m.application = application
	m.applyTheme()
	m.reload()
	if err := m.open(m.settings.Compact, nil); err != nil {
		return err
	}
	var placement desktop.Placement
	if err := m.store.GetJSON("ball_position", &placement); err != nil {
		m.fail(err)
	}
	ball, err := desktop.NewBall(todoAppName()+" 桌面浮球", m.settings.ShowBall, m.light, m.ballAppearance(), placement,
		m.ballDockOptions(), func(action desktop.Action, anchor desktop.Anchor) {
			m.application.Post(func() { m.ballAction(action, anchor) })
		}, func(placement desktop.Placement) {
			m.application.Post(func() {
				if !m.restoring {
					m.report(m.store.SetJSON("ball_position", placement), "")
				}
			})
		})
	if err != nil {
		m.fail(err)
	} else {
		m.ball = ball
		ball.Focus(m.settings.FocusEnd > time.Now().Unix())
	}
	m.tray, err = application.AddStatusItem(app.StatusItemConfig{
		Icon: m.windowIcon().StatusIcon(32), Tooltip: todoAppName() + " 待办",
		OnClick: func(app.StatusClick) { m.switchWindow(m.settings.Compact, nil) },
		Menu: func() []app.MenuItem {
			ballTitle := "显示浮球"
			if m.settings.ShowBall {
				ballTitle = "隐藏浮球"
			}
			return []app.MenuItem{
				{Title: "打开工作台", OnSelect: func() { m.switchWindow(false, nil) }},
				{Title: "打开快捷面板", OnSelect: func() { m.switchWindow(true, nil) }},
				{Title: "新建任务", OnSelect: func() { m.newTask(); m.switchWindow(true, nil) }},
				{Title: ballTitle, Disabled: m.ball == nil, OnSelect: func() { m.setBallVisible(!m.settings.ShowBall) }},
				{Title: "找回浮球", Disabled: m.ball == nil, OnSelect: m.findBall},
				{Separator: true}, {Title: "退出 " + todoAppName(), OnSelect: m.quit},
			}
		},
	})
	if err != nil {
		return fmt.Errorf("创建系统托盘：%w", err)
	}
	if err := m.registerShortcut(m.settings.Hotkey); err != nil {
		m.fail(err)
	}
	if err := m.registerCapture(m.settings.CaptureHotkey); err != nil {
		m.fail(err)
	}
	m.stopAppearance = app.WatchSystemAppearance(func() {
		application.Post(func() {
			if m.settings.Theme == "system" {
				m.applyTheme()
				m.repaint()
			}
		})
	})
	m.resetUpdateCheck()
	m.tick()
	return nil
}

func (m *model) quit() {
	if m.restoring {
		m.fail(errors.New("恢复完成后可退出"))
		return
	}
	if m.draft != nil && m.draft.dirty() {
		m.confirmQuit()
		return
	}
	m.application.Quit()
}

func (m *model) open(compact bool, origin *gfx.Point) error {
	width, height, minWidth := 1040, 700, 660
	title := workspaceTitle(compact)
	invalid := &m.workbenchPaint
	if compact {
		width, height, minWidth = panelWidth, panelHeight, 410
		invalid = &m.panelPaint
	}
	layout := m.workspaceLayout(compact)
	if layout.width != 0 {
		width, height = layout.width, layout.height
	}
	var window *app.Window
	config := app.Config{
		Title: title, Width: width, Height: height, MinWidth: minWidth, MinHeight: 460, Icon: m.windowIcon(),
		Origin: origin, Maximized: layout.maximized, WindowMode: app.WindowCustomTitlebar, TitlebarHeight: titlebarHeight, Invalidator: invalid,
		WindowControls: func() app.WindowControlsStyle {
			return app.WindowControlsStyle{Foreground: m.theme.Foreground, Hover: m.theme.Hover, Pressed: m.theme.CardElevated,
				Minimize: "最小化", Maximize: "最大化", Restore: "还原", CloseName: "收起到托盘"}
		},
		OnCloseRequest: func(func()) { m.hideWorkspace(compact) },
		OnKey:          func(event gfx.KeyEvent) gfx.EventResult { return m.handleKey(window, event) },
		OnShortcut:     func(event gfx.KeyEvent) gfx.EventResult { return m.handleWorkspaceShortcut(compact, event) },
		OnDeactivate: func() gfx.EventResult {
			m.cancelShortcutRecording(m.settingsDraft)
			return gfx.EventResult{}
		},
		OnPointer:  func(event gfx.PointerEvent) gfx.EventResult { return m.trackBallPreview(window, compact, event) },
		OnFileDrop: m.handleFileDrop,
	}
	var err error
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, compact) }})
	page.SetApplication(m.application)
	canvas := new(gfx.Canvas)
	config = m.configureTaskWorkspace(page, canvas, config)
	window, err = m.application.OpenWindow(config, canvas)
	if err != nil {
		page.Close()
		return err
	}
	if compact {
		m.panel = window
	} else {
		m.workbench = window
	}
	if layout.pinned {
		m.report(window.SetAlwaysOnTop(true), "")
	}
	if origin == nil && layout.width != 0 && !layout.maximized {
		desktop.MoveCurrentThreadWindow(title, layout.position)
	}
	return nil
}

func (m *model) switchWindow(compact bool, origin *gfx.Point) {
	m.closeBallMenu()
	m.closePreview()
	target := m.workspaceWindow(compact)
	if *target == nil && !m.report(m.open(compact, origin), "") {
		return
	}
	if compact && origin != nil && !(*target).Maximized() {
		desktop.MoveCurrentThreadWindow(workspaceTitle(true), desktop.Point{X: int32(origin.X), Y: int32(origin.Y)})
	}
	(*target).Show()
	m.releaseWorkspace(!compact)
	if m.background != nil {
		m.background.Close()
		m.background = nil
	}
	if compact != m.settings.Compact && !m.restoring {
		m.settings.Compact = compact
		m.report(m.store.SaveSettings(m.settings), "")
	}
	m.repaint()
	m.reschedule()
}

const panelWidth = 440
const panelHeight = 600

func (m *model) ballAction(action desktop.Action, anchor desktop.Anchor) {
	switch action {
	case desktop.TogglePanel:
		if m.ballMenu != nil && !m.ballMenu.closing {
			m.dismissBallMenu(func() { m.ballAction(action, anchor) })
			return
		}
		m.closePreview()
		if m.panel != nil && !m.panel.Hidden() {
			m.hideWorkspace(true)
			return
		}
		m.switchWindow(true, m.panelPopupPosition(anchor))
	case desktop.NewTask:
		m.newTask()
		m.switchWindow(true, m.panelPopupPosition(anchor))
	case desktop.NewProject:
		m.switchWindow(false, nil)
		if m.workbench != nil {
			m.newProject()
		}
	case desktop.OpenWorkbench:
		m.switchWindow(false, nil)
	case desktop.ToggleFocus:
		m.toggleFocus()
	case desktop.HideBall:
		m.setBallVisible(false)
	case desktop.ClockChanged:
		m.tick()
	case desktop.PreviewBall:
		m.showPreview(anchor)
	case desktop.DragBall:
		m.closeBallMenu()
		m.closePreview()
	case desktop.BallContextMenu:
		m.toggleBallMenu(anchor)
	}
}

func (m *model) panelPopupPosition(anchor desktop.Anchor) *gfx.Point {
	layout := m.workspaceLayout(true)
	width, height := layout.width, layout.height
	if m.panel != nil && !m.panel.Maximized() {
		if frame, ok := m.panel.Frame(); ok {
			width, height = int(frame.Width), int(frame.Height)
		}
	}
	if width == 0 {
		width, height = panelWidth, panelHeight
	}
	return popupPosition(anchor, width, height, 10)
}

func popupPosition(anchor desktop.Anchor, desiredWidth, desiredHeight, desiredGap int) *gfx.Point {
	if anchor.DPI == 0 {
		return nil
	}
	scale := float32(anchor.DPI) / 96
	width := int32(float32(desiredWidth) * scale)
	height := int32(float32(desiredHeight) * scale)
	gap := int32(float32(desiredGap) * scale)
	work, bounds := anchor.Work, anchor.Bounds
	x := bounds.Right + gap
	if x+width > work.Right {
		x = bounds.Left - width - gap
	}
	x = max(work.Left+gap, min(x, work.Right-width-gap))
	y := max(work.Top+gap, min(bounds.Top, work.Bottom-height-gap))
	return &gfx.Point{X: float32(x), Y: float32(y)}
}

func (m *model) setBallVisible(visible bool) {
	if m.restoring || m.ball == nil {
		return
	}
	settings := m.settings
	settings.ShowBall = visible
	if m.report(m.store.SaveSettings(settings), "") {
		m.settings = settings
		if m.settingsDraft != nil {
			m.settingsDraft.value.ShowBall = visible
		}
		m.ball.Show(visible)
		if !visible {
			m.closeBallMenu()
			m.closePreview()
		}
	}
}

func (m *model) findBall() {
	if m.restoring || m.ball == nil {
		return
	}
	settings := m.settings
	settings.ShowBall, settings.BallOpacity = true, 100
	if !m.report(m.store.SaveSettings(settings), "已将浮球移到当前屏幕右侧") {
		return
	}
	m.settings = settings
	if form := m.settingsDraft; form != nil {
		form.value.ShowBall, form.value.BallOpacity = true, 100
		form.ballOpacity.Value, form.ballOpacityEdited = 100, false
	}
	m.closeBallMenu()
	m.closePreview()
	m.ball.SetDockOptions(m.ballDockOptions())
	m.ball.ResetPosition()
	m.ball.Show(true)
}

func (m *model) registerShortcut(value string) error {
	return m.registerBinding(value, &m.stopShortcut, func() {
		m.newTask()
		m.switchWindow(true, nil)
	})
}

func (m *model) registerCapture(value string) error {
	return m.registerBinding(value, &m.stopCapture, m.captureSelection)
}

func (m *model) registerBinding(value string, current *func(), callback func()) error {
	value = strings.TrimSpace(value)
	if value == "" {
		if *current != nil {
			(*current)()
			*current = nil
		}
		return nil
	}
	shortcut, err := parseShortcut(value)
	if err != nil {
		return err
	}
	stop, err := app.RegisterGlobalShortcut(shortcut, func() { m.application.Post(callback) })
	if err != nil {
		return fmt.Errorf("快捷键 %s 无法注册，请尝试其他组合", value)
	}
	if *current != nil {
		(*current)()
	}
	*current = stop
	return nil
}

func (m *model) reload() {
	tasks, err := m.store.Tasks()
	if err != nil {
		m.fail(err)
		return
	}
	stages, err := m.store.Stages()
	if err != nil {
		m.fail(err)
		return
	}
	categories, err := m.store.Categories()
	if err != nil {
		m.fail(err)
		return
	}
	if !m.reloadProjects() {
		return
	}
	m.tasks, m.stages = tasks, stages
	m.categories = categories
	m.savedTaskFilters, _ = m.store.SavedTaskFilters()
	m.calendarFile, _ = m.store.CalendarFile()
	m.calendarSubscription, _ = m.store.CalendarSubscription()
	m.syncFolder, _ = m.store.SyncFolder()
	m.calendarEventDay = ""
	m.calendarGeneration++
	if m.filter == "回收站" {
		m.reloadTrash()
	}
	if m.category(m.categoryFilter).ID == 0 {
		m.categoryFilter = 0
	}
	taskIDs := make(map[int64]struct{}, len(tasks))
	for _, task := range tasks {
		taskIDs[task.ID] = struct{}{}
	}
	for _, cards := range m.cards {
		for id := range cards {
			if _, exists := taskIDs[id]; !exists {
				delete(cards, id)
			}
		}
	}
	for _, list := range m.taskLists {
		if list == nil {
			continue
		}
		for key := range list.keys {
			if _, exists := taskIDs[key.id]; key.id != 0 && !exists {
				delete(list.keys, key)
			}
		}
	}
	m.phonetic = nil
	m.resizePreview()
	m.repaint()
}

func (m *model) refreshTask(id int64) {
	task, err := m.store.TaskSummary(id)
	if err != nil {
		m.reload()
		return
	}
	index := slices.IndexFunc(m.tasks, func(item todo.Task) bool { return item.ID == id })
	if index >= 0 {
		previous := m.tasks[index]
		m.tasks[index] = task
		if m.phonetic != nil && (previous.Title != task.Title || previous.Source != task.Source) {
			delete(m.phonetic, id)
		}
	} else {
		index = slices.IndexFunc(m.tasks, func(item todo.Task) bool {
			return task.CreatedAt > item.CreatedAt || task.CreatedAt == item.CreatedAt && task.ID > item.ID
		})
		if index < 0 {
			index = len(m.tasks)
		}
		m.tasks = slices.Insert(m.tasks, index, task)
	}
	m.resizePreview()
	m.repaint()
}

func (m *model) forgetTask(id int64) {
	m.tasks = slices.DeleteFunc(m.tasks, func(task todo.Task) bool { return task.ID == id })
	delete(m.phonetic, id)
	for _, cards := range m.cards {
		delete(cards, id)
	}
	for _, list := range m.taskLists {
		if list != nil {
			delete(list.keys, workspaceRowKey{id: id})
		}
	}
	if projectTasks := m.projectPage.tasks; projectTasks != nil {
		delete(projectTasks.keys, workspaceRowKey{id: id})
	}
	m.resizePreview()
	m.repaint()
}

func (m *model) repaint() {
	m.workbenchPaint.Invalidate()
	m.panelPaint.Invalidate()
	if m.previewPaint != nil {
		m.previewPaint.Invalidate()
	}
	if m.previewMenu != nil {
		m.previewMenu.paint.Invalidate()
	}
	if m.ballMenu != nil {
		m.ballMenu.paint.Invalidate()
	}
}

func (m *model) fail(err error) {
	if err != nil {
		log.Print(err)
		m.problem, m.status = err.Error(), ""
		m.repaint()
	}
}

func (m *model) report(err error, message string) bool {
	if err != nil {
		m.fail(err)
		return false
	}
	if message != "" {
		m.status, m.problem = message, ""
		m.repaint()
	}
	return true
}
