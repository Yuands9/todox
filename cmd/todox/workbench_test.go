//go:build windows || darwin

package main

import (
	"fmt"
	"math"
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func TestWorkspaceInboxTodaySuggestionsAndSubtaskScheduling(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	now := time.Now()
	parent, err := store.Save(todo.Task{Title: "准备发布"}, now)
	if err != nil {
		t.Fatal(err)
	}
	delayed, err := store.Save(todo.Task{Title: "昨天未完成"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.PlanToday(delayed, true, now.AddDate(0, 0, -1)); err != nil {
		t.Fatal(err)
	}
	m := &model{store: store, settings: todo.DefaultSettings(), theme: seriesTheme(false), tab: "列表", filter: "全部", calendarDay: now, calendarMonth: now}
	m.reload()
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 1180, Height: 900}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	click := func(label string) {
		t.Helper()
		if err := session.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	click("收件箱 1 项")
	if m.filter != "收件箱" || !session.HasText("准备发布") || session.HasText("昨天未完成") {
		t.Fatal("inbox did not show only the unplanned root task")
	}
	click("今日 0 项")
	click("button:今日建议")
	click("button:加入今天")
	if task, err := store.Task(delayed); err != nil || !task.IsToday(now) {
		t.Fatalf("suggestion was not added to today: %+v, %v", task, err)
	}
	click("收件箱 1 项")
	click("准备发布")
	click("button:子任务")
	click("button:添加子任务")
	if m.draft == nil || m.draft.task.ParentID != parent {
		t.Fatal("the subtask did not inherit the parent")
	}
	click("标题")
	if err := session.Type("校对发布说明"); err != nil {
		t.Fatal(err)
	}
	click("button:排期")
	click("button:安排时段…")
	click("button:保存任务")
	children, err := store.Subtasks(parent)
	if err != nil || len(children) != 1 || children[0].Title != "校对发布说明" || children[0].DurationMinutes != 30 || !children[0].IsToday(now) {
		t.Fatalf("saved child: %+v, %v", children, err)
	}
	click("全部 3 项")
	click("tab:日历")
	if !session.HasText("校对发布说明") || !session.HasText("09:00–09:30") {
		t.Fatal("new slot is missing from its calendar day")
	}
}

func TestWorkbenchCanSelectTasksForBatchOperations(t *testing.T) {
	m := &model{theme: seriesTheme(false), tab: "列表", filter: "全部", tasks: []todo.Task{{ID: 1, Title: "整理会议纪要", Due: "2030-03-12"}, {ID: 2, Title: "回邮件"}}}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 1040, Height: 660}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.ClickLabel("button:批量操作"); err != nil {
		t.Fatal(err)
	}
	if !session.HasText("2030-03-12") {
		t.Fatal("batch selection hides the original due date")
	}
	if err := session.ClickLabel("选择 整理会议纪要"); err != nil {
		t.Fatal(err)
	}
	if selected := m.batchSelection[1]; selected == nil || !*selected {
		t.Fatal("the checked task did not retain its selection")
	}
	if selected := m.batchSelection[2]; selected == nil || *selected {
		t.Fatal("a different task was selected")
	}
}

func TestTrashCountOnWorkspaceLoad(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	id, err := store.Save(todo.Task{Title: "准备清单"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := store.TrashTask(id, time.Now()); err != nil {
		t.Fatal(err)
	}
	m := &model{store: store, filter: "全部", tab: "列表"}
	m.reload()
	if m.trashCount != 1 || len(m.trash) != 0 {
		t.Fatalf("startup counts trash without loading its rows: count=%d rows=%d", m.trashCount, len(m.trash))
	}
	m.restoreTrashTask(id)
	if m.trashCount != 0 {
		t.Fatalf("restored task still counted in the trash: %d", m.trashCount)
	}
}

func TestLargeBoardAndCalendarVirtualizeTaskControls(t *testing.T) {
	now := time.Now()
	tasks := make([]todo.Task, 1500)
	for i := range tasks {
		tasks[i] = todo.Task{ID: int64(i + 1), Title: fmt.Sprintf("虚拟任务 %04d", i), Due: now.Format(todo.DateLayout)}
	}
	for _, view := range []string{"看板", "日历"} {
		t.Run(view, func(t *testing.T) {
			m := &model{theme: seriesTheme(false), tab: view, filter: "全部", tasks: tasks, calendarMonth: now, calendarDay: now}
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
			session, err := headless.Open(ui.Configure(page, app.Config{Width: 1040, Height: 700}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			if err := session.Frame(); err != nil {
				t.Fatal(err)
			}
			if count := len(m.cards[workbenchCards]); count == 0 || count >= 80 {
				t.Fatalf("rendered %d task cards for %d tasks", count, len(tasks))
			}
			if view == "日历" && (len(m.dragTaskIDs) == 0 || len(m.dragTaskIDs) >= 80) {
				t.Fatalf("rendered %d draggable queue rows", len(m.dragTaskIDs))
			}
		})
	}
}

func TestTodayCacheRefreshesWhenFollowUpBecomesDue(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	m := &model{tab: "列表", filter: "今日", tasks: []todo.Task{{ID: 1, ProjectFollowUp: true, ReminderAt: now.Add(time.Minute).Unix()}}}
	if tasks := m.visibleTasks("今日", now); len(tasks) != 0 {
		t.Fatalf("future follow-up is already visible: %+v", tasks)
	}
	if tasks := m.visibleTasks("今日", now.Add(time.Minute)); len(tasks) != 1 {
		t.Fatalf("follow-up did not appear when due: %+v", tasks)
	}
}

func TestTaskPrimaryButtonsAlign(t *testing.T) {
	for _, width := range []int{1480, 970, 660, 410} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := &model{theme: seriesTheme(false), tab: "列表", filter: "全部"}
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) {
				m.page(c, width == 410)
			}})
			session, err := headless.Open(ui.Configure(page, app.Config{Width: width, Height: 500}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			buttonBounds := func(label string) gfx.Rect {
				t.Helper()
				for _, hit := range session.Snapshot().Hits {
					if hit.Label == label {
						return hit.Bounds
					}
				}
				t.Fatalf("missing %q button", label)
				return gfx.Rect{}
			}
			create := buttonBounds("新建任务")
			if width != 410 {
				first := buttonBounds("列表")
				previous := first
				for _, name := range []string{"看板", "日历", "记录", "项目"} {
					tab := buttonBounds(name)
					if tab.Width < first.Width-1 || tab.Width > first.Width+1 || tab.X-previous.Right() > 5 {
						t.Fatalf("navigation did not divide its width evenly: %+v and %+v", previous, tab)
					}
					previous = tab
				}
				if gap := create.X - previous.Right(); gap < 15 || gap > 17 {
					t.Fatalf("navigation did not fill the available width: gap=%g", gap)
				}
			}
			if err := session.ClickLabel("新建任务"); err != nil {
				t.Fatal(err)
			}
			if save := buttonBounds("保存任务"); save != create || save.Width != 108 || save.Height != 34 {
				t.Fatalf("create and save are not aligned: create %+v, save %+v", create, save)
			}
		})
	}
}

func TestWorkbenchSearchStaysBetweenCategoryAndSource(t *testing.T) {
	for _, width := range []int{660, 1040, 1480} {
		t.Run(fmt.Sprint(width), func(t *testing.T) {
			m := &model{theme: seriesTheme(false), tab: "列表", filter: "全部", tasks: []todo.Task{
				{ID: 1, Title: "整理周报", Source: "工作"},
				{ID: 2, Title: "归档发票", Source: "生活"},
			}}
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
			height := 560
			if width == 660 {
				height = 460
			}
			session, err := headless.Open(ui.Configure(page, app.Config{Width: width, Height: height}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()

			bounds := func(name string) gfx.Rect {
				t.Helper()
				hit, err := session.Locate(name)
				if err != nil {
					t.Fatal(err)
				}
				return hit.Bounds
			}
			sidebar := bounds("今日 0 项")
			if sidebar.Width < 150 || sidebar.Height < 42 {
				t.Fatalf("sidebar category does not have the expected hit area: %+v", sidebar)
			}
			search := bounds("textfield:搜索待办")
			source := bounds("combobox:来源")
			if search.X <= sidebar.Right() || search.Right() >= source.X ||
				search.Bottom() <= source.Y || source.Bottom() <= search.Y ||
				search.Width < 136 || search.Height < 38 ||
				math.Abs(float64(source.Right()-(float32(width)-toolRailWidth-12))) > 0.5 {
				t.Fatalf("search row does not fit between category and source: sidebar=%+v search=%+v source=%+v", sidebar, search, source)
			}
			var categoryHeading, visibleStatus bool
			for _, label := range session.Snapshot().Labels {
				if label.Value == "待办分类" {
					t.Fatal("sidebar still has a category heading")
				}
				if label.Value == "全部" && label.Bounds.X > sidebar.Right() && label.Bounds.Right() < search.X &&
					label.Bounds.Y < search.Bottom() && label.Bounds.Bottom() > search.Y {
					categoryHeading = true
				}
				if label.Value == "就绪" && label.Bounds.Bottom() <= float32(height) {
					visibleStatus = true
				}
			}
			if !categoryHeading {
				t.Fatal("the selected category is missing from the search row")
			}
			if !visibleStatus {
				t.Fatal("the sidebar layout pushed the status bar out of the workspace")
			}

			for _, action := range []func() error{
				func() error { return session.ClickLabel("textfield:搜索待办") },
				func() error { return session.Type("周报") },
				session.Frame,
			} {
				if err := action(); err != nil {
					t.Fatal(err)
				}
			}
			if !session.HasText("整理周报") || session.HasText("归档发票") {
				t.Fatal("search did not filter the visible task list")
			}
			if err := session.ClickLabel("button:清除搜索"); err != nil {
				t.Fatal(err)
			}
			if err := session.Frame(); err != nil {
				t.Fatal(err)
			}
			if m.search != "" || !session.HasText("归档发票") {
				t.Fatal("clearing search did not restore the visible task list")
			}
			if width == 660 {
				if err := session.Scroll(gfx.ScrollEvent{X: sidebar.X + 20, Y: sidebar.Y + 20, DeltaY: 240}); err != nil {
					t.Fatal(err)
				}
				if err := session.ClickLabel("归档 0 项"); err != nil {
					t.Fatal(err)
				}
				if m.filter != "归档" {
					t.Fatal("archive category is unreachable in the short workspace")
				}
			}
		})
	}
}

func TestWorkspaceFindShortcutFocusesSearch(t *testing.T) {
	for _, compact := range []bool{false, true} {
		m := &model{theme: seriesTheme(false), tab: "列表", filter: "全部"}
		page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, compact) }})
		config := app.Config{Width: 1040, Height: 650, OnShortcut: func(event gfx.KeyEvent) gfx.EventResult {
			return m.handleWorkspaceShortcut(compact, event)
		}}
		session, err := headless.Open(ui.Configure(page, config), nil, headless.Options{})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(session.Close)
		if err := session.Keys(workspaceShortcut('f')); err != nil {
			t.Fatal(err)
		}
		if err := session.Type("待办关键字"); err != nil || m.search != "待办关键字" {
			t.Fatalf("the search shortcut did not focus the search field (compact %t, query %q, error %v)", compact, m.search, err)
		}
	}
}

