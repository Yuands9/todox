//go:build windows || darwin

package main

import (
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	uimarkdown "github.com/vivaui/viva/ui/markdown"
	"todox/internal/desktop"
	"todox/internal/organize"
	"todox/internal/todo"
)

const settingsContentWidth = 1020

var zipFilter = []app.FileFilter{{Name: "TodoX 备份", Pattern: "*.zip"}}

type settingsForm struct {
	startupLoaded, startupEnabled     bool
	startupError                      error
	section                           string
	value                             todo.Settings
	stageList                         ui.ListState
	stageEditor                       stageSettingsEdit
	categoryEdit                      *todo.Category
	categoryList                      ui.ListState
	categoryDelete                    int64
	categoryDialog                    bool
	categoryProblem                   string
	focusMinutes, snoozeMinutes, keep string
	query, secret, aiHeaders          ui.Field
	shortcut                          shortcutRecorder
	quietEnabled                      bool
	aiEditing, aiAdvanced             bool
	aiProvidersOpen, aiModelsOpen     bool
	aiDiscard, aiCloseSettings        bool
	aiModels                          []string
	aiProbe                           *aiSettingsProbe
	aiStatus, aiRemove                string
	aiHasSavedKey                     bool
	aiProfile, aiOriginal             todo.AIProfile
	aiReturnTask                      *taskForm
	storage                           storageUsage
	confirmSyncHistory                bool
	expandedRelease                   string
	releaseNotes                      uimarkdown.State
	aboutCopied                       bool
	ballOpacity                       ui.SliderState
	ballOpacityEdited                 bool
	showMoreBallStyles                bool
	ballPreviews                      [2]ballAppearancePreview
}

const (
	settingsGeneral    = "通用"
	settingsAppearance = "外观"
	settingsBall       = "浮球"
	settingsStorage    = "存储管理"
	settingsShortcuts  = "快捷键"
	settingsStages     = "阶段"
	settingsCategories = "分类"
	settingsReminders  = "提醒"
	settingsAI         = "AI"
	settingsUpdate     = "更新"
	settingsAbout      = "关于"
)

var settingSections = []struct {
	name, topics string
	icon         gfx.Icon
}{
	{settingsGeneral, "开机自启、登录启动、任务排序、交付时间、添加时间、加急", settingsIcon},
	{settingsAppearance, "颜色主题、深色、浅色、跟随系统", themeIcon},
	{settingsBall, "显示桌面浮球、找回浮球、浮球位置、透明度、贴边隐藏、材质、眼睛、表情、经典、月白", ballSettingsIcon},
	{settingsStorage, "数据目录、占用空间、导出备份、恢复、自动备份", storageIcon},
	{settingsShortcuts, "快捷键、快速新增、整理选中文字、Ctrl、Alt", shortcutIcon},
	{settingsStages, "任务阶段、进行中、看板、排序", stepsIcon},
	{settingsCategories, "任务分类、颜色、标签、排序、显示、隐藏", categoryIcon},
	{settingsReminders, "任务提醒、稍后提醒、免打扰、番茄钟、专注", clockIcon},
	{settingsAI, "服务商、模型、API Key、密钥、AI 整理", modelIcon},
	{settingsUpdate, "更新下载源、CNB、版本历史、检查更新、自动检查、GitHub、发布", updateAvailableIcon},
	{settingsAbout, "TodoX、版本、构建、运行平台、使用说明", infoIcon},
}

func (m *model) openSettings() {
	if m.restoring {
		return
	}
	m.cancelShortcutRecording(m.settingsDraft)
	form := &settingsForm{section: settingsAppearance, value: m.settings,
		focusMinutes: strconv.Itoa(m.settings.FocusMinutes), snoozeMinutes: strconv.Itoa(m.settings.SnoozeMinutes), keep: strconv.Itoa(m.settings.BackupKeep),
		quietEnabled: m.settings.QuietStart != "" || m.settings.QuietEnd != ""}
	form.secret.Secure = true
	form.ballOpacity.Value = float32(max(1, min(100, form.value.BallOpacity)))
	m.settingsDraft = form
	m.problem, m.status = "", ""
	m.repaint()
}

