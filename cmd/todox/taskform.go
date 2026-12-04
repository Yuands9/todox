//go:build windows || darwin

package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"github.com/vivaui/viva/text"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop"
	"todox/internal/organize"
	"todox/internal/todo"
)

const unsavedStepPosition = -1
const savingTask = "正在保存任务…"

type taskForm struct {
	task, original                         todo.Task
	section                                string
	remindAt, originalReminder             string
	otherReminders, originalOtherReminders []string
	repeatInterval                         string
	slotDuration                           string
	slotOpen                               bool
	literalTitle                           string
	aiText                                 string
	aiOpen                                 bool
	aiSetup                                bool
	aiPending                              []taskAIInput
	aiRunning                              *taskAIRequest
	showSchedule                           bool
	fileWork                               string
	attachmentImages                       map[attachmentImageKey]attachmentPreview
	imageViewer                            *attachmentImageViewer
	textFields                             [3]gfx.ID
	textGesture                            taskTextGesture
}

func (form *taskForm) dirty() bool {
	return strings.TrimSpace(form.aiText) != "" || form.task.Title != form.original.Title || form.task.Notes != form.original.Notes ||
		form.task.Source != form.original.Source || form.task.Due != form.original.Due || form.task.CategoryID != form.original.CategoryID ||
		form.task.ScheduledAt != form.original.ScheduledAt || form.slotDuration != slotDurationText(form.original.DurationMinutes) ||
		form.task.Repeat != form.original.Repeat || form.task.RepeatDays != form.original.RepeatDays ||
		(form.task.Repeat == todo.EveryNDays && form.repeatInterval != strconv.Itoa(form.original.RepeatInterval)) || form.remindAt != form.originalReminder ||
		!slices.Equal(form.otherReminders, form.originalOtherReminders) ||
		form.task.ProjectID != form.original.ProjectID || form.task.ProjectPhaseID != form.original.ProjectPhaseID ||
		!slices.Equal(form.task.Steps, form.original.Steps) ||
		!slices.EqualFunc(form.task.Attachments, form.original.Attachments, func(a, b todo.Attachment) bool {
			return a.ID == b.ID && a.Name == b.Name && bytes.Equal(a.Data, b.Data)
		})
}

func (m *model) newTask() {
	if m.restoring || m.draft != nil {
		return
	}
	m.closeSettings()
	m.quick = nil
	m.draft = &taskForm{section: "内容", task: todo.Task{CategoryID: m.categoryFilter}, original: todo.Task{CategoryID: m.categoryFilter}}
	m.problem, m.status = "", ""
	m.repaint()
}

func (m *model) openTask(id int64) bool {
	if m.restoring || m.draft != nil && (m.draft.dirty() || m.draft.fileWork != "") {
		m.fail(errors.New("请先保存或关闭当前草稿"))
		return false
	}
	task, err := m.store.Task(id)
	if err != nil {
		m.fail(err)
		return false
	}
	original := task
	original.Steps, original.Attachments = slices.Clone(task.Steps), slices.Clone(task.Attachments)
	form := &taskForm{task: task, original: original, section: "内容"}
	form.slotDuration, form.slotOpen = slotDurationText(task.DurationMinutes), task.ScheduledAt != ""
	if task.RepeatInterval > 0 {
		form.repeatInterval = strconv.Itoa(task.RepeatInterval)
	}
	form.loadReminders(task)
	if m.draft != nil {
		m.closeAttachmentImage(m.draft)
	}
	m.closeSettings()
	m.draft = form
	m.quick = nil
	m.confirmDelete, m.confirmDiscard = false, false
	m.problem, m.status = "", ""
	m.repaint()
	return true
}

func (m *model) closeDraft() {
	if m.draft != nil && m.draft.fileWork != "" {
		return
	}
	if m.draft != nil && m.draft.dirty() {
		m.confirmDiscard = true
	} else {
		m.dismissDraft()
	}
	m.repaint()
}

func (m *model) dismissDraft() {
	if m.draft != nil && m.draft.aiRunning != nil {
		m.draft.aiRunning.cancel()
	}
	if m.draft != nil {
		m.closeAttachmentImage(m.draft)
	}
	m.draft = nil
	m.confirmDelete, m.confirmDiscard, m.quitPending = false, false, false
	m.problem, m.status = "", ""
}

func (m *model) confirmQuit() {
	m.confirmDiscard, m.quitPending = true, true
	m.closeSettings()
	m.switchWindow(m.settings.Compact, nil)
}

