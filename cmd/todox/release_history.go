//go:build windows || darwin

package main

import (
	"fmt"
	"net/url"
	"slices"
	"strings"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	uimarkdown "github.com/vivaui/viva/ui/markdown"
)

const todoReleasesPage = todoGitHub + "/releases"
const releaseHistoryPageSize = 5

type todoReleaseHistory struct {
	entries        []todoRelease
	page, nextPage int
	loading        bool
	problem        string
}

func (m *model) loadReleaseHistory(page int) {
	if m.ctx == nil {
		return
	}
	if m.updateCheck == nil {
		m.resetUpdateCheck()
	}
	check := m.updateCheck
	history := &check.history
	if history.loading {
		return
	}
	history.loading, history.page, history.problem = true, page, ""
	m.repaint()
	m.workers.Go(func() {
		target := fmt.Sprintf("%s?per_page=%d&page=%d", todoReleaseAPI, releaseHistoryPageSize, page)
		releases, more, err := readTodoReleasePage(m.ctx, target)
		if err != nil && page == 1 && m.ctx.Err() == nil {
			if release, mirrorErr := readCNBTodoRelease(m.ctx, ""); mirrorErr == nil {
				releases, more, err = []todoRelease{release}, false, nil
			}
		}
		m.application.Post(func() {
			if check != m.updateCheck {
				return
			}
			history.loading = false
			if err != nil {
				history.problem = err.Error()
				m.repaint()
				return
			}
			if page == 1 {
				history.entries = nil
			}
			for _, release := range releases {
				switch release.Tag {
				case "", ".", "..":
					continue
				}
				if release.Draft || slices.ContainsFunc(history.entries, func(entry todoRelease) bool { return entry.Tag == release.Tag }) {
					continue
				}
				release.Assets = nil
				history.entries = append(history.entries, release)
			}
			history.nextPage = 0
			if more {
				history.nextPage = page + 1
			}
			m.repaint()
		})
	})
}

func (m *model) releaseHistorySettings(c ui.C, form *settingsForm, compact bool) {
	check := m.updateCheck
	heading := func() {
		ui.Column(c.Part("heading")).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, "更新日志").FontSize(16).Bold()
			ui.Text(c, "当前版本 v"+todoVersion).FontSize(12).Muted()
		})
	}
	actions := func() {
		label, icon := "检查更新", refreshIcon
		if check != nil && check.staged != nil {
			label, icon = "查看已下载的更新", updateAvailableIcon
		} else if check != nil && check.download != nil {
			label, icon = "查看下载进度", updateAvailableIcon
		}
		if !isPreviewBuild() && settingsPrimaryAction(c.Part("check"), label).Icon(icon).Height(34).Clicked() {
			c.After(m.requestUpdateCheck)
		}
		if ui.Button(c.Part("github"), "GitHub Releases").Icon(externalLinkIcon).Link().Height(32).Shrink(0).Clicked() {
			c.After(func() { m.report(app.OpenURL(todoReleasesPage), "") })
		}
		const refreshLabel = "刷新更新日志"
		if ui.Button(c.Part("refresh-history"), refreshLabel).Icon(refreshIcon).IconOnly().Secondary().Size(34, 34).
			Radius(9).Shrink(0).Tooltip(refreshLabel).Disabled(check != nil && check.history.loading).Clicked() {
			c.After(func() { m.loadReleaseHistory(1) })
		}
	}
	if compact {
		ui.Column(c.Part("header")).FillWidth().Gap(7).Children(func() {
			heading()
			ui.Flow(c.Part("actions")).FillWidth().Gap(7).Items(ui.Center).Children(actions)
		})
	} else {
		ui.Row(c.Part("header")).FillWidth().Gap(8).Items(ui.Center).Children(func() {
			heading()
			actions()
		})
	}
	if check == nil {
		return
	}
	history := &check.history
	latest := todoRelease{}
	for _, release := range history.entries {
		if !release.PreRelease && newerThanTodo(release.Tag) {
			latest = release
			break
		}
	}
	for _, release := range history.entries {
		m.releaseHistoryEntry(c.Part("release").Key(release.Tag), form, release, release.Tag == latest.Tag)
	}
	switch {
	case history.loading:
		ui.Text(c.Part("loading"), "正在读取版本历史…").Muted().FontSize(12)
		return
	case history.problem != "":
		ui.Wrap(c.Part("load-error"), history.problem).FillWidth().FontSize(12).Color(m.theme.Danger)
	case len(history.entries) == 0 && history.page > 0:
		ui.Text(c.Part("empty"), "暂无公开版本。").Muted().FontSize(12)
	}
	label, icon, next := "加载更多版本", downIcon, history.nextPage
	if history.problem != "" {
		label, icon, next = "重试", refreshIcon, history.page
	}
	if next > 0 {
		ui.Row(c.Part("pagination")).FillWidth().Justify(ui.Center).PadY(6).Children(func() {
			if settingsPrimaryAction(c.Part("more"), label).Icon(icon).Secondary().Height(34).Clicked() {
				c.After(func() { m.loadReleaseHistory(next) })
			}
		})
	}
}

