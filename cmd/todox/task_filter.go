//go:build windows || darwin

package main

import (
	"fmt"
	"strings"

	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (m *model) listManagementActions(c ui.C) {
	ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
		filter := ui.Button(c.Part("advanced"), "更多筛选").Outline().Height(30).PadX(8).Tooltip("按项目和交付日期筛选")
		if m.advancedTaskFilterOpen || m.advancedTaskFilter.ProjectID != 0 || m.advancedTaskFilter.Due != "" && m.advancedTaskFilter.Due != todo.DueFilters[0] {
			filter.Secondary()
		}
		if filter.Clicked() {
			m.advancedTaskFilterOpen = !m.advancedTaskFilterOpen
			m.namingTaskFilter = false
		}
		batch := ui.Button(c.Part("batch"), "批量操作").Outline().Height(30).PadX(8)
		if m.batchSelection != nil {
			batch.Secondary()
		}
		if batch.Clicked() {
			if m.batchSelection == nil {
				m.batchSelection = make(map[int64]*bool)
			} else {
				m.batchSelection = nil
			}
		}
	})
}

func (m *model) advancedFilterPanel(c ui.C) {
	filter := &m.advancedTaskFilter
	if filter.Due == "" {
		filter.Due = todo.DueFilters[0]
	}
	focusName := false
	ui.Flow(c).FillWidth().Gap(8).Children(func() {
		projects := []int64{0}
		labels := map[int64]string{0: "全部项目"}
		for _, project := range m.projects {
			projects = append(projects, project.ID)
			labels[project.ID] = project.Name
		}
		if _, exists := labels[filter.ProjectID]; !exists {
			labels[filter.ProjectID] = "已不存在的项目"
		}
		ui.Select(c.Part("project"), &filter.ProjectID, projects, func(id int64) string { return labels[id] }).Width(136).Label("筛选项目")
		ui.Select(c.Part("due"), &filter.Due, todo.DueFilters, func(value string) string { return value }).Width(118).Label("筛选交付日期")
		if ui.Button(c.Part("save-as"), "保存为常用筛选…").Outline().Small().Clicked() {
			m.namingTaskFilter = true
			focusName = true
		}
		if ui.Button(c.Part("clear"), "重置").Ghost().Small().Tooltip("清除项目和交付日期条件").Clicked() {
			m.advancedTaskFilter = todo.TaskFilter{}
			m.namingTaskFilter = false
		}
		for _, saved := range m.savedTaskFilters {
			if saved.Name == filter.Name && ui.Button(c.Part("remove"), "删除筛选").Ghost().Small().Clicked() {
				c.After(func() {
					if m.report(m.store.RemoveTaskFilter(filter.Name), "已删除筛选") {
						m.savedTaskFilters, _ = m.store.SavedTaskFilters()
						filter.Name = ""
					}
				})
			}
		}
	})
	if m.namingTaskFilter {
		ui.Row(c.Part("name-filter")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			name := ui.TextField(c.Part("name"), &filter.Name, "筛选名称", "例如 本周交付").Grow(1).MinWidth(80)
			if focusName {
				name.RequestFocus()
			}
			if ui.Button(c.Part("save"), "保存到侧栏").Outline().Small().Disabled(strings.TrimSpace(filter.Name) == "").Clicked() {
				c.After(func() {
					filter.Name = strings.TrimSpace(filter.Name)
					filter.Status, filter.CategoryID = m.filter, m.categoryFilter
					if m.report(m.store.SaveTaskFilter(*filter), "已保存筛选") {
						m.savedTaskFilters, _ = m.store.SavedTaskFilters()
						m.namingTaskFilter = false
					}
				})
			}
			if ui.Button(c.Part("cancel"), "取消").Ghost().Small().Clicked() {
				m.namingTaskFilter = false
			}
		})
	}
}

func (m *model) activeTaskFilters(c ui.C) {
	filter := m.advancedTaskFilter
	var labels []string
	if filter.ProjectID != 0 {
		name := m.project(filter.ProjectID).Name
		if name == "" {
			name = "已不存在的项目"
		}
		labels = append(labels, name)
	}
	if filter.Due != "" && filter.Due != todo.DueFilters[0] {
		labels = append(labels, filter.Due)
	}
	if len(labels) == 0 {
		return
	}
	ui.Flow(c).FillWidth().Gap(6).Items(ui.Center).Children(func() {
		for _, label := range labels {
			ui.Text(c.Key(label), label).PadX(8).PadY(3).Radius(6).Background(m.theme.Secondary).FontSize(12)
		}
		if ui.Button(c.Part("clear"), "清除筛选").Ghost().Height(28).Clicked() {
			m.advancedTaskFilter = todo.TaskFilter{}
		}
	})
}

func (m *model) batchTaskPanel(c ui.C, tasks []todo.Task) {
	ids := make([]int64, 0, len(m.batchSelection))
	for _, task := range tasks {
		if selected := m.batchSelection[task.ID]; selected != nil && *selected {
			ids = append(ids, task.ID)
		}
	}
	apply := func(action, message string) {
		if m.report(m.store.ApplyTaskBatch(ids, action, strings.TrimSpace(m.batchDue), m.batchCategory), message) {
			m.batchSelection = nil
			m.reload()
			m.reschedule()
		}
	}
	ui.Column(c).FillWidth().Gap(6).Pad(8).Background(m.theme.Card).Radius(8).Children(func() {
		ui.Row(c.Part("selection")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("已选 %d 项", len(ids)))
			if ui.Button(c.Part("select-all"), "全选当前结果").Ghost().Small().Clicked() {
				for _, task := range tasks {
					if selected := m.batchSelection[task.ID]; selected != nil {
						*selected = true
					} else {
						selected := true
						m.batchSelection[task.ID] = &selected
					}
				}
			}
			if ui.Button(c.Part("archive"), "归档所选").Outline().Small().Disabled(len(ids) == 0).Clicked() {
				c.After(func() { apply("archive", "已批量归档") })
			}
		})
		ui.Flow(c.Part("changes")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			ui.TextField(c.Part("date"), &m.batchDue, "交付日期", "YYYY-MM-DD").Width(128)
			if ui.Button(c.Part("pick-date"), "选择交付日期").Icon(calendarIcon).IconOnly().Ghost().Size(30, 30).Tooltip("选择交付日期").Clicked() {
				c.After(func() {
					dialog := newDateDialog(todo.Task{Due: m.batchDue}, false)
					dialog.onDate = func(date string) { m.batchDue = date }
					m.quick = dialog
					m.repaint()
				})
			}
			if ui.Button(c.Part("schedule"), "改交付日").Outline().Small().Disabled(len(ids) == 0).Clicked() {
				c.After(func() { apply("schedule", "已批量改期，保留原提醒") })
			}
			m.categorySelect(c.Part("category"), &m.batchCategory, "未分类").Width(106)
			if ui.Button(c.Part("set-category"), "换分类").Outline().Small().Disabled(len(ids) == 0).Clicked() {
				c.After(func() { apply("category", "已批量更换分类") })
			}
		})
	})
}
