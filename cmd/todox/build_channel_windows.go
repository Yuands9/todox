package main

import (
	"os"
	"path/filepath"

	"todox/internal/todo"
)

// Set by scripts/build.ps1 for binaries intended to run alongside the release.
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

func defaultTodoDataDir() string {
	dir := os.Getenv("LOCALAPPDATA")
	if dir == "" {
		dir, _ = os.UserConfigDir()
	}
	if isPreviewBuild() {
		return filepath.Join(dir, "TodoX-Preview")
	}
	return filepath.Join(dir, "TodoX")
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