func (m *model) closeSettings() {
	if m.restore != nil {
		m.restore.Close()
		m.restore = nil
	}
	if m.settingsDraft != nil {
		m.cancelShortcutRecording(m.settingsDraft)
		m.settingsDraft.stopBallPreviews()
		m.stopAISettingsProbe(m.settingsDraft)
		m.settingsDraft.secret = ui.Field{Secure: true}
	}
	m.settingsDraft = nil
}

func (m *model) requestCloseSettings() {
	if form := m.settingsDraft; form != nil && form.aiEditing && form.aiDirty() {
		form.aiDiscard, form.aiCloseSettings = true, true
		m.showSettingsSection(form, settingsAI)
		return
	}
	m.returnFromSettings()
}

func (m *model) returnFromSettings() {
	var task *taskForm
	if m.settingsDraft != nil {
		task = m.settingsDraft.aiReturnTask
	}
	m.closeSettings()
	if task != nil && m.draft == task {
		if taskAIConfigured(m.settings.ModelProfile()) {
			m.runTaskAI(task)
		} else {
			task.aiPending = nil
		}
	}
	m.repaint()
}

func (m *model) showSettingsSection(form *settingsForm, section string) {
	form.stopBallPreviews()
	form.query.SetText("")
	if section != settingsShortcuts {
		m.cancelShortcutRecording(form)
	}
	if section != settingsAI {
		form.hideAIKey()
	}
	form.section = section
	if section == settingsStorage {
		m.loadStorageUsage(form)
	}
	if section == settingsUpdate && (m.updateCheck == nil || m.updateCheck.history.page == 0) {
		m.loadReleaseHistory(1)
	}
	m.repaint()
}

func (m *model) settingsView(c ui.C, compact bool) {
	form := m.settingsDraft
	query := strings.ToLower(strings.TrimSpace(form.query.Text()))
	aiDetail := form.section == settingsAI && (form.aiEditing || form.aiRemove == "profile")
	if aiDetail {
		query = ""
	}
	title := form.section
	if query != "" {
		title = "搜索结果"
	}
	ui.Column(c).Fill().MinHeight(0).Pad(4).Gap(8).Background(m.theme.Card).Children(func() {
		ui.Row(c.Part("heading")).FillWidth().Height(44).PadX(10).Gap(8).Items(ui.Center).Children(func() {
			backLabel := "返回"
			if task := form.aiReturnTask; task != nil {
				backLabel = "返回任务"
				if task.task.ID == 0 {
					backLabel = "返回新建任务"
				}
			}
			if ui.Button(c.Part("back"), backLabel).Icon(settingsBackIcon).IconOnly().Ghost().Size(34, 34).Tooltip("返回上一步 · Esc").Clicked() {
				c.After(m.requestCloseSettings)
			}
			ui.Text(c, "设置").Grow(1).Bold().FontSize(20)
			if form.aiReturnTask == nil {
				if ui.Button(c, "关闭设置").Icon(closeIcon).IconOnly().Ghost().Size(34, 34).Tooltip("关闭设置 · Esc").Clicked() {
					c.After(m.requestCloseSettings)
				}
			}
		})
		if compact {
			ui.Grid(c.Part("navigation"), 79).FillWidth().Gap(4).Pad(5).Radius(12).Background(m.theme.Background).Children(func() {
				m.settingsNavigation(c.Part("compact-nav"), form, true)
			})
		}
		ui.Row(c.Part("layout")).FillWidth().Grow(1).MinHeight(0).Gap(8).Children(func() {
			if !compact {
				ui.Scroll(c.Part("navigation")).Width(164).Shrink(0).FillHeight().Pad(8).Gap(4).
					Radius(m.theme.Metrics.RadiusSurface).Background(m.theme.Background).Scrollbars().Children(func() {
					m.settingsNavigation(c.Part("desktop-nav"), form, false)
				})
			}
			padding := float32(16)
			if compact {
				padding = 10
			}
			align := ui.Center
			if title == settingsUpdate {
				align = ui.Start
			}
			ui.Column(c.Part("content")).Grow(1).FillHeight().MinWidth(0).MinHeight(0).Pad(padding).Gap(9).
				Items(align).Radius(m.theme.Metrics.RadiusSurface).Background(m.theme.Background).Clip().Children(func() {
				m.settingsContent(c.Part("page"), form, title, query, compact, aiDetail)
			})
		})
	})
}

