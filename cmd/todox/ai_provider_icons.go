//go:build windows || darwin

package main

import (
	"embed"
	"sync"

	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
)

//go:embed assets/ai-providers/*.png
var providerIconFiles embed.FS

var providerIcons = sync.OnceValue(func() map[string]gfx.Bitmap {
	icons := make(map[string]gfx.Bitmap)
	const dir = "assets/ai-providers"
	files, _ := providerIconFiles.ReadDir(dir)
	for _, file := range files {
		if data, err := providerIconFiles.ReadFile(dir + "/" + file.Name()); err == nil {
			icons[file.Name()] = thumbnail(data)
		}
	}
	return icons
})

var providerIconNames = map[string]string{
	"anthropic": "claude", "openai": "openai", "gemini": "gemini", "deepseek": "deepseek", "qwen": "qwen",
	"zhipu": "zhipu", "minimax": "minimax", "ollama": "ollama", "claude-code-cli": "claudecode", "codex-cli": "codex",
	"opencode-cli": "opencode", "cursor-cli": "cursor", "codebuddy-cli": "codebuddy", "grok-cli": "grok", "pi-cli": "pi",
}

func (m *model) aiProviderMark(c ui.C, provider string, size float32) {
	stem := providerIconNames[provider]
	if stem != "" {
		suffix := "-dark.png"
		if m.light {
			suffix = "-light.png"
		}
		icon := providerIcons()[stem+suffix]
		if icon.Width == 0 {
			icon = providerIcons()[stem+".png"]
		}
		if icon.Width > 0 {
			ui.Image(c, icon).Size(size, size).Shrink(0)
			return
		}
	}
	if provider == "kimi" || provider == "qoder-cli" {
		letter := "K"
		if provider == "qoder-cli" {
			letter = "Q"
		}
		ui.Row(c).Size(size, size).Shrink(0).Radius(4).Center().Background(m.theme.CardElevated).Children(func() {
			ui.Text(c, letter).FontSize(size * .66).Bold()
		})
		return
	}
	ui.Icon(c, customAPIIcon).Size(size, size).Color(m.theme.MutedForeground)
}

var (
	customAPIIcon = toolbarIcon(gfx.MoveTo(7, 7), gfx.LineTo(2, 12), gfx.LineTo(7, 17),
		gfx.MoveTo(17, 7), gfx.LineTo(22, 12), gfx.LineTo(17, 17), gfx.MoveTo(14, 5), gfx.LineTo(10, 19))
	downIcon = toolbarIcon(gfx.MoveTo(6, 9), gfx.LineTo(12, 15), gfx.LineTo(18, 9))
	eyeIcon  = toolbarIcon(gfx.MoveTo(2, 12), gfx.CubicTo(7, 4, 17, 4, 22, 12), gfx.CubicTo(17, 20, 7, 20, 2, 12),
		gfx.MoveTo(15, 12), gfx.CubicTo(15, 16, 9, 16, 9, 12), gfx.CubicTo(9, 8, 15, 8, 15, 12))
	eyeOffIcon = toolbarIcon(gfx.MoveTo(2, 12), gfx.CubicTo(7, 4, 17, 4, 22, 12), gfx.CubicTo(17, 20, 7, 20, 2, 12),
		gfx.MoveTo(4, 4), gfx.LineTo(20, 20))
)
