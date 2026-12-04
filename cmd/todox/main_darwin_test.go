package main

import (
	"os"
	"path/filepath"
	"testing"
	"todox/internal/todo"
)

func TestMacExportScratchAfterInterruptedWrite(t *testing.T) {
	dataDir, exportDir := t.TempDir(), t.TempDir()
	work, err := prepareMacWorkDir(dataDir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(work) })
	store := todo.Store{NewExportTempDir: func(path string) (string, error) { return macExportTempDir(work, path) }}
	for _, pattern := range []string{".todox-backup-*.tmp", ".todox-export-*"} {
		partial, cleanup, err := store.CreateExportFile(filepath.Join(exportDir, "user-file"), pattern)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(cleanup)
		if filepath.Dir(filepath.Dir(partial.Name())) != work {
			t.Fatalf("unexpected staging location: %s", partial.Name())
		}
		if _, err := partial.WriteString("interrupted"); err != nil {
			t.Fatal(err)
		}
		if err := partial.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := prepareMacWorkDir(dataDir); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{exportDir, work} {
		files, err := os.ReadDir(dir)
		if err != nil || len(files) != 0 {
			t.Fatalf("abandoned export in %s: %v (%v)", dir, files, err)
		}
	}
}

func TestMacReplacementDirectoryOnDestinationVolume(t *testing.T) {
	destination := t.TempDir()
	first, err := macReplacementDirectory(destination)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(first) })
	second, err := macReplacementDirectory(destination)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(second) })
	if first == second || first == destination {
		t.Fatal("system replacement directories must be exclusive")
	}
	// Publication across different volumes would fail with EXDEV.
	file := filepath.Join(first, "staged")
	if err := os.WriteFile(file, []byte("payload"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(file, filepath.Join(destination, "published")); err != nil {
		t.Fatal(err)
	}
}