func (m *model) handleKey(window *app.Window, event gfx.KeyEvent) gfx.EventResult {
	if event.Key != gfx.KeyEscape || m.restoring || window == nil {
		return gfx.EventResult{}
	}
	if m.draft != nil && m.draft.fileWork == savingTask && m.settingsDraft == nil {
		return gfx.EventResult{Handled: true}
	}
	switch {
	case m.settingsDraft != nil && m.settingsDraft.shortcut.action != noShortcut:
		m.cancelShortcutRecording(m.settingsDraft)
	case m.updateCheck != nil && m.updateCheck.dialog:
		m.updateCheck.dismissDialog()
	case m.quick != nil:
		m.quick = nil
	case m.restore != nil:
		m.restore.Close()
		m.restore = nil
	case m.settingsDraft != nil && m.settingsDraft.categoryDialog:
		m.settingsDraft.categoryDialog = false
	case m.settingsDraft != nil && m.settingsDraft.stageEditor.open:
		m.settingsDraft.stageEditor.open = false
	case m.settingsDraft != nil:
		m.requestCloseSettings()
	case m.draft != nil && m.draft.imageViewer != nil:
		m.closeAttachmentImage(m.draft)
	case m.draft != nil && m.draft.aiSetup:
		m.draft.aiSetup, m.draft.aiPending = false, nil
	case m.confirmDelete || m.confirmDiscard:
		m.confirmDelete, m.confirmDiscard, m.quitPending = false, false, false
	case m.draft != nil:
		m.closeDraft()
	default:
		if window != m.workbench || m.tab != "项目" || !m.closeProjectPage() {
			m.hideWorkspace(window == m.panel)
		}
	}
	m.repaint()
	return gfx.EventResult{Handled: true, Repaint: true}
}

const taskHeaderHeight = 52

func taskPrimaryButton(c ui.C, label string, icon gfx.Icon) ui.Box {
	return ui.Button(c, label).Icon(icon).Size(108, 34).Shrink(0).PadX(10).Radius(9)
}

func (m *model) taskView(c ui.C, compact bool) {
	form := m.draft
	task := &form.task
	ui.Column(c).FillWidth().Grow(1).MinHeight(0).Pad(12).Gap(10).Children(func() {
		ui.Row(c.Part("heading")).FillWidth().Height(taskHeaderHeight).Items(ui.Center).Gap(8).Children(func() {
			if ui.Button(c, "返回").Icon(backIcon).IconOnly().Ghost().Size(34, 34).
				Disabled(form.fileWork != "").Tooltip("返回待办").Clicked() {
				m.closeDraft()
			}
			title := "新建任务"
			if task.ID != 0 {
				title = "编辑任务"
			}
			if task.ParentID != 0 {
				if task.ID == 0 {
					title = "新建子任务"
				} else {
					title = "编辑子任务"
				}
			}
			ui.Text(c, title).Grow(1).Bold().FontSize(18)
			if taskPrimaryButton(c.Part("save"), "保存任务", checkIcon).Disabled(form.aiRunning != nil || form.fileWork != "").Clicked() {
				c.After(func() { m.saveTask(form) })
			}
		})
		if form.fileWork != "" {
			ui.Text(c.Part("file-progress"), form.fileWork).Color(m.theme.Ring)
		}
		if form.fileWork == savingTask {
			return
		}
		if !compact {
			ui.Flow(c.Key("sections")).FillWidth().Gap(4).Children(func() {
				for _, section := range []string{"内容", "排期", "步骤", "子任务", "附件", "状态"} {
					if section == "状态" && task.ID == 0 {
						continue
					}
					if section == "子任务" && (task.ID == 0 || task.ProjectFollowUp) {
						continue
					}
					label := section
					switch section {
					case "步骤":
						if count := len(task.Steps); count > 0 {
							label = fmt.Sprintf("步骤 %d", count)
						}
					case "附件":
						if count := len(task.Attachments); count > 0 {
							label = fmt.Sprintf("附件 %d", count)
						}
					}
					button := ui.Button(c.Key(section), label).Outline().Height(34).PadX(10).Radius(8)
					if form.section == section {
						button.Secondary()
					}
					if button.Clicked() {
						form.section = section
					}
				}
			})
		}
		if m.confirmDiscard {
			m.taskConfirmation(c.Key("discard"), "当前草稿有未保存的内容", "放弃草稿", func() {
				quit := m.quitPending
				m.dismissDraft()
				if quit {
					m.application.Quit()
				}
			}, func() { m.confirmDiscard, m.quitPending = false, false })
		}
		if m.confirmDelete {
			m.taskConfirmation(c.Key("delete"), "将任务、步骤和附件移入回收站？", "确认删除", func() {
				m.deleteTask(task.ID)
			}, func() { m.confirmDelete = false })
		}
		ui.Scroll(c.Key(form.section)).Grow(1).MinHeight(0).FillWidth().Gap(10).Scrollbars().Children(func() {
			if compact {
				m.compactTaskFields(c.Key(form.section), form)
				return
			}
			switch form.section {
			case "排期":
				if task.ID == 0 && form.slotOpen {
					m.taskTextArea(c.Part("title"), form, taskTitleField, "标题", "需要做什么？", 48)
				}
				m.taskSchedule(c.Key("schedule"), form)
			case "步骤":
				m.formSection(c.Key("steps"), "任务步骤", func() { m.stepsView(c, form) })
			case "子任务":
				m.subtasksView(c.Part("subtasks"), form)
			case "附件":
				m.formSection(c.Key("attachments"), "任务附件", func() {
					m.attachmentUpload(c.Part("upload"), form)
					m.attachmentsView(c, form)
				})
			case "状态":
				m.taskStateView(c.Key("status"), *task)
			default:
				m.formSection(c.Key("details"), "任务内容", func() {
					ui.Text(c, "标题").Muted().FontSize(12)
					m.taskTextArea(c.Part("title"), form, taskTitleField, "标题", "需要做什么？", 48)
					m.quickEntryView(c.Part("quick-entry"), form)
					ui.Text(c, "来源").Muted().FontSize(12)
					m.taskTextArea(c.Part("source"), form, taskSourceField, "来源", "例如邮件或会议", 40)
					m.taskCategoryField(c.Part("category"), task)
					m.projectTaskFields(c.Part("project"), form)
					if task.ProjectFollowUp {
						m.formDateField(c.Part("follow-up"), form, true)
					}
					ui.Text(c, "备注").Muted().FontSize(12)
					m.taskTextArea(c.Part("notes"), form, taskNotesField, "备注", "补充上下文", 84)
					ui.Row(c).FillWidth().Gap(8).Children(func() {
						if ui.Button(c, "粘贴文字或截图 · "+workspaceShortcut('v')).Outline().Small().Clicked() {
							m.paste(form)
						}
						if ui.Button(c, "AI 智能整理").Icon(sparkleIcon).Secondary().Small().
							Disabled(form.aiRunning != nil || firstTaskPicture(form) < 0).Clicked() {
							c.After(func() { m.organizeAttachedPicture(form) })
						}
					})
					if form.aiOpen {
						m.organizeView(c.Key("ai"), form)
					}
				})
			}
		})
		m.taskAISetupDialog(c.Part("configure-ai"), form)
		if form.imageViewer != nil {
			m.attachmentImageDialog(c.Part("attachment-image"), form)
		}
	})
}

