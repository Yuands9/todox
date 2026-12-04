//go:build windows || darwin

package main

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (m *model) compactTaskFields(c ui.C, form *taskForm) {
	task := &form.task
	if form.section == "步骤" || form.section == "子任务" || form.section == "状态" || form.section == "附件" {
		if ui.Button(c.Part("back"), "返回任务内容").Icon(backIcon).Outline().Small().Clicked() {
			form.section = "内容"
			m.repaint()
		}
		switch form.section {
		case "步骤":
			m.formSection(c.Part("steps"), "任务步骤", func() { m.stepsView(c, form) })
		case "子任务":
			m.subtasksView(c.Part("subtasks"), form)
		case "状态":
			m.taskStateView(c.Part("state"), *task)
		case "附件":
			m.compactTaskAttachments(c.Part("attachments"), form)
		}
		return
	}
	clipboard := c.Part("clipboard-ai")
	aiLabel := "从剪贴板智能整理"
	if form.aiRunning != nil {
		aiLabel = taskAIProcessing
	}
	disabled := form.aiRunning != nil || firstTaskPicture(form) < 0
	fill, color := m.theme.CardElevated, m.theme.Foreground
	if disabled {
		fill, color = m.theme.Card, m.theme.MutedForeground
	}
	const shortcutWidth = 56
	button := ui.Row(clipboard).FillWidth().Height(42).PadX(10).Gap(6).Items(ui.Center).Radius(10).
		Background(fill).HitWith(ui.ID(clipboard), aiLabel, gfx.HitOptions{Role: gfx.RoleButton, Disabled: disabled})
	if !disabled {
		button.Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Border(m.theme.Ring))
	}
	button.Children(func() {
		ui.Row(clipboard.Part("leading")).Width(shortcutWidth).Shrink(0)
		ui.Row(clipboard.Part("label")).Grow(1).MinWidth(0).Center().Gap(6).Children(func() {
			ui.Icon(clipboard, sparkleIcon).Size(16, 16).Color(color)
			ui.Text(clipboard, aiLabel).Color(color).FontSize(13)
		})
		ui.Row(clipboard.Part("shortcut")).Width(shortcutWidth).Shrink(0).Gap(4).Items(ui.Center).Children(func() {
			for _, key := range strings.Split(workspaceShortcut('v'), "+") {
				ui.Row(clipboard.Key(key)).Height(23).Grow(1).Center().Radius(5).Background(m.theme.Background).Children(func() {
					ui.Text(clipboard, key).Muted().FontSize(11)
				})
			}
		})
	})
	if button.Clicked() {
		c.After(func() { m.organizeAttachedPicture(form) })
	}
	if form.aiOpen {
		m.organizeView(c.Part("captured-ai"), form)
	}
	ui.Column(c.Part("details")).FillWidth().Gap(10).Children(func() {
		ui.Flow(c.Part("content-heading")).FillWidth().Gap(5).Children(func() {
			ui.Text(c, "任务内容").Bold().FontSize(13).Grow(1)
			steps := "步骤"
			if total := len(task.Steps); total != 0 {
				steps = fmt.Sprintf("步骤 %d", total)
			}
			if ui.Button(c.Part("steps"), steps).Icon(stepsIcon).Outline().Small().Clicked() {
				form.section = "步骤"
				m.repaint()
			}
			if task.ID != 0 && !task.ProjectFollowUp && ui.Button(c.Part("subtasks"), "子任务").Outline().Small().Clicked() {
				form.section = "子任务"
				m.repaint()
			}
			if task.ID != 0 && ui.Button(c.Part("state"), m.taskStateLabel(*task)).Outline().Small().Clicked() {
				form.section = "状态"
				m.repaint()
			}
		})
		m.taskTextArea(c.Part("title"), form, taskTitleField, "任务内容", "要完成什么？", 44)
		m.quickEntryView(c.Part("quick-entry"), form)
		ui.Column(c.Part("source")).FillWidth().Gap(4).Children(func() {
			ui.Text(c, "来源").Muted().FontSize(12)
			m.taskTextArea(c.Part("source-field"), form, taskSourceField, "来源", "客户或项目名称", 38)
		})
		m.taskCategoryField(c.Part("category"), task)
		m.projectTaskFields(c.Part("project"), form)
		if task.ProjectFollowUp {
			m.formDateField(c.Part("follow-up"), form, true)
		} else {
			m.compactTaskSchedule(c.Part("schedule"), form)
		}
		ui.Column(c.Part("notes")).FillWidth().Gap(4).Children(func() {
			ui.Text(c, "备注").Muted().FontSize(12)
			m.taskTextArea(c.Part("notes-field"), form, taskNotesField, "备注", "补充任务细节", 60)
		})
		m.compactTaskAttachments(c.Part("attachments"), form)
	})
}

