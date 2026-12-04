//go:build windows || darwin

package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
	"time"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/headless"
	"github.com/vivaui/viva/ui"
	"todox/internal/todo"
)

func TestAttachmentPageLoadsExtraPicturesOnDemand(t *testing.T) {
	m := &model{settings: todo.DefaultSettings(), theme: seriesTheme(false)}
	m.newTask()
	form := m.draft
	form.section = "附件"
	picture := testTaskPicture(t)
	for _, name := range []string{"第一张.png", "第二张.png", "第三张.png"} {
		m.addAttachment(form, name, bytes.Clone(picture))
	}
	page := ui.NewPage(ui.PageConfig{Theme: &m.theme, Styles: &controlStyles, View: func(c ui.C) { m.page(c, false) }})
	session, err := headless.Open(ui.Configure(page, app.Config{Width: 1040, Height: 1200}), nil, headless.Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if len(form.attachmentImages) != 2 {
		t.Fatalf("cached %d inline previews", len(form.attachmentImages))
	}
	if err := session.ClickLabel("button:预览"); err != nil {
		t.Fatal(err)
	}
	if viewer := form.imageViewer; viewer == nil || viewer.name != "第三张.png" || viewer.fit.Width == 0 {
		t.Fatal("the attachment's viewer did not load the requested picture")
	}
	if len(form.attachmentImages) != 2 {
		t.Fatal("the extra picture was added to the inline cache")
	}
}

func TestAttachmentPreviewUsesDisplayPixels(t *testing.T) {
	size := image.Pt(3840, 2160)
	source := image.NewNRGBA(image.Rectangle{Max: size})
	source.SetNRGBA(0, 0, color.NRGBA{R: 200, G: 30, B: 70, A: 255})
	var data bytes.Buffer
	if err := png.Encode(&data, source); err != nil {
		t.Fatal(err)
	}
	inline := decodeAttachmentPreview(data.Bytes(), image.Pt(1360, 572))
	if inline.original != size || inline.bitmap.Width != 1017 || inline.bitmap.Height != 572 ||
		len(inline.bitmap.Pix) != 1017*572*4 {
		t.Fatalf("inline preview has original %v and bitmap %d × %d", inline.original, inline.bitmap.Width, inline.bitmap.Height)
	}
	actual := decodeAttachmentPreview(data.Bytes(), image.Point{}).bitmap
	if actual.Width != size.X || actual.Height != size.Y || !bytes.Equal(actual.Pix[:4], []byte{70, 30, 200, 255}) {
		t.Fatal("the original viewer must keep the pixel dimensions and colors")
	}
	t.Logf("4K image BGRA cache at 200%%: %.2f MiB inline, %.2f MiB original", float64(len(inline.bitmap.Pix))/(1<<20), float64(len(actual.Pix))/(1<<20))
}

func TestAttachmentViewerReversesImmediatelyAtEdge(t *testing.T) {
	viewer := newAttachmentImageViewer("图片", image.Pt(640, 280))
	viewer.actual = true
	viewer.original = gfx.Bitmap{Width: 640, Height: 280, Stride: 640 * 4, Pix: make([]byte, 640*280*4)}
	canvas := new(gfx.Canvas)
	canvas.SetPixelScale(1)
	canvas.BeginFrame()
	theme := seriesTheme(false)
	viewer.paint(&ui.DrawContext{Canvas: canvas, Theme: &theme, Rect: gfx.Rect{Width: 400, Height: 300}})
	canvas.EndFrame()
	pointer := viewer.handlers.Pointer
	pointer(gfx.PointerEvent{Kind: gfx.PointerDown, Button: gfx.PointerButtonPrimary, X: 20})
	pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 380, Y: 60})
	if viewer.pan != (gfx.Point{X: 120}) {
		t.Fatalf("drag overshot the image: %+v", viewer.pan)
	}
	pointer(gfx.PointerEvent{Kind: gfx.PointerMove, X: 375, Y: 60})
	if viewer.pan.X != 115 {
		t.Fatalf("reverse drag did not move immediately: %+v", viewer.pan)
	}
}

func TestAttachmentPreviewsLoadInDesktopWindow(t *testing.T) {
	m := &model{settings: todo.DefaultSettings(), theme: seriesTheme(false)}
	m.newTask()
	form := m.draft
	m.addAttachment(form, "第一张.png", testTaskPicture(t))
	m.addAttachment(form, "第二张.png", testTaskPicture(t))
	result := make(chan error, 1)
	err := app.RunApplication(func(application *app.Application) error {
		m.application = application
		if err := m.open(true, nil); err != nil {
			return err
		}
		deadline := time.Now().Add(3 * time.Second)
		var check func()
		check = func() {
			if len(form.attachmentImages) == 2 {
				first, second := imageKey(form.task.Attachments[0]), imageKey(form.task.Attachments[1])
				if form.attachmentImages[first].bitmap.Width == 0 || form.attachmentImages[second].bitmap.Width == 0 {
					result <- errors.New("decoded a valid screenshot as an empty preview")
				} else {
					m.removeTaskAttachment(form, 0)
					if len(form.attachmentImages) != 1 || form.attachmentImages[second].bitmap.Width == 0 {
						result <- errors.New("removal discarded another attachment's preview")
					} else {
						result <- nil
					}
				}
				application.Quit()
				return
			}
			if time.Now().After(deadline) {
				result <- errors.New("background attachment previews did not load")
				application.Quit()
				return
			}
			application.PostAfter(20*time.Millisecond, check)
		}
		application.PostAfter(20*time.Millisecond, check)
		return nil
	})
	m.workers.Wait()
	if err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	default:
		t.Fatal("application closed before checking the previews")
	}
}