func (m *model) deleteTask(id int64) bool {
	if m.draft != nil && m.draft.fileWork != "" {
		return false
	}
	if !m.report(m.store.TrashTask(id, time.Now()), "") {
		return false
	}
	if m.draft != nil && m.draft.task.ID == id {
		m.dismissDraft()
	}
	if m.reminderTaskID == id {
		m.reminderTaskID = 0
		if m.notification != nil {
			m.notification.Close()
			m.notification = nil
		}
	}
	m.lastTrashedTask = id
	m.report(nil, "任务已移入回收站")
	m.forgetTask(id)
	m.refreshTrashCount()
	m.reschedule()
	return true
}

func (m *model) formSection(c ui.C, name string, content func()) {
	ui.Column(c).FillWidth().Pad(12).Gap(8).Radius(10).Border(1, m.theme.Border).Background(m.theme.Background).Children(func() {
		ui.Text(c, name).Bold().FontSize(15)
		content()
	})
}

func (m *model) formField(c ui.C, label string, value *string, hint string) {
	ui.Column(c.Key(label)).FillWidth().Gap(4).Children(func() {
		ui.Text(c, label).Muted().FontSize(12)
		ui.TextField(c, value, label, hint).FillWidth()
	})
}

func (m *model) formDateField(c ui.C, form *taskForm, reminder bool) {
	label, hint, value := "交付日期", "YYYY-MM-DD", &form.task.Due
	icon := calendarIcon
	if reminder {
		label, hint, value = "提醒时间", "YYYY-MM-DD HH:MM", &form.remindAt
		if form.task.ProjectFollowUp {
			label = "跟进时间"
		}
		icon = clockIcon
	}
	ui.Column(c).FillWidth().MaxWidth(430).Gap(4).Children(func() {
		display := *value
		if display == "" {
			display = hint
		}
		ui.Row(c).FillWidth().Gap(5).Items(ui.Center).Children(func() {
			valueClicked := ui.Button(c.Key("value"), display).Icon(icon).Outline().Height(38).Grow(1).MinWidth(0).Tooltip("设置" + label).Clicked()
			openClicked := ui.Button(c.Key("picker"), "设置"+label).Icon(nextIcon).IconOnly().Outline().Size(38, 38).Tooltip("打开" + label + "选择器").Clicked()
			if valueClicked || openClicked {
				task := form.task
				task.ReminderAt = 0
				if at, err := time.ParseInLocation(todo.TimestampLayout, strings.TrimSpace(form.remindAt), time.Local); err == nil {
					task.ReminderAt = at.Unix()
				}
				m.quick = newDateDialog(task, reminder)
				m.quick.draft = form
				m.repaint()
			}
		})
	})
}

func (m *model) taskConfirmation(c ui.C, text, button string, confirm, cancel func()) {
	ui.Column(c).FillWidth().Gap(6).Pad(9).Radius(8).Background(m.theme.Muted).Children(func() {
		ui.Text(c, text).Color(m.theme.Danger)
		ui.Row(c).Gap(8).Children(func() {
			if ui.Button(c, "取消").Outline().Small().Clicked() {
				cancel()
			}
			if ui.Button(c, button).Destructive().Small().Clicked() {
				confirm()
			}
		})
	})
}

func repeatLabel(repeat todo.Repeat) string {
	return [...]string{"不重复", "每天", "每周", "工作日（周一至周五）", "指定星期", "每月", "每隔 N 天"}[repeat]
}