func TestWorkbenchSidebarCollapseKeepsCategories(t *testing.T) {
	m := &model{theme: seriesTheme(false), tab: "列表", filter: "全部", tasks: []todo.Task{
		{ID: 1, Title: "准备演示", State: todo.Active},
		{ID: 2, Title: "整理素材", State: todo.Pending},
	}}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 960, Height: 620}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	bounds := func(label string) gfx.Rect {
		t.Helper()
		hit, err := session.Locate(label)
		if err != nil {
			t.Fatal(err)
		}
		return hit.Bounds
	}
	const category = "进行中 1 项"
	expandedWidth := bounds(category).Width
	expandedSearch := bounds("textfield:搜索待办")
	if bounds("button:收起侧栏").Y <= bounds(category).Bottom() {
		t.Fatal("the sidebar toggle must stay below the scrollable filters")
	}
	if err := session.ClickLabel("button:收起侧栏"); err != nil {
		t.Fatal(err)
	}
	if collapsedWidth := bounds(category).Width; collapsedWidth >= expandedWidth || collapsedWidth < 36 {
		t.Fatalf("unexpected collapsed category width: %g (expanded %g)", collapsedWidth, expandedWidth)
	}
	if collapsedSearch := bounds("textfield:搜索待办"); collapsedSearch.X >= expandedSearch.X || collapsedSearch.Width <= expandedSearch.Width {
		t.Fatalf("collapsed sidebar did not free room for the task list: %+v", collapsedSearch)
	}
	if err := session.ClickLabel(category); err != nil {
		t.Fatal(err)
	}
	if err := session.ClickLabel("button:展开侧栏"); err != nil {
		t.Fatal(err)
	}
	if bounds(category).Width != expandedWidth || m.filter != "进行中" || !session.HasText("准备演示") || session.HasText("整理素材") {
		t.Fatalf("expanding the sidebar did not preserve the selected category: %q", m.filter)
	}
}

