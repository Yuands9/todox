package desktop

type Point struct{ X, Y int32 }
type Rect struct{ Left, Top, Right, Bottom int32 }

type Placement struct {
	X, Y     int32
	Edge     string
	Fraction float64
	Monitor  string
	Saved    bool
}

type Anchor struct {
	Bounds Rect
	Work   Rect
	DPI    int32
}

type Action int

const (
	TogglePanel Action = iota + 1
	NewTask
	OpenWorkbench
	ToggleFocus
	HideBall
	ClockChanged
	PreviewBall
	LeaveBall
	DragBall
	BallContextMenu
	NewProject
)

type DockOptions struct {
	Opacity          int
	AutoHide         bool
	DisableAnimation bool
}
