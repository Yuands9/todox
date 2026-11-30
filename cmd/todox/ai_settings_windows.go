package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/organize"
	"todox/internal/todo"
)

type todoAIProvider struct{ id, label, endpoint, protocol string }

var todoAIProviders = []todoAIProvider{
	{"anthropic", "Claude", "https://api.anthropic.com/v1", organize.Messages},
	{"openai", "OpenAI", "https://api.openai.com/v1", organize.Responses},
	{"gemini", "Gemini", "https://generativelanguage.googleapis.com/v1beta/openai", organize.Chat},
	{"deepseek", "DeepSeek", "https://api.deepseek.com/v1", organize.Chat},
	{"kimi", "Kimi", "https://api.moonshot.cn/v1", organize.Chat},
	{"qwen", "通义千问", "https://dashscope.aliyuncs.com/compatible-mode/v1", organize.Chat},
	{"zhipu", "智谱", "https://open.bigmodel.cn/api/paas/v4", organize.Chat},
	{"minimax", "MiniMax", "https://api.minimax.io/v1", organize.Chat},
	{"ollama", "Ollama", "http://127.0.0.1:11434/v1", organize.Chat},
	{"claude-code-cli", "Claude Code CLI", "", ""},
	{"codex-cli", "Codex CLI", "", ""},
	{"opencode-cli", "OpenCode CLI", "", ""},
	{"cursor-cli", "Cursor CLI", "", ""},
	{"codebuddy-cli", "CodeBuddy Code CLI", "", ""},
	{"qoder-cli", "Qoder CLI", "", ""},
	{"grok-cli", "Grok CLI", "", ""},
	{"pi-cli", "Pi Coding Agent", "", ""},
	{"custom", "自定义 API", "", organize.Chat},
}

func providerLabel(id string) string {
	for _, preset := range todoAIProviders {
		if preset.id == id {
			return preset.label
		}
	}
	return "自定义 API"
}

type aiSettingsProbe struct{ cancel context.CancelFunc }

func credentialAccount(profile todo.AIProfile) string {
	endpoint, _ := organize.Endpoint(profile.Endpoint)
	hash := sha256.Sum256([]byte(endpoint))
	if profile.ID == todo.LegacyAIProfileID {
		return fmt.Sprintf("provider-%x", hash[:12])
	}
	return fmt.Sprintf("profile-%s-%x", profile.ID, hash[:12])
}

func (m *model) aiSettings(c ui.C, form *settingsForm, compact bool) {
	if form.aiRemove == "profile" {
		m.settingRow(c.Part("remove"), "删除模型配置？", "将移除「"+form.aiProfile.Name+"」和当前接口的本地凭据。", true, func() {
			ui.Row(c.Part("remove-actions")).Gap(8).Items(ui.Center).Children(func() {
				if settingsAction(c.Part("cancel"), "取消删除").Clicked() {
					c.After(func() { form.aiRemove = ""; m.repaint() })
				}
				if ui.Button(c.Part("confirm"), "确认删除配置").Destructive().Height(34).Clicked() {
					c.After(func() { m.removeAIProfile(form) })
				}
			})
		})
		return
	}
	if form.aiEditing {
		m.aiProfileSettings(c, form, compact)
		return
	}
	ui.Row(c.Part("model-heading")).FillWidth().Gap(10).Items(ui.Center).Children(func() {
		ui.Text(c, "模型配置").Bold().FontSize(18).Grow(1)
		if ui.Button(c.Part("new"), "新增配置").Icon(addIcon).Height(34).Radius(9).Clicked() {
			c.After(func() { m.editAIProfile(form, todo.AIProfile{Provider: "custom", Protocol: organize.Chat}) })
		}
	})
	profiles, active := m.settings.ModelProfiles(), m.settings.ModelProfile()
	if len(profiles) == 0 {
		m.settingRow(c.Part("empty"), "AI 整理", "添加服务商配置后，即可把文字或截图整理成待办草稿。", false, func() {})
	}
	for _, profile := range profiles {
		m.aiProfileCard(c.Part("model").Key(profile.ID), form, profile, profile.ID == active.ID, compact)
	}
}