func TestTaskCategoryCanBeCreatedAssignedAndFiltered(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	taskID, err := store.Save(todo.Task{Title: "整理原型"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(todo.Task{Title: "准备会议"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	m := &model{store: store, theme: seriesTheme(false), settings: todo.DefaultSettings(), tab: "列表", filter: "全部"}
	m.reload()
	m.openSettings()
	m.showSettingsSection(m.settingsDraft, settingsCategories)
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 1180, Height: 850}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	click := func(label string) {
		t.Helper()
		if err := session.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
	}
	click("button:新增分类")
	click("textfield:分类名称")
	if err := session.Type("设计事项"); err != nil {
		t.Fatal(err)
	}
	click("button:青色")
	click("button:保存分类")
	if len(m.categories) != 4 || m.categories[3].Name != "设计事项" || m.categories[3].Color != 0x318C96 {
		t.Fatalf("category name or color was not saved: %+v", m.categories)
	}
	click("button:返回")
	click("整理原型")
	click("combobox:任务分类")
	click("option:设计事项")
	click("button:保存任务")
	task, err := store.Task(taskID)
	if err != nil || task.CategoryID != m.categories[3].ID {
		t.Fatalf("task did not keep its selected category: %+v, %v", task, err)
	}
	click("button:收起侧栏")
	click("分类 设计事项 1 项")
	if !session.HasText("整理原型") || session.HasText("准备会议") {
		t.Fatal("collapsed sidebar did not filter the task list by category")
	}
	click("tab:看板")
	if !session.HasText("整理原型") || session.HasText("准备会议") || !session.HasText("设计事项") {
		t.Fatal("the board did not keep the category filter and task marker")
	}
	collapsed, err := session.Locate("整理原型")
	if err != nil {
		t.Fatal(err)
	}
	click("button:展开侧栏")
	expanded, err := session.Locate("整理原型")
	if err != nil || collapsed.Bounds.Width <= expanded.Bounds.Width {
		t.Fatalf("the board should use the space freed by collapsing the sidebar: collapsed=%+v expanded=%+v err=%v", collapsed.Bounds, expanded.Bounds, err)
	}
	m.openSettings()
	m.showSettingsSection(m.settingsDraft, settingsCategories)
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	click("button:删除 设计事项")
	click("button:删除分类")
	task, err = store.Task(taskID)
	if err != nil || task.CategoryID != 0 || m.categoryFilter != 0 {
		t.Fatalf("deleting the category should clear the assignment and filter: task=%+v filter=%d err=%v", task, m.categoryFilter, err)
	}
}

func TestCategorySidebarFollowsDragOrderAndVisibility(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, theme: seriesTheme(false), settings: todo.DefaultSettings(), tab: "列表", filter: "全部"}
	m.reload()
	work := m.categories[0]
	taskID, err := store.Save(todo.Task{Title: "整理周报", CategoryID: work.ID}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	m.reload()
	settings := func() {
		m.openSettings()
		m.showSettingsSection(m.settingsDraft, settingsCategories)
	}
	settings()
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
	canvas := new(gfx.Canvas)
	session, err := headless.Open(m.configureTaskWorkspace(page, canvas, app.Config{Width: 1040, Height: 840}), canvas, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	bounds := func(label string) gfx.Rect {
		t.Helper()
		hit, err := session.Locate(label)
		check(err)
		return hit.Bounds
	}
	from, to := bounds("button:排序 工作"), bounds("button:排序 学习")
	if from.X <= bounds("button:从侧栏隐藏 工作").Right() {
		t.Fatal("the sort handle should appear after the visibility button")
	}
	check(session.ClickLabel("textfield:搜索设置"))
	check(session.Move(from.X+from.Width/2, from.Y+from.Height/2))
	check(session.Keys("down"))
	if m.categories[0].ID != work.ID {
		t.Fatal("hovering over a sort handle took arrow keys from the search field")
	}
	check(session.ClickLabel("button:分类"))
	check(session.Move(from.X+from.Width/2, from.Y+from.Height/2))
	check(session.Keys("down"))
	if m.categories[1].ID != work.ID {
		t.Fatalf("Down did not move the category under the pointer: %+v", m.categories)
	}
	check(session.Keys("up"))
	if m.categories[0].ID != work.ID {
		t.Fatalf("Up did not follow the moved category: %+v", m.categories)
	}
	x, y := to.X+to.Width/2, to.Y+to.Height-2
	check(session.Press(from.X+from.Width/2, from.Y+from.Height/2))
	check(session.Move(x, y))
	check(session.Release(x, y))
	if m.categories[2].ID != work.ID {
		t.Fatalf("drag did not move 工作 below 学习: %+v", m.categories)
	}
	check(session.ClickLabel("button:从侧栏隐藏 工作"))
	check(session.ClickLabel("button:返回"))
	if _, err := session.Locate("分类 工作 1 项"); err == nil {
		t.Fatal("hidden category is still in the sidebar")
	}
	if !session.HasText("整理周报") || !session.HasText("工作") || m.category(work.ID).Color != work.Color {
		t.Fatal("hidden category lost its task card marker")
	}
	check(session.ClickLabel("整理周报"))
	check(session.ClickLabel("combobox:任务分类"))
	check(session.ClickLabel("option:工作"))
	check(session.ClickLabel("button:保存任务"))
	task, err := store.Task(taskID)
	check(err)
	if task.CategoryID != work.ID {
		t.Fatalf("hidden category was lost after editing: %+v", task)
	}
	settings()
	check(session.Frame())
	check(session.ClickLabel("button:在侧栏显示 工作"))
	check(session.ClickLabel("button:返回"))
	if bounds("分类 工作 1 项").Y <= bounds("分类 学习 0 项").Y {
		t.Fatal("the sidebar did not restore the category at its saved position")
	}
}

func TestSettingsBackReturnsToPreviousWorkspace(t *testing.T) {
	m := &model{theme: seriesTheme(false), tab: "看板", filter: "全部"}
	m.openSettings()
	m.settingsDraft.section = settingsGeneral
	m.settingsDraft.startupLoaded = true
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) {
		m.page(c, false)
	}})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 960, Height: 620}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if _, err := session.Locate("switch:开机自启"); err != nil {
		t.Fatal(err)
	}
	if session.HasText("返回") {
		t.Fatal("the settings back button still renders a text label")
	}
	if err := session.ClickLabel("button:返回"); err != nil {
		t.Fatal(err)
	}
	if m.settingsDraft != nil || m.tab != "看板" {
		t.Fatalf("settings back did not return to the previous view: section=%q", m.tab)
	}
}

