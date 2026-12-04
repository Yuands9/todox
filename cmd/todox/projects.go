//go:build windows || darwin

package main

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/todo"
)

var projectTemplates = []struct{ name, phases string }{
	{"个人开发", "规划\n实现\n测试\n发布"},
	{"项目交付", "项目接手\n需求确认\n合同与立项\n开发交付\n联调与试运行\n验收结项"},
	{"自由安排", "推进"},
}

var projectEditIcon = toolbarIcon(gfx.MoveTo(4, 20), gfx.LineTo(5, 15), gfx.LineTo(16, 4),
	gfx.LineTo(20, 8), gfx.LineTo(9, 19), gfx.LineTo(4, 20), gfx.MoveTo(13, 7), gfx.LineTo(17, 11))

type projectPage struct {
	id      int64
	tab     string
	history *projectHistoryPage
	edit    *projectForm
	phase   *projectPhaseForm
	tasks   *workspaceTaskList
	advance bool
	note    bool
	text    string
}

type projectHistoryPage struct {
	before int64
	events []todo.ProjectEvent
	more   bool
	list   ui.ListState
}

type projectForm struct {
	project  todo.Project
	template int
	phases   string
}

type projectPhaseForm struct {
	phase  todo.ProjectPhase
	reason string
}

func (m *model) project(id int64) todo.Project {
	for _, project := range m.projects {
		if project.ID == id {
			return project
		}
	}
	return todo.Project{}
}

func (m *model) openProject(id int64) {
	m.projectPage = projectPage{id: id, tab: "阶段"}
	m.problem, m.status = "", ""
	m.repaint()
}

func (m *model) reloadProjectEvents() {
	page := &m.projectPage
	if page.history == nil || page.history.before != 0 {
		return
	}
	m.loadProjectHistory(0)
}

func (m *model) loadProjectHistory(before int64) {
	page := &m.projectPage
	events, more, err := m.store.ProjectEvents(page.id, before)
	if m.report(err, "") {
		page.history = &projectHistoryPage{before: before, events: events, more: more}
		m.repaint()
	} else if page.history == nil {
		page.history = &projectHistoryPage{}
	}
}

func (m *model) reloadProjects() bool {
	projects, err := m.store.Projects()
	if !m.report(err, "") {
		return false
	}
	m.projects = projects
	m.reloadProjectEvents()
	m.repaint()
	return true
}

func (m *model) newProject() {
	if m.restoring {
		return
	}
	if m.draft != nil || m.quick != nil || m.settingsDraft != nil {
		m.fail(errors.New("请先保存或关闭当前编辑页面，再新建项目"))
		return
	}
	m.tab = "项目"
	page := &m.projectPage
	if page.edit != nil && page.edit.project.ID == 0 {
		m.repaint()
		return
	}
	if page.edit != nil || page.phase != nil || page.note || page.advance {
		m.fail(errors.New("请先保存或关闭当前项目编辑页面，再新建项目"))
		return
	}
	m.projectPage.edit = &projectForm{phases: projectTemplates[0].phases}
	m.clearProjectMessage()
}

func (m *model) clearProjectMessage() {
	m.problem, m.status = "", ""
	m.repaint()
}

func (m *model) closeProjectPage() bool {
	page := &m.projectPage
	switch {
	case page.edit != nil || page.phase != nil || page.advance || page.note:
		page.edit, page.phase, page.advance, page.note, page.text = nil, nil, false, false, ""
		m.clearProjectMessage()
	case page.id != 0:
		m.openProject(0)
	default:
		return false
	}
	return true
}

func (m *model) projectContent(c ui.C, now time.Time) {
	page := &m.projectPage
	project := m.project(page.id)
	switch {
	case page.edit != nil:
		m.projectEditor(c.Part("project-editor"), page.edit)
	case page.phase != nil:
		m.projectPhaseEditor(c.Part("phase-editor"), page.phase)
	case page.advance || page.note:
		m.projectNoteEditor(c.Part("note-editor"), project)
	case project.ID != 0:
		m.projectDetail(c.KeyInt(int(project.ID)), project, now)
	default:
		m.projectOverview(c.Part("project-overview"), now)
	}
}