func (m *model) compactTaskSchedule(c ui.C, form *taskForm) {
	task := &form.task
	now := time.Now()
	if form.section == "排期" {
		form.showSchedule = true
		form.section = "内容"
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c.Part("due-heading")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "交付日期").Muted().FontSize(12).Grow(1)
			if task.Due != "" {
				ui.Text(c.Part("date-value"), task.Due).FontSize(12)
			}
		})
		ui.Row(c.Part("quick-dates")).FillWidth().Gap(6).Items(ui.Center).Children(func() {
			label := "日期与提醒"
			if form.showSchedule {
				label = "收起日期与提醒"
			} else {
				for day, name := range []string{"今天", "明天", "后天"} {
					value := now.AddDate(0, 0, day).Format(todo.DateLayout)
					button := ui.Button(c.Key(name), name).Outline().Small().Radius(7)
					if task.Due == value {
						button.Secondary()
					}
					if button.Clicked() {
						task.Due = value
						m.repaint()
					}
				}
			}
			ui.Row(c).Grow(1)
			if ui.Button(c.Part("date"), label).Icon(calendarIcon).Outline().Small().Clicked() {
				form.showSchedule = !form.showSchedule
				m.repaint()
			}
		})
		if form.showSchedule {
			m.taskSchedule(c.Part("fields"), form)
		} else {
			m.taskTimeSlot(c.Part("slot"), form)
		}
	})
}

func (m *model) compactTaskAttachments(c ui.C, form *taskForm) {
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		ui.Row(c.Part("heading")).FillWidth().Gap(7).Items(ui.Center).Children(func() {
			label := "附件"
			if count := len(form.task.Attachments); count != 0 {
				label = fmt.Sprintf("附件 %d", count)
			}
			ui.Text(c, label).Muted().FontSize(12).Grow(1)
			if ui.Button(c.Part("paste"), "粘贴图片").Outline().Small().Tooltip("也可以按 " + workspaceShortcut('v')).Clicked() {
				c.After(func() {
					if !m.pasteTaskAttachments(form) {
						m.fail(errors.New("剪贴板中没有图片或文件"))
					}
				})
			}
		})
		m.attachmentUpload(c.Part("upload"), form)
		m.attachmentsView(c.Part("files"), form)
	})
}

func (m *model) attachmentUpload(c ui.C, form *taskForm) {
	const label = "拖入或点击上传"
	upload := ui.Row(c).FillWidth().Height(42).Gap(7).Center().Radius(10).Background(m.theme.Card).
		Border(1, m.theme.Border).Dashed().HitWith(ui.ID(c), label, gfx.HitOptions{Role: gfx.RoleButton}).
		Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Border(m.theme.Ring))
	upload.Children(func() {
		ui.Icon(c, attachmentIcon).Size(16, 16).Color(m.theme.MutedForeground)
		ui.Text(c, label).Muted().FontSize(13)
	})
	if upload.Clicked() {
		c.After(func() { m.chooseAttachments(form) })
	}
}
