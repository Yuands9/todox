//go:build windows || darwin

package main

import (
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (m *model) category(id int64) todo.Category {
	for _, category := range m.categories {
		if category.ID == id {
			return category
		}
	}
	return todo.Category{}
}

func (m *model) categorySelect(c ui.C, value *int64, empty string) ui.Box {
	ids := make([]int64, 1, len(m.categories)+1)
	for _, category := range m.categories {
		ids = append(ids, category.ID)
	}
	return ui.Select(c, value, ids, func(id int64) string {
		if id == 0 {
			return empty
		}
		return m.category(id).Name
	}).Label("任务分类").Radius(8)
}

func (m *model) taskCategoryField(c ui.C, task *todo.Task) {
	ui.Column(c).FillWidth().Gap(4).Children(func() {
		ui.Text(c, "任务分类").Muted().FontSize(12)
		ui.Row(c.Part("choice")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			if category := m.category(task.CategoryID); category.ID != 0 {
				categoryDot(c.Part("current"), category.Color, 11)
			}
			m.categorySelect(c.Part("select"), &task.CategoryID, "未分类").Grow(1).MinWidth(0).Height(36)
		})
	})
}

func categoryDot(c ui.C, color uint32, size float32) {
	ui.Row(c).Size(size, size).Shrink(0).Radius(size / 2).Background(gfx.RGB24(color))
}

func (m *model) categorySettings(c ui.C, form *settingsForm) {
	m.settingsCard(c.Part("data")).MinHeight(0).Shrink(1).Children(func() {
		if len(m.categories) > 0 {
			m.categorySettingsList(c.Part("list"), form)
		} else {
			ui.Text(c.Part("empty"), "还没有任务分类").Muted()
		}
	})
	if !form.categoryDialog {
		return
	}
	if category := m.category(form.categoryDelete); category.ID != 0 {
		spec := ui.ModalSpec{Width: settingsListDialogWidth, Description: "此分类下的任务会保留，并改为未分类。"}
		ui.Modal(c.Part("confirm"), &form.categoryDialog, "删除「"+category.Name+"」？", spec, func() {
			if form.categoryProblem != "" {
				ui.Text(c.Part("error"), form.categoryProblem).Color(m.theme.Danger)
			}
		}, func() {
			if ui.Button(c.Part("cancel"), "取消").Outline().Height(34).Clicked() {
				form.categoryDialog = false
			}
			if ui.Button(c.Part("delete"), "删除分类").Destructive().Height(34).Clicked() {
				c.After(func() { m.removeCategory(form, category.ID) })
			}
		})
		return
	}
	if category := form.categoryEdit; category != nil {
		title := "编辑分类"
		if category.ID == 0 {
			title = "新增分类"
		}
		ui.Modal(c.Part("editor"), &form.categoryDialog, title, ui.ModalSpec{Width: settingsListDialogWidth}, func() {
			m.formField(c.Part("name"), "分类名称", &category.Name, "1 至 24 个字符")
			ui.Text(c.Part("color-label"), "分类颜色").FontSize(12).Muted()
			ui.Grid(c.Part("colors"), 34).MaxWidth(314).FillWidth().Gap(6).Children(func() {
				for _, option := range todo.CategoryColors() {
					swatch := c.Part("color").KeyInt(int(option.Color))
					selected := category.Color == option.Color
					button := ui.Row(swatch).FillWidth().Height(34).Center().Radius(8).Border(1, m.theme.Border).
						HitWith(ui.ID(swatch), option.Name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).Tooltip(option.Name).
						Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring))
					if selected {
						button.Background(m.theme.Secondary).Border(2, m.theme.Ring)
					}
					button.Children(func() { categoryDot(swatch, option.Color, 15) })
					if button.Clicked() {
						category.Color = option.Color
					}
				}
			})
			if form.categoryProblem != "" {
				ui.Text(c.Part("error"), form.categoryProblem).Color(m.theme.Danger)
			}
		}, func() {
			if ui.Button(c.Part("cancel"), "取消").Outline().Height(34).Clicked() {
				form.categoryDialog = false
			}
			if ui.Button(c.Part("save"), "保存分类").Icon(checkIcon).Height(34).Clicked() {
				c.After(func() {
					if _, err := m.store.SaveCategory(*category); err != nil {
						form.categoryProblem = err.Error()
						m.fail(err)
						return
					}
					form.categoryDialog = false
					m.report(nil, "已保存分类")
					m.reload()
				})
			}
		})
	}
}

func (m *model) categorySettingsList(c ui.C, form *settingsForm) {
	categories := m.categories
	list := &form.categoryList
	list.Handle = c.Canvas().Tree().Feature("todox-category-reorder")
	list.Label = func(index int) string { return categories[index].Name }
	list.Reorder = func(rows []int, to int) {
		if len(rows) != 1 {
			return
		}
		var beforeID int64
		if to < len(categories) {
			beforeID = categories[to].ID
		}
		m.refreshCategorySidebar(m.store.MoveCategory(categories[rows[0]].ID, beforeID), "已保存分类顺序")
	}
	m.settingsListRows(c, list, len(categories), "任务分类列表", func(item ui.ListRow) {
		category := categories[item.Index]
		row := item.C
		categoryDot(row.Part("color"), category.Color, 10)
		name := ui.Text(row.Part("name"), category.Name).Grow(1).MinWidth(0).Ellipsis().EllipsisTooltip(true)
		if category.Hidden {
			name.Muted()
		}
		if settingsListAction(row.Part("edit"), "编辑 "+category.Name, "编辑分类", settingsEditIcon).Clicked() {
			form.categoryEdit, form.categoryDelete = &category, 0
			form.categoryDialog, form.categoryProblem = true, ""
		}
		if settingsListAction(row.Part("delete"), "删除 "+category.Name, "删除分类", trashIcon).Clicked() {
			form.categoryEdit, form.categoryDelete = nil, category.ID
			form.categoryDialog, form.categoryProblem = true, ""
		}
		icon, action := eyeIcon, "从侧栏隐藏"
		if category.Hidden {
			icon, action = eyeOffIcon, "在侧栏显示"
		}
		if settingsListAction(row.Part("visibility"), action+" "+category.Name, action, icon).Clicked() {
			c.After(func() {
				message := "已从侧栏隐藏分类"
				if category.Hidden {
					message = "已在侧栏显示分类"
				}
				m.refreshCategorySidebar(m.store.SetCategoryHidden(category.ID, !category.Hidden), message)
			})
		}
		m.settingsListGrip(row.Part("grip"), list.Handle.At(item.Index), category.Name, len(categories) < 2)
	})
}

func (m *model) refreshCategorySidebar(err error, message string) {
	if err != nil {
		m.fail(err)
		return
	}
	categories, err := m.store.Categories()
	if err != nil {
		m.fail(err)
		return
	}
	m.categories = categories
	m.report(nil, message)
}

func (m *model) removeCategory(form *settingsForm, id int64) {
	if err := m.store.DeleteCategory(id); err != nil {
		form.categoryProblem = err.Error()
		m.fail(err)
		return
	}
	form.categoryDialog = false
	if draft := m.draft; draft != nil {
		if draft.task.CategoryID == id {
			draft.task.CategoryID = 0
		}
		if draft.original.CategoryID == id {
			draft.original.CategoryID = 0
		}
	}
	m.report(nil, "已删除分类")
	m.reload()
}
