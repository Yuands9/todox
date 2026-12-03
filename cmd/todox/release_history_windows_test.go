package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

type releaseHistoryTestTransport func(*http.Request) (*http.Response, error)

func (request releaseHistoryTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	return request(r)
}

func TestUpdateSettingsHistoryAndDialog(t *testing.T) {
	current := "v" + todoVersion
	version, _ := releaseVersion(todoVersion)
	newer := fmt.Sprintf("v%d.0.0", version[0]+1)
	const older = "v0.1.50"
	var firstPage, moreRequests, updateRequests atomic.Int32
	originalClient := todoReleaseHTTP
	todoReleaseHTTP = &http.Client{Transport: releaseHistoryTestTransport(func(request *http.Request) (*http.Response, error) {
		if request.URL.Path != "/repos/Yuands9/todox/releases" {
			return nil, fmt.Errorf("unexpected release request %s", request.URL)
		}
		var body string
		header := make(http.Header)
		switch query := request.URL.Query(); {
		case query.Get("per_page") == "20":
			updateRequests.Add(1)
			body = fmt.Sprintf(`[{"tag_name":%q,"body":"### 本次改进\n- 测试更新说明","assets":[{"name":%q,"size":4096,"state":"uploaded","digest":%q,"browser_download_url":%q}]}]`,
				newer, updateExecutable, "sha256:"+strings.Repeat("a", 64), todoReleasesPage+"/download/"+newer+"/"+updateExecutable)
		case query.Get("per_page") == "5" && query.Get("page") == "1":
			firstPage.Add(1)
			header.Set("Link", `<https://api.github.com/repos/Yuands9/todox/releases?per_page=5&page=2>; rel="next"`)
			body = fmt.Sprintf(`[{"tag_name":%q,"published_at":"2026-11-30T03:00:00Z"},{"tag_name":%q,"published_at":"2026-11-29T03:00:00Z","body":"### 界面改进\n- 点整行可以展开日志。\n- 版本与日期保持同一行。"}]`, current, older)
		case query.Get("per_page") == "5" && query.Get("page") == "2":
			moreRequests.Add(1)
			body = fmt.Sprintf(`[{"tag_name":%q},{"tag_name":"v0.1.20"}]`, older)
		default:
			return nil, fmt.Errorf("unexpected query %s", request.URL.RawQuery)
		}
		return &http.Response{StatusCode: http.StatusOK, Header: header, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	defer func() { todoReleaseHTTP = originalClient }()

	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	result := make(chan error, 1)
	if err := app.RunApplication(func(application *app.Application) error {
		m := &model{application: application, ctx: t.Context(), store: store, settings: todo.DefaultSettings(), theme: seriesTheme(false)}
		if err := m.open(true, nil); err != nil {
			return err
		}
		m.panel.Hide()
		m.openSettings()
		page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
		session, err := headless.Open(ui.Configure(page, app.Config{Width: 1200, Height: 850}), nil, headless.Options{})
		if err != nil {
			return err
		}
		finish := func(err error) {
			session.Close()
			result <- err
			application.Quit()
		}
		if err := session.ClickLabel("button:更新"); err != nil {
			session.Close()
			return err
		}
		history := &m.updateCheck.history
		expandedAndLoad := func() error {
			if firstPage.Load() != 1 || moreRequests.Load() != 0 || updateRequests.Load() != 0 ||
				len(history.entries) != 2 || history.nextPage != 2 || !session.HasText("当前版本") {
				return fmt.Errorf("opening settings did not load a separate first history page")
			}
			for _, label := range []string{"combobox:更新下载源", "option:CNB", "switch:自动检查更新"} {
				if err := session.ClickLabel(label); err != nil {
					return err
				}
			}
			saved, err := store.Settings()
			if err != nil || saved.UpdateSource != "cnb" || saved.AutoUpdate {
				return fmt.Errorf("update preferences were not saved: %v", err)
			}
			for _, label := range []string{"combobox:更新下载源", "option:GitHub（默认）"} {
				if err := session.ClickLabel(label); err != nil {
					return err
				}
			}
			if err := session.ClickLabel("button:" + older); err != nil {
				return err
			}
			if err := session.Frame(); err != nil {
				return err
			}
			if !session.HasText("点整行可以展开日志。") || !session.HasText("版本与日期保持同一行。") {
				return fmt.Errorf("release notes did not render inside the expanded row")
			}
			if err := session.ClickLabel("button:GitHub Release"); err != nil {
				return err
			}
			if target, _ := session.Driver().LastOpenedURL(); target != todoReleasesPage+"/tag/"+older {
				return fmt.Errorf("the release link opened %q", target)
			}
			if directory := os.Getenv("TODOX_TEST_PREVIEW_DIR"); directory != "" {
				if err := session.Screenshot(filepath.Join(directory, "todox-updates-expanded.png")); err != nil {
					return err
				}
			}
			if err := session.ClickLabel("button:" + older); err != nil {
				return err
			}
			return session.ClickLabel("button:加载更多版本")
		}
		paginatedAndRefresh := func() error {
			if moreRequests.Load() != 1 || len(history.entries) != 3 || history.nextPage != 0 {
				return fmt.Errorf("load more did not append a unique second page")
			}
			return session.ClickLabel("button:刷新更新日志")
		}
		refreshedAndCheck := func() error {
			if firstPage.Load() != 2 || updateRequests.Load() != 0 || len(history.entries) != 2 {
				return fmt.Errorf("refresh did not reload the first history page independently")
			}
			return session.ClickLabel("button:检查更新")
		}
		verifyDialog := func() error {
			if updateRequests.Load() != 1 || firstPage.Load() != 2 || !m.updateCheck.dialog {
				return fmt.Errorf("check for updates did not open an independent dialog")
			}
			if _, err := session.Locate("button:下载更新"); err != nil {
				return err
			}
			if err := session.Frame(); err != nil {
				return err
			}
			if !session.HasText("测试更新说明") {
				return fmt.Errorf("the update dialog did not render the release details")
			}
			if directory := os.Getenv("TODOX_TEST_PREVIEW_DIR"); directory != "" {
				if err := session.Screenshot(filepath.Join(directory, "todox-update-dialog.png")); err != nil {
					return err
				}
			}
			m.updateCheck.staged = &todoUpdateDownload{tag: newer}
			if err := session.Frame(); err != nil {
				return err
			}
			if err := session.ClickLabel("button:安装并重启"); err != nil {
				return err
			}
			if _, err := session.Locate("button:确认安装并重启"); err != nil {
				return err
			}
			if err := session.ClickLabel("button:取消"); err != nil {
				return err
			}
			if m.updateCheck.install || m.updateCheck.staged == nil || !m.updateCheck.dialog {
				return fmt.Errorf("cancel did not return to the downloaded update")
			}
			return nil
		}
		checks := []func() error{expandedAndLoad, paginatedAndRefresh, refreshedAndCheck, verifyDialog}
		var verifyNext func()
		verifyNext = func() {
			go func() {
				m.workers.Wait()
				application.Post(func() {
					if err := session.Frame(); err != nil {
						finish(err)
						return
					}
					if err := checks[0](); err != nil {
						finish(err)
						return
					}
					checks = checks[1:]
					if len(checks) == 0 {
						finish(nil)
					} else {
						verifyNext()
					}
				})
			}()
		}
		verifyNext()
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("application exited before update settings checks finished")
	}
}
