//go:build windows || darwin

package main

import "github.com/vivaui/viva/ui"

func (m *model) reloadTrash() {
	tasks, err := m.store.TrashedTasks()
	if m.report(err, "") {
		m.trash = tasks
		m.trashCount = len(tasks)
	}
	m.repaint()
}

func (m *model) refreshTrashCount() {
	count, err := m.store.TrashCount()
	if m.report(err, "") {
		m.trashCount = count
	}
}

func (m *model) restoreTrashTask(id int64) {
	if !m.report(m.store.RestoreTask(id), "已恢复任务") {
		return
	}
	if m.lastTrashedTask == id {
		m.lastTrashedTask = 0
	}
	m.refreshTask(id)
	m.reloadTrash()
	m.reschedule()
}

func (m *model) trashList(c ui.C) {
	m.listHeading(c.Part("heading"), "回收站", len(m.trash))
	if len(m.trash) == 0 {
		ui.Text(c.Part("empty"), "回收站为空").Muted()
		return
	}
	ui.Scroll(c.Part("tasks")).FillWidth().Grow(1).MinHeight(0).Gap(6).Scrollbars().Children(func() {
		for _, task := range m.trash {
			row := c.KeyInt(int(task.ID))
			if m.purgeTaskID == task.ID {
				m.taskConfirmation(row, "永久删除「"+task.Title+"」及其附件？", "永久删除", func() {
					if m.report(m.store.PurgeTask(task.ID), "已永久删除任务") {
						if m.lastTrashedTask == task.ID {
							m.lastTrashedTask = 0
						}
						m.purgeTaskID = 0
						m.reload()
					}
				}, func() { m.purgeTaskID = 0 })
				continue
			}
			ui.Row(row).FillWidth().MinHeight(44).PadX(10).Items(ui.Center).Gap(8).Background(m.theme.Card).Radius(8).Children(func() {
				ui.Text(row.Part("title"), task.Title).Grow(1).MinWidth(0).Ellipsis()
				if ui.Button(row.Part("restore"), "恢复任务").Outline().Small().Clicked() {
					c.After(func() { m.restoreTrashTask(task.ID) })
				}
				if ui.Button(row.Part("purge"), "永久删除…").Ghost().Small().Clicked() {
					m.purgeTaskID = task.ID
				}
			})
		}
	})
}
