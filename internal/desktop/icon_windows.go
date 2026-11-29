package desktop

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/png"
)

//go:embed assets/tx-dark.png
var darkTilePNG []byte

//go:embed assets/tx-light.png
var lightTilePNG []byte

var darkTile = decodeIcon(darkTilePNG)
var lightTile = decodeIcon(lightTilePNG)

func decodeIcon(data []byte) *image.NRGBA {
	source, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		panic(err)
	}
	icon := image.NewNRGBA(source.Bounds())
	draw.Draw(icon, icon.Bounds(), source, source.Bounds().Min, draw.Src)
	return icon
}

// Icon returns the TX artwork for the selected theme in straight RGBA.
func Icon(size int, light bool) []byte {
	source := darkTile
	if light {
		source = lightTile
	}
	bounds := source.Bounds()
	pixels := make([]byte, size*size*4)
	for y := range size {
		top := y * bounds.Dy() / size
		bottom := max(top+1, (y+1)*bounds.Dy()/size)
		for x := range size {
			left := x * bounds.Dx() / size
			right := max(left+1, (x+1)*bounds.Dx()/size)
			var color [3]uint64
			var alpha uint64
			// Average premultiplied samples so transparent corners stay clean at small sizes.
			for sy := top; sy < bottom; sy++ {
				for sx := left; sx < right; sx++ {
					pixel := source.NRGBAAt(bounds.Min.X+sx, bounds.Min.Y+sy)
					a := uint64(pixel.A)
					color[0] += uint64(pixel.R) * a
					color[1] += uint64(pixel.G) * a
					color[2] += uint64(pixel.B) * a
					alpha += a
				}
			}
			if alpha == 0 {
				continue
			}
			count := uint64((right - left) * (bottom - top))
			offset := (y*size + x) * 4
			for channel, value := range color {
				pixels[offset+channel] = byte((value + alpha/2) / alpha)
			}
			pixels[offset+3] = byte((alpha + count/2) / count)
		}
	}
	return pixels
}
