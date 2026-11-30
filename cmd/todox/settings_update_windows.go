package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/ui"
)

const (
	todoGitHub     = "https://github.com/Yuands9/todox"
	todoCNB        = "https://cnb.cool/yuands9/todox"
	todoReleaseAPI = "https://api.github.com/repos/Yuands9/todox/releases?per_page=20"
	updateInterval = 6 * time.Hour
)

var todoVersion = "0.2.19"
var todoBuild = "本地开发构建"

type todoRelease struct {
	Tag        string    `json:"tag_name"`
	Notes      string    `json:"body"`
	Published  time.Time `json:"published_at"`
	Draft      bool      `json:"draft"`
	PreRelease bool      `json:"prerelease"`
	Assets     []todoReleaseAsset
}

type todoUpdateCheck struct {
	next, checked time.Time
	loading       bool
	problem       string
	releases      []todoRelease
	download      *todoUpdateDownload
	staged        *todoUpdateDownload
	install       bool
}

func (check *todoUpdateCheck) hasUpdate() bool {
	if check != nil {
		for _, release := range check.releases {
			if newerThanTodo(release.Tag) {
				return true
			}
		}
	}
	return false
}

func readTodoReleases(ctx context.Context, target string) ([]todoRelease, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "TodoX/"+todoVersion)
	client := &http.Client{Timeout: 12 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	response, err := client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("无法连接发布服务器：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, fmt.Errorf("暂时无法读取 TodoX 的 GitHub 发布仓库")
	}
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("无法读取发布记录（HTTP %d）", response.StatusCode)
	}
	var releases []todoRelease
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&releases); err != nil {
		return nil, fmt.Errorf("无法读取发布记录：%w", err)
	}
	var stable []todoRelease
	for _, release := range releases {
		if !release.Draft && !release.PreRelease && release.Tag != "" {
			stable = append(stable, release)
		}
	}
	slices.SortStableFunc(stable, func(a, b todoRelease) int {
		left, _ := releaseVersion(a.Tag)
		right, _ := releaseVersion(b.Tag)
		for i := range left {
			if left[i] != right[i] {
				if left[i] > right[i] {
					return -1
				}
				return 1
			}
		}
		return 0
	})
	return stable, nil
}

func releaseVersion(tag string) ([3]int, bool) {
	var version [3]int
	parts := strings.Split(strings.TrimPrefix(tag, "v"), ".")
	if len(parts) != len(version) {
		return version, false
	}
	for i, part := range parts {
		value, err := strconv.Atoi(part)
		if err != nil || value < 0 || strconv.Itoa(value) != part {
			return version, false
		}
		version[i] = value
	}
	return version, true
}

func newerThanTodo(tag string) bool {
	version, valid := releaseVersion(tag)
	if !valid {
		return false
	}
	current, _ := releaseVersion(todoVersion)
	for i, value := range version {
		if value != current[i] {
			return value > current[i]
		}
	}
	return false
}

func (m *model) resetUpdateCheck() {
	if m.updateCheck != nil {
		m.updateCheck.close()
	}
	m.updateCheck = new(todoUpdateCheck)
	if m.settings.AutoUpdate {
		m.updateCheck.next = time.Now().Add(10 * time.Second)
	}
}

func (check *todoUpdateCheck) close() {
	if check.download != nil {
		check.download.cancel()
		_ = os.Remove(check.download.path)
	}
	if check.staged != nil {
		_ = os.Remove(check.staged.path)
	}
}

func (m *model) saveUpdateSettings(source string, automatic bool) {
	settings := m.settings
	settings.UpdateSource, settings.AutoUpdate = source, automatic
	if !m.report(m.store.SaveSettings(settings), "已保存更新设置") {
		return
	}
	autoChanged := automatic != m.settings.AutoUpdate
	m.settings = settings
	if m.updateCheck == nil {
		m.resetUpdateCheck()
	} else if autoChanged {
		m.updateCheck.next = time.Time{}
		if settings.AutoUpdate && !m.updateCheck.loading {
			m.updateCheck.next = time.Now().Add(10 * time.Second)
		}
	}
	m.reschedule()
}

func (m *model) checkForUpdates() {
	if m.updateCheck == nil {
		m.resetUpdateCheck()
	}
	check := m.updateCheck
	if check.loading {
		return
	}
	check.loading, check.problem = true, ""
	check.next = time.Time{}
	m.repaint()
	m.workers.Go(func() {
		releases, err := readTodoReleases(m.ctx, todoReleaseAPI)
		m.application.Post(func() {
			if check != m.updateCheck {
				return
			}
			check.loading, check.checked = false, time.Now()
			if err != nil {
				check.problem = err.Error()
			} else {
				check.releases = releases
			}
			if m.settings.AutoUpdate {
				check.next = check.checked.Add(updateInterval)
			}
			m.repaint()
			m.reschedule()
		})
	})
}