func (m *model) settingsContent(c ui.C, form *settingsForm, title, query string, compact, aiDetail bool) {
	ui.Column(c).FillWidth().MaxWidth(settingsContentWidth).Grow(1).MinHeight(0).Gap(10).Children(func() {
		if !aiDetail {
			ui.Row(c.Part("search-bar")).FillWidth().Height(36).PadX(10).Gap(5).Shrink(0).
				Items(ui.Center).Radius(9).Background(m.theme.Card).Border(1, m.theme.Border).Children(func() {
				ui.Icon(c, settingsSearchIcon).Size(16, 16).Color(m.theme.MutedForeground)
				if ui.TextFieldBase(c.Part("search"), &form.query, "搜索设置", "搜索设置").Grow(1).MinWidth(0).Height(32).Changed() &&
					form.shortcut.action != noShortcut {
					c.After(func() { m.cancelShortcutRecording(form) })
				}
			})
			headingHeight := float32(36)
			if title == settingsUpdate {
				headingHeight = 30
			}
			ui.Row(c.Part("section-heading")).FillWidth().Height(headingHeight).Shrink(0).Gap(8).Items(ui.Center).Children(func() {
				ui.Text(c.Part("section-title"), title).FontSize(21).Bold().Grow(1).MinWidth(0).Ellipsis()
				if query == "" {
					m.settingsHeadingAction(c.Part("section-action"), form)
				}
			})
		} else if form.aiRemove != "profile" {
			m.aiProfileHeading(c.Part("profile-heading"), form)
		}
		ui.Column(c.Part("section")).FillWidth().Grow(1).MinHeight(0).Children(func() {
			if query == "" {
				switch form.section {
				case settingsStages:
					m.stageSettings(c.Part("stages"), form)
					return
				case settingsCategories:
					m.categorySettings(c.Part("categories"), form)
					return
				}
			}
			ui.Scroll(c.Part("options").Key(title)).FillWidth().Grow(1).MinHeight(0).Scrollbars().Children(func() {
				body := ui.Column(c.Part("options-body")).FillWidth().Gap(10)
				if title == settingsUpdate {
					body.PadRight(4).Gap(12)
				}
				body.Children(func() {
					if query != "" {
						m.settingsSearch(c.Part("results"), form, query, compact)
						return
					}
					m.settingsSection(c.Key(form.section), form, compact)
				})
			})
		})
	})
}

func (m *model) settingsHeadingAction(c ui.C, form *settingsForm) {
	switch form.section {
	case settingsStages:
		if settingsAction(c, "新增阶段").Icon(addIcon).Clicked() {
			form.stageEditor = stageSettingsEdit{index: -1, open: true}
		}
	case settingsCategories:
		if settingsAction(c, "新增分类").Icon(addIcon).Clicked() {
			form.categoryEdit, form.categoryDelete = &todo.Category{Color: todo.DefaultCategoryColor}, 0
			form.categoryDialog, form.categoryProblem = true, ""
		}
	case settingsReminders:
		if settingsPrimaryAction(c, "保存设置").Icon(checkIcon).Disabled(m.restoring).Clicked() {
			c.After(func() { m.saveReminderSettings(form) })
		}
	case settingsAI:
		if settingsPrimaryAction(c, "新增配置").Icon(addIcon).Clicked() {
			c.After(func() { m.editAIProfile(form, todo.AIProfile{Provider: "custom", Protocol: organize.Chat}) })
		}
	}
}

func (m *model) settingsNavigation(c ui.C, form *settingsForm, compact bool) {
	for _, section := range settingSections {
		item := c.Key(section.name)
		row := ui.Row(item).FillWidth().Height(38).PadX(12).Gap(9).Items(ui.Center).Radius(10)
		if compact {
			row.Height(30).PadX(5).Gap(4).Justify(ui.Center)
		}
		selected := section.name == form.section
		if selected {
			row.Background(m.theme.Secondary)
		}
		row.HitWith(ui.ID(item), section.name, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).
			Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring))
		row.Children(func() {
			iconColor, textColor := m.theme.MutedForeground, m.theme.Foreground
			iconSize := float32(22)
			if compact {
				iconSize = 16
			}
			icon := ui.Row(item.Part("icon")).Size(iconSize, iconSize).Shrink(0).Center().Radius(5)
			if selected {
				iconColor, textColor = m.theme.Ring, m.theme.SecondaryForeground
				icon.Background(iconColor.WithAlpha(.16))
			}
			icon.Children(func() {
				ui.Icon(item, section.icon).Size(16, 16).Color(iconColor)
			})
			label := ui.Text(item, section.name).FontSize(14).Color(textColor).MinWidth(0).Ellipsis()
			if selected {
				label.Weight(gfx.WeightSemibold)
			}
			if compact {
				label.FontSize(12)
			}
		})
		if row.Clicked() {
			c.After(func() { m.showSettingsSection(form, section.name) })
		}
	}
}

