//go:build windows || darwin

package main

import "github.com/vivaui/viva/gfx"

var (
	settingsBackIcon = toolbarIcon(gfx.MoveTo(19, 12), gfx.LineTo(5, 12),
		gfx.MoveTo(11, 6), gfx.LineTo(5, 12), gfx.LineTo(11, 18))
	filterIcon = toolbarIcon(gfx.MoveTo(3, 5), gfx.LineTo(21, 5), gfx.LineTo(14, 13),
		gfx.LineTo(14, 19), gfx.LineTo(10, 21), gfx.LineTo(10, 13), gfx.LineTo(3, 5))
	sparkleIcon = toolbarIcon(gfx.MoveTo(10, 3), gfx.QuadTo(11, 10, 17, 11), gfx.QuadTo(11, 12, 10, 19),
		gfx.QuadTo(9, 12, 3, 11), gfx.QuadTo(9, 10, 10, 3),
		gfx.MoveTo(19, 3), gfx.LineTo(19, 8), gfx.MoveTo(16.5, 5.5), gfx.LineTo(21.5, 5.5))
	storageIcon = toolbarIcon(gfx.MoveTo(3, 6), gfx.LineTo(9, 6), gfx.LineTo(12, 9),
		gfx.LineTo(21, 9), gfx.LineTo(21, 19), gfx.LineTo(3, 19), gfx.LineTo(3, 6))
	shortcutIcon = toolbarIcon(gfx.MoveTo(3, 6), gfx.LineTo(21, 6), gfx.LineTo(21, 18), gfx.LineTo(3, 18),
		gfx.LineTo(3, 6), gfx.MoveTo(7, 10), gfx.LineTo(8, 10), gfx.MoveTo(11, 10), gfx.LineTo(12, 10),
		gfx.MoveTo(15, 10), gfx.LineTo(16, 10), gfx.MoveTo(7, 14), gfx.LineTo(17, 14))
	modelIcon = toolbarIcon(gfx.MoveTo(5, 8), gfx.LineTo(19, 8), gfx.LineTo(19, 19), gfx.LineTo(5, 19),
		gfx.LineTo(5, 8), gfx.MoveTo(12, 5), gfx.LineTo(12, 8), gfx.MoveTo(9, 12), gfx.LineTo(9, 14),
		gfx.MoveTo(15, 12), gfx.LineTo(15, 14), gfx.MoveTo(2, 11), gfx.LineTo(2, 16),
		gfx.MoveTo(22, 11), gfx.LineTo(22, 16))
	downloadIcon = toolbarIcon(gfx.MoveTo(12, 3), gfx.LineTo(12, 15), gfx.MoveTo(7, 10), gfx.LineTo(12, 15),
		gfx.LineTo(17, 10), gfx.MoveTo(4, 16), gfx.LineTo(4, 20), gfx.LineTo(20, 20), gfx.LineTo(20, 16))
	updateAvailableIcon = toolbarIcon(gfx.MoveTo(21, 12), gfx.CubicTo(21, 16.97, 16.97, 21, 12, 21),
		gfx.CubicTo(7.03, 21, 3, 16.97, 3, 12), gfx.CubicTo(3, 7.03, 7.03, 3, 12, 3),
		gfx.CubicTo(16.97, 3, 21, 7.03, 21, 12),
		gfx.MoveTo(12, 7), gfx.LineTo(12, 16), gfx.MoveTo(8.5, 12.5), gfx.LineTo(12, 16), gfx.LineTo(15.5, 12.5))
	infoIcon = toolbarIcon(gfx.MoveTo(21, 12), gfx.CubicTo(21, 17, 17, 21, 12, 21), gfx.CubicTo(7, 21, 3, 17, 3, 12),
		gfx.CubicTo(3, 7, 7, 3, 12, 3), gfx.CubicTo(17, 3, 21, 7, 21, 12),
		gfx.MoveTo(12, 8), gfx.LineTo(12, 8.5), gfx.MoveTo(12, 11), gfx.LineTo(12, 16))
	settingsSearchIcon = toolbarIcon(gfx.MoveTo(17, 10.5), gfx.CubicTo(17, 14, 14, 17, 10.5, 17),
		gfx.CubicTo(7, 17, 4, 14, 4, 10.5), gfx.CubicTo(4, 7, 7, 4, 10.5, 4),
		gfx.CubicTo(14, 4, 17, 7, 17, 10.5), gfx.MoveTo(15.3, 15.3), gfx.LineTo(20, 20))
	refreshIcon = toolbarIcon(gfx.MoveTo(20, 7), gfx.LineTo(20, 12), gfx.LineTo(15, 12),
		gfx.MoveTo(20, 12), gfx.CubicTo(20, 7, 16, 4, 12, 4), gfx.CubicTo(7.6, 4, 4, 7.6, 4, 12),
		gfx.CubicTo(4, 16.4, 7.6, 20, 12, 20), gfx.CubicTo(15.3, 20, 18, 18, 19.2, 15))
	copyIcon = toolbarIcon(gfx.MoveTo(8, 8), gfx.LineTo(20, 8), gfx.LineTo(20, 20), gfx.LineTo(8, 20),
		gfx.LineTo(8, 8), gfx.MoveTo(16, 4), gfx.LineTo(4, 4), gfx.LineTo(4, 16))
	externalLinkIcon = toolbarIcon(gfx.MoveTo(14, 4), gfx.LineTo(20, 4), gfx.LineTo(20, 10),
		gfx.MoveTo(20, 4), gfx.LineTo(10, 14), gfx.MoveTo(17, 13), gfx.LineTo(17, 20),
		gfx.LineTo(4, 20), gfx.LineTo(4, 7), gfx.LineTo(11, 7))
)