func TestTaskCardsKeepStatusStageAndArchiveLabels(t *testing.T) {
	for _, light := range []bool{false, true} {
		m := &model{light: light, theme: seriesTheme(light), stages: []todo.Stage{{ID: 1, Name: "审稿"}}}
		tasks := []todo.Task{
			{ID: 1, State: todo.Pending}, {ID: 2, State: todo.Active, StageID: 1},
			{ID: 3, State: todo.Done, Archived: true}, {ID: 4, State: todo.Paused},
		}
		page := ui.NewPage(ui.PageConfig{Theme: &m.theme, View: func(c ui.C) {
			ui.Column(c).FillWidth().Children(func() {
				for _, task := range tasks {
					m.taskCard(c.KeyInt(int(task.ID)), task, panelCards, false, nil)
				}
			})
		}})
		session, err := headless.Open(ui.Configure(page, app.Config{Width: panelWidth, Height: 420}), nil, headless.Options{})
		if err != nil {
			t.Fatal(err)
		}
		labels := map[string]gfx.Color{}
		for _, l := range session.Snapshot().Labels {
			labels[l.Value] = l.Color
		}
		session.Close()
		colors := map[gfx.Color]bool{}
		for _, name := range []string{"未开始", "进行中", "已完成", "已搁置"} {
			color, found := labels[name]
			if !found || colors[color] {
				t.Fatalf("light=%t status %q missing or shares a text color", light, name)
			}
			colors[color] = true
		}
		for _, name := range []string{"审稿", "已归档"} {
			if _, found := labels[name]; !found {
				t.Fatalf("light=%t missing task detail %q", light, name)
			}
		}
	}
}