func (m *model) projectOverview(c ui.C, now time.Time) {
	active := 0
	for _, project := range m.projects {
		if project.CurrentPhase().ID != 0 {
			active++
		}
	}
	m.listHeading(c.Part("title"), "项目", len(m.projects))
	if len(m.projects) == 0 {
		ui.Column(c.Part("empty")).FillWidth().Grow(1).Center().Gap(7).Children(func() {
			ui.Text(c, "把持续推进的工作放在一起").Bold().FontSize(16)
			ui.Text(c, "可用于个人开发、学习计划或客户交付。").Muted().FontSize(13)
		})
		return
	}
	ui.Scroll(c.Part("items")).FillWidth().Grow(1).MinHeight(0).Gap(10).Scrollbars().Children(func() {
		for _, inProgress := range []bool{true, false} {
			count, label := active, "进行中"
			if !inProgress {
				count, label = len(m.projects)-active, "已完成"
			}
			if count == 0 {
				continue
			}
			m.groupLabel(c.Key(label), label, count, m.theme.MutedForeground)
			for _, project := range m.projects {
				phase := project.CurrentPhase()
				if (phase.ID != 0) != inProgress {
					continue
				}
				m.projectOverviewCard(c.KeyInt(int(project.ID)), project, phase, now)
			}
		}
	})
}

func (m *model) projectOverviewCard(c ui.C, project todo.Project, phase todo.ProjectPhase, now time.Time) {
	row := ui.Column(c).FillWidth().Pad(12).Gap(7).Radius(10).Border(1, m.theme.Border).Background(m.theme.Card).
		HitWith(ui.ID(c), "打开项目 "+project.Name, gfx.HitOptions{Role: gfx.RoleButton}).
		Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring))
	row.Children(func() {
		ui.Row(c.Part("title")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, project.Name).Grow(1).MinWidth(0).Ellipsis().Bold().FontSize(16)
			ui.Text(c, projectProgress(project)).FontSize(12).Muted().Shrink(0)
			ui.Icon(c, nextIcon).Size(14, 14).Color(m.theme.MutedForeground)
		})
		m.projectSummary(c.Part("summary"), project, phase, now)
	})
	if row.Clicked() {
		c.After(func() { m.openProject(project.ID) })
	}
}

func projectProgress(project todo.Project) string {
	count := 0
	for _, phase := range project.Phases {
		if phase.CompletedAt != 0 {
			count++
		}
	}
	return fmt.Sprintf("%d/%d 阶段", count, len(project.Phases))
}

func (m *model) projectSummary(c ui.C, project todo.Project, phase todo.ProjectPhase, now time.Time) {
	if phase.ID != 0 {
		state := "当前 · " + phase.Name
		if phase.WaitingFor != "" {
			state += "  ·  等待 " + phase.WaitingFor
		}
		ui.Wrap(c.Part("state"), state).FillWidth().FontSize(13).Color(m.theme.Ring)
	} else {
		ui.Text(c.Part("state"), "已完成").FontSize(13).Color(m.theme.Success)
	}
	var nextDeadline string
	for _, item := range project.Phases {
		if item.CompletedAt == 0 && item.Deadline != "" && (nextDeadline == "" || item.Deadline < nextDeadline) {
			nextDeadline = item.Deadline
		}
	}
	var followUp int64
	for _, task := range m.tasks {
		if task.ProjectID == project.ID && task.ProjectFollowUp && taskInPreview(task) &&
			task.ReminderAt > 0 && (followUp == 0 || task.ReminderAt < followUp) {
			followUp = task.ReminderAt
		}
	}
	ui.Row(c.Part("dates")).FillWidth().Gap(12).Items(ui.Center).Children(func() {
		if followUp != 0 {
			label := "下次跟进 " + time.Unix(followUp, 0).Local().Format(todo.TimestampLayout)
			color := m.theme.MutedForeground
			if followUp <= now.Unix() {
				color = m.theme.Ring
				label = "待跟进 · " + time.Unix(followUp, 0).Local().Format(todo.TimestampLayout)
			}
			ui.Text(c, label).FontSize(12).Color(color)
		}
		if nextDeadline != "" {
			label, color := "最近截止 "+nextDeadline, m.theme.MutedForeground
			if nextDeadline < now.Format(todo.DateLayout) {
				label, color = "已逾期 · "+nextDeadline, m.theme.Danger
			}
			ui.Text(c, label).FontSize(12).Color(color)
		}
	})
}

