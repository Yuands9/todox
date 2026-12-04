//go:build windows || darwin

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	"math"
	"runtime/debug"
	"slices"
	"time"

	"github.com/vivaui/viva/components"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/ui"
	_ "golang.org/x/image/bmp"
	imagedraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	"todox/internal/todo"
)

const inlineAttachmentPreviews = 2

func (m *model) attachmentsView(c ui.C, form *taskForm) {
	inlineCount := 0
	for i, attachment := range form.task.Attachments {
		picture := attachment.Size > 0 && isPictureAttachment(attachment)
		inline := picture && inlineCount < inlineAttachmentPreviews
		if inline {
			inlineCount++
		}
		card := c.KeyInt(i)
		ui.Column(card).FillWidth().Pad(8).Gap(6).Radius(9).Border(1, m.theme.Border).Background(m.theme.Card).Children(func() {
			if inline {
				available := max(80, min(680, c.Bounds().Width-58))
				m.attachmentImageCard(card.Part("preview"), form, attachment, available)
			}
			ui.Row(card.Part("actions")).FillWidth().Items(ui.Center).Gap(4).Children(func() {
				ui.Icon(card, attachmentIcon).Size(14, 14).Color(m.theme.MutedForeground)
				ui.Text(card, attachment.Name).Grow(1).MinWidth(0).FontSize(12).Ellipsis().EllipsisTooltip(true)
				if picture && !inline && ui.Button(card.Part("view"), "预览").Outline().Small().Tooltip("预览图片 "+attachment.Name).Clicked() {
					c.After(func() { m.openAttachmentImage(form, attachment, attachmentPreview{}) })
				}
				if picture &&
					ui.Button(card.Part("recognize"), "AI 识图").Outline().Small().Disabled(form.aiRunning != nil).Clicked() {
					c.After(func() { m.organizePicture(form, attachment) })
				}
				if ui.Button(card.Part("save"), "另存").Outline().Small().Clicked() {
					c.After(func() { m.saveAttachment(form, attachment) })
				}
				if ui.Button(card.Part("remove"), "移除").Outline().Small().Clicked() {
					c.After(func() { m.removeTaskAttachment(form, i) })
				}
			})
		})
	}
}

func (m *model) removeTaskAttachment(form *taskForm, index int) {
	if form.fileWork != "" {
		return
	}
	attachment := form.task.Attachments[index]
	form.task.Attachments = slices.Delete(form.task.Attachments, index, index+1)
	delete(form.attachmentImages, imageKey(attachment))
	form.aiPending = slices.DeleteFunc(form.aiPending, func(input taskAIInput) bool {
		return sameTaskPicture(input.picture, attachment)
	})
	if request := form.aiRunning; request != nil && sameTaskPicture(request.picture, attachment) {
		request.cancel()
		form.aiRunning = nil
		if m.status == taskAIProcessing {
			m.status = ""
		}
	}
	if firstTaskPicture(form) < 0 && m.status == taskAICompleted {
		m.status = ""
	}
	m.runTaskAI(form)
	m.repaint()
}

type attachmentImageKey struct {
	id   int64
	data *byte
}

func imageKey(attachment todo.Attachment) attachmentImageKey {
	if attachment.ID != 0 {
		return attachmentImageKey{id: attachment.ID}
	}
	if len(attachment.Data) != 0 {
		return attachmentImageKey{data: &attachment.Data[0]}
	}
	return attachmentImageKey{}
}

type attachmentPreview struct {
	bitmap           gfx.Bitmap
	original, target image.Point
}

func (m *model) attachmentImageCard(c ui.C, form *taskForm, attachment todo.Attachment, available float32) {
	const previewHeight = 286
	density := min(2, max(1, int(math.Ceil(float64(c.Canvas().PixelScale())))))
	// Resizing across a small interval reuses the same raster.
	previewWidth := min(680, int(math.Ceil(float64(available)/128))*128)
	target := image.Pt(previewWidth*density, previewHeight*density)
	preview := m.attachmentPreview(form, attachment, target)
	if preview.bitmap.Width == 0 {
		label := "正在加载图片…"
		if preview.target != (image.Point{}) {
			label = "无法预览此图片"
		}
		ui.Text(c, label).Muted().FontSize(12).Pad(7)
		return
	}
	scale := min(1, available/float32(preview.original.X), previewHeight/float32(preview.original.Y))
	button := ui.Row(c).FillWidth().Center().Radius(6).Clip().Background(m.theme.Background).
		HitWith(ui.ID(c), "查看原图 "+attachment.Name, gfx.HitOptions{Role: gfx.RoleButton}).
		Hover(ui.Look{}.Background(m.theme.Hover))
	button.Children(func() {
		ui.Image(c, preview.bitmap).Size(max(1, float32(preview.original.X)*scale), max(1, float32(preview.original.Y)*scale))
	})
	if button.Clicked() {
		c.After(func() { m.openAttachmentImage(form, attachment, preview) })
	}
}