func (m *model) settingsSearch(c ui.C, form *settingsForm, query string, compact bool) {
	found := false
	for _, section := range settingSections {
		if !strings.Contains(strings.ToLower(section.name+" "+section.topics), query) {
			continue
		}
		found = true
		item := c.Key(section.name)
		m.settingRow(item, section.name, section.topics, compact, func() {
			if settingsAction(item, "打开").Icon(nextIcon).Clicked() {
				c.After(func() { m.showSettingsSection(form, section.name) })
			}
		})
	}
	if !found {
		ui.Text(c, "没有匹配的设置").Muted().FontSize(13)
	}
}

func (m *model) settingsSection(c ui.C, form *settingsForm, compact bool) {
	switch form.section {
	case settingsGeneral:
		m.generalSettings(c, form, compact)
	case settingsAppearance:
		m.appearanceSettings(c, form, compact)
	case settingsBall:
		m.ballSettings(c, form, compact)
	case settingsStorage:
		m.storageSettings(c, form, compact)
	case settingsShortcuts:
		m.shortcutSettings(c.Part("shortcuts"), form)
	case settingsReminders:
		m.reminderSettings(c, form)
	case settingsAI:
		m.aiSettings(c, form, compact)
	case settingsUpdate:
		m.updateSettings(c, form, compact)
	case settingsAbout:
		m.aboutSettings(c, form, compact)
	}
}

func (m *model) settingRow(c ui.C, title, description string, stacked bool, control func()) {
	contents := func() {
		settingsCardHeading(c.Part("label"), title, description)
		control()
	}
	if stacked {
		m.settingsCard(c).Children(contents)
		return
	}
	ui.Row(c).FillWidth().PadX(12).PadY(10).Gap(16).Items(ui.Center).Radius(12).
		Border(1, m.theme.Border).Background(m.theme.Card).Children(contents)
}

func (m *model) settingsCard(c ui.C) ui.Box {
	return ui.Column(c).FillWidth().Pad(12).Gap(8).Radius(12).Border(1, m.theme.Border).Background(m.theme.Card)
}

func settingsCardHeading(c ui.C, title, description string) {
	ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
		ui.Text(c, title).FontSize(14).Bold().MinWidth(0).Ellipsis()
		if description != "" {
			ui.Wrap(c, description).FillWidth().FontSize(12).Muted()
		}
	})
}

func settingsActions(c ui.C) ui.Box {
	return ui.Row(c).FillWidth().Shrink(0).Gap(8).Items(ui.Center).Justify(ui.End)
}

func settingsPrimaryAction(c ui.C, label string) ui.Box {
	return ui.Button(c, label).Height(36).PadX(12).Radius(9).Shrink(0)
}

func settingsAction(c ui.C, label string) ui.Box {
	return ui.Button(c, label).Outline().Height(36).PadX(12).Radius(9).Shrink(0)
}

func settingsLink(c ui.C, label string) ui.Box {
	return settingsAction(c, label).Icon(externalLinkIcon)
}

func (m *model) settingsChoices(c ui.C) ui.Box {
	return ui.Row(c).Gap(3).Pad(3).Radius(9).Items(ui.Center).Background(m.theme.Background).Border(1, m.theme.Border)
}

func (m *model) settingSwitch(c ui.C, title, description string, enabled *bool) bool {
	changed := false
	m.settingRow(c, title, description, false, func() {
		changed = ui.Switch(c.Part("switch"), enabled, "").Label(title).Shrink(0).Changed()
	})
	return changed
}