func (m *model) projectDetail(c ui.C, project todo.Project, now time.Time) {
	page := &m.projectPage
	current := project.CurrentPhase()
	ui.Row(c.Part("heading")).FillWidth().Gap(7).Items(ui.Center).Children(func() {
		if ui.Button(c.Part("back"), "返回项目列表").Icon(backIcon).IconOnly().Ghost().Size(30, 30).Clicked() {
			c.After(func() { m.openProject(0) })
		}
		ui.Text(c, project.Name).Bold().FontSize(20).Grow(1).MinWidth(0).Ellipsis()
		if ui.Button(c.Part("edit"), "编辑项目").Outline().Small().Clicked() {
			page.edit = &projectForm{project: project}
			m.clearProjectMessage()
		}
	})
	ui.Column(c.Part("summary")).FillWidth().Pad(12).Gap(5).Radius(10).Background(m.theme.Card).Children(func() {
		m.projectSummary(c, project, current, now)
		if project.Notes != "" {
			ui.Wrap(c.Part("notes"), project.Notes).FillWidth().FontSize(13).Muted()
		}
	})
	ui.Row(c.Part("sections")).FillWidth().Gap(5).Items(ui.Center).Children(func() {
		for _, section := range []string{"阶段", "待办", "跟进记录"} {
			button := ui.Button(c.Key(section), section).Ghost().Small().Height(30)
			if section == page.tab {
				button.Secondary()
			}
			if button.Clicked() {
				c.After(func() {
					page.tab = section
					if section == "跟进记录" {
						m.loadProjectHistory(0)
					} else {
						page.history = nil
						m.repaint()
					}
				})
			}
		}
		ui.Row(c).Grow(1)
		switch page.tab {
		case "待办":
			if ui.Button(c.Part("add"), "新增项目待办").Icon(addIcon).Outline().Small().Clicked() {
				c.After(func() { m.newProjectTask(project, current, false) })
			}
		case "跟进记录":
			if ui.Button(c.Part("note"), "记录跟进").Icon(addIcon).Outline().Small().Clicked() {
				page.note = true
				m.clearProjectMessage()
			}
		default:
			if ui.Button(c.Part("phase"), "新增阶段").Icon(addIcon).Outline().Small().Clicked() {
				page.phase = &projectPhaseForm{phase: todo.ProjectPhase{ProjectID: project.ID}}
				m.clearProjectMessage()
			}
		}
	})
	if page.tab == "待办" {
		m.projectTaskRows(c.Part("tasks"), project, now)
		return
	}
	if page.tab == "跟进记录" {
		m.projectHistory(c.Part("history"))
		return
	}
	ui.Scroll(c.Key(page.tab)).FillWidth().Grow(1).MinHeight(0).Gap(7).Scrollbars().Children(func() {
		lastCompleted := slices.IndexFunc(project.Phases, func(phase todo.ProjectPhase) bool { return phase.CompletedAt == 0 }) - 1
		if current.ID == 0 {
			lastCompleted = len(project.Phases) - 1
		}
		for index, phase := range project.Phases {
			m.projectPhaseCard(c.KeyInt(int(phase.ID)), project, phase, phase.ID == current.ID, index == lastCompleted, now)
		}
	})
}

func (m *model) projectPhaseCard(c ui.C, project todo.Project, phase todo.ProjectPhase, current, reopen bool, now time.Time) {
	border := m.theme.Border
	if current {
		border = m.theme.Ring.Mix(m.theme.Border, .5)
	}
	ui.Column(c).FillWidth().Pad(10).Gap(6).Radius(9).Border(1, border).Background(m.theme.Card).Children(func() {
		ui.Row(c.Part("title")).FillWidth().Gap(7).Items(ui.Center).Children(func() {
			status, color := "待推进", m.theme.MutedForeground
			switch {
			case phase.CompletedAt != 0:
				status, color = "已完成", m.theme.Success
			case current && phase.WaitingFor != "":
				status, color = "等待反馈", m.theme.Ring
			case current:
				status, color = "当前阶段", m.theme.Ring
			}
			ui.Text(c, phase.Name).Bold().Grow(1).MinWidth(0).Ellipsis()
			ui.Text(c, status).FontSize(12).Color(color)
			if reopen && ui.Button(c.Part("reopen"), "重新打开").Ghost().Small().Clicked() {
				c.After(func() {
					if m.report(m.store.ReopenProjectPhase(project.ID, phase.ID, time.Now()), "已重新打开阶段") {
						m.reloadProjects()
					}
				})
			}
			if ui.Button(c.Part("edit"), "编辑阶段 · "+phase.Name).Icon(projectEditIcon).IconOnly().Ghost().Size(28, 26).Clicked() {
				m.projectPage.phase = &projectPhaseForm{phase: phase}
				m.clearProjectMessage()
			}
		})
		ui.Row(c.Part("dates")).FillWidth().Gap(12).Items(ui.Center).Children(func() {
			ui.Text(c, "预计 "+phase.PlanLabel()).Muted().FontSize(12)
			if phase.Deadline != "" {
				ui.Text(c, "截止 "+phase.Deadline).Muted().FontSize(12)
			}
			if status := phase.ScheduleStatus(now); status != "" {
				color := m.theme.Ring
				if status == "已逾期" {
					color = m.theme.Danger
				}
				ui.Text(c, status).Color(color).FontSize(12)
			}
		})
		if current {
			ui.Row(c.Part("actions")).FillWidth().Gap(6).Items(ui.Center).Children(func() {
				ui.Row(c).Grow(1)
				if ui.Button(c.Part("follow"), "安排跟进").Icon(clockIcon).Outline().Small().Clicked() {
					c.After(func() { m.newProjectTask(project, phase, true) })
				}
				if ui.Button(c.Part("advance"), "完成阶段").Icon(checkIcon).Secondary().Small().Clicked() {
					m.projectPage.advance = true
					m.clearProjectMessage()
				}
			})
		}
	})
}