func (m *model) attachmentPreview(form *taskForm, attachment todo.Attachment, target image.Point) attachmentPreview {
	key := imageKey(attachment)
	cached := form.attachmentImages[key]
	if cached.target == target || form.imageViewer != nil || form.fileWork != "" {
		return cached
	}
	taskID := form.task.ID
	if m.application == nil {
		preview := decodeAttachmentPreview(m.attachmentBytes(taskID, attachment), target)
		form.cacheAttachmentPreview(key, preview)
		return preview
	}
	m.decodeAttachment(taskID, attachment, target, func(preview attachmentPreview) {
		if m.draft == form && (m.workbench != nil || m.panel != nil) &&
			slices.ContainsFunc(form.task.Attachments, func(file todo.Attachment) bool { return imageKey(file) == key }) {
			form.cacheAttachmentPreview(key, preview)
		}
	})
	return cached
}

func (m *model) decodeAttachment(taskID int64, attachment todo.Attachment, target image.Point, done func(attachmentPreview)) bool {
	if m.attachmentDecoding {
		return false
	}
	if m.application == nil {
		done(decodeAttachmentPreview(m.attachmentBytes(taskID, attachment), target))
		return true
	}
	m.attachmentDecoding = true
	m.workers.Go(func() {
		preview := decodeAttachmentPreview(m.attachmentBytes(taskID, attachment), target)
		m.application.Post(func() {
			m.attachmentDecoding = false
			done(preview)
			m.repaint()
		})
	})
	return true
}

func (form *taskForm) cacheAttachmentPreview(key attachmentImageKey, preview attachmentPreview) {
	if form.attachmentImages == nil {
		form.attachmentImages = make(map[attachmentImageKey]attachmentPreview)
	}
	form.attachmentImages[key] = preview
}

func (m *model) attachmentBytes(taskID int64, attachment todo.Attachment) []byte {
	data := attachment.Data
	if attachment.ID != 0 {
		item, err := m.store.Attachment(taskID, attachment.ID)
		if err == nil {
			data = item.Data
		}
	}
	return data
}

// An empty target decodes the original dimensions for the 100% viewer.
func decodeAttachmentPreview(data []byte, target image.Point) attachmentPreview {
	preview := attachmentPreview{target: target}
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	// Keep decoded file size and maximum texture dimensions bounded.
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 16384 || config.Height > 16384 ||
		int64(config.Width)*int64(config.Height) > 40_000_000 {
		return preview
	}
	source, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return preview
	}
	preview.original = image.Pt(config.Width, config.Height)
	size := preview.original
	if target.X > 0 && target.Y > 0 {
		scale := min(1, float64(target.X)/float64(size.X), float64(target.Y)/float64(size.Y))
		size = image.Pt(max(1, int(math.Round(float64(size.X)*scale))), max(1, int(math.Round(float64(size.Y)*scale))))
	}
	pixels, isRGBA := source.(*image.RGBA)
	if size != preview.original {
		pixels = scaleAttachmentPreview(source, size)
	} else if !isRGBA {
		pixels = image.NewRGBA(image.Rectangle{Max: size})
		draw.Draw(pixels, pixels.Bounds(), source, image.Point{}, draw.Src)
	}
	for i := 0; i < len(pixels.Pix); i += 4 {
		pixels.Pix[i], pixels.Pix[i+2] = pixels.Pix[i+2], pixels.Pix[i]
	}
	preview.bitmap = gfx.Bitmap{Width: size.X, Height: size.Y, Pix: pixels.Pix, Stride: pixels.Stride}
	return preview
}

