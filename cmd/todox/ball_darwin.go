package main

import "C"

import (
	"unsafe"

	"todox/internal/desktop"
)

//export txRenderBall
func txRenderBall(buffer unsafe.Pointer, size, light, focused C.int, material, eyes *C.char, x, y, hover, blink C.double, reaction C.int, phase C.double) {
	if buffer == nil || size < 1 || size > 512 {
		return
	}
	appearance := desktop.ParseBallAppearance(C.GoString(material), C.GoString(eyes))
	desktop.DrawDesktopBall(unsafe.Slice((*byte)(buffer), int(size)*int(size)*4), int(size), light != 0, focused != 0,
		appearance, float64(x), float64(y), float64(hover), float64(blink), desktop.BallReaction(reaction), float64(phase))
}

//export txBallReactionDuration
func txBallReactionDuration(reaction C.int) C.double {
	return C.double(desktop.BallReaction(reaction).Duration().Seconds())
}