func (m *model) updateSettings(c ui.C, form *settingsForm, compact bool) {
	check := m.updateCheck
	if check != nil {
		m.updateDownloadSettings(c.Part("update-package"), check, compact)
	}
	source := m.settings.UpdateSource
	if source != "cnb" {
		source = "github"
	}
	m.settingRow(c.Part("source"), "更新下载源", "使用 TodoX 官方发布。CNB 下载或校验失败时会回退到 GitHub。", compact, func() {
		if ui.Select(c.Part("choice"), &source, []string{"github", "cnb"}, func(value string) string {
			if value == "cnb" {
				return "CNB"
			}
			return "GitHub（默认）"
		}).Width(155).Height(34).Label("更新下载源").Changed() {
			c.After(func() { m.saveUpdateSettings(source, m.settings.AutoUpdate) })
		}
	})
	auto := m.settings.AutoUpdate
	if m.settingSwitch(c.Part("auto-update"), "自动检查更新", "每次启动后检查，运行期间每 6 小时检查一次。", &auto) {
		c.After(func() { m.saveUpdateSettings(source, auto) })
	}
	loading := check != nil && check.loading
	m.settingRow(c.Part("history"), "更新日志", "当前版本 v"+todoVersion, compact, func() {
		ui.Row(c.Part("history-actions")).Gap(8).Items(ui.Center).Children(func() {
			label := "检查更新"
			if loading {
				label = "正在检查…"
			}
			if ui.Button(c.Part("check"), label).Icon(refreshIcon).Height(34).Radius(9).Disabled(loading).Clicked() {
				c.After(m.checkForUpdates)
			}
			if settingsLink(c.Part("github-releases"), "GitHub Releases").Clicked() {
				c.After(func() { m.report(app.OpenURL(todoGitHub+"/releases"), "") })
			}
		})
	})
	if check == nil {
		return
	}
	if check.problem != "" {
		ui.Wrap(c.Part("update-error"), check.problem).FillWidth().FontSize(12).Color(m.theme.Danger)
	} else if !check.checked.IsZero() && len(check.releases) == 0 {
		ui.Text(c.Part("no-releases"), "暂无公开的正式版本。").Muted().FontSize(13)
	}
	for _, release := range check.releases {
		entry := c.Part("release").Key(release.Tag)
		description := ""
		if !release.Published.IsZero() {
			description = release.Published.Local().Format("2006-01-02")
		}
		if newerThanTodo(release.Tag) {
			description = strings.TrimSpace("有新版本  " + description)
		}
		m.settingRow(entry, release.Tag, description, compact, func() {
			ui.Row(entry.Part("actions")).Gap(8).Items(ui.Center).Children(func() {
				if release.Notes != "" && settingsAction(entry.Part("details"), "版本说明").Clicked() {
					if form.expandedRelease == release.Tag {
						form.expandedRelease = ""
					} else {
						form.expandedRelease = release.Tag
					}
				}
				if settingsLink(entry.Part("open"), "打开发行版").Clicked() {
					target := todoGitHub + "/releases/tag/" + url.PathEscape(release.Tag)
					c.After(func() { m.report(app.OpenURL(target), "") })
				}
			})
		})
		if form.expandedRelease == release.Tag {
			notes := []rune(release.Notes)
			if len(notes) > 2400 {
				notes = append(notes[:2400], '…')
			}
			ui.Wrap(entry.Part("notes"), string(notes)).FillWidth().PadX(14).FontSize(13).Muted()
		}
	}
}