func scaleAttachmentPreview(source image.Image, size image.Point) *image.RGBA {
	const filterScratchLimit = 16 << 20
	bounds := source.Bounds()
	for int64(size.X)*int64(bounds.Dy())*32 > filterScratchLimit &&
		bounds.Dx() >= 2*size.X && bounds.Dy() >= 2*size.Y {
		// Each near-half pass blends neighboring pixels without a full-size filter buffer.
		half := image.NewRGBA(image.Rect(0, 0, (bounds.Dx()+1)/2, (bounds.Dy()+1)/2))
		imagedraw.ApproxBiLinear.Scale(half, half.Bounds(), source, bounds, draw.Src, nil)
		source, bounds = half, half.Bounds()
	}
	if pixels, ok := source.(*image.RGBA); ok && bounds.Size() == size {
		return pixels
	}
	pixels := image.NewRGBA(image.Rectangle{Max: size})
	scale := imagedraw.ApproxBiLinear
	if int64(size.X)*int64(bounds.Dy())*32 <= filterScratchLimit {
		scale = imagedraw.BiLinear
	}
	scale.Scale(pixels, pixels.Bounds(), source, bounds, draw.Src, nil)
	return pixels
}

func (m *model) openAttachmentImage(form *taskForm, attachment todo.Attachment, preview attachmentPreview) {
	m.closeAttachmentImage(form)
	viewer := newAttachmentImageViewer(attachment.Name, preview.original)
	viewer.attachment, viewer.fit = attachment, preview.bitmap
	if preview.bitmap.Width == preview.original.X && preview.bitmap.Height == preview.original.Y {
		viewer.original = preview.bitmap
	}
	form.imageViewer = viewer
	m.repaint()
}

func (m *model) requestOriginalAttachment(form *taskForm, viewer *attachmentImageViewer) {
	if viewer.loading || viewer.failed || viewer.original.Width != 0 || m.attachmentDecoding {
		return
	}
	viewer.loading = true
	m.decodeAttachment(form.task.ID, viewer.attachment, image.Point{}, func(result attachmentPreview) {
		viewer.loading = false
		if (m.application == nil || m.draft == form) && form.imageViewer == viewer && viewer.actual {
			viewer.original, viewer.failed = result.bitmap, result.bitmap.Width == 0
		} else {
			m.trimAttachmentMemory(result.bitmap)
		}
	})
}

func (m *model) requestFitAttachment(form *taskForm, viewer *attachmentImageViewer, target image.Point) {
	if viewer.loading || viewer.failed || viewer.fit.Width != 0 || m.attachmentDecoding {
		return
	}
	viewer.loading = true
	m.decodeAttachment(form.task.ID, viewer.attachment, target, func(result attachmentPreview) {
		viewer.loading = false
		if form.imageViewer == viewer {
			viewer.fit, viewer.size = result.bitmap, result.original
			viewer.failed = result.bitmap.Width == 0
		}
	})
}

func (m *model) closeAttachmentImage(form *taskForm) {
	if viewer := form.imageViewer; viewer != nil {
		form.imageViewer = nil
		m.trimAttachmentMemory(viewer.original)
	}
}

func (m *model) trimAttachmentMemory(bitmap gfx.Bitmap) {
	if len(bitmap.Pix) < 16<<20 || m.application == nil {
		return
	}
	if m.stopAttachmentTrim != nil {
		m.stopAttachmentTrim()
	}
	m.stopAttachmentTrim = m.application.PostAfter(2*time.Second, func() {
		m.stopAttachmentTrim = nil
		m.workers.Go(debug.FreeOSMemory)
	})
}

type attachmentImageViewer struct {
	name            string
	size            image.Point
	attachment      todo.Attachment
	fit             gfx.Bitmap
	original        gfx.Bitmap
	open, actual    bool
	loading, failed bool
	dragging        bool
	pan, last       gfx.Point
	panLimit        gfx.Point
	handlers        ui.Handlers
}