func (m *model) aiProfileCard(c ui.C, form *settingsForm, profile todo.AIProfile, active, compact bool) {
	border, background := m.theme.Border, m.theme.Background
	tint := m.theme.Ring
	tint.Alpha = .14
	if active {
		border, background = m.theme.Ring, tint.Over(background)
	}
	summary := func() {
		ui.Row(c.Part("provider-mark")).Size(36, 36).Pad(9).Radius(10).Items(ui.Center).Background(tint.Over(background)).Children(func() {
			m.aiProviderMark(c, profile.Provider, 18)
		})
		ui.Column(c.Part("metadata")).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Row(c.Part("name")).FillWidth().Items(ui.Center).Gap(7).Children(func() {
				ui.Text(c, profile.Name).FontSize(14).Bold().MinWidth(0).Ellipsis()
				if active {
					ui.Text(c, "默认").FontSize(11).Color(m.theme.Ring).PadX(7).PadY(2).Radius(7).Background(tint.Over(background)).Shrink(0)
				}
			})
			model := profile.Model
			if model == "" && organize.IsCLI(profile.Provider) {
				model = "CLI 默认模型"
			}
			ui.Text(c, providerLabel(profile.Provider)+" · "+model).FillWidth().FontSize(12).Muted().Ellipsis()
		})
	}
	actions := func() {
		if !active && ui.Button(c.Part("activate"), "设为默认").Ghost().Height(30).Clicked() {
			c.After(func() { m.saveAIProfiles(m.settings.ModelProfiles(), profile.ID, "已切换默认模型") })
		}
		if ui.Button(c.Part("edit"), "编辑").Ghost().Height(30).Clicked() {
			c.After(func() { m.editAIProfile(form, profile) })
		}
		if ui.Button(c.Part("remove"), "删除").Outline().Height(30).Clicked() {
			c.After(func() { form.aiProfile, form.aiRemove = profile, "profile"; m.repaint() })
		}
	}
	if compact {
		ui.Column(c).FillWidth().Pad(10).Gap(6).Radius(13).Border(1, border).Background(background).Children(func() {
			ui.Row(c.Part("summary")).FillWidth().Gap(9).Items(ui.Center).Children(summary)
			ui.Row(c.Part("actions")).FillWidth().Gap(4).Justify(ui.End).Children(actions)
		})
		return
	}
	ui.Row(c).FillWidth().Height(66).PadX(12).Gap(10).Items(ui.Center).Radius(13).Border(1, border).Background(background).Children(func() {
		summary()
		actions()
	})
}

func (m *model) aiProfileSettings(c ui.C, form *settingsForm, compact bool) {
	profile, busy := &form.aiProfile, form.aiProbe != nil
	cli := organize.IsCLI(profile.Provider)
	title := "编辑模型配置"
	if profile.ID == "" {
		title = "新增模型配置"
	}
	ui.Row(c.Part("edit-heading")).FillWidth().Height(39).Gap(6).Items(ui.Center).Children(func() {
		if ui.Button(c.Part("back"), "返回模型配置").Icon(backIcon).IconOnly().Ghost().Size(32, 32).Clicked() {
			c.After(func() {
				if form.aiDirty() {
					form.aiDiscard, form.aiCloseSettings = true, false
				} else {
					m.leaveAIProfile(form)
				}
				m.repaint()
			})
		}
		ui.Text(c, title).Grow(1).MinWidth(0).Ellipsis().FontSize(21).Bold()
		if busy {
			if settingsAction(c.Part("stop"), "停止检测").Clicked() {
				c.After(func() { m.stopAISettingsProbe(form); form.aiStatus = "已停止检测"; m.repaint() })
			}
		} else if ui.Button(c.Part("save"), "保存配置").Height(34).Radius(9).Disabled(profile.ID != "" && !form.aiDirty()).Clicked() {
			c.After(func() { m.saveAISettings(form) })
		}
	})
	m.aiFieldRow(c.Part("name"), "配置名称", compact, func() {
		ui.TextField(c, &profile.Name, "配置名称", "新配置").FillWidth().Height(36).Disabled(busy)
	})
	m.aiFieldRow(c.Part("provider"), "服务商", compact, func() { m.aiProviderPicker(c, form, busy, compact) })
	if cli {
		m.aiFieldRow(c.Part("cli-path"), "CLI 路径", compact, func() {
			ui.TextField(c, &profile.CLIPath, "CLI 路径", "留空自动查找已安装的 CLI").FillWidth().Height(36).Disabled(busy)
		})
	} else {
		m.aiFieldRow(c.Part("key"), "API 密钥", compact, func() { m.aiKeyField(c, form, busy) })
		m.aiFieldRow(c.Part("endpoint"), "接口基址", compact, func() {
			if ui.TextField(c, &profile.Endpoint, "接口基址", "https://example.com/v1").FillWidth().Height(36).Disabled(busy).Changed() {
				form.aiModels = nil
				if form.secret.ReadOnly && !form.matchesSavedAIKey() {
					form.hideAIKey()
				}
			}
		})
	}
	m.aiFieldRow(c.Part("model"), "默认模型", compact, func() { m.aiModelField(c, form, cli, busy) })
	if !cli {
		ui.Row(c.Part("divider")).FillWidth().Height(1).Background(m.theme.Border)
		icon := nextIcon
		if form.aiAdvanced {
			icon = downIcon
		}
		if ui.Button(c.Part("advanced-toggle"), "高级设置").Ghost().Icon(icon).Height(31).Disabled(busy).Clicked() {
			form.aiAdvanced = !form.aiAdvanced
		}
		if form.aiAdvanced {
			m.aiAdvancedSettings(c.Part("advanced"), form, compact, busy)
		}
	}
	if ui.Modal(c.Part("discard"), &form.aiDiscard, "放弃未保存的模型配置？", ui.ModalSpec{Width: 360}, nil, func() {
		if settingsAction(c.Part("continue"), "继续编辑").Clicked() {
			form.aiDiscard, form.aiCloseSettings = false, false
		}
		if ui.Button(c.Part("discard-change"), "放弃修改").Destructive().Height(34).Clicked() {
			c.After(func() {
				if form.aiCloseSettings {
					m.returnFromSettings()
				} else {
					m.leaveAIProfile(form)
				}
				m.repaint()
			})
		}
	}) {
		form.aiCloseSettings = false
	}
}