func (m *model) saveTask(form *taskForm) {
	if form.fileWork != "" {
		return
	}
	now := time.Now()
	task := form.task
	if task.Repeat == todo.EveryNDays {
		task.RepeatInterval, _ = strconv.Atoi(strings.TrimSpace(form.repeatInterval))
	}
	task.DurationMinutes = 0
	if duration := strings.TrimSpace(form.slotDuration); duration != "" {
		minutes, err := strconv.Atoi(duration)
		if err != nil || minutes < 1 {
			m.fail(errors.New("请填写有效的时段分钟数"))
			return
		}
		task.DurationMinutes = minutes
	}
	reminder := form.remindAt
	if entry, ok := form.quickEntry(now); ok {
		applyQuickEntry(&task, &reminder, entry)
	}
	task.Reminders = []int64{}
	originalTimes := make(map[string]int64, len(form.task.Reminders))
	for _, at := range form.task.Reminders {
		originalTimes[time.Unix(at, 0).In(now.Location()).Format(todo.TimestampLayout)] = at
	}
	for _, value := range append([]string{reminder}, form.otherReminders...) {
		value = strings.TrimSpace(value)
		if value == "" {
			continue
		}
		if at, ok := originalTimes[value]; ok {
			task.Reminders = append(task.Reminders, at)
			continue
		}
		at, err := time.ParseInLocation(todo.TimestampLayout, value, now.Location())
		if err != nil {
			m.fail(errors.New("提醒时间格式应为 YYYY-MM-DD HH:MM"))
			return
		}
		task.Reminders = append(task.Reminders, at.Unix())
	}
	if m.application != nil {
		task.Steps, task.Attachments = slices.Clone(task.Steps), slices.Clone(task.Attachments)
		form.fileWork = savingTask
		m.repaint()
		m.workers.Go(func() {
			id, err := m.store.Save(task, now)
			m.application.Post(func() { m.finishTaskSave(form, task, id, err) })
		})
		return
	}
	id, err := m.store.Save(task, now)
	m.finishTaskSave(form, task, id, err)
}

func (m *model) finishTaskSave(form *taskForm, task todo.Task, id int64, err error) {
	form.fileWork = ""
	if m.draft != form {
		if err == nil {
			m.refreshTask(id)
			m.reschedule()
		}
		return
	}
	if err != nil {
		m.quitPending = false
		m.fail(err)
		return
	}
	m.reactToAction(taskSaveReaction(form.original, task))
	quit := m.quitPending
	m.dismissDraft()
	m.report(nil, "已保存任务")
	m.refreshTask(id)
	m.reschedule()
	if quit {
		m.application.Quit()
	}
}

func (m *model) taskStateView(c ui.C, task todo.Task) {
	m.formSection(c.Part("workflow"), "当前状态", func() {
		ui.Row(c.Part("state")).Items(ui.Center).Gap(8).Children(func() {
			m.taskStateBadge(c.Part("badge"), task.State)
			if label := m.taskStateLabel(task); label != stateLabel(task.State) {
				ui.Text(c, label).FontSize(14)
			}
		})
		ui.Grid(c.Part("actions"), 113).FillWidth().Gap(8).Children(func() {
			for index, action := range m.taskActions(task) {
				button := ui.Button(c.Key(action.label), action.label).Outline().Height(38).Radius(8)
				if index == 0 && !task.Archived {
					button.Secondary()
				}
				if button.Clicked() {
					c.After(action.run)
				}
			}
			if !task.Archived && task.State != todo.Done && task.ReminderAt != 0 &&
				ui.Button(c, "稍后提醒").Icon(clockIcon).Outline().Height(38).Clicked() {
				c.After(func() { m.snooze(task.ID) })
			}
		})
	})
	m.formSection(c.Part("delete"), "删除任务", func() {
		if ui.Button(c, "删除任务…").DestructiveOutline().Height(38).Clicked() {
			m.confirmDelete = true
		}
	})
}

func (m *model) archiveTask(task todo.Task, value bool) {
	if m.report(m.store.Archive(task.ID, value), "已更新归档状态") {
		if m.draft != nil && m.draft.task.ID == task.ID {
			m.draft.task.Archived = value
		}
		m.refreshTask(task.ID)
		m.reschedule()
	}
}

func (m *model) stepsView(c ui.C, form *taskForm) {
	remove := -1
	for i := range form.task.Steps {
		step := &form.task.Steps[i]
		row := c.KeyInt(i)
		ui.Row(row).FillWidth().Gap(7).Items(ui.Center).Children(func() {
			ui.Checkbox(row, &step.Done, "完成步骤").Small()
			ui.TextField(row, &step.Title, "步骤名称", "步骤内容").Grow(1).MinWidth(60)
			if ui.Button(row, "移除").Outline().Small().Clicked() {
				remove = i
			}
		})
	}
	if remove >= 0 {
		form.task.Steps = slices.Delete(form.task.Steps, remove, remove+1)
	}
	if ui.Button(c, "添加步骤").Outline().Small().Clicked() {
		form.task.Steps = append(form.task.Steps, todo.Step{Position: unsavedStepPosition})
	}
}

