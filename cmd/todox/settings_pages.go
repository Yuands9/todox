//go:build windows || darwin

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

type storageUsage struct {
	todo.StorageDetails
	ready   bool
	loading bool
	problem string
}

func (m *model) loadStorageUsage(form *settingsForm) {
	if m.store == nil || form.storage.loading {
		return
	}
	apply := func(details todo.StorageDetails, err error) {
		form.storage = storageUsage{ready: true, StorageDetails: details}
		if err != nil {
			form.storage.problem = err.Error()
		}
		m.repaint()
	}
	if m.application == nil {
		details, err := m.store.StorageDetails()
		apply(details, err)
		return
	}
	form.storage.loading = true
	m.repaint()
	m.workers.Go(func() {
		details, err := m.store.StorageDetails()
		m.application.Post(func() { apply(details, err) })
	})
}

func (m *model) refreshOpenStorage() {
	if form := m.settingsDraft; form != nil && form.section == settingsStorage {
		m.loadStorageUsage(form)
	}
}

func storageSize(size int64) string {
	switch {
	case size >= 1<<30:
		return fmt.Sprintf("%.1f GiB", float64(size)/(1<<30))
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MiB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KiB", float64(size)/(1<<10))
	default:
		return fmt.Sprintf("%d B", size)
	}
}