func (m *model) aiFieldRow(c ui.C, label string, compact bool, content func()) {
	if compact {
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Text(c, label).Muted().FontSize(12)
			content()
		})
		return
	}
	ui.Row(c).FillWidth().Gap(12).Items(ui.Start).Children(func() {
		ui.Text(c, label).Width(142).PadTop(9).Muted().FontSize(13)
		ui.Column(c.Part("content")).Grow(1).MinWidth(0).Gap(5).Children(content)
	})
}

func (m *model) aiProviderPicker(c ui.C, form *settingsForm, busy, compact bool) {
	label := providerLabel(form.aiProfile.Provider)
	selector := c.Part("open")
	trigger := ui.Row(selector).Width(222).Height(36).PadX(10).Gap(8).Items(ui.Center).Radius(9).
		Background(m.theme.Card).Border(1, m.theme.Border).
		HitWith(ui.ID(selector), "服务商预设", gfx.HitOptions{Role: gfx.RoleCombobox, Value: label, Expandable: true, Expanded: form.aiProvidersOpen, Disabled: busy}).
		Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Border(m.theme.Ring))
	trigger.Children(func() {
		m.aiProviderMark(selector, form.aiProfile.Provider, 17)
		ui.Text(selector, label).FontSize(13).Grow(1).MinWidth(0).Ellipsis()
		ui.Icon(selector, downIcon).Size(12, 12).Color(m.theme.MutedForeground)
	})
	if trigger.Clicked() {
		form.aiProvidersOpen = !form.aiProvidersOpen
	}
	ui.Popover(c.Part("providers"), trigger, &form.aiProvidersOpen, ui.PopoverSpec{
		Side: ui.PopoverBottom, Align: ui.Start, Width: 258, Offset: 5, Padding: 6, Radius: 11, Instant: true, ConsumeOutsidePress: true,
	}, func() {
		limit := max(float32(170), c.Bounds().Height-208)
		if compact {
			limit = max(float32(170), c.Bounds().Height-280)
		}
		height := min(float32(len(todoAIProviders)*31+51), limit)
		ui.Scroll(c.Part("provider-list")).FillWidth().Height(height).Scrollbars().Children(func() {
			ui.Text(c.Part("api-heading"), "API 服务").Muted().FontSize(11).PadX(9).Height(23)
			for _, preset := range todoAIProviders {
				if preset.id == "claude-code-cli" {
					ui.Text(c.Part("cli-heading"), "命令行").Muted().FontSize(11).PadX(9).Height(23)
				} else if preset.id == "custom" {
					ui.Row(c.Part("provider-separator")).FillWidth().Height(1).Background(m.theme.Border)
				}
				option := c.Part("option").Key(preset.id)
				selected := form.aiProfile.Provider == preset.id
				row := ui.Row(option).FillWidth().Height(31).PadX(9).Gap(8).Items(ui.Center).Radius(7).
					HitWith(ui.ID(option), preset.label, gfx.HitOptions{Role: gfx.RoleOption, Selected: selected}).
					Hover(ui.Look{}.Background(m.theme.Hover))
				if selected {
					row.Background(m.theme.Selection)
				}
				row.Children(func() {
					m.aiProviderMark(option, preset.id, 17)
					ui.Text(option, preset.label).FontSize(13).Grow(1)
					if selected {
						ui.Icon(option, checkIcon).Size(14, 14).Color(m.theme.Ring)
					}
				})
				if row.Clicked() {
					c.After(func() {
						form.aiProvidersOpen = false
						if !selected {
							m.applyAIProvider(form, preset)
						}
						m.repaint()
					})
				}
			}
		})
	})
}