func TestLongWorkspaceListRendersAndScrollsVisibleTasks(t *testing.T) {
	for _, compact := range []bool{false, true} {
		t.Run(fmt.Sprint(compact), func(t *testing.T) {
			width, window, x := 1040, workbenchCards, float32(500)
			if compact {
				width, window, x = panelWidth, panelCards, 220
			}
			store, err := todo.Open(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			defer store.Close()
			target, err := store.Save(todo.Task{Title: "虚拟待办 0500"}, time.Now())
			if err != nil {
				t.Fatal(err)
			}
			m := &model{store: store, theme: seriesTheme(false), tab: "列表", filter: "全部"}
			for i := range 1000 {
				id := int64(i + 100)
				if i == 500 {
					id = target
				}
				m.tasks = append(m.tasks, todo.Task{ID: id, Title: fmt.Sprintf("虚拟待办 %04d", i), CreatedAt: int64(1000 - i)})
			}
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, compact) }})
			session, err := headless.Open(ui.Configure(page, app.Config{Width: width, Height: 580}), nil, headless.Options{})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			visible := func(title string) bool {
				for _, hit := range session.Snapshot().Hits {
					if hit.Label == title && hit.Bounds.Height > 0 {
						return true
					}
				}
				return false
			}
			if !visible("虚拟待办 0000") || visible("虚拟待办 0500") || len(m.cards[window]) > 30 {
				t.Fatalf("expected only initial list rows, built %d cards", len(m.cards[window]))
			}
			if err := session.Scroll(gfx.ScrollEvent{X: x, Y: 380, DeltaY: 900}); err != nil {
				t.Fatal(err)
			}
			list := m.taskLists[window]
			first, _ := list.state.Visible()
			if first < 5 || visible("虚拟待办 0000") {
				t.Fatalf("wheel did not scroll the list, first=%d", first)
			}
			list.state.ScrollTo(500, ui.ListStart)
			for range 5 {
				if err := session.Frame(); err != nil {
					t.Fatal(err)
				}
			}
			if !visible("虚拟待办 0500") || len(m.cards[window]) > 90 {
				t.Fatalf("expected distant rows without painting the whole list, built %d cards", len(m.cards[window]))
			}
			if err := session.ClickLabel("虚拟待办 0500"); err != nil || m.draft == nil || m.draft.task.ID != target {
				t.Fatalf("could not open the distant task, %v", err)
			}
		})
	}
}

