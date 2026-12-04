package main

import (
	"os"
	"path/filepath"
)

// Set by scripts/build.ps1 for binaries intended to run alongside the release.
var todoPreview string

func isPreviewBuild() bool {
	return todoPreview == "1"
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