func (m *model) applyAIProvider(form *settingsForm, preset todoAIProvider) {
	profile := &form.aiProfile
	profile.Provider, profile.Endpoint, profile.Protocol = preset.id, preset.endpoint, preset.protocol
	profile.Auth, profile.CLIPath, profile.Model, profile.Direct = "", "", "", false
	if form.aiOriginal.ID == "" || profile.Name == "" {
		profile.Name = preset.label
	}
	form.secret = ui.Field{Secure: true}
	form.aiHeaders.SetText("")
	form.aiModels, form.aiStatus = nil, ""
}

func (m *model) aiKeyField(c ui.C, form *settingsForm, busy bool) {
	noAuth := form.aiProfile.Auth == "none"
	if noAuth {
		form.hideAIKey()
	}
	hasSavedKey := form.aiHasSavedKey && form.matchesSavedAIKey()
	placeholder := "输入 API 密钥"
	if hasSavedKey && form.secret.Secure {
		placeholder = strings.Repeat("•", 24)
	}
	showLabel, icon := "显示密钥", eyeIcon
	if !form.secret.Secure {
		showLabel, icon = "隐藏密钥", eyeOffIcon
	}
	ui.Row(c).FillWidth().Gap(6).Items(ui.Center).Children(func() {
		field := ui.TextField(c.Part("entry"), &form.secret, "API 密钥", placeholder).Grow(1).MinWidth(0).Height(36).
			Disabled(busy || noAuth).Action(icon, showLabel)
		if field.ActionClicked() {
			c.After(func() {
				if !form.secret.Secure {
					form.hideAIKey()
				} else if form.secret.Text() == "" && form.matchesSavedAIKey() {
					key, err := readProfileSecret(form.aiProfile, "")
					if !m.report(err, "") {
						return
					}
					form.secret.SetText(key)
					form.aiHasSavedKey = key != ""
					form.secret.Secure, form.secret.ReadOnly = false, form.aiHasSavedKey
				} else {
					form.secret.Secure = false
				}
				m.repaint()
			})
		}
		if form.secret.Secure {
			return
		}
		canCopy := !busy && !noAuth && form.secret.Text() != ""
		copyKey := ui.Button(c.Part("copy"), "复制 API 密钥").Icon(copyIcon).IconOnly().Ghost().
			Size(36, 36).Shrink(0).Tooltip("复制 API 密钥").Disabled(!canCopy)
		copyRequested := copyKey.Clicked()
		if canCopy && form.secret.ReadOnly {
			if field.Shortcut(ui.Primary, "a") {
				form.secret.Select(0, form.secret.GetEditor().RuneCount())
			}
			if field.Shortcut(ui.Primary, "c") {
				copyRequested = true
			}
		}
		if copyRequested {
			c.After(func() { m.report(app.SetClipboardText(form.secret.Text()), "已复制 API 密钥") })
		}
	})
	if hasSavedKey &&
		ui.Button(c.Part("clear"), "清除已保存的密钥").Ghost().Height(30).Disabled(busy).Clicked() {
		form.aiRemove = "key"
	}
	if form.aiRemove == "key" {
		m.taskConfirmation(c.Part("clear-confirm"), "清除此接口的 API 密钥？", "确认清除", func() {
			c.After(func() {
				if m.report(app.DeleteSecret(credentialService, credentialAccount(form.aiOriginal)), "已清除 API 密钥") {
					form.secret = ui.Field{Secure: true}
					form.aiHasSavedKey = false
					form.aiRemove = ""
				}
			})
		}, func() { form.aiRemove = "" })
	}
}