func TestGeneralTaskSort(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, settings: todo.DefaultSettings(), theme: seriesTheme(false), tasks: []todo.Task{
		{ID: 1, Due: "2026-12-01", CreatedAt: 1},
		{ID: 2, CreatedAt: 3},
		{ID: 3, Due: "2026-12-03", CreatedAt: 2},
		{ID: 4, Urgent: true, CreatedAt: 1},
		{ID: 5, State: todo.Done, CreatedAt: 3, CompletedAt: 5},
		{ID: 6, State: todo.Done, CreatedAt: 1, CompletedAt: 6},
	}}
	form := &settingsForm{section: settingsGeneral, value: m.settings}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) {
		ui.Column(c).FillWidth().Children(func() { m.settingsSection(c, form, true) })
	}})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 372, Height: 240}), nil, headless.Options{Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	check := func(label string, due bool, pending []int64) {
		t.Helper()
		if err := session.ClickLabel(label); err != nil {
			t.Fatal(err)
		}
		settings, err := store.Settings()
		if err != nil || settings.SortByDue != due {
			t.Fatalf("%q did not persist: %+v, %v", label, settings.SortByDue, err)
		}
		taskIDs := func(tasks []todo.Task) []int64 {
			var ids []int64
			for _, task := range tasks {
				ids = append(ids, task.ID)
			}
			return ids
		}
		if actual := taskIDs(m.previewTasks()); !slices.Equal(actual, pending) {
			t.Fatalf("floating preview ordered tasks as %v, want %v", actual, pending)
		}
		want := append(slices.Clone(pending), 6, 5)
		if actual := taskIDs(m.visibleTasks("全部", time.Now())); !slices.Equal(actual, want) {
			t.Fatalf("workbench ordered tasks as %v, want %v", actual, want)
		}
	}
	check("交付时间", true, []int64{4, 1, 3, 2})
	check("添加时间", false, []int64{4, 2, 3, 1})
}

