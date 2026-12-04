package desktop

/*
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import "unsafe"

type Ball struct {
	onAction func(Action, Anchor)
	onMove   func(Placement)
}

var macBall *Ball

func NewBall(title string, visible, light bool, appearance BallAppearance, placement Placement, dock DockOptions, onAction func(Action, Anchor), onMove func(Placement)) (*Ball, error) {
	ball := &Ball{onAction: onAction, onMove: onMove}
	macBall = ball
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	C.txOpenBall(name, C.int(placement.X), C.int(placement.Y), cBool(placement.Saved))
	ball.SetAppearance(light, appearance)
	ball.SetDockOptions(dock)
	ball.Show(visible)
	return ball, nil
}

func (ball *Ball) Show(visible bool)      { C.txShowBall(cBool(visible)) }
func (ball *Ball) ResetPosition()         { C.txResetBall() }
func (ball *Ball) Focus(active bool)      { C.txFocusBall(cBool(active)) }
func (ball *Ball) TrackPreview(open bool) { C.txTrackBallPreview(cBool(open)) }
func (ball *Ball) React(value BallReaction) {
	C.txReactBall(C.int(value))
}

func (ball *Ball) ContainsCursor() bool { return C.txBallContainsPointer() != 0 }

func (ball *Ball) SetAppearance(light bool, appearance BallAppearance) {
	C.txStyleBall(cBool(light), C.int(appearance.Material), C.int(appearance.Eyes))
}

func (ball *Ball) SetDockOptions(options DockOptions) {
	C.txDockBall(C.int(max(1, min(100, options.Opacity))), cBool(options.AutoHide), cBool(options.DisableAnimation))
}

func (ball *Ball) Close() {
	C.txCloseBall()
	macBall = nil
}

func LegacyMacBallPlacement(x, y float64) Placement {
	point := C.txLegacyBallPosition(C.double(x), C.double(y))
	return Placement{X: int32(point.x), Y: int32(point.y), Saved: true}
}

func cBool(value bool) C.int {
	if value {
		return 1
	}
	return 0
}

//export txDesktopBallAction
func txDesktopBallAction(action C.int, frame, work C.TXRect) {
	if macBall != nil {
		macBall.onAction(Action(action), Anchor{
			Bounds: Rect{int32(frame.left), int32(frame.top), int32(frame.right), int32(frame.bottom)},
			Work:   Rect{int32(work.left), int32(work.top), int32(work.right), int32(work.bottom)},
			DPI:    96, // AppKit window positions and event coordinates are in points.
		})
	}
}

//export txDesktopBallMoved
func txDesktopBallMoved(point C.TXPoint) {
	if macBall != nil {
		macBall.onMove(Placement{X: int32(point.x), Y: int32(point.y), Saved: true})
	}
}

//export txRenderBall
func txRenderBall(buffer unsafe.Pointer, size, light, focused, material, eyes C.int, x, y, hover, blink C.double, reaction C.int, phase C.double) {
	if buffer == nil || size < 1 || size > 512 {
		return
	}
	appearance := BallAppearance{Material: BallMaterial(material), Eyes: BallEyes(eyes)}
	DrawDesktopBall(unsafe.Slice((*byte)(buffer), int(size)*int(size)*4), int(size), light != 0, focused != 0,
		appearance, float64(x), float64(y), float64(hover), float64(blink), BallReaction(reaction), float64(phase))
}

//export txBallReactionDuration
func txBallReactionDuration(reaction C.int) C.double {
	return C.double(BallReaction(reaction).Duration().Seconds())
}