func (form *settingsForm) matchesSavedAIKey() bool {
	return form.aiOriginal.ID != "" && form.aiProfile.Provider == form.aiOriginal.Provider &&
		credentialAccount(form.aiProfile) == credentialAccount(form.aiOriginal)
}

func (form *settingsForm) hideAIKey() {
	if form.secret.ReadOnly {
		form.secret = ui.Field{Secure: true}
	}
	form.secret.Secure = true
}

func (form *settingsForm) enteredAIKey() string {
	if form.secret.ReadOnly {
		return ""
	}
	return strings.TrimSpace(form.secret.Text())
}

func (m *model) aiModelField(c ui.C, form *settingsForm, cli, busy bool) {
	hint := "手动输入模型 ID"
	if cli {
		hint = "留空使用 CLI 默认模型"
	}
	ui.Row(c.Part("model-input")).FillWidth().Gap(6).Items(ui.Center).Children(func() {
		ui.TextField(c.Part("model"), &form.aiProfile.Model, "模型 ID", hint).Grow(1).MinWidth(0).Height(36).Disabled(busy)
		if (!cli || organize.CanListCLIModels(form.aiProfile.Provider)) &&
			ui.Button(c.Part("fetch"), "获取模型").Icon(refreshIcon).Outline().Height(34).Shrink(0).Disabled(busy || !cli && strings.TrimSpace(form.aiProfile.Endpoint) == "").Clicked() {
			c.After(func() { m.checkAISettings(form, true) })
		}
	})
	ui.Row(c.Part("model-actions")).FillWidth().Gap(5).Items(ui.Center).Children(func() {
		if len(form.aiModels) != 0 {
			picker := ui.Button(c.Part("picker"), "选择模型").Outline().Height(31).Disabled(busy)
			if picker.Clicked() {
				form.aiModelsOpen = !form.aiModelsOpen
			}
			ui.Menu(c.Part("models"), picker, &form.aiModelsOpen, func(menu *ui.MenuItems) {
				menu.WidthRange(180, 345)
				for _, model := range form.aiModels {
					if menu.Item(model).Checked(model == form.aiProfile.Model).Clicked() {
						c.After(func() { form.aiProfile.Model = model; m.repaint() })
					}
				}
			})
		}
		if ui.Button(c.Part("test"), "测试连接").Outline().Height(31).Disabled(busy).Clicked() {
			c.After(func() { m.checkAISettings(form, false) })
		}
	})
	if form.aiStatus != "" {
		ui.Wrap(c.Part("status"), form.aiStatus).FillWidth().FontSize(12).Muted()
	}
}

func (m *model) aiAdvancedSettings(c ui.C, form *settingsForm, compact, busy bool) {
	profile := &form.aiProfile
	m.aiFieldRow(c.Part("protocol"), "API 协议", compact, func() {
		ui.Select(c, &profile.Protocol, []string{organize.Chat, organize.Responses, organize.Messages}, func(value string) string {
			return map[string]string{organize.Chat: "Chat Completions", organize.Responses: "OpenAI Responses", organize.Messages: "Anthropic Messages"}[value]
		}).Width(229).Height(34).Label("API 协议").Disabled(busy)
	})
	m.aiFieldRow(c.Part("auth"), "认证方式", compact, func() {
		ui.Select(c, &profile.Auth, []string{"", "bearer", "x-api-key", "none"}, func(value string) string {
			return map[string]string{"": "按协议自动选择", "bearer": "Bearer Token", "x-api-key": "X-API-Key", "none": "无认证"}[value]
		}).Width(229).Height(34).Label("认证方式").Disabled(busy)
	})
	m.aiFieldRow(c.Part("direct"), "网络直连", compact, func() {
		ui.Switch(c, &profile.Direct, "").Label("网络直连").Tooltip("不使用环境代理").Disabled(busy)
	})
	m.aiFieldRow(c.Part("headers"), "自定义请求头", compact, func() {
		ui.TextField(c, &form.aiHeaders, "自定义请求头", `{"X-Tenant":"example"}`).FillWidth().Height(36).Disabled(busy)
		if profile.ID != "" && credentialAccount(*profile) == credentialAccount(form.aiOriginal) &&
			ui.Button(c.Part("clear-headers"), "清除已保存的请求头").Ghost().Height(30).Disabled(busy).Clicked() {
			form.aiRemove = "headers"
		}
		if form.aiRemove == "headers" {
			m.taskConfirmation(c.Part("clear-confirm"), "清除此接口保存的自定义请求头？", "确认清除", func() {
				c.After(func() {
					if m.report(app.DeleteSecret(credentialService, credentialAccount(form.aiOriginal)+"-headers"), "已清除自定义请求头") {
						form.aiHeaders.SetText("")
						form.aiRemove = ""
					}
				})
			}, func() { form.aiRemove = "" })
		}
	})
}