func (m *model) generalSettings(c ui.C, form *settingsForm, compact bool) {
	if !form.startupLoaded {
		form.startupEnabled, form.startupError = todoLoginStartup()
		form.startupLoaded = true
	}
	enabled := form.startupEnabled
	if m.settingSwitch(c.Part("startup"), "开机自启", "登录 "+desktopName+" 后自动启动 TodoX。", &enabled) {
		c.After(func() {
			form.startupError = setTodoLoginStartup(enabled)
			if m.report(form.startupError, "已保存开机自启设置") {
				form.startupEnabled = enabled
			}
		})
	}
	if form.startupError != nil {
		ui.Wrap(c.Part("startup-error"), form.startupError.Error()).FillWidth().Color(m.theme.Danger).FontSize(12)
	}
	m.settingRow(c.Part("task-order"), "任务排序", "加急优先，已完成按完成时间从新到旧。", compact, func() {
		m.settingsChoices(c.Part("sort-options")).Children(func() {
			for _, option := range []struct {
				label string
				due   bool
			}{{"交付时间", true}, {"添加时间", false}} {
				item := c.Key(option.label)
				id := ui.ID(item)
				selected := option.due == m.settings.SortByDue
				button := ui.Row(item).Height(31).PadX(9).Radius(7).Center().
					HitWith(id, option.label, gfx.HitOptions{Role: gfx.RoleButton, Selected: selected}).
					Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Ring(1, m.theme.Ring))
				if selected {
					button.Background(m.theme.Secondary)
				}
				button.Children(func() { ui.Text(item, option.label).FontSize(13) })
				if button.Clicked() && !selected {
					c.After(func() {
						settings := m.settings
						settings.SortByDue = option.due
						if m.report(m.store.SaveSettings(settings), "已按"+option.label+"排序") {
							m.settings, form.value.SortByDue = settings, option.due
						}
					})
				}
			}
		})
	})
}

func (m *model) appearanceSettings(c ui.C, form *settingsForm, compact bool) {
	settings := &form.value
	m.settingRow(c.Part("theme"), "颜色主题", "应用与浮球一同切换配色，也可跟随系统。", compact, func() {
		m.settingsChoices(c.Part("themes")).Children(func() {
			for _, option := range []struct{ key, label string }{{"dark", "深色"}, {"light", "浅色"}, {"system", "跟随系统"}} {
				button := ui.Button(c.Part("theme-choice").Key(option.key), option.label).Ghost().MinWidth(55).Height(31).Radius(7)
				if settings.Theme == option.key {
					button.Secondary()
				}
				if button.Clicked() && settings.Theme != option.key {
					c.After(func() {
						saved := m.settings
						saved.Theme = option.key
						if m.report(m.store.SaveSettings(saved), "已保存外观") {
							m.settings, settings.Theme = saved, option.key
							m.applyTheme()
						}
					})
				}
			}
		})
	})
}

