package desktop

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework QuartzCore -framework ApplicationServices -framework Vision -framework ImageIO
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import (
	"fmt"
	"unsafe"
)

func MoveCurrentThreadWindow(title string, position Point) {
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	C.txMoveDesktopWindow(name, C.TXPoint{x: C.int(position.X), y: C.int(position.Y)})
}

func SetCurrentThreadWindowBounds(title string, bounds Rect) error {
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	rect := C.TXRect{left: C.int(bounds.Left), top: C.int(bounds.Top), right: C.int(bounds.Right), bottom: C.int(bounds.Bottom)}
	if C.txResizeDesktopWindow(name, rect) == 0 {
		return fmt.Errorf("找不到窗口 %q", title)
	}
	return nil
}

func CurrentThreadWindowBounds(title string) (Rect, bool) {
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	var rect C.TXRect
	ok := C.txDesktopWindowBounds(name, &rect) != 0
	return Rect{int32(rect.left), int32(rect.top), int32(rect.right), int32(rect.bottom)}, ok
}

func ActivateCurrentThreadWindow(title string) {
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	C.txActivateDesktopWindow(name)
}

func SetCurrentThreadWindowOpacity(title string, opacity uint8) bool {
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	return C.txDesktopWindowOpacity(name, C.int(opacity)) != 0
}

func CursorInCurrentThreadWindows(titles ...string) (Point, bool) {
	cursor := C.txDesktopPointer()
	point := Point{int32(cursor.x), int32(cursor.y)}
	for _, title := range titles {
		bounds, found := CurrentThreadWindowBounds(title)
		if found && point.X >= bounds.Left && point.X < bounds.Right && point.Y >= bounds.Top && point.Y < bounds.Bottom {
			return point, true
		}
	}
	return point, false
}

func RoundCurrentThreadWindow(title string, radius int) {
	name := C.CString(title)
	defer C.free(unsafe.Pointer(name))
	C.txRoundDesktopWindow(name, C.int(radius))
}
