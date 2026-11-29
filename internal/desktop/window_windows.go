package desktop

import (
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	enumThreadWindows = user32.NewProc("EnumThreadWindows")
	getWindowTitle    = user32.NewProc("GetWindowTextW")
	getWindowRect     = user32.NewProc("GetWindowRect")
	setWindowRegion   = user32.NewProc("SetWindowRgn")
	createRoundRegion = gdi32.NewProc("CreateRoundRectRgn")
	getWindowLong     = user32.NewProc("GetWindowLongW")
	setWindowLong     = user32.NewProc("SetWindowLongW")
	setWindowAlpha    = user32.NewProc("SetLayeredWindowAttributes")
	foregroundWindow  = user32.NewProc("SetForegroundWindow")
)

type threadWindowLookup struct {
	title  string
	window uintptr
}

var matchThreadWindow = windows.NewCallback(func(window uintptr, lookup *threadWindowLookup) uintptr {
	var title [128]uint16
	getWindowTitle.Call(window, uintptr(unsafe.Pointer(&title[0])), uintptr(len(title)))
	if windows.UTF16ToString(title[:]) == lookup.title {
		lookup.window = window
		return 0
	}
	return 1
})

// MoveCurrentThreadWindow applies a physical origin to the application's own
// window. Viva's ordinary window origin is scaled by the creation monitor.
func MoveCurrentThreadWindow(title string, position Point) {
	if window := currentThreadWindow(title); window != 0 {
		setWindowPos.Call(window, 0, uintptr(position.X), uintptr(position.Y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
	}
}

// SetCurrentThreadWindowBounds applies a physical rectangle in one move and resize.
func SetCurrentThreadWindowBounds(title string, bounds Rect) error {
	window := currentThreadWindow(title)
	if window == 0 {
		return fmt.Errorf("找不到窗口 %q", title)
	}
	ok, _, err := setWindowPos.Call(window, 0, uintptr(bounds.Left), uintptr(bounds.Top),
		uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), swpNoZOrder|swpNoActivate)
	if ok == 0 {
		return fmt.Errorf("调整窗口尺寸失败：%w", err)
	}
	return nil
}

func CurrentThreadWindowBounds(title string) (Rect, bool) {
	window := currentThreadWindow(title)
	if window == 0 {
		return Rect{}, false
	}
	var bounds Rect
	ok, _, _ := getWindowRect.Call(window, uintptr(unsafe.Pointer(&bounds)))
	return bounds, ok != 0
}

func ActivateCurrentThreadWindow(title string) {
	if window := currentThreadWindow(title); window != 0 {
		foregroundWindow.Call(window)
	}
}

func SetCurrentThreadWindowOpacity(title string, opacity uint8) bool {
	window := currentThreadWindow(title)
	if window == 0 {
		return false
	}
	const extendedStyle = ^uintptr(19) // GWL_EXSTYLE (-20)
	style, _, _ := getWindowLong.Call(window, extendedStyle)
	if style&wsExLayered == 0 {
		if opacity == 255 {
			return true
		}
		setWindowLong.Call(window, extendedStyle, style|wsExLayered)
	}
	ok, _, _ := setWindowAlpha.Call(window, 0, uintptr(opacity), 2) // LWA_ALPHA
	return ok != 0
}

func CursorInCurrentThreadWindows(titles ...string) (Point, bool) {
	point := cursorPosition()
	for _, title := range titles {
		bounds, found := CurrentThreadWindowBounds(title)
		if found && point.X >= bounds.Left && point.X < bounds.Right && point.Y >= bounds.Top && point.Y < bounds.Bottom {
			return point, true
		}
	}
	return point, false
}

// RoundCurrentThreadWindow lets the corners show the desktop and pass clicks through.
func RoundCurrentThreadWindow(title string, radius int) {
	window := currentThreadWindow(title)
	if window == 0 {
		return
	}
	var bounds Rect
	if ok, _, _ := getWindowRect.Call(window, uintptr(unsafe.Pointer(&bounds))); ok == 0 {
		return
	}
	dpi := uintptr(96)
	if getDPI.Find() == nil {
		if actual, _, _ := getDPI.Call(window); actual != 0 {
			dpi = actual
		}
	}
	diameter := (uintptr(2*radius)*dpi + 48) / 96
	region, _, _ := createRoundRegion.Call(0, 0, uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), diameter, diameter)
	if region != 0 {
		if ok, _, _ := setWindowRegion.Call(window, region, 1); ok == 0 {
			deleteObject.Call(region)
		}
	}
}

func currentThreadWindow(title string) uintptr {
	lookup := threadWindowLookup{title: title}
	enumThreadWindows.Call(uintptr(windows.GetCurrentThreadId()), matchThreadWindow, uintptr(unsafe.Pointer(&lookup)))
	return lookup.window
}
