package main

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func TestTaskPrimaryButtonsAlign(t *testing.T) {
	for _, width := range []int{660, 410} {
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
			if err := session.ClickLabel("新建任务"); err != nil {
				t.Fatal(err)
			}
			if save := buttonBounds("保存任务"); save != create || save.Width != 108 || save.Height != 34 {
				t.Fatalf("create and save are not aligned: create %+v, save %+v", create, save)
			}
		})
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
					m.taskCard(c.KeyInt(int(task.ID)), task, panelCards, false)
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