func (m *model) subtasksView(c ui.C, form *taskForm) {
	task := form.task
	if task.ProjectFollowUp {
		return
	}
	if task.ParentID != 0 {
		for _, parent := range m.tasks {
			if parent.ID == task.ParentID {
				if ui.Button(c, "查看父任务 · "+parent.Title).Ghost().Small().Clicked() {
					c.After(func() {
						if m.openTask(parent.ID) {
							m.draft.section = "子任务"
						}
					})
				}
				return
			}
		}
		ui.Text(c, "父任务已移入回收站").Muted()
		return
	}
	if task.ID == 0 {
		return
	}
	m.formSection(c, "子任务", func() {
		found := false
		for _, child := range m.tasks {
			if child.ParentID != task.ID {
				continue
			}
			found = true
			row := c.KeyInt(int(child.ID))
			ui.Row(row).FillWidth().Items(ui.Center).Gap(8).Children(func() {
				m.taskStateBadge(row.Part("state"), child.State)
				if ui.Button(row.Part("open"), child.Title).Ghost().Small().Grow(1).MinWidth(0).Clicked() {
					c.After(func() { m.openTask(child.ID) })
				}
				if child.Due != "" {
					ui.Text(row.Part("due"), child.Due).Muted().FontSize(12)
				}
			})
		}
		if !found {
			ui.Text(c, "暂无子任务").Muted().FontSize(12)
		}
		if ui.Button(c.Part("add"), "添加子任务").Icon(addIcon).Outline().Small().Clicked() {
			c.After(func() {
				if form.dirty() {
					m.fail(errors.New("请先保存当前任务的修改"))
					return
				}
				m.dismissDraft()
				m.newTask()
				if m.draft != nil {
					child := todo.Task{ParentID: task.ID, ProjectID: task.ProjectID, ProjectPhaseID: task.ProjectPhaseID, CategoryID: task.CategoryID}
					m.draft.task, m.draft.original = child, child
				}
			})
		}
	})
}

func (m *model) chooseAttachments(form *taskForm) {
	if form.fileWork != "" {
		return
	}
	paths, err := app.OpenFiles(app.OpenFileOptions{Title: "选择附件", AllowMultiple: true})
	if err == nil {
		m.addPaths(form, paths, false)
	} else if !errors.Is(err, app.ErrCanceled) {
		m.fail(err)
	}
}

func (m *model) readAttachment(id int64, attachment todo.Attachment) (todo.Attachment, bool) {
	if attachment.ID == 0 {
		return attachment, true
	}
	item, err := m.store.Attachment(id, attachment.ID)
	return item, m.report(err, "")
}

func (m *model) saveAttachment(form *taskForm, attachment todo.Attachment) {
	if form.fileWork != "" {
		return
	}
	path, err := app.SaveFile(app.SaveFileOptions{Title: "另存附件", SuggestedName: filepath.Base(attachment.Name)})
	if errors.Is(err, app.ErrCanceled) {
		return
	}
	if !m.report(err, "") {
		return
	}
	id := form.task.ID
	export := func() error {
		item := attachment
		var err error
		if attachment.ID != 0 {
			item, err = m.store.Attachment(id, attachment.ID)
		}
		if err != nil {
			return err
		}
		return os.WriteFile(path, item.Data, 0600)
	}
	if m.application == nil {
		m.report(export(), "附件已另存")
		return
	}
	form.fileWork = "正在另存附件…"
	m.repaint()
	m.workers.Go(func() {
		err := export()
		m.application.Post(func() {
			form.fileWork = ""
			m.report(err, "附件已另存")
		})
	})
}

func thumbnail(data []byte) gfx.Bitmap {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || config.Width < 1 || config.Height < 1 || int64(config.Width)*int64(config.Height) > 24_000_000 {
		return gfx.Bitmap{}
	}
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return gfx.Bitmap{}
	}
	scale := min(1.0, 280.0/float64(config.Width), 160.0/float64(config.Height))
	width, height := max(1, int(float64(config.Width)*scale)), max(1, int(float64(config.Height)*scale))
	pixels := make([]byte, width*height*4)
	for y := range height {
		for x := range width {
			original := decoded.At(decoded.Bounds().Min.X+x*config.Width/width, decoded.Bounds().Min.Y+y*config.Height/height)
			r, g, b, a := original.RGBA()
			index := (y*width + x) * 4
			pixels[index], pixels[index+1], pixels[index+2], pixels[index+3] = byte(b>>8), byte(g>>8), byte(r>>8), byte(a>>8)
		}
	}
	return gfx.Bitmap{Width: width, Height: height, Pix: pixels, Stride: width * 4}
}

func (m *model) addAttachment(form *taskForm, name string, data []byte) bool {
	total := int64(len(data))
	for _, item := range form.task.Attachments {
		total += item.Size
	}
	if len(data) > todo.MaxAttachmentBytes || total > todo.MaxTaskAttachmentBytes {
		m.fail(errors.New("单个附件最多 25 MB，每项任务合计最多 100 MB"))
		return false
	}
	form.task.Attachments = append(form.task.Attachments, todo.Attachment{Name: filepath.Base(name), Data: data, Size: int64(len(data))})
	m.repaint()
	return true
}