func (m *model) projectHistory(c ui.C) {
	history := m.projectPage.history
	if history == nil {
		c.After(func() { m.loadProjectHistory(0) })
		return
	}
	if len(history.events) == 0 {
		ui.Text(c, "暂无跟进记录").Muted()
	}
	ui.List(c.Key(fmt.Sprint(history.before)), &history.list, len(history.events), func(row ui.ListRow) {
		event, item := history.events[row.Index], row.C
		row.Element.PadBottom(7).Children(func() {
			ui.Column(item).FillWidth().MinWidth(0).Pad(10).Gap(4).Radius(8).Background(m.theme.Card).Children(func() {
				ui.Row(item).FillWidth().Gap(6).Items(ui.Center).Children(func() {
					ui.Text(item, event.Title).Grow(1).MinWidth(0).Ellipsis().Bold()
					ui.Text(item, time.Unix(event.At, 0).Local().Format(todo.TimestampLayout)).Muted().FontSize(12)
				})
				if event.Notes != "" {
					ui.Wrap(item, event.Notes).FillWidth().Muted().FontSize(13)
				}
			})
		})
	}).Label("项目跟进记录").FillWidth().Grow(1).MinHeight(0).Scrollbars()
	if history.before != 0 || history.more {
		ui.Row(c.Part("history-nav")).FillWidth().Gap(7).Justify(ui.End).Children(func() {
			if history.before != 0 && ui.Button(c.Part("latest"), "回到最新").Ghost().Small().Clicked() {
				c.After(func() { m.loadProjectHistory(0) })
			}
			if history.more && ui.Button(c.Part("older"), "更早记录").Outline().Small().Clicked() {
				before := history.events[len(history.events)-1].ID
				c.After(func() { m.loadProjectHistory(before) })
			}
		})
	}
}

func (m *model) projectEditor(c ui.C, form *projectForm) {
	title := "新建项目"
	if form.project.ID != 0 {
		title = "编辑项目"
	}
	m.projectEditorHeader(c.Part("heading"), title, "保存项目", func() {
		var phases []string
		for _, name := range strings.Split(form.phases, "\n") {
			if name := strings.TrimSpace(name); name != "" {
				phases = append(phases, name)
			}
		}
		id, err := m.store.SaveProject(form.project, phases, time.Now())
		if !m.report(err, "") {
			return
		}
		if form.project.ID == 0 {
			m.reactToAction(desktop.BallStarted)
		}
		if m.reloadProjects() {
			m.openProject(id)
		}
	})
	ui.Scroll(c.Part("fields")).FillWidth().Grow(1).MinHeight(0).Gap(11).Scrollbars().Children(func() {
		m.formSection(c.Part("project"), "项目信息", func() {
			m.formField(c, "项目名称", &form.project.Name, "例如 发布个人工具或交付客户门户")
			ui.Text(c, "项目备注").Muted().FontSize(12)
			ui.TextArea(c.Part("notes"), &form.project.Notes, "项目备注", "目标、验收条件或材料链接").FillWidth().Height(84)
		})
		if form.project.ID == 0 {
			m.formSection(c.Part("template"), "阶段模板", func() {
				ui.Row(c).FillWidth().Gap(5).Children(func() {
					for index, template := range projectTemplates {
						button := ui.Button(c.Key(template.name), template.name).Outline().Small()
						if index == form.template {
							button.Secondary()
						}
						if button.Clicked() && index != form.template {
							form.template, form.phases = index, template.phases
							m.repaint()
						}
					}
				})
				ui.Text(c, "阶段名称，每行一个，按推进顺序填写").Muted().FontSize(12)
				ui.TextArea(c.Part("phase-names"), &form.phases, "阶段名称", "").FillWidth().Height(154)
			})
		}
	})
}

