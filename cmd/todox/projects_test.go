//go:build windows || darwin

package main

import (
	"slices"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

func TestProjectAndPersonalTaskEntryPoints(t *testing.T) {
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, theme: seriesTheme(false), settings: todo.DefaultSettings(), tab: "列表", filter: "全部"}
	view := func(c ui.C) { m.page(c, false) }
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: view})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 1040, Height: 700}), nil, headless.Options{})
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
	typeAt := func(label, text string) {
		t.Helper()
		click(label)
		if err := session.Type(text); err != nil {
			t.Fatal(err)
		}
	}
	click("新建任务")
	typeAt("标题", "更新本地调试配置")
	click("保存任务")
	if len(m.tasks) != 1 || m.tasks[0].ProjectID != 0 {
		t.Fatalf("normal tasks should be independent: %+v", m.tasks)
	}

	click("项目")
	click("新建项目")
	typeAt("项目名称", "个人工具重构")
	m.newProject()
	if m.projectPage.edit.project.Name != "个人工具重构" {
		t.Fatal("再次新建项目覆盖了未保存的项目名称")
	}
	click("保存项目")
	project := m.project(m.projectPage.id)
	if len(project.Phases) != 4 || project.CurrentPhase().Name != "规划" {
		t.Fatalf("unexpected personal development template: %+v", project)
	}

	click("新建项目")
	click("项目交付")
	typeAt("项目名称", "客户工作台")
	click("保存项目")
	project = m.project(m.projectPage.id)
	if len(project.Phases) != 6 || project.Phases[2].Name != "合同与立项" {
		t.Fatalf("unexpected delivery template: %+v", project)
	}
	if m.projectPage.history != nil {
		t.Fatal("opening phases eagerly loaded the project history")
	}
	click("编辑阶段 · 项目接手")
	typeAt("等待对象或事项", "等待测试环境确认")
	click("保存阶段")
	project = m.project(m.projectPage.id)
	if project.CurrentPhase().WaitingFor != "等待测试环境确认" {
		t.Fatalf("waiting state not saved: %+v", project)
	}
	click("安排跟进")
	click("保存任务")
	follow := m.tasks[0]
	if !follow.ProjectFollowUp || follow.ProjectID != project.ID || follow.ReminderAt == 0 || len(m.previewTasks()) != 1 {
		t.Fatalf("future follow-up should be saved out of the floating preview: %+v", follow)
	}
	if !m.setReminder(follow.ID, time.Now().Add(-time.Minute), "") {
		t.Fatal(m.problem)
	}
	tasks := m.previewTasks()
	if len(tasks) != 2 || tasks[0].ID != follow.ID || !tasks[0].IsToday(time.Now()) {
		t.Fatalf("due follow-up not prioritized: %+v", tasks)
	}
	popup := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: m.previewView})
	ballSession, err := headless.Open(ui.Configure(popup, app.Config{
		Width: previewWidth, Height: previewWindowHeight(len(tasks), desktop.Anchor{}), WindowMode: app.WindowFrameless,
	}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if err := ballSession.Advance(250 * time.Millisecond); err != nil {
		ballSession.Close()
		t.Fatal(err)
	}
	if !slices.Contains(ballSession.Texts(), "客户工作台") {
		ballSession.Close()
		t.Fatal("floating follow-up is missing its project name")
	}
	if err := ballSession.ClickLabel("完成跟进"); err != nil {
		ballSession.Close()
		t.Fatal(err)
	}
	ballSession.Close()
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	click("跟进记录")
	if err := session.Frame(); err != nil {
		t.Fatal(err)
	}
	history := m.projectPage.history
	if m.project(project.ID).CurrentPhase().Name != "项目接手" || history == nil ||
		len(history.events) == 0 || history.events[0].Title != "已跟进 · 跟进 项目接手" {
		t.Fatalf("completing follow-up did not preserve the phase and record history: tab=%q, problem=%q, history=%+v", m.projectPage.tab, m.problem, history)
	}
	click("阶段")
	if m.projectPage.history != nil {
		t.Fatal("history page retained after returning to phases")
	}
	click("完成阶段")
	click("确认完成")
	if m.project(project.ID).CurrentPhase().Name != "需求确认" {
		t.Fatal("did not move to the next phase")
	}
	click("重新打开")
	if m.project(project.ID).CurrentPhase().Name != "项目接手" {
		t.Fatal("reopening the last completed stage failed")
	}

	click("列表")
	click("更新本地调试配置")
	click("项目归属")
	click("个人工具重构")
	click("保存任务")
	if m.tasks[1].ProjectID == 0 || m.project(m.tasks[1].ProjectID).Name != "个人工具重构" ||
		m.tasks[1].ProjectPhaseID != m.project(m.tasks[1].ProjectID).CurrentPhase().ID {
		t.Fatalf("selection did not link an existing task to the right project phase: %+v", m.tasks[1])
	}
}