func (form *settingsForm) aiDirty() bool {
	return form.aiOriginal != form.aiProfile || form.enteredAIKey() != "" || form.aiHeaders.Text() != ""
}

func (m *model) editAIProfile(form *settingsForm, profile todo.AIProfile) {
	if profile.Provider == "" {
		profile.Provider = "custom"
	}
	if profile.Protocol == "" && !organize.IsCLI(profile.Provider) {
		profile.Protocol = organize.Chat
	}
	form.aiProfile, form.aiOriginal = profile, profile
	form.aiEditing, form.aiAdvanced = true, false
	form.aiStatus, form.aiRemove, form.aiModels = "", "", nil
	form.aiProvidersOpen, form.aiModelsOpen = false, false
	form.secret = ui.Field{Secure: true}
	form.aiHasSavedKey = false
	if profile.ID != "" && !organize.IsCLI(profile.Provider) {
		key, _ := app.LoadSecret(credentialService, credentialAccount(profile))
		form.aiHasSavedKey = len(key) != 0
		clear(key)
	}
	form.aiHeaders.SetText("")
	m.repaint()
}

func (m *model) leaveAIProfile(form *settingsForm) {
	m.stopAISettingsProbe(form)
	form.aiEditing, form.aiDiscard, form.aiCloseSettings = false, false, false
	form.aiStatus, form.aiRemove = "", ""
	form.aiHasSavedKey = false
	form.secret = ui.Field{Secure: true}
	form.aiHeaders.SetText("")
}

func aiSettingsValues(form *settingsForm, requireModel bool) (todo.AIProfile, error) {
	profile := form.aiProfile
	profile.Endpoint, profile.Model = strings.TrimSpace(profile.Endpoint), strings.TrimSpace(profile.Model)
	profile.Name, profile.CLIPath = strings.TrimSpace(profile.Name), strings.TrimSpace(profile.CLIPath)
	if len(profile.Model) > 256 || strings.ContainsFunc(profile.Model, unicode.IsControl) {
		return profile, errors.New("模型 ID 超长或包含控制字符")
	}
	if organize.IsCLI(profile.Provider) {
		if profile.CLIPath != "" {
			if _, err := organize.CLIExecutable(profile.Provider, profile.CLIPath); err != nil {
				return profile, err
			}
		}
	} else {
		if _, err := organize.Endpoint(profile.Endpoint); err != nil {
			return profile, err
		}
		if requireModel && profile.Model == "" {
			return profile, errors.New("请输入模型 ID")
		}
		if _, err := organize.ParseHeaders(form.aiHeaders.Text()); err != nil {
			return profile, err
		}
		if key := form.enteredAIKey(); len(key) > 2048 || strings.ContainsFunc(key, unicode.IsControl) {
			return profile, errors.New("API 密钥超长或包含控制字符")
		}
	}
	if profile.Name == "" {
		profile.Name = profile.Model
		if profile.Name == "" {
			profile.Name = providerLabel(profile.Provider)
		}
	}
	return profile, nil
}

func (m *model) saveAIProfiles(profiles []todo.AIProfile, active, message string) bool {
	settings := m.settings
	settings.AIProfiles, settings.ActiveAIProfile = profiles, active
	settings.AIEndpoint, settings.AIModel = "", ""
	if !m.report(m.store.SaveSettings(settings), message) {
		return false
	}
	m.settings = settings
	return true
}

