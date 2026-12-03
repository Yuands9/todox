package main

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func TestCompactTaskPasteInTitle(t *testing.T) {
	m := &model{settings: todo.DefaultSettings(), theme: seriesTheme(false)}
	m.newTask()
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, true) }})
	canvas := new(gfx.Canvas)
	config := m.configureTaskWorkspace(page, canvas, app.Config{Width: panelWidth, Height: panelHeight})
	session, err := headless.Open(config, canvas, headless.Options{Scale: 1})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if err := session.ClickLabel("任务内容"); err != nil {
		t.Fatal(err)
	}
	session.Driver().SetClipboard("整理截图")
	if handled, err := session.Driver().ShortcutChord(gfx.ModifierControl, 'v'); err != nil || !handled || m.draft.task.Title != "整理截图" {
		t.Fatalf("text paste in title yielded %q (handled=%v, err=%v)", m.draft.task.Title, handled, err)
	}
	picture := testTaskPicture(t)
	if err := session.Driver().SetClipboardImage(picture); err != nil {
		t.Fatal(err)
	}
	if handled, err := session.Driver().ShortcutChord(gfx.ModifierControl, 'v'); err != nil || !handled {
		t.Fatalf("image paste shortcut handled=%v, err=%v", handled, err)
	}
	task := m.draft.task
	if task.Title != "整理截图" || len(task.Attachments) != 1 || !bytes.Equal(task.Attachments[0].Data, picture) {
		t.Fatalf("image paste in title yielded %q and %d attachments", task.Title, len(task.Attachments))
	}
	if !m.draft.aiSetup || len(m.draft.aiPending) != 1 {
		t.Fatal("pasting with no model did not prompt for configuration")
	}
	if err := session.ClickLabel("稍后"); err != nil || m.draft.aiSetup || len(m.draft.aiPending) != 0 || len(m.draft.task.Attachments) != 1 {
		t.Fatalf("dismissing AI setup lost the attachment or kept the request queued: %v", err)
	}
	if err := session.Scroll(gfx.ScrollEvent{X: 320, Y: 440, DeltaY: 420}); err != nil {
		t.Fatal(err)
	}
	if err := session.ClickLabel("查看原图 " + task.Attachments[0].Name); err != nil {
		t.Fatal(err)
	}
	viewer := m.draft.imageViewer
	if viewer == nil || viewer.fit.Width == 0 || viewer.fit.Width >= 640 || viewer.original.Width != 0 {
		t.Fatal("opening the viewer did not reuse the scaled preview")
	}
	if err := session.ClickLabel("100% 原始像素"); err != nil || !viewer.actual {
		t.Fatalf("could not switch to actual pixels: %v", err)
	}
	if viewer.original.Width != 640 || viewer.original.Height != 280 ||
		!bytes.Equal(viewer.original.Pix[:4], []byte{70, 30, 200, 255}) {
		t.Fatal("the original image did not preserve its dimensions and pixels")
	}
	if err := session.ClickLabel("关闭"); err != nil || m.draft.imageViewer != nil {
		t.Fatalf("could not close the image viewer: %v", err)
	}
}

func TestTaskPictureActionTracksAttachment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "附件.png")
	if err := os.WriteFile(path, testTaskPicture(t), 0600); err != nil {
		t.Fatal(err)
	}
	for _, compact := range []bool{true, false} {
		label, width := "AI 智能整理", 900
		if compact {
			label, width = "从剪贴板智能整理", panelWidth
		}
		t.Run(label, func(t *testing.T) {
			m := &model{theme: seriesTheme(false)}
			m.newTask()
			form := m.draft
			page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, compact) }})
			canvas := new(gfx.Canvas)
			config := m.configureTaskWorkspace(page, canvas, app.Config{Width: width, Height: 790, OnFileDrop: m.handleFileDrop,
				Invalidator: &m.panelPaint})
			session, err := headless.Open(config, canvas, headless.Options{Scale: 1})
			if err != nil {
				t.Fatal(err)
			}
			defer session.Close()
			disabled := func(want bool) {
				t.Helper()
				for _, hit := range session.Snapshot().Hits {
					if hit.Label == label && hit.Role == gfx.RoleButton && hit.Disabled == want {
						return
					}
				}
				t.Fatalf("expected %q disabled=%v", label, want)
			}
			disabled(true)
			if handled, err := session.Drop(gfx.FileDropEvent{Phase: gfx.FileDropDrop, Paths: []string{path}}); err != nil || !handled {
				t.Fatalf("drop image: handled=%v, err=%v", handled, err)
			}
			disabled(false)
			if !compact {
				if err := session.ClickLabel("附件 1"); err != nil {
					t.Fatal(err)
				}
			}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			form.aiRunning = &taskAIRequest{picture: form.task.Attachments[0], cancel: cancel}
			m.report(nil, taskAIProcessing)
			if err := session.Driver().Pump(); err != nil {
				t.Fatal(err)
			}
			if compact {
				if err := session.Scroll(gfx.ScrollEvent{X: 310, Y: 610, DeltaY: 420}); err != nil {
					t.Fatal(err)
				}
			}
			if err := session.ClickLabel("移除"); err != nil {
				t.Fatal(err)
			}
			if ctx.Err() == nil || form.aiRunning != nil || m.status != "" {
				t.Fatalf("removing an image did not cancel recognition: context=%v, running=%v, images=%d, status=%q",
					ctx.Err(), form.aiRunning != nil, len(form.task.Attachments), m.status)
			}
			if !compact {
				if err := session.ClickLabel("内容"); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := session.Scroll(gfx.ScrollEvent{X: 310, Y: 610, DeltaY: -420}); err != nil {
					t.Fatal(err)
				}
			}
			disabled(true)
			m.organizeAttachedPicture(form)
			if m.problem != "当前没有可整理的文件，请先添加图片" || form.aiSetup {
				t.Fatalf("stale action did not show the empty attachment message: %q", m.problem)
			}
		})
	}
}