func (m *model) ballSettings(c ui.C, form *settingsForm, compact bool) {
	settings := &form.value
	if m.settingSwitch(c.Part("show-ball"), "显示桌面浮球", "悬停查看待办，单击打开快捷面板。", &settings.ShowBall) {
		c.After(func() { m.saveBallSettings(form) })
	}
	m.settingRow(c.Part("find-ball"), "浮球位置", "移到当前屏幕右侧，并恢复到 100% 不透明。", compact, func() {
		if settingsAction(c.Part("reset-position"), "找回浮球").Disabled(m.ball == nil || m.restoring).Clicked() {
			c.After(m.findBall)
		}
	})
	m.settingRow(c.Part("floating-ball"), "浮球外观", "选择外形和眼睛，悬停预览视线跟随和完成动画。", true, func() {
		m.ballAppearancePicker(c.Part("ball-appearance"), form, compact)
	})
	m.settingRow(c.Part("opacity"), "浮球透明度", "1% 最淡，100% 完全显示。", compact, func() {
		ui.Row(c.Part("opacity-control")).Gap(8).Items(ui.Center).Children(func() {
			if ui.Slider(c.Part("slider"), &form.ballOpacity).Range(1, 100).Step(1).Label("浮球透明度").Width(124).Changed() {
				form.ballOpacityEdited = true
				if m.ball != nil {
					dock := m.ballDockOptions()
					dock.Opacity = int(form.ballOpacity.Value)
					m.ball.SetDockOptions(dock)
				}
			}
			label := fmt.Sprintf("%d%%", int(form.ballOpacity.Value))
			ui.Control(c.Part("opacity-value"), "调整浮球透明度 "+label, &ui.Handlers{Scroll: func(event gfx.ScrollEvent) gfx.EventResult {
				return wheelStep(event, func(step int) {
					next := max(1, min(100, int(form.ballOpacity.Value)+step))
					if next != int(form.ballOpacity.Value) {
						form.ballOpacity.Value = float32(next)
						form.ballOpacityEdited = true
					}
				})
			}}).Size(38, 26).Tooltip("滚动调整透明度").Draw(func(d *ui.DrawContext) {
				d.Canvas.LabelCenter(label, d.Rect, gfx.TextStyle{Size: 12, Color: m.theme.MutedForeground})
			})
		})
	})
	if form.ballOpacityEdited && !form.ballOpacity.Dragging() {
		form.ballOpacityEdited = false
		if int(form.ballOpacity.Value) != settings.BallOpacity {
			c.After(func() {
				settings.BallOpacity = int(form.ballOpacity.Value)
				m.saveBallSettings(form)
			})
		}
	}
	if m.settingSwitch(c.Part("hide-edge"), "贴边自动隐藏", "收起后保留一条细标记，鼠标移到标记即可唤出。", &settings.BallAutoHide) {
		c.After(func() { m.saveBallSettings(form) })
	}
	if m.settingSwitch(c.Part("ball-animations"), "浮球动画", "控制浮球、弹框展开收起和任务补位。", &settings.BallAnimations) {
		c.After(func() { m.saveBallSettings(form) })
	}
}

func (m *model) ballDockOptions() desktop.DockOptions {
	return desktop.DockOptions{Opacity: m.settings.BallOpacity, AutoHide: m.settings.BallAutoHide,
		DisableAnimation: !m.settings.BallAnimations}
}

func (m *model) saveBallSettings(form *settingsForm) {
	settings := m.settings
	settings.ShowBall = form.value.ShowBall
	settings.BallOpacity, settings.BallAutoHide = form.value.BallOpacity, form.value.BallAutoHide
	settings.BallAnimations = form.value.BallAnimations
	if !m.report(m.store.SaveSettings(settings), "已保存浮球设置") {
		form.value.ShowBall = m.settings.ShowBall
		form.value.BallOpacity, form.value.BallAutoHide = m.settings.BallOpacity, m.settings.BallAutoHide
		form.value.BallAnimations = m.settings.BallAnimations
		form.ballOpacity.Value = float32(m.settings.BallOpacity)
		if m.ball != nil {
			m.ball.SetDockOptions(m.ballDockOptions())
		}
		return
	}
	m.settings = settings
	if m.ball != nil {
		m.ball.SetDockOptions(m.ballDockOptions())
		m.ball.Show(settings.ShowBall)
	}
	if !settings.ShowBall {
		m.closeBallMenu()
		m.closePreview()
	}
	m.repaint()
}

func settingInt(value, label string, low, high int) (int, error) {
	result, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil || result < low || result > high {
		return 0, fmt.Errorf("%s需在 %d 到 %d 之间", label, low, high)
	}
	return result, nil
}

func (m *model) saveReminderSettings(form *settingsForm) {
	settings := m.settings
	var err error
	if settings.FocusMinutes, err = settingInt(form.focusMinutes, "专注时长", minFocusMinutes, maxFocusMinutes); !m.report(err, "") {
		return
	}
	if settings.SnoozeMinutes, err = settingInt(form.snoozeMinutes, "稍后提醒时长", minSnoozeMinutes, maxSnoozeMinutes); !m.report(err, "") {
		return
	}
	settings.QuietStart, settings.QuietEnd = "", ""
	if form.quietEnabled {
		settings.QuietStart, settings.QuietEnd = form.value.QuietStart, form.value.QuietEnd
		_, start := time.Parse("15:04", settings.QuietStart)
		_, end := time.Parse("15:04", settings.QuietEnd)
		if start != nil || end != nil || settings.QuietStart == settings.QuietEnd {
			m.fail(errors.New("免打扰需要两个不同的 HH:MM 时间"))
			return
		}
	}
	if !m.report(m.store.SaveSettings(settings), "已保存提醒设置") {
		return
	}
	m.settings = settings
	m.reschedule()
}