func (m *model) addPaths(form *taskForm, paths []string, organizePictures bool) {
	if form == nil || form.fileWork != "" {
		return
	}
	remaining := int64(todo.MaxTaskAttachmentBytes)
	for _, file := range form.task.Attachments {
		remaining -= file.Size
	}
	apply := func(files []todo.Attachment, err error) {
		form.fileWork = ""
		if m.draft != form {
			return
		}
		form.task.Attachments = append(form.task.Attachments, files...)
		m.report(err, "")
		if organizePictures {
			m.queuePastedPictures(form, files)
		}
		m.repaint()
	}
	if m.application == nil {
		files, err := readAttachmentPaths(paths, remaining)
		apply(files, err)
		return
	}
	form.fileWork = "正在读取附件…"
	m.repaint()
	paths = slices.Clone(paths)
	m.workers.Go(func() {
		files, err := readAttachmentPaths(paths, remaining)
		m.application.Post(func() { apply(files, err) })
	})
}

func readAttachmentPaths(paths []string, remaining int64) ([]todo.Attachment, error) {
	var files []todo.Attachment
	var problem error
	for _, path := range paths {
		file, err := os.Open(path)
		if err != nil {
			problem = err
			continue
		}
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() || info.Size() > todo.MaxAttachmentBytes {
			file.Close()
			problem = fmt.Errorf("%s 需要是 25 MB 以内的文件", filepath.Base(path))
			continue
		}
		limit := min(int64(todo.MaxAttachmentBytes), remaining)
		if info.Size() > limit {
			file.Close()
			problem = errors.New("单个附件最多 25 MB，每项任务合计最多 100 MB")
			continue
		}
		data := make([]byte, int(info.Size()))
		_, err = io.ReadFull(file, data)
		var extra [1]byte
		if err == nil {
			n, probeErr := file.Read(extra[:])
			switch {
			case n != 0:
				err = fmt.Errorf("读取期间「%s」已变化，请重新添加", info.Name())
			case probeErr != nil && !errors.Is(probeErr, io.EOF):
				err = probeErr
			}
		}
		file.Close()
		if err != nil {
			problem = err
			continue
		}
		remaining -= int64(len(data))
		files = append(files, todo.Attachment{Name: info.Name(), Data: data, Size: int64(len(data))})
	}
	return files, problem
}

func (m *model) handleFileDrop(event gfx.FileDropEvent) gfx.EventResult {
	if m.restoring || m.settingsDraft != nil || m.confirmDiscard || m.confirmDelete {
		return gfx.EventResult{}
	}
	if event.Phase == gfx.FileDropDrop && len(event.Paths) > 0 {
		wasEditing := m.draft != nil
		m.newTask()
		m.addPaths(m.draft, event.Paths, false)
		if !wasEditing {
			m.draft.section = "附件"
		}
	}
	return gfx.EventResult{Handled: true, Repaint: event.Phase == gfx.FileDropDrop}
}

func (m *model) paste(form *taskForm) {
	if m.pasteTaskAttachments(form) {
		return
	}
	value, err := app.ClipboardText()
	if err != nil || strings.TrimSpace(value) == "" {
		m.fail(errors.New("剪贴板中没有可用的文字、截图或文件"))
		return
	}
	pasteText(form, value)
	m.repaint()
}

func (m *model) pasteTaskAttachments(form *taskForm) bool {
	if form.fileWork != "" {
		return true
	}
	first := len(form.task.Attachments)
	if paths, err := app.ClipboardFiles(); err == nil && len(paths) != 0 {
		m.addPaths(form, paths, true)
		return true
	} else if !app.HasClipboardImage() {
		return false
	} else {
		png, err := app.ClipboardImagePNG()
		if err != nil || len(png) == 0 {
			m.fail(errors.New("读取剪贴板图片失败，请重新复制后再试"))
			return true
		}
		name := "截图-" + time.Now().Format("20060102-150405.000") + ".png"
		m.addAttachment(form, name, png)
	}
	m.queuePastedPictures(form, form.task.Attachments[first:])
	return true
}

func (m *model) queuePastedPictures(form *taskForm, files []todo.Attachment) {
	for _, file := range files {
		if file.Size > 0 && isPictureAttachment(file) {
			form.aiPending = append(form.aiPending, taskAIInput{picture: file})
		}
	}
	m.runTaskAI(form)
}

func (m *model) handleWorkspaceShortcut(compact bool, event gfx.KeyEvent) gfx.EventResult {
	if result := m.recordShortcut(event); result.Handled {
		return result
	}
	if event.Modifiers != keymap.Primary ||
		m.restoring || m.settingsDraft != nil || m.quick != nil || m.confirmDiscard || m.confirmDelete ||
		m.draft != nil && (m.draft.aiSetup || m.draft.imageViewer != nil || m.draft.fileWork != "") {
		return gfx.EventResult{}
	}
	if m.draft == nil && strings.EqualFold(event.Text, "f") {
		m.focusTaskSearch = true
		if compact {
			m.panelSearchOpen = true
		} else if m.tab == "项目" || m.filter == "回收站" {
			m.tab, m.filter = "列表", "全部"
		}
		return gfx.EventResult{Handled: true, Repaint: true}
	}
	if !strings.EqualFold(event.Text, "v") {
		return gfx.EventResult{}
	}
	if m.draft == nil {
		if !compact {
			return gfx.EventResult{}
		}
		paths, _ := app.ClipboardFiles()
		if !app.HasClipboardImage() && len(paths) == 0 {
			return gfx.EventResult{}
		}
		m.newTask()
	}
	attached := m.pasteTaskAttachments(m.draft)
	return gfx.EventResult{Handled: attached, Repaint: attached}
}