func (m *model) saveAISettings(form *settingsForm) {
	profile, err := aiSettingsValues(form, true)
	if !m.report(err, "") {
		return
	}
	profiles := slices.Clone(m.settings.ModelProfiles())
	if profile.ID == "" {
		profile.ID = rand.Text()
		profiles = append(profiles, profile)
	} else if i := slices.IndexFunc(profiles, func(saved todo.AIProfile) bool { return saved.ID == profile.ID }); i >= 0 {
		profiles[i] = profile
	}
	if !organize.IsCLI(profile.Provider) {
		for _, secret := range []struct{ suffix, text string }{{"", form.enteredAIKey()}, {"-headers", form.aiHeaders.Text()}} {
			if value := strings.TrimSpace(secret.text); value != "" &&
				!m.report(app.StoreSecret(credentialService, credentialAccount(profile)+secret.suffix, []byte(value)), "") {
				return
			}
		}
	}
	active := m.settings.ModelProfile().ID
	if active == "" || form.aiReturnTask != nil && !taskAIConfigured(m.settings.ModelProfile()) {
		active = profile.ID
	}
	if m.saveAIProfiles(profiles, active, "已保存模型配置") {
		m.leaveAIProfile(form)
	}
}

func (m *model) removeAIProfile(form *settingsForm) {
	profiles := slices.Clone(m.settings.ModelProfiles())
	profile := form.aiProfile
	index := slices.IndexFunc(profiles, func(saved todo.AIProfile) bool { return saved.ID == profile.ID })
	if index < 0 {
		return
	}
	profiles = slices.Delete(profiles, index, index+1)
	active := m.settings.ModelProfile().ID
	if active == profile.ID {
		active = ""
		if len(profiles) != 0 {
			active = profiles[0].ID
		}
	}
	if m.saveAIProfiles(profiles, active, "已删除配置") {
		m.leaveAIProfile(form)
		if !organize.IsCLI(profile.Provider) {
			account := credentialAccount(profile)
			m.report(errors.Join(app.DeleteSecret(credentialService, account),
				app.DeleteSecret(credentialService, account+"-headers")), "")
		}
	}
}

func readProfileSecret(profile todo.AIProfile, suffix string) (string, error) {
	if profile.ID == "" {
		return "", nil
	}
	secret, err := app.LoadSecret(credentialService, credentialAccount(profile)+suffix)
	defer clear(secret)
	if errors.Is(err, app.ErrSecretNotFound) {
		return "", nil
	}
	return string(secret), err
}

func configuredAIModel(profile todo.AIProfile, key, headers string) (organize.ModelConfig, error) {
	config := organize.ModelConfig{Endpoint: profile.Endpoint, Model: profile.Model, Protocol: profile.Protocol, Auth: profile.Auth,
		Direct: profile.Direct, Provider: profile.Provider, CLIPath: profile.CLIPath}
	if organize.IsCLI(profile.Provider) {
		return config, nil
	}
	var err error
	if key == "" && config.Auth != "none" {
		key, err = readProfileSecret(profile, "")
		if err != nil {
			return config, err
		}
	}
	if headers == "" {
		headers, err = readProfileSecret(profile, "-headers")
		if err != nil {
			return config, err
		}
	}
	config.Key = key
	config.Headers, err = organize.ParseHeaders(headers)
	return config, err
}

func (m *model) stopAISettingsProbe(form *settingsForm) {
	if form.aiProbe != nil {
		form.aiProbe.cancel()
		form.aiProbe = nil
	}
}

func (m *model) checkAISettings(form *settingsForm, discover bool) {
	profile, err := aiSettingsValues(form, !discover)
	if !m.report(err, "") {
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	probe := &aiSettingsProbe{cancel: cancel}
	form.aiProbe, form.aiStatus = probe, "正在测试模型连接…"
	if discover {
		form.aiStatus, form.aiModels = "正在获取模型…", nil
	}
	key, headers := form.enteredAIKey(), strings.TrimSpace(form.aiHeaders.Text())
	m.repaint()
	m.workers.Go(func() {
		defer cancel()
		config, err := configuredAIModel(profile, key, headers)
		var models []string
		if err == nil {
			if discover {
				models, err = config.Models(ctx)
			} else {
				_, err = config.Extract(ctx, "测试待办：检查 TodoX 模型连接。", nil, time.Now())
			}
		}
		m.application.Post(func() {
			if m.settingsDraft != form || form.aiProbe != probe {
				return
			}
			form.aiProbe = nil
			switch {
			case err != nil:
				form.aiStatus = err.Error()
			case discover:
				form.aiModels = models
				form.aiStatus = fmt.Sprintf("已获取 %d 个模型", len(models))
			default:
				form.aiStatus = "模型连接正常"
			}
			m.repaint()
		})
	})
}
