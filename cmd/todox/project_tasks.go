//go:build windows || darwin

package main

import (
	"time"

	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (m *model) newProjectTask(project todo.Project, phase todo.ProjectPhase, followUp bool) {
	if m.restoring || m.draft != nil {
		return
	}
	m.newTask()
	form := m.draft
	form.task.ProjectID, form.task.ProjectPhaseID = project.ID, phase.ID
	if followUp {
		tomorrow := time.Now().AddDate(0, 0, 1)
		at := time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 9, 0, 0, 0, tomorrow.Location())
		form.task.ProjectFollowUp = true
		form.task.Title = "跟进 " + phase.Name
		form.task.Notes = phase.WaitingFor
		form.remindAt, form.originalReminder = at.Format(todo.TimestampLayout), at.Format(todo.TimestampLayout)
	}
	form.original = form.task
}

func (m *model) projectTaskFields(c ui.C, form *taskForm) {
	if len(m.projects) == 0 {
		return
	}
	task := &form.task
	if task.ProjectFollowUp {
		project := m.project(task.ProjectID)
		for _, phase := range project.Phases {
			if phase.ID == task.ProjectPhaseID {
				ui.Text(c, project.Name+" · "+phase.Name).FillWidth().Ellipsis().Muted().FontSize(12)
				break
			}
		}
		return
	}
	ids := make([]int64, 1, len(m.projects)+1)
	for _, project := range m.projects {
		ids = append(ids, project.ID)
	}
	before := task.ProjectID
	ui.Text(c.Part("label"), "项目归属（选填）").FontSize(12).Muted()
	ui.Select(c.Part("project"), &task.ProjectID, ids, func(id int64) string {
		if id == 0 {
			return "无项目"
		}
		return m.project(id).Name
	}).Label("项目归属").FillWidth()
	project := m.project(task.ProjectID)
	if task.ProjectID != before {
		task.ProjectPhaseID = project.CurrentPhase().ID
	}
	if project.ID == 0 {
		return
	}
	phases := make([]int64, 1, len(project.Phases)+1)
	for _, phase := range project.Phases {
		phases = append(phases, phase.ID)
	}
	ui.Select(c.Part("phase"), &task.ProjectPhaseID, phases, func(id int64) string {
		for _, phase := range project.Phases {
			if phase.ID == id {
				return phase.Name
			}
		}
		return "整个项目"
	}).Label("项目阶段").FillWidth()
}
