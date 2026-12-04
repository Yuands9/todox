//go:build windows || darwin

package main

import (
	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	"todox/internal/desktop/assets"
)

const (
	workspaceInset = 8
	toolRailWidth  = 44
	titlebarHeight = 34
)

var controlStyles = ui.Styles{
	Button: func(theme gfx.Theme, variant components.ButtonVariant, state gfx.State) components.ButtonLook {
		look := components.ButtonRecipe(theme, variant, state)
		look.Shadow = gfx.ShadowNone
		switch variant {
		case components.ButtonOutline:
			look.Background = theme.Card
			if state.Hovered || state.Pressed {
				look.Background = theme.Hover
			}
			if !state.FocusVisible && !state.Invalid {
				look.Border = theme.Border
			}
		case components.ButtonDestructiveOutline:
			if !state.FocusVisible && !state.Invalid {
				look.Border = theme.Danger
				look.Border.Alpha *= .55
			}
		}
		if state.Disabled && (variant == components.ButtonOutline || variant == components.ButtonDestructiveOutline) {
			look.Border.Alpha *= .5
		}
		if variant == components.ButtonLink {
			look.Foreground, look.Underlined = theme.Ring, true
			if state.Disabled {
				look.Foreground.Alpha *= .5
			}
		}
		return look
	},
	TextEntry: func(theme gfx.Theme, state gfx.State) components.TextEntryLook {
		return desktopEntryLook(theme, state)
	},
	Select: func(theme gfx.Theme, state gfx.State, placeholder bool) (components.TextEntryLook, gfx.Color, gfx.Color) {
		foreground := theme.Foreground
		if placeholder || state.Disabled {
			foreground = theme.MutedForeground
		}
		return desktopEntryLook(theme, state), foreground, theme.MutedForeground
	},
	Checkbox: func(theme gfx.Theme, state gfx.State) components.CheckboxLook {
		theme.Input = theme.MutedForeground
		theme.Input.Alpha = .7
		return components.CheckboxRecipe(theme, state)
	},
	Switch: func(theme gfx.Theme, state gfx.State, progress float32) components.SwitchLook {
		theme.Input = theme.MutedForeground
		theme.Primary = theme.Ring
		return components.SwitchRecipe(theme, state, progress)
	},
}

func desktopEntryLook(theme gfx.Theme, state gfx.State) components.TextEntryLook {
	fill, border := theme.Muted, theme.Border
	if (state.Hovered || state.Focused) && !state.Disabled {
		fill = theme.Hover
	}
	if state.FocusVisible {
		border = theme.Ring
	}
	if state.Invalid {
		border = theme.Danger
	}
	return components.TextEntryLook{Fill: fill, Border: border, BorderWidth: 1, Radius: theme.Metrics.RadiusControl}
}

// Colors and density follow EditorX's native workspace palette.
func seriesTheme(light bool) gfx.Theme {
	theme := gfx.DarkTheme()
	theme.Background = gfx.RGB(24, 24, 24)
	theme.Foreground = gfx.RGB(229, 229, 229)
	theme.Card = gfx.RGB(29, 30, 32)
	theme.CardElevated = gfx.RGB(47, 49, 54)
	theme.Popover = gfx.RGB(38, 39, 41)
	theme.Muted = gfx.RGB(35, 36, 38)
	theme.MutedForeground = gfx.RGB(157, 162, 172)
	theme.Border = gfx.RGB(49, 52, 57)
	theme.Hover = gfx.RGB(47, 50, 53)
	theme.Primary = gfx.RGB(229, 233, 240)
	theme.PrimaryForeground = gfx.RGB(30, 33, 39)
	theme.Secondary = gfx.RGB(55, 57, 60)
	theme.SecondaryForeground = gfx.RGB(242, 242, 242)
	theme.Selection = gfx.RGB(58, 67, 78)
	theme.SelectionForeground = gfx.RGB(247, 247, 247)
	theme.Ring = gfx.RGB(151, 182, 230)
	metrics := theme.Metrics.WithDensity(gfx.DensityCompact)
	if light {
		theme = gfx.LightTheme()
		theme.Background = gfx.RGB(255, 255, 255)
		theme.Foreground = gfx.RGB(38, 44, 53)
		theme.Card = gfx.RGB(245, 246, 248)
		theme.CardElevated = gfx.RGB(232, 235, 240)
		theme.Popover = theme.Background
		theme.Muted = gfx.RGB(239, 241, 244)
		theme.MutedForeground = gfx.RGB(96, 105, 118)
		theme.Border = gfx.RGB(218, 223, 230)
		theme.Hover = gfx.RGB(230, 235, 242)
		theme.Primary = gfx.RGB(44, 100, 178)
		theme.PrimaryForeground = theme.Background
		theme.Secondary = gfx.RGB(222, 232, 246)
		theme.SecondaryForeground = gfx.RGB(31, 72, 127)
		theme.Selection = gfx.RGB(190, 216, 252)
		theme.SelectionForeground = theme.Foreground
		theme.Ring = gfx.RGB(45, 99, 172)
		theme.Success = gfx.RGB(30, 112, 68)
		theme.Danger = gfx.RGB(178, 46, 56)
	}
	theme.CardForeground, theme.PopoverForeground = theme.Foreground, theme.Foreground
	theme.Accent, theme.AccentForeground = theme.Hover, theme.Foreground
	theme.Input = theme.Background
	theme.Input.Alpha = 0
	theme.Metrics = metrics
	theme.Metrics.RadiusSurface = 18
	theme.Transition = gfx.Motion{}
	theme = theme.WithFontSize(14).WithRadius(8)
	theme.Metrics.FontSizeS = 12
	return theme
}

var darkIcon = app.WindowIcon{Size: 64, RGBA: assets.Icon(64, false)}
var lightIcon = app.WindowIcon{Size: 64, RGBA: assets.Icon(64, true)}

func (m *model) windowIcon() app.WindowIcon {
	if m.light {
		return lightIcon
	}
	return darkIcon
}

func (m *model) applyTheme() {
	m.light = m.settings.Theme == "light" || m.settings.Theme == "system" && app.SystemAppearance() == app.AppearanceLight
	m.theme = seriesTheme(m.light)
	appearance := app.AppearanceDark
	if m.light {
		appearance = app.AppearanceLight
	}
	app.SetNativeAppearance(appearance)
	icon := m.windowIcon()
	for _, window := range []*app.Window{m.workbench, m.panel, m.preview} {
		if window != nil {
			_ = window.SetIcon(icon)
		}
	}
	if m.tray != nil {
		_ = m.tray.SetIcon(icon.StatusIcon(32))
	}
	if m.ball != nil {
		m.ball.SetAppearance(m.light, m.ballAppearance())
		m.ball.SetDockOptions(m.ballDockOptions())
	}
}

func (m *model) toggleTheme() {
	settings := m.settings
	settings.Theme = "light"
	if m.light {
		settings.Theme = "dark"
	}
	if m.report(m.store.SaveSettings(settings), "") {
		m.settings = settings
		if m.settingsDraft != nil {
			m.settingsDraft.value.Theme = settings.Theme
		}
		m.applyTheme()
		m.repaint()
	}
}