func (m *model) projectPhaseEditor(c ui.C, form *projectPhaseForm) {
	title := "编辑阶段"
	if form.phase.ID == 0 {
		title = "新增阶段"
	}
	m.projectEditorHeader(c.Part("heading"), title, "保存阶段", func() {
		if m.report(m.store.SaveProjectPhase(form.phase, form.reason, time.Now()), "") {
			m.projectPage.phase = nil
			m.reloadProjects()
		}
	})
	ui.Scroll(c.Part("fields")).FillWidth().Grow(1).MinHeight(0).Gap(10).Scrollbars().Children(func() {
		m.formSection(c.Part("schedule"), "阶段与排期", func() {
			m.formField(c, "阶段名称", &form.phase.Name, "")
			m.formField(c, "等待对象或事项", &form.phase.WaitingFor, "例如 客户法务反馈、测试环境恢复")
			ui.Grid(c.Part("dates"), 178).FillWidth().Gap(8).Children(func() {
				m.projectDateField(c.Part("start"), "预计日期／区间起始", &form.phase.PlanStart)
				m.projectDateField(c.Part("end"), "预计区间结束（选填）", &form.phase.PlanEnd)
				m.projectDateField(c.Part("deadline"), "正式截止（选填）", &form.phase.Deadline)
			})
			if form.phase.ID != 0 {
				m.formField(c, "排期变更原因", &form.reason, "修改已有排期或截止日期时填写")
			}
		})
	})
}

func (m *model) projectDateField(c ui.C, label string, value *string) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, label).Muted().FontSize(12)
		ui.Row(c).FillWidth().Gap(5).Items(ui.Center).Children(func() {
			ui.TextField(c, value, label, "YYYY-MM-DD").Grow(1).MinWidth(0)
			if ui.Button(c.Part("picker"), "选择"+label).Icon(calendarIcon).IconOnly().Ghost().Size(29, 27).Clicked() {
				m.quick = newDateDialog(todo.Task{Due: *value}, false)
				m.quick.title = label
				m.quick.onDate = func(date string) { *value = date }
				m.repaint()
			}
		})
	})
}

func (m *model) projectNoteEditor(c ui.C, project todo.Project) {
	page := &m.projectPage
	phase := project.CurrentPhase()
	title, action, hint := "记录跟进", "保存记录", "这次确认了什么，还有什么需要等待？"
	if page.advance {
		title, action, hint = "完成阶段 · "+phase.Name, "确认完成", "可填写阶段结果、交付件或验收结论"
	}
	m.projectEditorHeader(c.Part("heading"), title, action, func() {
		now := time.Now()
		var err error
		if page.advance {
			err = m.store.CompleteProjectPhase(project.ID, phase.ID, page.text, now)
		} else {
			err = m.store.NoteProject(project.ID, page.text, now)
		}
		if m.report(err, "") {
			if page.note {
				m.loadProjectHistory(0)
			}
			page.advance, page.note, page.text = false, false, ""
			m.reloadProjects()
		}
	})
	ui.TextArea(c.Part("text"), &page.text, title, hint).FillWidth().Height(130)
}

func (m *model) projectEditorHeader(c ui.C, title, action string, save func()) {
	ui.Row(c).FillWidth().Height(38).Gap(7).Items(ui.Center).Children(func() {
		if ui.Button(c.Part("cancel"), "返回").Icon(backIcon).IconOnly().Ghost().Size(30, 30).Clicked() {
			c.After(func() { m.closeProjectPage() })
		}
		ui.Text(c, title).Bold().FontSize(19).Grow(1).MinWidth(0).Ellipsis()
		if taskPrimaryButton(c.Part("save"), action, checkIcon).Clicked() {
			c.After(save)
		}
	})
}

func (m *model) projectTaskRows(c ui.C, project todo.Project, now time.Time) {
	var tasks []todo.Task
	for _, task := range m.tasks {
		if task.ProjectID == project.ID {
			tasks = append(tasks, task)
		}
	}
	if len(tasks) == 0 {
		ui.Text(c, "暂无关联待办").Muted()
		return
	}
	slices.SortStableFunc(tasks, m.compareTaskOrder)
	if m.projectPage.tasks == nil {
		m.projectPage.tasks = &workspaceTaskList{keys: make(map[workspaceRowKey]int)}
	}
	m.drawWorkspaceRows(c, m.projectPage.tasks, tasks, now, workbenchCards)
}
