//go:build windows || darwin

package main

import (
	"slices"
	"strings"

	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

type stageSettingsEdit struct {
	index    int
	name     string
	problem  string
	open     bool
	removing bool
}

func (m *model) stageSettings(c ui.C, form *settingsForm) {
	m.settingsCard(c.Part("data")).MinHeight(0).Shrink(1).Children(func() {
		ui.Wrap(c.Part("description"), "阶段用于看板分栏和任务推进。").FillWidth().Muted().FontSize(13)
		m.stageSettingsList(c.Part("list"), form)
	})
	m.stageSettingsDialog(c.Part("dialog"), form)
}

func (m *model) stageSettingsList(c ui.C, form *settingsForm) {
	list := &form.stageList
	list.Handle = c.Canvas().Tree().Feature("todox-stage-reorder")
	stages := m.stages
	list.Label = func(index int) string { return stages[index].Name }
	list.Reorder = func(rows []int, to int) {
		if len(rows) != 1 {
			return
		}
		from := rows[0]
		if from < to {
			to--
		}
		if from == to {
			return
		}
		reordered := slices.Delete(slices.Clone(stages), from, from+1)
		reordered = slices.Insert(reordered, to, stages[from])
		m.saveTaskStages(reordered, "已调整阶段顺序")
	}
	m.settingsListRows(c, list, len(stages), "任务阶段列表", func(item ui.ListRow) {
		stage, row := stages[item.Index], item.C
		single := len(stages) <= 1
		ui.Icon(row.Part("stage"), stepsIcon).Size(14, 14).Shrink(0).Color(m.theme.MutedForeground)
		ui.Text(row.Part("name"), stage.Name).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if settingsListAction(row.Part("edit"), "编辑 "+stage.Name, "编辑阶段", settingsEditIcon).Clicked() {
			form.stageEditor = stageSettingsEdit{index: item.Index, name: stage.Name, open: true}
		}
		if settingsListAction(row.Part("delete"), "删除 "+stage.Name, "删除阶段", trashIcon).Disabled(single).Clicked() {
			form.stageEditor = stageSettingsEdit{index: item.Index, name: stage.Name, open: true, removing: true}
		}
		m.settingsListGrip(row.Part("grip"), list.Handle.At(item.Index), stage.Name, single)
	})
}

func (m *model) stageSettingsDialog(c ui.C, form *settingsForm) {
	edit := &form.stageEditor
	if !edit.open {
		return
	}
	showError := func() {
		if edit.problem != "" {
			ui.Wrap(c.Part("error"), edit.problem).FillWidth().Color(m.theme.Danger)
		}
	}
	if edit.removing {
		spec := ui.ModalSpec{Width: settingsListDialogWidth, Description: "使用该阶段的进行中任务会移到首个阶段。"}
		ui.Modal(c.Part("confirm"), &edit.open, "删除「"+edit.name+"」？", spec, showError, func() {
			if ui.Button(c.Part("cancel"), "取消").Outline().Height(34).Clicked() {
				edit.open = false
			}
			if ui.Button(c.Part("delete"), "删除阶段").Destructive().Height(34).Clicked() {
				c.After(func() {
					stages := slices.Delete(slices.Clone(m.stages), edit.index, edit.index+1)
					edit.problem = m.saveTaskStages(stages, "已删除阶段")
					edit.open = edit.problem != ""
				})
			}
		})
		return
	}
	title := "编辑阶段"
	if edit.index < 0 {
		title = "新增阶段"
	}
	ui.Modal(c.Part("editor"), &edit.open, title, ui.ModalSpec{Width: settingsListDialogWidth}, func() {
		m.formField(c.Part("name"), "阶段名称", &edit.name, "1 至 30 个字符")
		showError()
	}, func() {
		if ui.Button(c.Part("cancel"), "取消").Outline().Height(34).Clicked() {
			edit.open = false
		}
		name := strings.TrimSpace(edit.name)
		if ui.Button(c.Part("apply"), "确定").Icon(checkIcon).Height(34).Disabled(name == "").Clicked() {
			c.After(func() {
				stages := slices.Clone(m.stages)
				if edit.index < 0 {
					stages = append(stages, todo.Stage{Name: name})
				} else {
					stages[edit.index].Name = name
				}
				edit.problem = m.saveTaskStages(stages, "已保存阶段")
				edit.open = edit.problem != ""
			})
		}
	})
}

func (m *model) saveTaskStages(stages []todo.Stage, message string) string {
	err := m.store.SaveStages(stages)
	if !m.report(err, message) {
		return err.Error()
	}
	m.reload()
	return ""
}