func (m *model) storageSettings(c ui.C, form *settingsForm, compact bool) {
	usage := form.storage
	dir := ""
	if m.store != nil {
		dir = m.store.Dir
	}
	total := usage.Database + usage.Backups
	size := "—"
	if usage.ready {
		size = storageSize(total)
	}
	if usage.loading && !usage.ready {
		size = "正在统计…"
	}
	m.settingsCard(c.Part("usage")).Children(func() {
		ui.Row(c.Part("usage-heading")).FillWidth().Items(ui.Center).Gap(6).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, "TodoX 本地占用").FontSize(12).Muted()
				ui.Text(c, size).FontSize(22).Bold()
			})
			if settingsAction(c, "刷新占用").Icon(refreshIcon).Disabled(dir == "" || m.backupBusy || m.restoring || usage.loading).Clicked() {
				c.After(func() { m.loadStorageUsage(form) })
			}
		})
		if total > 0 {
			ui.Row(c.Part("usage-bar")).FillWidth().Height(7).Radius(4).Clip().Children(func() {
				if usage.Database > 0 {
					ui.Row(c.Part("db-segment")).Grow(float32(float64(usage.Database) / float64(total))).FillHeight().Background(m.theme.Ring)
				}
				if usage.Backups > 0 {
					ui.Row(c.Part("backup-segment")).Grow(float32(float64(usage.Backups) / float64(total))).FillHeight().Background(m.theme.Success)
				}
			})
		}
		ui.Grid(c.Part("usage-legend"), 126).FillWidth().Gap(8).Children(func() {
			ui.Text(c.Part("db"), "应用数据 "+storageSize(usage.Database)).FontSize(12).Color(m.theme.Ring)
			ui.Text(c.Part("attachments"), "其中附件 "+storageSize(usage.Attachments)).FontSize(12).Muted()
			ui.Text(c.Part("backup"), "本地备份 "+storageSize(usage.Backups)).FontSize(12).Color(m.theme.Success)
			ui.Text(c.Part("reclaim"), "可回收 "+storageSize(usage.Reclaimable)).FontSize(12).Muted()
		})
		if usage.problem != "" {
			ui.Wrap(c, "存储统计不完整："+usage.problem).FillWidth().FontSize(12).Color(m.theme.Danger)
		}
	})
	m.settingRow(c.Part("compact-storage"), "整理空间", "回收任务库中删除内容后留下的空闲空间。整理时需要额外的磁盘空间。", compact, func() {
		if settingsAction(c, "整理空间").Disabled(m.backupBusy || m.restoring || usage.Reclaimable == 0).Clicked() {
			c.After(m.compactStorage)
		}
	})
	if usage.SyncFolder != "" {
		m.settingsCard(c.Part("sync-history")).Children(func() {
			ui.Row(c.Part("summary")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
				settingsCardHeading(c.Part("sync-usage"), "同步文件占用 "+storageSize(usage.SyncHistory), usage.SyncFolder)
				if settingsAction(c.Part("compact-sync"), "整理同步历史…").Disabled(m.backupBusy || usage.loading || usage.SyncHistory == 0 || m.draft != nil).Clicked() {
					form.confirmSyncHistory = true
				}
			})
			if form.confirmSyncHistory {
				detail := fmt.Sprintf("保留最近 %d 层同步快照，其余快照仅保留版本关系。整理后无法从旧快照恢复数据。", todo.SyncHistoryKeep)
				m.taskConfirmation(c.Part("confirm"), detail, "整理同步历史", func() {
					form.confirmSyncHistory = false
					m.compactSyncHistory(usage.SyncFolder)
				}, func() { form.confirmSyncHistory = false })
			}
		})
	}
	m.settingRow(c.Part("data"), "应用数据", dir, compact, func() {
		if settingsAction(c, "打开数据目录").Icon(storageIcon).Disabled(dir == "").Clicked() {
			c.After(func() { m.report(app.OpenPath(dir), "") })
		}
	})
	m.settingRow(c.Part("backup"), "备份与恢复", "导出任务、附件和设置。恢复前会生成一份当前数据的备份。", true, func() {
		ui.Flow(c.Part("backup-actions")).FillWidth().Gap(8).Children(func() {
			if settingsAction(c.Part("export"), "导出备份").Icon(downloadIcon).Disabled(m.backupBusy).Clicked() {
				c.After(m.exportBackup)
			}
			if settingsAction(c.Part("restore"), "选择备份恢复").Icon(storageIcon).Disabled(m.backupBusy || m.draft != nil).Clicked() {
				c.After(m.selectRestore)
			}
		})
		if m.restore != nil {
			info := m.restore.Info
			ui.Text(c, fmt.Sprintf("%s · %d 项任务 · %d 个附件", info.CreatedAt.Local().Format(todo.TimestampLayout), info.Tasks, info.Attachments)).Muted()
			m.taskConfirmation(c.Part("restore-confirm"), "恢复会替换任务和设置，并自动备份当前数据。", "确认恢复", m.applyRestore, func() {
				m.restore.Close()
				m.restore = nil
			})
		}
	})
	m.syncSettings(c.Part("sync-folder"))
	m.settingsCard(c.Part("auto-backup")).Children(func() {
		ui.Row(c.Part("auto-backup-heading")).FillWidth().Gap(12).Items(ui.Center).Children(func() {
			ui.Text(c, "自动备份").FontSize(14).Bold().Grow(1).MinWidth(0).Ellipsis()
			unchanged := form.value.AutoBackup == m.settings.AutoBackup && strings.TrimSpace(form.keep) == fmt.Sprint(m.settings.BackupKeep)
			if settingsPrimaryAction(c.Part("save"), "保存备份设置").Icon(checkIcon).Disabled(m.restoring || unchanged).Clicked() {
				c.After(func() { m.saveBackupSettings(form) })
			}
		})
		ui.Wrap(c, "自动把备份保存在数据目录，按设置的数量保留。").FillWidth().FontSize(12).Muted()
		ui.Grid(c.Part("backup-fields"), 136).FillWidth().Gap(8).Children(func() {
			ui.Column(c.Part("interval")).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, "备份频率").FontSize(12).Muted()
				ui.Select(c, &form.value.AutoBackup, []string{"", "daily", "weekly"}, func(value string) string {
					return map[string]string{"": "关闭", "daily": "每天", "weekly": "每周"}[value]
				}).FillWidth().Height(34).Label("备份频率")
			})
			m.numberPicker(c.Part("retention"), "保留备份份数", &form.keep, minBackupCopies, maxBackupCopies)
		})
	})
}

func (m *model) compactSyncHistory(folder string) {
	if m.backupBusy || m.store == nil || m.application == nil || m.draft != nil {
		return
	}
	m.backupBusy = true
	m.report(nil, "正在整理同步历史…")
	m.workers.Go(func() {
		saved, err := m.store.CompactSyncHistory(m.ctx, folder)
		m.application.Post(func() {
			m.backupBusy = false
			message := "没有可整理的同步快照"
			if saved > 0 {
				message = "同步文件已减少 " + storageSize(saved)
			}
			m.report(err, message)
			m.refreshOpenStorage()
		})
	})
}

func (m *model) compactStorage() {
	if m.backupBusy || m.restoring {
		return
	}
	m.backupBusy = true
	m.report(nil, "正在整理任务库…")
	m.workers.Go(func() {
		err := m.store.CompactStorage(m.ctx)
		m.application.Post(func() {
			m.backupBusy = false
			m.report(err, "任务库整理完成")
			m.refreshOpenStorage()
			m.reschedule()
		})
	})
}

