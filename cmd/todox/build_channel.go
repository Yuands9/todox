//go:build windows || darwin

package main

import "todox/internal/todo"

// Set by the platform build scripts for binaries that run alongside the release.
var todoPreview string

func isPreviewBuild() bool {
	return todoPreview == "1"
}

func todoAppName() string {
	if isPreviewBuild() {
		return "TodoX 预览"
	}
	return "TodoX"
}

func todoSettingsDefaults() todo.Settings {
	settings := todo.DefaultSettings()
	if isPreviewBuild() {
		settings.Hotkey, settings.CaptureHotkey = "", ""
		settings.ShowBall, settings.AutoUpdate = false, false
	}
	return settings
}

func workspaceTitle(compact bool) string {
	if compact {
		return todoAppName() + " 快捷面板"
	}
	return todoAppName() + " 工作台"
}