func workspaceShortcut(key byte) string {
	return (keymap.Chord{Modifiers: keymap.Primary, Char: key}).Label()
}

func (m *model) pasteTaskTextInput(input app.TextInputProvider) app.TextInputProvider {
	return func(ctx app.TextInputContext) *app.TextInput {
		native := input(ctx)
		form := m.draft
		if native == nil || native.Editor == nil || ctx.Secure || form == nil || m.settingsDraft != nil {
			return native
		}
		editor := native.Editor
		target := *native
		target.Editor, target.State = nil, app.TextStateOf(editor)
		target.OnEvent = func(event app.TextEvent) (app.TextState, error) {
			paste := event.Kind == app.TextPaste || event.Kind == app.TextPasteNoText
			if paste && m.draft == form && m.settingsDraft == nil && !m.confirmDiscard && !m.confirmDelete &&
				!form.aiSetup && form.imageViewer == nil && m.pasteTaskAttachments(form) {
				state := app.TextStateOf(editor)
				state.Redraw = true
				return state, nil
			}
			if ctx.ID == form.textFields[taskTitleField] || ctx.ID == form.textFields[taskSourceField] {
				if event.Kind == app.TextCommandEvent && (event.Command == app.TextInsertNewline || event.Command == app.TextInsertLineBreak) {
					return app.TextStateOf(editor), nil
				}
				event.Text = text.SingleLine(event.Text)
			}
			event.Apply(editor)
			return app.TextStateOf(editor), nil
		}
		return &target
	}
}

func pasteText(form *taskForm, value string) {
	value = strings.TrimSpace(value)
	if form.task.Title == "" && form.task.Notes == "" {
		first, rest, _ := strings.Cut(value, "\n")
		if len([]rune(first)) <= 100 {
			form.task.Title, form.task.Notes = strings.TrimSpace(first), strings.TrimSpace(rest)
			return
		}
	}
	if form.task.Notes != "" {
		form.task.Notes += "\n\n"
	}
	form.task.Notes += value
}

func (m *model) captureSelection() {
	if m.captureBusy || m.restoring || m.draft != nil && m.draft.fileWork != "" {
		return
	}
	m.captureBusy = true
	m.workers.Go(func() {
		value, source, err := desktop.SelectedText(m.ctx)
		m.application.Post(func() {
			m.captureBusy = false
			if m.restoring || m.draft != nil && m.draft.fileWork != "" {
				return
			}
			m.closeSettings()
			m.newTask()
			m.switchWindow(true, nil)
			if err != nil || value == "" {
				if runtime.GOOS == "darwin" && err != nil {
					m.fail(err)
					return
				}
				m.report(nil, "当前应用未提供选中文字，可先复制再粘贴")
				return
			}
			pasteText(m.draft, value)
			if source != "" {
				m.draft.task.Source = source
			}
			m.draft.aiOpen = true
			m.report(nil, "已将选中文字加入草稿")
		})
	})
}

func (m *model) organizeView(c ui.C, form *taskForm) {
	ui.Text(c, "发送所选内容到配置的模型服务，结果可编辑。").Muted().FontSize(12)
	ui.TextArea(c, &form.aiText, "待整理内容", "留空时使用草稿中的文字及第一张图片").FillWidth().Height(68)
	label := "发送并整理"
	if form.aiRunning != nil {
		label = "正在整理…"
	}
	if ui.Button(c, label).Outline().Small().Disabled(form.aiRunning != nil).Clicked() {
		m.organize(form)
	}
}

func (m *model) organize(form *taskForm) {
	text := strings.TrimSpace(form.aiText)
	var picture todo.Attachment
	if text == "" {
		text = strings.TrimSpace(form.task.Title + "\n" + form.task.Notes)
		if index := firstTaskPicture(form); index >= 0 {
			picture, _ = m.readAttachment(form.task.ID, form.task.Attachments[index])
		}
	}
	m.extractTask(form, text, picture)
}

func isPictureAttachment(attachment todo.Attachment) bool {
	switch strings.ToLower(filepath.Ext(attachment.Name)) {
	case ".png", ".jpg", ".jpeg", ".webp", ".gif", ".bmp":
		return len(attachment.Data) == 0 || strings.HasPrefix(http.DetectContentType(attachment.Data), "image/")
	default:
		return false
	}
}

func firstTaskPicture(form *taskForm) int {
	return slices.IndexFunc(form.task.Attachments, func(file todo.Attachment) bool {
		return file.Size > 0 && isPictureAttachment(file)
	})
}