func TestPaintTaskViews(t *testing.T) {
	now := time.Now()
	day := now.Format(todo.DateLayout)
	m := &model{theme: seriesTheme(false), filter: "今日", tab: "列表", calendarMonth: now, calendarDay: now,
		stages: []todo.Stage{{ID: 1, Name: "处理中"}},
		tasks: []todo.Task{
			{ID: 1, Title: "今日交付一", Due: day, StepCount: 2, DoneStepCount: 1, AttachmentCount: 1, ReminderAt: now.Unix()},
			{ID: 2, Title: "今日交付二", Due: day, Source: "工作"},
			{ID: 3, Title: "今日开始", State: todo.Active, StageID: 1, StartedOn: day},
			{ID: 4, Title: "已完成", State: todo.Done, CompletedAt: now.Unix(), Archived: true},
		},
	}
	if tasks := m.visibleTasks("记录", now); len(tasks) != 1 || tasks[0].ID != 4 {
		t.Fatalf("current list filter hid completion history: %#v", tasks)
	}
	paint := func(view func(ui.C), width, height float32) {
		page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: view})
		canvas := new(gfx.Canvas)
		canvas.BeginFrame()
		page.Draw(canvas, gfx.Rect{Width: width, Height: height}, view)
		canvas.EndFrame()
	}
	for _, tab := range []string{"列表", "看板", "日历", "记录"} {
		t.Run(tab, func(t *testing.T) {
			m.tab = tab
			paint(func(c ui.C) { m.page(c, false) }, 660, 510)
		})
	}
	t.Run("快捷面板", func(t *testing.T) {
		paint(func(c ui.C) { m.page(c, true) }, 410, 500)
	})
	t.Run("浮球预览", func(t *testing.T) {
		paint(m.previewView, previewWidth, 132)
	})
	t.Run("浮球设置", func(t *testing.T) {
		m.settingsDraft = &settingsForm{section: settingsBall, value: todo.DefaultSettings()}
		paint(func(c ui.C) { m.page(c, false) }, 660, 510)
		paint(func(c ui.C) { m.page(c, true) }, 410, 500)
		m.settingsDraft = nil
	})
	t.Run("设置分类", func(t *testing.T) {
		for _, section := range settingSections {
			m.settingsDraft = &settingsForm{section: section.name, value: todo.DefaultSettings()}
			paint(func(c ui.C) { m.page(c, false) }, 660, 480)
			paint(func(c ui.C) { m.page(c, true) }, 410, 500)
		}
		m.settingsDraft = nil
	})
	t.Run("任务编辑", func(t *testing.T) {
		m.draft = &taskForm{task: m.tasks[0]}
		for _, section := range []string{"内容", "排期", "步骤", "附件", "状态"} {
			m.draft.section = section
			paint(func(c ui.C) { m.page(c, true) }, 410, 500)
		}
		m.draft = nil
	})
	t.Run("卡片弹层", func(t *testing.T) {
		m.quick = newDateDialog(m.tasks[0], false)
		paint(func(c ui.C) { m.page(c, true) }, 410, 460)
		m.quick = newDateDialog(m.tasks[0], true)
		paint(func(c ui.C) { m.page(c, true) }, 410, 460)
		m.quick = &taskDialog{open: true, title: "任务步骤", task: todo.Task{
			Steps: []todo.Step{{Position: 0, Title: "一"}, {Position: 2, Title: "二"}},
		}}
		paint(func(c ui.C) { m.page(c, true) }, 410, 460)
	})
}

