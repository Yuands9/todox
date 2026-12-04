//go:build windows || darwin

package main

import "github.com/vivaui/viva/gfx"

func toolbarIcon(commands ...gfx.PathCommand) gfx.Icon {
	return gfx.Icon{ViewBox: 24, Stroke: 1.6, Cap: gfx.CapRound, Join: gfx.JoinRound, Commands: commands}
}

var (
	collapseSidebarIcon = toolbarIcon(gfx.MoveTo(4, 4), gfx.LineTo(20, 4), gfx.LineTo(20, 20), gfx.LineTo(4, 20), gfx.LineTo(4, 4),
		gfx.MoveTo(14, 4), gfx.LineTo(14, 20), gfx.MoveTo(10, 9), gfx.LineTo(7, 12), gfx.LineTo(10, 15))
	expandSidebarIcon = toolbarIcon(gfx.MoveTo(4, 4), gfx.LineTo(20, 4), gfx.LineTo(20, 20), gfx.LineTo(4, 20), gfx.LineTo(4, 4),
		gfx.MoveTo(14, 4), gfx.LineTo(14, 20), gfx.MoveTo(7, 9), gfx.LineTo(10, 12), gfx.LineTo(7, 15))
	categoryIcon = toolbarIcon(gfx.MoveTo(3, 4), gfx.LineTo(11, 4), gfx.LineTo(21, 14), gfx.LineTo(13, 22),
		gfx.LineTo(3, 12), gfx.LineTo(3, 4), gfx.MoveTo(7.5, 8.5), gfx.LineTo(8, 8.5))
	settingsEditIcon = toolbarIcon(gfx.MoveTo(5, 15), gfx.LineTo(16, 4), gfx.LineTo(20, 8), gfx.LineTo(9, 19),
		gfx.LineTo(4, 20), gfx.LineTo(5, 15), gfx.MoveTo(13, 7), gfx.LineTo(17, 11))
	settingsGripIcon = toolbarIcon(gfx.MoveTo(9, 6), gfx.LineTo(9.5, 6), gfx.MoveTo(14, 6), gfx.LineTo(14.5, 6),
		gfx.MoveTo(9, 12), gfx.LineTo(9.5, 12), gfx.MoveTo(14, 12), gfx.LineTo(14.5, 12),
		gfx.MoveTo(9, 18), gfx.LineTo(9.5, 18), gfx.MoveTo(14, 18), gfx.LineTo(14.5, 18))
	addIcon    = toolbarIcon(gfx.MoveTo(12, 5), gfx.LineTo(12, 19), gfx.MoveTo(5, 12), gfx.LineTo(19, 12))
	checkIcon  = toolbarIcon(gfx.MoveTo(5, 12), gfx.LineTo(10, 17), gfx.LineTo(19, 7))
	playIcon   = toolbarIcon(gfx.MoveTo(8, 4), gfx.LineTo(20, 12), gfx.LineTo(8, 20), gfx.LineTo(8, 4))
	urgentIcon = toolbarIcon(gfx.MoveTo(13, 2), gfx.LineTo(4, 13), gfx.LineTo(11, 13),
		gfx.LineTo(10, 22), gfx.LineTo(20, 11), gfx.LineTo(13, 11), gfx.LineTo(13, 2))
	pauseTaskIcon = toolbarIcon(gfx.MoveTo(20, 12), gfx.CubicTo(20, 16.42, 16.42, 20, 12, 20),
		gfx.CubicTo(7.58, 20, 4, 16.42, 4, 12), gfx.CubicTo(4, 7.58, 7.58, 4, 12, 4),
		gfx.CubicTo(16.42, 4, 20, 7.58, 20, 12), gfx.MoveTo(6.5, 6.5), gfx.LineTo(17.5, 17.5))
	trashIcon = toolbarIcon(gfx.MoveTo(4, 6), gfx.LineTo(20, 6), gfx.MoveTo(9, 6), gfx.LineTo(9, 3),
		gfx.LineTo(15, 3), gfx.LineTo(15, 6), gfx.MoveTo(6, 6), gfx.LineTo(7, 21), gfx.LineTo(17, 21),
		gfx.LineTo(18, 6), gfx.MoveTo(10, 10), gfx.LineTo(10, 17), gfx.MoveTo(14, 10), gfx.LineTo(14, 17))
	taskCircleIcon = toolbarIcon(
		gfx.MoveTo(20, 12), gfx.CubicTo(20, 16.42, 16.42, 20, 12, 20),
		gfx.CubicTo(7.58, 20, 4, 16.42, 4, 12), gfx.CubicTo(4, 7.58, 7.58, 4, 12, 4),
		gfx.CubicTo(16.42, 4, 20, 7.58, 20, 12))
	moreIcon = toolbarIcon(gfx.MoveTo(5, 12), gfx.LineTo(6, 12),
		gfx.MoveTo(11.5, 12), gfx.LineTo(12.5, 12), gfx.MoveTo(18, 12), gfx.LineTo(19, 12))
	calendarIcon = toolbarIcon(
		gfx.MoveTo(4, 6), gfx.LineTo(20, 6), gfx.LineTo(20, 20), gfx.LineTo(4, 20), gfx.LineTo(4, 6),
		gfx.MoveTo(4, 10), gfx.LineTo(20, 10), gfx.MoveTo(8, 4), gfx.LineTo(8, 8), gfx.MoveTo(16, 4), gfx.LineTo(16, 8))
	clockIcon = toolbarIcon(
		gfx.MoveTo(20, 12), gfx.CubicTo(20, 16.42, 16.42, 20, 12, 20),
		gfx.CubicTo(7.58, 20, 4, 16.42, 4, 12), gfx.CubicTo(4, 7.58, 7.58, 4, 12, 4),
		gfx.CubicTo(16.42, 4, 20, 7.58, 20, 12), gfx.MoveTo(12, 8), gfx.LineTo(12, 12), gfx.LineTo(15, 14))
	stepsIcon = toolbarIcon(
		gfx.MoveTo(4, 7), gfx.LineTo(6, 9), gfx.LineTo(9, 5), gfx.MoveTo(12, 7), gfx.LineTo(20, 7),
		gfx.MoveTo(4, 16), gfx.LineTo(6, 18), gfx.LineTo(9, 14), gfx.MoveTo(12, 16), gfx.LineTo(20, 16))
	attachmentIcon = toolbarIcon(
		gfx.MoveTo(16, 8), gfx.LineTo(9, 15), gfx.QuadTo(7, 17, 9, 19), gfx.QuadTo(11, 21, 13, 19),
		gfx.LineTo(20, 12), gfx.QuadTo(24, 8, 20, 4), gfx.QuadTo(16, 0, 12, 4), gfx.LineTo(5, 11))
	closeIcon = toolbarIcon(gfx.MoveTo(6, 6), gfx.LineTo(18, 18), gfx.MoveTo(6, 18), gfx.LineTo(18, 6))
	backIcon  = toolbarIcon(gfx.MoveTo(15, 5), gfx.LineTo(8, 12), gfx.LineTo(15, 19))
	nextIcon  = toolbarIcon(gfx.MoveTo(9, 5), gfx.LineTo(16, 12), gfx.LineTo(9, 19))
	panelIcon = toolbarIcon(
		gfx.MoveTo(4, 5), gfx.LineTo(20, 5), gfx.LineTo(20, 19), gfx.LineTo(4, 19), gfx.LineTo(4, 5),
		gfx.MoveTo(14, 5), gfx.LineTo(14, 19))
	workbenchIcon = toolbarIcon(
		gfx.MoveTo(3, 5), gfx.LineTo(21, 5), gfx.LineTo(21, 19), gfx.LineTo(3, 19), gfx.LineTo(3, 5),
		gfx.MoveTo(3, 9), gfx.LineTo(21, 9), gfx.MoveTo(9, 9), gfx.LineTo(9, 19))
	pinIcon = toolbarIcon(
		gfx.MoveTo(8, 3), gfx.LineTo(16, 3), gfx.MoveTo(10, 3), gfx.LineTo(10, 9),
		gfx.LineTo(6, 14), gfx.LineTo(18, 14), gfx.LineTo(14, 9), gfx.LineTo(14, 3), gfx.MoveTo(12, 14), gfx.LineTo(12, 21))
	focusIcon = toolbarIcon(
		gfx.MoveTo(12, 5), gfx.CubicTo(16, 5, 19.5, 8.5, 19.5, 12.5), gfx.CubicTo(19.5, 17, 16, 20, 12, 20),
		gfx.CubicTo(8, 20, 4.5, 17, 4.5, 12.5), gfx.CubicTo(4.5, 8.5, 8, 5, 12, 5),
		gfx.MoveTo(12, 9), gfx.LineTo(12, 13), gfx.LineTo(15, 14.5))
	themeIcon = toolbarIcon(
		gfx.MoveTo(12, 4), gfx.LineTo(17.7, 6.3), gfx.LineTo(20, 12), gfx.LineTo(17.7, 17.7),
		gfx.LineTo(12, 20), gfx.LineTo(6.3, 17.7), gfx.LineTo(4, 12), gfx.LineTo(6.3, 6.3), gfx.LineTo(12, 4),
		gfx.MoveTo(12, 4), gfx.LineTo(12, 20), gfx.MoveTo(15, 7), gfx.LineTo(15, 17), gfx.MoveTo(17, 9), gfx.LineTo(17, 15))
	ballSettingsIcon = toolbarIcon(
		gfx.MoveTo(20, 11), gfx.CubicTo(20, 15.42, 16.42, 19, 12, 19), gfx.CubicTo(7.58, 19, 4, 15.42, 4, 11),
		gfx.CubicTo(4, 6.58, 7.58, 3, 12, 3), gfx.CubicTo(16.42, 3, 20, 6.58, 20, 11),
		gfx.MoveTo(9.5, 10), gfx.LineTo(9.5, 11.5), gfx.MoveTo(14.5, 10), gfx.LineTo(14.5, 11.5),
		gfx.MoveTo(9, 22), gfx.LineTo(15, 22))
	settingsIcon = toolbarIcon(
		gfx.MoveTo(10, 3), gfx.LineTo(14, 3), gfx.LineTo(14.7, 5.8), gfx.LineTo(16.6, 6.9),
		gfx.LineTo(19.4, 6.1), gfx.LineTo(21.4, 9.5), gfx.LineTo(19.4, 11.6), gfx.LineTo(19.4, 12.4),
		gfx.LineTo(21.4, 14.5), gfx.LineTo(19.4, 17.9), gfx.LineTo(16.6, 17.1), gfx.LineTo(14.7, 18.2),
		gfx.LineTo(14, 21), gfx.LineTo(10, 21), gfx.LineTo(9.3, 18.2), gfx.LineTo(7.4, 17.1),
		gfx.LineTo(4.6, 17.9), gfx.LineTo(2.6, 14.5), gfx.LineTo(4.6, 12.4), gfx.LineTo(4.6, 11.6),
		gfx.LineTo(2.6, 9.5), gfx.LineTo(4.6, 6.1), gfx.LineTo(7.4, 6.9), gfx.LineTo(9.3, 5.8), gfx.LineTo(10, 3),
		gfx.MoveTo(15, 12), gfx.CubicTo(15, 13.66, 13.66, 15, 12, 15), gfx.CubicTo(10.34, 15, 9, 13.66, 9, 12),
		gfx.CubicTo(9, 10.34, 10.34, 9, 12, 9), gfx.CubicTo(13.66, 9, 15, 10.34, 15, 12))
)