func (m *model) organizeAttachedPicture(form *taskForm) {
	if m.draft != form {
		return
	}
	index := firstTaskPicture(form)
	if index < 0 {
		m.fail(errNoTaskPicture)
		return
	}
	if form.aiRunning == nil {
		m.organizePicture(form, form.task.Attachments[index])
	}
}

type taskAIInput struct {
	text    string
	picture todo.Attachment
}

type taskAIRequest struct {
	picture todo.Attachment
	cancel  context.CancelFunc
}

const (
	taskAIProcessing = "AI 正在整理…"
	taskAICompleted  = "整理完成，可修改草稿后保存"
)

var errNoTaskPicture = errors.New("当前没有可整理的文件，请先添加图片")

func sameTaskPicture(a, b todo.Attachment) bool {
	if a.ID != 0 || b.ID != 0 {
		return a.ID != 0 && a.ID == b.ID
	}
	return len(a.Data) != 0 && len(b.Data) != 0 && &a.Data[0] == &b.Data[0]
}

func (m *model) organizePicture(form *taskForm, attachment todo.Attachment) {
	if !slices.ContainsFunc(form.task.Attachments, func(current todo.Attachment) bool {
		return sameTaskPicture(current, attachment)
	}) {
		m.fail(errNoTaskPicture)
		return
	}
	picture, ok := m.readAttachment(form.task.ID, attachment)
	if !ok {
		return
	}
	if len(picture.Data) == 0 || !isPictureAttachment(picture) {
		m.fail(errNoTaskPicture)
		return
	}
	m.extractTask(form, "", picture)
}

func taskAIConfigured(profile todo.AIProfile) bool {
	return organize.IsCLI(profile.Provider) || strings.TrimSpace(profile.Model) != "" && strings.TrimSpace(profile.Endpoint) != ""
}

func (m *model) extractTask(form *taskForm, text string, picture todo.Attachment) {
	if strings.TrimSpace(text) == "" && len(picture.Data) == 0 {
		m.fail(errors.New("请先复制文字或图片，或添加图片附件"))
		return
	}
	form.aiPending = append(form.aiPending, taskAIInput{text, picture})
	m.runTaskAI(form)
}

func (m *model) runTaskAI(form *taskForm) {
	if form.aiRunning != nil || len(form.aiPending) == 0 || m.draft != form {
		return
	}
	profile := m.settings.ModelProfile()
	if !taskAIConfigured(profile) {
		form.aiSetup = true
		m.repaint()
		return
	}
	input := form.aiPending[0]
	form.aiPending = slices.Delete(form.aiPending, 0, 1)
	text, picture := input.text, input.picture.Data
	ctx, cancel := context.WithCancel(m.ctx)
	request := &taskAIRequest{picture: input.picture, cancel: cancel}
	form.aiRunning = request
	m.report(nil, taskAIProcessing)
	m.workers.Go(func() {
		defer cancel()
		config, err := m.configuredAIModel(profile, "", "")
		var result organize.Draft
		if err == nil {
			mime := http.DetectContentType(picture)
			useOCR := len(picture) > organize.MaxImageBytes || mime == "image/gif" || mime == "image/bmp"
			if !useOCR {
				result, err = config.Extract(ctx, text, picture, time.Now())
			}
			if useOCR || len(picture) != 0 && organize.ImageRejected(err) {
				var recognized string
				recognized, err = desktop.OCR(ctx, picture)
				if err == nil {
					result, err = config.Extract(ctx, strings.TrimSpace(text+"\n\n"+recognized), nil, time.Now())
				}
			}
		}
		m.application.Post(func() {
			if m.draft != form || form.aiRunning != request {
				return
			}
			form.aiRunning = nil
			defer m.runTaskAI(form)
			if !m.report(err, taskAICompleted) {
				return
			}
			if form.task.Title == "" {
				form.task.Title = result.Title
			}
			if form.task.Notes == "" {
				form.task.Notes = result.Notes
			}
			if form.task.Source == "" {
				form.task.Source = result.Source
			}
			if form.task.Due == "" {
				form.task.Due = result.Due
			}
			if len(form.task.Steps) == 0 {
				for _, step := range result.Steps {
					form.task.Steps = append(form.task.Steps, todo.Step{Position: unsavedStepPosition, Title: step})
				}
			}
		})
	})
}

func (m *model) taskAISetupDialog(c ui.C, form *taskForm) {
	if ui.Modal(c, &form.aiSetup, "请先配置 AI 模型", ui.ModalSpec{Width: 340}, func() {
		ui.Paragraph(c, "配置后返回当前任务，继续用默认模型整理刚刚提交的内容。", 3).FillWidth().Muted()
	}, func() {
		if ui.Button(c.Part("later"), "稍后").Ghost().Clicked() {
			c.After(func() { form.aiSetup, form.aiPending = false, nil; m.repaint() })
		}
		if ui.Button(c.Part("settings"), "前往 AI 配置").Clicked() {
			c.After(func() {
				form.aiSetup = false
				m.openSettings()
				settings := m.settingsDraft
				settings.aiReturnTask = form
				m.showSettingsSection(settings, settingsAI)
				m.editAIProfile(settings, m.settings.ModelProfile())
			})
		}
	}) {
		form.aiPending = nil
	}
}