func TestPastedImageResumesAfterAIConfiguration(t *testing.T) {
	due := time.Now().AddDate(0, 0, 2).Format(todo.DateLayout)
	picture := testTaskPicture(t)
	encoded := []byte("data:image/png;base64," + base64.StdEncoding.EncodeToString(picture))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != "/v1/chat/completions" || !bytes.Contains(body, encoded) {
			http.Error(w, "expected an image request", http.StatusBadRequest)
			return
		}
		draft := fmt.Sprintf(`{"title":"截图任务","source":"演示项目","notes":"识图备注","due":%q,"steps":["验证结果"]}`, due)
		fmt.Fprintf(w, `{"choices":[{"message":{"content":%q}}]}`, draft)
	}))
	defer server.Close()
	store, err := todo.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := &model{store: store, settings: todo.DefaultSettings(), theme: seriesTheme(false), ctx: t.Context()}
	m.newTask()
	form := m.draft
	form.task.Notes = "本地备注"
	err = app.RunApplication(func(application *app.Application) error {
		m.application = application
		if err := m.open(true, nil); err != nil {
			return err
		}
		if m.panel.AlwaysOnTop() {
			return fmt.Errorf("the quick panel starts pinned")
		}
		page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, true) }})
		config := ui.Configure(page, app.Config{Width: panelWidth, Height: panelHeight})
		config.TextInput = m.pasteTaskTextInput(config.TextInput)
		config.OnShortcut = func(event gfx.KeyEvent) gfx.EventResult { return m.handleWorkspaceShortcut(true, event) }
		session, err := headless.Open(config, nil, headless.Options{Scale: 1})
		if err != nil {
			return err
		}
		defer session.Close()
		if err := session.Driver().SetClipboardImage(picture); err != nil {
			return err
		}
		if handled, err := session.Driver().ShortcutChord(gfx.ModifierControl, 'v'); err != nil || !handled {
			return fmt.Errorf("paste with no focused field handled=%v: %v", handled, err)
		}
		if err := session.ClickLabel("前往 AI 配置"); err != nil {
			return err
		}
		settings := m.settingsDraft
		if settings == nil || settings.section != settingsAI || !settings.aiEditing || settings.aiReturnTask != form {
			return fmt.Errorf("AI setup did not open the model editor for the current draft")
		}
		settings.aiProfile.Name = "测试服务"
		settings.aiProfile.Model = "vision"
		settings.aiProfile.Endpoint = server.URL + "/v1"
		settings.aiProfile.Auth = "none"
		if err := session.ClickLabel("保存配置"); err != nil {
			return err
		}
		if err := session.ClickLabel("返回新建任务"); err != nil {
			return err
		}
		if m.settingsDraft != nil || m.draft != form || form.aiRunning == nil {
			return fmt.Errorf("return did not restore the same draft and start recognition")
		}
		go func() {
			m.workers.Wait()
			application.Post(application.Quit)
		}()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	task := form.task
	if task.Title != "截图任务" || task.Source != "演示项目" || task.Notes != "本地备注" || task.Due != due ||
		len(task.Steps) != 1 || len(task.Attachments) != 1 {
		t.Fatalf("draft did not apply image result: %+v (%s)", task, m.problem)
	}
	id, err := store.Save(task, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.Task(id)
	if err != nil || len(saved.Attachments) != 1 {
		t.Fatalf("saved task lost its original attachment: %v", err)
	}
	attachment, err := store.Attachment(id, saved.Attachments[0].ID)
	if err != nil || !bytes.Equal(attachment.Data, picture) {
		t.Fatalf("saved attachment bytes changed: %v", err)
	}
}

func testTaskPicture(t *testing.T) []byte {
	t.Helper()
	var buffer bytes.Buffer
	source := image.NewNRGBA(image.Rect(0, 0, 640, 280))
	source.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 30, B: 70, A: 255})
	if err := png.Encode(&buffer, source); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}