func newAttachmentImageViewer(name string, size image.Point) *attachmentImageViewer {
	viewer := &attachmentImageViewer{name: name, size: size, open: true}
	viewer.handlers.Role = gfx.RoleGroup
	viewer.handlers.Pointer = func(event gfx.PointerEvent) gfx.EventResult {
		if !viewer.actual || viewer.original.Width == 0 {
			return gfx.EventResult{}
		}
		switch event.Kind {
		case gfx.PointerDown:
			viewer.dragging = event.Button == gfx.PointerButtonPrimary
			viewer.last = gfx.Point{X: event.X, Y: event.Y}
		case gfx.PointerMove:
			if viewer.dragging {
				viewer.pan.X = min(viewer.panLimit.X, max(-viewer.panLimit.X, viewer.pan.X+event.X-viewer.last.X))
				viewer.pan.Y = min(viewer.panLimit.Y, max(-viewer.panLimit.Y, viewer.pan.Y+event.Y-viewer.last.Y))
				viewer.last = gfx.Point{X: event.X, Y: event.Y}
				return gfx.EventResult{Handled: true, Repaint: true}
			}
		case gfx.PointerUp, gfx.PointerExit:
			viewer.dragging = false
		}
		return gfx.EventResult{}
	}
	return viewer
}

func (viewer *attachmentImageViewer) paint(d *ui.DrawContext) {
	options := components.ImageViewOptions{Bitmap: viewer.fit}
	if viewer.actual && viewer.original.Width != 0 {
		options.Bitmap = viewer.original
		scale := d.Canvas.PixelScale()
		viewer.panLimit = gfx.Point{
			X: max(0, (float32(viewer.original.Width)/scale-d.Rect.Width)/2),
			Y: max(0, (float32(viewer.original.Height)/scale-d.Rect.Height)/2),
		}
		viewer.pan.X = min(viewer.panLimit.X, max(-viewer.panLimit.X, viewer.pan.X))
		viewer.pan.Y = min(viewer.panLimit.Y, max(-viewer.panLimit.Y, viewer.pan.Y))
		options.Zoom, options.Pan = 1, viewer.pan
	}
	components.PaintImageView(d.Canvas, *d.Theme, d.Rect, options)
}

func (m *model) attachmentImageDialog(c ui.C, form *taskForm) {
	viewer := form.imageViewer
	width := max(280, min(900, c.Bounds().Width-38))
	height := max(134, min(620, c.Bounds().Height-170))
	if viewer.actual {
		m.requestOriginalAttachment(form, viewer)
	} else {
		density := min(2, max(1, int(math.Ceil(float64(c.Canvas().PixelScale())))))
		m.requestFitAttachment(form, viewer, image.Pt(int(width)*density, int(height)*density))
	}
	if ui.Modal(c, &viewer.open, viewer.name, ui.ModalSpec{Width: width}, func() {
		if viewer.fit.Width == 0 && viewer.original.Width == 0 {
			label := "正在加载图片…"
			if viewer.failed {
				label = "无法预览此图片，可另存附件后查看"
			}
			ui.Text(c.Part("picture-state"), label).Muted().Pad(12)
			return
		}
		ui.Control(c.Part("picture"), "图片预览", &viewer.handlers).Draw(viewer.paint).FillWidth().
			Height(height).Radius(8).Clip()
		if viewer.actual && viewer.original.Width == 0 {
			label := "正在打开原图…"
			if viewer.failed {
				label = "原图无法预览，可另存查看"
			}
			ui.Text(c, label).Muted().FontSize(12)
		}
	}, func() {
		size := ""
		if viewer.size.X > 0 {
			size = fmt.Sprintf("%d × %d", viewer.size.X, viewer.size.Y)
		}
		ui.Text(c, size).Muted().FontSize(12).Grow(1)
		actual := ui.Button(c.Part("zoom"), "100% 原始像素").Small().Ghost().
			Disabled(viewer.fit.Width == 0).Tooltip("拖动查看超出窗口的部分")
		if viewer.actual {
			actual.Secondary()
		}
		if actual.Clicked() {
			viewer.actual, viewer.failed, viewer.pan = true, false, gfx.Point{}
			m.requestOriginalAttachment(form, viewer)
		}
		fit := ui.Button(c.Part("fit"), "适应窗口").Small().Ghost().Disabled(viewer.fit.Width == 0)
		if !viewer.actual {
			fit.Secondary()
		}
		if fit.Clicked() {
			viewer.actual = false
			if viewer.original.Width != viewer.fit.Width || viewer.original.Height != viewer.fit.Height {
				m.trimAttachmentMemory(viewer.original)
				viewer.original = gfx.Bitmap{}
			}
		}
		if ui.Button(c.Part("close"), "关闭").Small().Clicked() {
			c.After(func() { m.closeAttachmentImage(form); m.repaint() })
		}
	}) {
		m.closeAttachmentImage(form)
	}
}