func (m *model) releaseHistoryEntry(c ui.C, form *settingsForm, release todoRelease, newer bool) {
	expanded := form.expandedRelease == release.Tag
	ui.Column(c).FillWidth().Radius(10).Border(1, m.theme.Border).Background(m.theme.Background).Children(func() {
		header := ui.Row(c.Part("summary")).FillWidth().Height(42).PadX(12).Gap(10).Items(ui.Center).Radius(9).
			HitWith(ui.ID(c), release.Tag, gfx.HitOptions{Role: gfx.RoleButton, Selected: expanded}).
			Hover(ui.Look{}.Background(m.theme.Hover)).Focus(ui.Look{}.Background(m.theme.Hover))
		header.Children(func() {
			ui.Text(c, release.Tag).Bold().FontSize(14).MinWidth(0).Ellipsis()
			if !release.Published.IsZero() {
				ui.Text(c, release.Published.Local().Format("2006-01-02")).Shrink(0).FontSize(12).Muted()
			}
			ui.Slot(c).Grow(1)
			switch {
			case !isPreviewBuild() && strings.TrimPrefix(release.Tag, "v") == todoVersion:
				ui.Text(c, "当前版本").Shrink(0).FontSize(12).Color(m.theme.Success)
			case newer:
				ui.Text(c, "有新版本").Shrink(0).FontSize(12).Color(m.theme.Success)
			case release.PreRelease:
				ui.Text(c, "预发布").Shrink(0).FontSize(12).Muted()
			}
			icon := nextIcon
			if expanded {
				icon = downIcon
			}
			ui.Icon(c, icon).Size(16, 16).Shrink(0).Color(m.theme.MutedForeground)
		})
		if header.Clicked() {
			c.After(func() {
				form.expandedRelease = release.Tag
				if expanded {
					form.expandedRelease = ""
				}
				form.releaseNotes = uimarkdown.State{}
				m.repaint()
			})
		}
		if !expanded {
			return
		}
		ui.Slot(c).FillWidth().Height(1).Background(m.theme.Border)
		ui.Column(c.Part("detail")).FillWidth().Pad(12).Gap(8).Children(func() {
			if notes := todoReleaseNotes(release.Notes); notes != "" {
				m.renderReleaseNotes(c.Part("notes"), &form.releaseNotes, notes)
			} else {
				ui.Text(c, "此版本没有更新说明。").Muted().FontSize(12)
			}
			link := "GitHub Release"
			if release.Mirror {
				link = "CNB Release"
			}
			if settingsLink(c.Part("link"), link).Clicked() {
				c.After(func() { m.report(app.OpenURL(release.pageURL()), "") })
			}
		})
	})
}

func todoReleaseNotes(body string) string {
	if _, notes, ok := strings.Cut(body, "## 本次更新"); ok {
		body = notes
	}
	notes, _, _ := strings.Cut(body, "## SHA-256")
	return strings.TrimSpace(notes)
}

func (m *model) renderReleaseNotes(c ui.C, state *uimarkdown.State, source string) {
	state.Source = source
	state.Style = uimarkdown.Style{Size: 13, LineHeight: 21}
	state.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
		link, found := state.LinkIndex(event.Target)
		if !found || event.Kind != gfx.PointerUp || event.Button != gfx.PointerButtonPrimary {
			return gfx.EventResult{}
		}
		address, err := url.Parse(state.Link(link))
		if err == nil && (address.Scheme == "https" || address.Scheme == "http") && address.Host != "" && address.User == nil {
			m.report(app.OpenURL(address.String()), "")
		}
		return gfx.EventResult{Handled: true}
	}
	height := max(24, state.Height())
	uimarkdown.View(c, "更新内容", state).FillWidth().Height(height).DrawOver(func(d *ui.DrawContext) {
		if max(24, state.Height()) != height {
			d.Canvas.RequestFrame()
		}
	})
}