func (m *model) updateDownloadSettings(c ui.C, check *todoUpdateCheck, compact bool) {
	if job := check.download; job != nil {
		progress := float32(job.received.Load()) / float32(job.asset.Size)
		label := "正在下载 " + job.tag
		if job.fallback.Load() {
			label += " · 已切换到 GitHub"
		}
		m.settingRow(c, label, fmt.Sprintf("%d%% · %s / %s", int(progress*100), storageSize(job.received.Load()), storageSize(job.asset.Size)), true, func() {
			ui.Progress(c.Part("progress"), min(1, progress)).FillWidth()
			if settingsAction(c.Part("cancel-download"), "取消下载").Clicked() {
				c.After(job.cancel)
			}
		})
		return
	}
	if job := check.staged; job != nil {
		m.settingRow(c, job.tag+" 已下载", "安装后会自动重新打开 TodoX，并继续使用当前数据目录。", compact, func() {
			if ui.Button(c.Part("install"), "安装并重启").Height(34).Radius(9).Clicked() {
				c.After(func() { check.install = true; m.repaint() })
			}
		})
		if check.install {
			m.settingRow(c.Part("confirm-install"), "安装 "+job.tag+"？", "TodoX 将短暂退出并重新启动。", compact, func() {
				ui.Row(c.Part("install-actions")).Gap(7).Items(ui.Center).Children(func() {
					if settingsAction(c.Part("cancel"), "取消").Clicked() {
						c.After(func() { check.install = false; m.repaint() })
					}
					if ui.Button(c.Part("confirm"), "确认安装并重启").Height(34).Radius(9).Clicked() {
						c.After(func() { m.installDownloadedUpdate(check, job) })
					}
				})
			})
		}
		return
	}
	for _, release := range check.releases {
		if !newerThanTodo(release.Tag) {
			continue
		}
		asset, ready := release.executable()
		description := "此版本暂未提供可校验的 Windows x64 更新文件。"
		if ready {
			description = "Windows x64 · " + storageSize(asset.Size)
		}
		m.settingRow(c, "发现新版本 "+release.Tag, description, compact, func() {
			if ui.Button(c.Part("download"), "下载更新").Icon(downloadIcon).Height(34).Radius(9).Disabled(!ready).Clicked() {
				c.After(func() { m.downloadUpdate(check, release, asset) })
			}
		})
		return
	}
}

func (m *model) downloadUpdate(check *todoUpdateCheck, release todoRelease, asset todoReleaseAsset) {
	if check != m.updateCheck || check.download != nil || check.staged != nil {
		return
	}
	executable, err := os.Executable()
	if !m.report(err, "") {
		return
	}
	file, err := os.CreateTemp(filepath.Dir(executable), ".todox-update-*")
	if !m.report(err, "") {
		return
	}
	path := file.Name()
	if !m.report(file.Close(), "") {
		_ = os.Remove(path)
		return
	}
	ctx, cancel := context.WithCancel(m.ctx)
	job := &todoUpdateDownload{tag: release.Tag, path: path, asset: asset, cancel: cancel}
	check.download, check.problem = job, ""
	mirror := m.settings.UpdateSource == "cnb"
	m.repaint()
	m.repaintUpdateProgress(check, job)
	m.workers.Go(func() {
		defer cancel()
		var err error
		if mirror {
			target := todoCNB + "/-/releases/download/" + release.Tag + "/" + updateExecutable
			err = receiveTodoUpdate(ctx, cnbUpdateHTTP, target, asset, path, job)
			if err != nil && ctx.Err() == nil {
				job.fallback.Store(true)
				job.received.Store(0)
				err = receiveTodoUpdate(ctx, githubUpdateHTTP, asset.URL, asset, path, job)
			}
		} else {
			err = receiveTodoUpdate(ctx, githubUpdateHTTP, asset.URL, asset, path, job)
		}
		if ctx.Err() != nil {
			err = ctx.Err()
		}
		if err != nil {
			_ = os.Remove(path)
		}
		m.application.Post(func() {
			if check != m.updateCheck || check.download != job {
				_ = os.Remove(path)
				return
			}
			check.download = nil
			switch err {
			case nil:
				check.staged = job
			case context.Canceled:
				m.report(nil, "已取消更新下载")
			default:
				check.problem = "下载更新失败：" + err.Error()
			}
			m.repaint()
		})
	})
}

func (m *model) repaintUpdateProgress(check *todoUpdateCheck, job *todoUpdateDownload) {
	m.application.PostAfter(160*time.Millisecond, func() {
		if m.updateCheck == check && check.download == job {
			m.repaint()
			m.repaintUpdateProgress(check, job)
		}
	})
}

func (m *model) installDownloadedUpdate(check *todoUpdateCheck, job *todoUpdateDownload) {
	check.install = false
	m.repaint()
	if m.restoring || m.backupBusy || m.captureBusy || m.draft != nil && m.draft.dirty() ||
		m.settingsDraft != nil && m.settingsDraft.aiEditing && m.settingsDraft.aiDirty() {
		m.fail(fmt.Errorf("请先完成当前编辑、捕获或备份，再安装更新"))
		return
	}
	if !m.report(verifyStagedTodoUpdate(job.path, job.asset), "") {
		_ = os.Remove(job.path)
		check.staged = nil
		return
	}
	executable, err := os.Executable()
	if !m.report(err, "") {
		return
	}
	update, err := replaceTodoExecutable(executable, job.path)
	if !m.report(err, "") {
		return
	}
	m.restartUpdate = &update
	m.application.Quit()
}
