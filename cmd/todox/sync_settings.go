//go:build windows || darwin

package main

import (
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func (m *model) syncSettings(c ui.C) {
	m.settingsCard(c).Children(func() {
		settingsCardHeading(c.Part("heading"), "同步文件夹", "在两台设备选择同一个 OneDrive 或网盘文件夹，再点击立即同步。同步任务、项目和筛选。")
		label := m.syncFolder
		if label == "" {
			label = "未选择同步文件夹"
		}
		ui.Text(c, label).Muted().Ellipsis().EllipsisTooltip(true)
		ui.Flow(c.Part("actions")).FillWidth().Gap(8).Children(func() {
			if settingsAction(c.Part("choose"), "选择文件夹").Disabled(m.backupBusy).Clicked() {
				c.After(func() {
					path, err := app.OpenDirectory(app.OpenDirectoryOptions{Title: "选择 TodoX 同步文件夹", InitialDirectory: m.syncFolder})
					if m.report(err, "") && path != "" {
						m.syncFolder, m.syncResult, m.syncChoice, m.syncConfirm = path, todo.SyncResult{}, "", ""
						m.repaint()
					}
				})
			}
			if settingsAction(c.Part("run"), "立即同步").Disabled(m.syncFolder == "" || m.backupBusy || m.draft != nil).Clicked() {
				c.After(func() { m.runFolderSync(m.syncFolder, "") })
			}
			if m.syncFolder != "" && settingsAction(c.Part("disable"), "关闭同步").Disabled(m.backupBusy).Clicked() {
				c.After(func() { m.runFolderSync("", "") })
			}
		})
		if m.syncResult.Message != "" {
			ui.Wrap(c, m.syncResult.Message).FillWidth().Muted()
		}
		if len(m.syncResult.Heads) > 0 {
			ids := make([]string, 0, len(m.syncResult.Heads))
			labels := make(map[string]string, len(m.syncResult.Heads))
			for _, head := range m.syncResult.Heads {
				ids = append(ids, head.ID)
				labels[head.ID] = head.Time.Local().Format(todo.TimestampLayout) + " · " + head.ID[:6]
			}
			ui.Select(c.Part("choices"), &m.syncChoice, ids, func(id string) string { return labels[id] }).MaxWidth(250).Label("共享版本")
			ui.Flow(c.Part("resolve")).FillWidth().Gap(8).Children(func() {
				if settingsAction(c.Part("accept"), "接收所选版本").Disabled(m.syncChoice == "" || m.backupBusy || m.draft != nil).Clicked() {
					m.syncConfirm = m.syncChoice
				}
				if settingsAction(c.Part("keep"), "以本机为准").Disabled(m.backupBusy || m.draft != nil).Clicked() {
					m.syncConfirm = "local"
				}
			})
		}
		if m.syncConfirm != "" {
			detail := "接收所选版本前会自动备份本机数据。"
			if m.syncConfirm == "local" {
				detail = "使用本机数据生成新的共享版本，其他版本保存在同步文件夹。"
			}
			m.taskConfirmation(c.Part("confirm"), detail, "确认同步", func() { m.runFolderSync(m.syncFolder, m.syncConfirm) }, func() { m.syncConfirm = "" })
		}
	})
}

func (m *model) runFolderSync(folder, choice string) {
	if m.backupBusy || m.draft != nil || m.store == nil {
		return
	}
	m.syncConfirm = ""
	m.restoring, m.backupBusy = true, true
	m.closeBallMenu()
	m.closePreview()
	m.report(nil, "正在同步任务…")
	m.workers.Go(func() {
		result, err := m.store.Sync(m.ctx, folder, choice)
		m.application.Post(func() {
			m.restoring, m.backupBusy = false, false
			if err == nil && strings.TrimSpace(folder) == "" {
				result.Message = "已关闭同步"
			}
			if m.report(err, result.Message) {
				m.syncResult, m.syncChoice = result, ""
				m.undoSchedule, m.schedulingTaskID, m.lastTrashedTask = nil, 0, 0
				m.batchSelection = nil
				m.reminderTaskID = 0
				m.projectPage = projectPage{}
				m.reload()
				m.refreshOpenStorage()
			}
			m.reschedule()
		})
	})
}