func (m *model) updateBindings(settings todo.Settings, quick, capture bool) error {
	if quick {
		_ = m.registerShortcut("")
	}
	if capture {
		_ = m.registerCapture("")
	}
	if quick {
		if err := m.registerShortcut(settings.Hotkey); err != nil {
			m.restoreBindings(quick, capture)
			return err
		}
	}
	if capture {
		if err := m.registerCapture(settings.CaptureHotkey); err != nil {
			m.restoreBindings(quick, capture)
			return err
		}
	}
	return nil
}

func (m *model) restoreBindings(quick, capture bool) {
	if quick {
		_ = m.registerShortcut("")
	}
	if capture {
		_ = m.registerCapture("")
	}
	if quick {
		_ = m.registerShortcut(m.settings.Hotkey)
	}
	if capture {
		_ = m.registerCapture(m.settings.CaptureHotkey)
	}
}

func (m *model) exportBackup() {
	path, err := app.SaveFile(app.SaveFileOptions{Title: "导出 TodoX 备份", SuggestedName: "todox-" + time.Now().Format("20060102") + ".zip", DefaultExtension: "zip", Filters: zipFilter})
	if err != nil {
		if !errors.Is(err, app.ErrCanceled) {
			m.fail(err)
		}
		return
	}
	m.backupBusy = true
	m.report(nil, "正在导出备份…")
	m.workers.Go(func() {
		err := m.store.Backup(m.ctx, path)
		m.application.Post(func() {
			m.backupBusy = false
			m.report(err, "已导出 "+filepath.Base(path))
			m.refreshOpenStorage()
		})
	})
}

func (m *model) selectRestore() {
	paths, err := app.OpenFiles(app.OpenFileOptions{Title: "选择 TodoX 备份", Filters: zipFilter})
	if err != nil || len(paths) == 0 {
		if err != nil && !errors.Is(err, app.ErrCanceled) {
			m.fail(err)
		}
		return
	}
	form := m.settingsDraft
	m.backupBusy = true
	m.report(nil, "正在检查备份…")
	m.workers.Go(func() {
		prepared, err := todo.PrepareRestore(paths[0])
		if m.ctx.Err() != nil && prepared != nil {
			prepared.Close()
			return
		}
		m.application.Post(func() {
			m.backupBusy = false
			if !m.report(err, "备份检查通过") {
				return
			}
			if m.settingsDraft != form {
				prepared.Close()
				return
			}
			if m.restore != nil {
				m.restore.Close()
			}
			m.restore = prepared
		})
	})
}

func (m *model) applyRestore() {
	if m.backupBusy || m.draft != nil || m.restore == nil {
		return
	}
	backup := m.restore
	m.restore, m.restoring, m.backupBusy = nil, true, true
	m.closeBallMenu()
	m.closePreview()
	m.report(nil, "正在恢复备份…")
	m.workers.Go(func() {
		defer backup.Close()
		err := m.store.ApplyRestore(m.ctx, backup)
		m.application.Post(func() {
			m.restoring, m.backupBusy = false, false
			if m.report(err, "恢复完成，恢复前的备份保存在数据目录") {
				settings, err := m.store.SettingsWithDefaults(todoSettingsDefaults())
				if m.report(err, "") {
					m.report(m.updateBindings(settings, !strings.EqualFold(settings.Hotkey, m.settings.Hotkey),
						!strings.EqualFold(settings.CaptureHotkey, m.settings.CaptureHotkey)), "")
					m.settings = settings
				}
				m.closeSettings()
				m.resetUpdateCheck()
				m.undoSchedule, m.schedulingTaskID = nil, 0
				m.lastTrashedTask, m.batchSelection = 0, nil
				m.reminderTaskID = 0
				m.projectPage = projectPage{}
				m.applyTheme()
				if m.ball != nil {
					m.ball.Show(m.settings.ShowBall)
					m.ball.Focus(m.settings.FocusEnd > time.Now().Unix())
				}
				m.reload()
			}
			m.reschedule()
		})
	})
}
