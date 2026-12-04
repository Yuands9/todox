package main

import (
	"os"
	"path/filepath"
)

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