func (m *model) saveBackupSettings(form *settingsForm) {
	keep, err := settingInt(form.keep, "备份份数", minBackupCopies, maxBackupCopies)
	if !m.report(err, "") {
		return
	}
	settings := m.settings
	settings.AutoBackup, settings.BackupKeep = form.value.AutoBackup, keep
	if m.report(m.store.SaveSettings(settings), "已保存备份设置") {
		m.settings = settings
		form.keep = fmt.Sprint(keep)
		m.reschedule()
	}
}

func (m *model) aboutSettings(c ui.C, form *settingsForm, compact bool) {
	icon := m.windowIcon()
	arch := runtime.GOARCH
	if arch == "amd64" {
		arch = "x86-64"
	}
	fields := []struct {
		label, value string
		icon         gfx.Icon
	}{
		{"版本", "v" + todoVersion, infoIcon},
		{"运行平台", desktopName + " · " + arch, workbenchIcon},
		{"构建", todoBuild, settingsIcon},
		{"运行时", runtime.Version(), modelIcon},
	}
	m.settingsCard(c.Part("product")).Children(func() {
		ui.Row(c.Part("product-heading")).FillWidth().Gap(12).Items(ui.Center).Children(func() {
			ui.Image(c.Part("logo"), gfx.Bitmap{Pix: icon.RGBA, Width: icon.Size, Height: icon.Size, Stride: icon.Size * 4}).Size(52, 52).Shrink(0)
			ui.Column(c.Part("name")).Grow(1).MinWidth(0).Gap(4).Children(func() {
				ui.Text(c, todoAppName()).FontSize(23).Bold()
				ui.Wrap(c, "个人待办，支持桌面浮球、专注计时和本地备份。").FillWidth().FontSize(13).Muted()
			})
			if !compact {
				m.copyVersionButton(c.Part("copy"), form)
			}
		})
		if compact {
			settingsActions(c.Part("copy-actions")).Children(func() { m.copyVersionButton(c.Part("copy"), form) })
		}
	})
	m.settingsCard(c.Part("version-grid")).Children(func() {
		settingsCardHeading(c.Part("version-title"), "版本信息", "")
		for row := 0; row < len(fields); row += 2 {
			ui.Row(c.KeyInt(row)).FillWidth().Gap(8).Children(func() {
				for _, field := range fields[row : row+2] {
					cell := c.Part("field").Key(field.label)
					ui.Column(cell).Grow(1).Basis(0).MinWidth(0).Pad(10).Gap(4).Background(m.theme.Background).Radius(8).Children(func() {
						ui.Row(cell.Part("label")).Gap(5).Items(ui.Center).Children(func() {
							ui.Icon(cell, field.icon).Size(14, 14).Color(m.theme.MutedForeground)
							ui.Text(cell, field.label).FontSize(12).Muted()
						})
						ui.Wrap(cell, field.value).FillWidth().FontSize(13)
					})
				}
			})
		}
	})
	m.settingRow(c.Part("guide"), "使用说明", "阅读快捷键、任务管理、浮球和备份的使用说明。", compact, func() {
		if settingsLink(c, "打开使用说明").Clicked() {
			c.After(m.openTodoGuide)
		}
	})
	m.settingRow(c.Part("project"), "发布仓库", "版本下载与更新日志。", compact, func() {
		ui.Flow(c.Part("links")).Gap(8).Items(ui.Center).Children(func() {
			if settingsLink(c.Part("github"), "GitHub").Clicked() {
				c.After(func() { m.report(app.OpenURL(todoGitHub), "") })
			}
			if settingsLink(c.Part("cnb"), "CNB").Clicked() {
				c.After(func() { m.report(app.OpenURL(todoCNB), "") })
			}
		})
	})
}

func (m *model) copyVersionButton(c ui.C, form *settingsForm) {
	label := "复制版本信息"
	if form.aboutCopied {
		label = "已复制"
	}
	if settingsAction(c, label).Icon(copyIcon).Clicked() {
		c.After(func() {
			report := fmt.Sprintf("TodoX v%s\n运行平台 %s · %s\n构建 %s\n运行时 %s", todoVersion, desktopName, runtime.GOARCH, todoBuild, runtime.Version())
			form.aboutCopied = m.report(app.SetClipboardText(report), "已复制版本信息")
		})
	}
}

func (m *model) openTodoGuide() {
	exe, err := os.Executable()
	if !m.report(err, "") {
		return
	}
	m.report(app.OpenPath(filepath.Join(filepath.Dir(exe), "README.md")), "")
}
