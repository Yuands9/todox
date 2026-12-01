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
	uimarkdown "github.com/vivaui/viva/ui/markdown"
)

const (
	todoGitHub         = "https://github.com/Yuands9/todox"
	todoCNB            = "https://cnb.cool/yuands9/todox"
	todoReleaseAPI     = "https://api.github.com/repos/Yuands9/todox/releases"
	updateStartupDelay = 10 * time.Second
	updateInterval     = 6 * time.Hour
)

var todoVersion = "0.2.22"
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
	next     time.Time
	loading  bool
	problem  string
	releases []todoRelease
	history  todoReleaseHistory
	download *todoUpdateDownload
	staged   *todoUpdateDownload
	dialog   bool
	install  bool
	notes    uimarkdown.State
}

func (check *todoUpdateCheck) availableRelease() (todoRelease, bool) {
	if check != nil {
		for _, release := range check.releases {
			if newerThanTodo(release.Tag) {
				return release, true
			}
		}
	}
	return todoRelease{}, false
}

var todoReleaseHTTP = &http.Client{
	Timeout:       12 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func readTodoReleasePage(ctx context.Context, target string) ([]todoRelease, bool, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, false, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	request.Header.Set("User-Agent", "TodoX/"+todoVersion)
	response, err := todoReleaseHTTP.Do(request)
	if err != nil {
		return nil, false, fmt.Errorf("无法连接发布服务器：%w", err)
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusNotFound {
		return nil, false, fmt.Errorf("暂时无法读取 TodoX 的 GitHub 发布仓库")
	}
	if response.StatusCode != http.StatusOK {
		return nil, false, fmt.Errorf("无法读取发布记录（HTTP %d）", response.StatusCode)
	}
	var releases []todoRelease
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(&releases); err != nil {
		return nil, false, fmt.Errorf("无法读取发布记录：%w", err)
	}
	more := slices.ContainsFunc(response.Header.Values("Link"), func(link string) bool {
		return strings.Contains(link, `rel="next"`)
	})
	return releases, more, nil
}

func readTodoReleases(ctx context.Context, target string) ([]todoRelease, error) {
	releases, _, err := readTodoReleasePage(ctx, target)
	if err != nil {
		return nil, err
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
	if !isPreviewBuild() && m.settings.AutoUpdate {
		m.updateCheck.next = time.Now().Add(updateStartupDelay)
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
			m.updateCheck.next = time.Now().Add(updateStartupDelay)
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
		releases, err := readTodoReleases(m.ctx, todoReleaseAPI+"?per_page=20")
		m.application.Post(func() {
			if check != m.updateCheck {
				return
			}
			check.loading = false
			if err != nil {
				check.problem = err.Error()
			} else {
				check.releases = releases
			}
			if m.settings.AutoUpdate {
				check.next = time.Now().Add(updateInterval)
			}
			m.repaint()
			m.reschedule()
		})
	})
}

func (m *model) updateSettings(c ui.C, form *settingsForm, compact bool) {
	if isPreviewBuild() {
		ui.Wrap(c.Part("preview-updates"), "预览版通过单独的 EXE 更新。").FillWidth().Muted()
		m.releaseHistorySettings(c.Part("history"), form, compact)
		return
	}
	source := m.settings.UpdateSource
	if source != "cnb" {
		source = "github"
	}
	m.settingRow(c.Part("source"), "更新下载源", "选择更新包的下载来源。CNB 下载或校验失败时回退到 GitHub。", compact, func() {
		if ui.Select(c.Part("choice"), &source, []string{"github", "cnb"}, func(value string) string {
			if value == "cnb" {
				return "CNB"
			}
			return "GitHub（默认）"
		}).Width(150).Height(32).Label("更新下载源").Changed() {
			c.After(func() { m.saveUpdateSettings(source, m.settings.AutoUpdate) })
		}
	})
	auto := m.settings.AutoUpdate
	schedule := fmt.Sprintf("每次启动约 %g 秒后检查，运行期间每 %g 小时检查一次。", updateStartupDelay.Seconds(), updateInterval.Hours())
	if m.settingSwitch(c.Part("auto-update"), "自动检查更新", schedule, &auto) {
		c.After(func() { m.saveUpdateSettings(source, auto) })
	}
	m.releaseHistorySettings(c.Part("history"), form, compact)
}

func (m *model) requestUpdateCheck() {
	if isPreviewBuild() || m.ctx == nil {
		return
	}
	if m.updateCheck == nil {
		m.resetUpdateCheck()
	}
	check := m.updateCheck
	check.dialog = true
	if check.download == nil && check.staged == nil {
		m.checkForUpdates()
	}
	m.repaint()
}

func (check *todoUpdateCheck) dismissDialog() {
	check.dialog, check.install = false, false
	check.notes = uimarkdown.State{}
}

func (m *model) updateDialog(c ui.C, compact bool) {
	check := m.updateCheck
	if check == nil || !check.dialog {
		return
	}
	release, available := check.availableRelease()
	asset, ready := release.executable()
	job, staged := check.download, check.staged
	checking := check.loading && job == nil && staged == nil
	tag := release.Tag
	if job != nil {
		tag = job.tag
	} else if staged != nil {
		tag = staged.tag
	}
	title := "检查更新"
	switch {
	case check.install && staged != nil:
		title = "安装 " + staged.tag + "？"
	case !checking && tag != "":
		title = "TodoX " + tag + " 可更新"
	}
	notesHeight, width := float32(190), float32(570)
	if compact {
		notesHeight, width = 140, 350
	}
	if ui.Modal(c, &check.dialog, title, ui.ModalSpec{Width: width}, func() {
		ui.Column(c.Part("body")).FillWidth().Gap(10).Children(func() {
			switch {
			case checking:
				ui.Text(c, "正在检查新版本…").Muted()
			case check.install && staged != nil:
				ui.Wrap(c, "TodoX 将短暂退出并重新启动，继续使用当前数据目录。").FillWidth()
			case staged != nil:
				ui.Text(c, "更新已下载并校验，可以重启安装。").FontSize(12).Color(m.theme.Success)
			case job != nil:
				received := job.received.Load()
				label := fmt.Sprintf("正在下载并校验 · %s / %s", storageSize(received), storageSize(job.asset.Size))
				if job.fallback.Load() {
					label += " · 已切换到 GitHub"
				}
				ui.Wrap(c, label).FillWidth().Muted().FontSize(12)
				progress := float32(received) / float32(job.asset.Size)
				ui.Progress(c.Part("progress"), min(1, progress)).FillWidth().Height(5)
			case available:
				description := "此版本暂未提供可校验的 Windows x64 更新文件。"
				if ready {
					description = "当前版本 v" + todoVersion + " · Windows x64 · " + storageSize(asset.Size)
				}
				ui.Wrap(c, description).FillWidth().Muted().FontSize(12)
			case check.problem == "":
				ui.Text(c, "已是最新版本 v"+todoVersion)
			}
			if notes := todoReleaseNotes(release.Notes); !checking && !check.install && tag == release.Tag && notes != "" {
				height := min(notesHeight, max(56, check.notes.Height()+24))
				ui.Scroll(c.Part("notes-scroll")).FillWidth().Height(height).Scrollbars().Pad(12).
					Border(1, m.theme.Border).Radius(8).Children(func() {
					m.renderReleaseNotes(c.Part("notes"), &check.notes, notes)
				})
			}
			if check.problem != "" {
				ui.Wrap(c, check.problem).FillWidth().FontSize(12).Color(m.theme.Danger)
			}
		})
	}, func() {
		dismiss := "关闭"
		switch {
		case check.install:
			dismiss = "取消"
		case job != nil:
			dismiss = "后台下载"
			if ui.Button(c.Part("cancel-download"), "取消下载").Ghost().Height(32).Clicked() {
				c.After(job.cancel)
			}
		case !checking && tag != "":
			dismiss = "稍后"
		}
		if ui.Button(c.Part("dismiss"), dismiss).Ghost().Height(32).Clicked() {
			c.After(func() {
				if check.install {
					check.install = false
				} else {
					check.dismissDialog()
				}
				m.repaint()
			})
		}
		switch {
		case checking || job != nil:
		case check.install && staged != nil:
			if ui.Button(c.Part("confirm"), "确认安装并重启").Height(34).Radius(9).Clicked() {
				c.After(func() { m.installDownloadedUpdate(check, staged) })
			}
		case staged != nil:
			if ui.Button(c.Part("install"), "安装并重启").Height(34).Radius(9).Clicked() {
				c.After(func() { check.install = true; m.repaint() })
			}
		case ready:
			if ui.Button(c.Part("download"), "下载更新").Icon(downloadIcon).Height(34).Radius(9).Clicked() {
				c.After(func() { m.downloadUpdate(check, release, asset) })
			}
		case available:
			if settingsLink(c.Part("open"), "GitHub Release").Clicked() {
				c.After(func() { m.report(app.OpenURL(todoReleasesPage+"/tag/"+url.PathEscape(tag)), "") })
			}
		case check.problem != "":
			if ui.Button(c.Part("retry"), "重新检查").Icon(refreshIcon).Height(34).Radius(9).Clicked() {
				c.After(m.requestUpdateCheck)
			}
		}
	}) {
		check.dismissDialog()
		m.repaint()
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
		check.problem = "请先完成当前编辑、捕获或备份，再安装更新。"
		return
	}
	check.problem = ""
	if !m.report(verifyStagedTodoUpdate(job.path, job.asset), "") {
		_ = os.Remove(job.path)
		check.staged = nil
		check.problem = m.problem
		return
	}
	executable, err := os.Executable()
	if !m.report(err, "") {
		check.problem = m.problem
		return
	}
	update, err := replaceTodoExecutable(executable, job.path)
	if !m.report(err, "") {
		check.problem = m.problem
		return
	}
	m.restartUpdate = &update
	m.application.Quit()
}