func TestBallAppearancePicker(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	settings, err := store.Settings()
	if material, eyes := settings.BallAppearanceKeys(); err != nil || material != "classic" || eyes != "a" {
		t.Fatalf("default ball appearance: %q, %q, %v", material, eyes, err)
	}
	settings.BallMaterial, settings.BallStyle = "cake", "c"
	if material, eyes := settings.BallAppearanceKeys(); material != "classic" || eyes != "c" {
		t.Fatalf("legacy appearance was not migrated: %q, %q", material, eyes)
	}
	for _, removed := range []string{"color-bean", "sunset-star", "crescent-cloud"} {
		settings.BallMaterial = removed
		if material, eyes := settings.BallAppearanceKeys(); material != "classic" || eyes != "c" {
			t.Fatalf("removed style %q did not fall back to classic while keeping eyes: %q, %q", removed, material, eyes)
		}
	}
	form := &settingsForm{section: settingsBall, value: settings}
	form.value.Theme = "light"
	m := &model{store: store, settings: settings, settingsDraft: form, theme: seriesTheme(false)}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) {
		ui.Column(c).FillWidth().Gap(8).Children(func() { m.ballAppearancePicker(c, form, true) })
	}})
	config := app.Config{Width: 372, Height: 620, OnPointer: func(event gfx.PointerEvent) gfx.EventResult {
		return m.trackBallPreview(nil, true, event)
	}}
	session, err := headless.Open(ui.Configure(page, config), nil, headless.Options{Strict: true})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	preview := form.ballPreview(true)
	extraStyles := []string{"白帆", "冰雾", "猫猫", "果冻", "夹心麻薯", "青瓷键"}
	checkHiddenStyles := func(labels []string) {
		t.Helper()
		for _, label := range labels {
			if _, err := session.Locate(label); err == nil {
				t.Errorf("unexpected visible style %q", label)
			}
		}
	}
	checkHiddenStyles(extraStyles)
	for _, thumbnail := range preview.materials[basicBallStyles:] {
		if thumbnail.Width != 0 {
			t.Fatal("the collapsed picker generated hidden thumbnails")
		}
	}
	if err := session.ClickLabel("查看更多"); err != nil {
		t.Fatal(err)
	}
	checkHiddenStyles([]string{"拼色豆", "日落星", "月牙云", "墨耳"})
	for _, step := range []struct{ label, material, eyes string }{
		{"青瓷键", "ceramic-key", "c"},
		{"白帆", "white-satin", "c"},
		{"冰雾", "ice-mist", "c"},
		{"猫猫", "folded-ear", "c"},
		{"果冻", "jelly-ghost", "c"},
		{"夹心麻薯", "layered-mochi", "c"},
		{"B 弧线眼", "layered-mochi", "b"},
	} {
		if err := session.ClickLabel(step.label); err != nil {
			t.Fatal(err)
		}
		saved, err := store.Settings()
		if err != nil || saved.BallMaterial != step.material || saved.BallEyes != step.eyes ||
			form.value.BallMaterial != step.material || form.value.BallEyes != step.eyes ||
			preview.appearance != m.ballAppearance() {
			t.Fatalf("choosing %q did not save and display its combination: %q, %q, %v", step.label, saved.BallMaterial, saved.BallEyes, err)
		}
		if saved.Theme != settings.Theme || form.value.Theme != "light" {
			t.Fatal("choosing a ball appearance changed an unrelated setting")
		}
	}
	selected := preview.appearance
	if err := session.ClickLabel("收起"); err != nil {
		t.Fatal(err)
	}
	checkHiddenStyles(extraStyles)
	if preview.appearance != selected {
		t.Fatal("collapsing more styles changed the selected appearance")
	}
	for _, hit := range session.Snapshot().Hits {
		if hit.Label == "浮球搭配预览" {
			bounds := hit.Bounds
			if err := session.Move(bounds.X+bounds.Width/2, bounds.Y+bounds.Height/2); err != nil {
				t.Fatal(err)
			}
			if preview.target != hit.ID || preview.entered.IsZero() {
				t.Fatal("the combined preview did not receive hover")
			}
			return
		}
	}
	t.Fatal("the combined preview is missing")
}

func TestBallAnimationSwitchPersists(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	if err := store.SetJSON("app", map[string]any{"theme": "dark"}); err != nil {
		t.Fatal(err)
	}
	settings, err := store.Settings()
	if err != nil || !settings.BallAnimations || settings.Theme != "dark" {
		t.Fatalf("older settings should default to ball animations enabled: %+v, %v", settings, err)
	}
	m := &model{store: store, settings: settings, theme: seriesTheme(false)}
	form := &settingsForm{value: settings}
	form.ballOpacity.Value = float32(settings.BallOpacity)
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) {
		ui.Scroll(c).Fill().Scrollbars().Children(func() {
			ui.Column(c).FillWidth().Gap(12).Children(func() { m.ballSettings(c, form, false) })
		})
	}})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 780, Height: 700}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.Scroll(gfx.ScrollEvent{X: 350, Y: 600, DeltaY: 500, Precise: true}); err != nil {
		t.Fatal(err)
	}
	for _, enabled := range []bool{false, true} {
		if err := session.ClickLabel("浮球动画"); err != nil {
			t.Fatal(err)
		}
		saved, err := store.Settings()
		if err != nil || saved.BallAnimations != enabled || m.settings.BallAnimations != enabled || saved.Theme != "dark" {
			t.Fatalf("ball animation switch did not save %t: %+v, %v", enabled, saved, err)
		}
	}
}
