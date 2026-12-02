package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"
	"todox/internal/todo"
)

func TestMacClosingEditorCancelsOrganize(t *testing.T) {
	received := make(chan struct{})
	stopServer := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.Copy(io.Discard, r.Body)
		close(received)
		select {
		case <-r.Context().Done():
		case <-stopServer:
		}
	}))
	defer server.Close()
	defer close(stopServer)
	job, err := (request{}).execute("beginOrganize")
	if err != nil {
		t.Fatal(err)
	}
	r := request{JobID: job.(int64), Text: "测试", Profile: &todo.AIProfile{Endpoint: server.URL, Model: "test", Auth: "none", Direct: true}}
	defer r.execute("cancelOrganize")
	done := make(chan error, 1)
	go func() {
		_, err := r.execute("organize")
		done <- err
	}()
	select {
	case <-received:
	case err := <-done:
		t.Fatalf("request did not reach model: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("request did not reach model")
	}
	if _, err = r.execute("cancelOrganize"); err != nil {
		t.Fatal(err)
	}
	select {
	case err = <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("model returned %v on close", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("model kept running after closing editor")
	}
	if _, err = r.execute("organize"); !errors.Is(err, context.Canceled) {
		t.Fatalf("closed draft started a queued request: %v", err)
	}
}

func TestMacAIProfileValidation(t *testing.T) {
	for _, tc := range []struct {
		title, endpoint, key, headers string
		valid                         bool
	}{
		{"loopback", "http://127.0.0.1:11434/v1", "", "", true},
		{"https", "https://example.test/v1", "test", `{"X-Project":"test"}`, true},
		{"invalid endpoint", "example.test", "", "", false},
		{"invalid key", "https://example.test", "test\nkey", "", false},
		{"invalid headers", "https://example.test", "", `[]`, false},
	} {
		t.Run(tc.title, func(t *testing.T) {
			p := todo.AIProfile{Name: "test", Model: "test", Endpoint: tc.endpoint}
			r := request{Profile: &p, Key: tc.key, Headers: tc.headers}
			if _, err := r.execute("validateProfile"); (err == nil) != tc.valid {
				t.Fatalf("valid=%v error=%v", tc.valid, err)
			}
		})
	}
}

func TestMacTaskRoundTrip(t *testing.T) {
	dir := t.TempDir()
	var err error
	db, err = todo.Open(filepath.Join(dir, "db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close(); db = nil })
	db.SnapshotTempDir = t.TempDir()
	db.NewExportTempDir = func(path string) (string, error) { return macExportTempDir(db.SnapshotTempDir, path) }
	run := func(op string, r request) any {
		t.Helper()
		result, err := r.execute(op)
		if err != nil {
			t.Fatalf("%s: %v", op, err)
		}
		return result
	}
	draft := run("parse", request{Text: "明天 上午9点 提醒我发送周报"}).(todo.Task)
	if draft.Title != "发送周报" || draft.ReminderAt == 0 {
		t.Fatal(draft)
	}
	draft.Steps = []todo.Step{{Title: "汇总"}}
	draft.Repeat = todo.Daily
	path := filepath.Join(dir, "file.bin")
	data := bytes.Repeat([]byte("fixture"), 4096)
	if err = os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	id := run("saveTask", request{Task: draft, Paths: []string{path}}).(int64)
	matches := run("tasks", request{Query: "fszb"}).([]todo.Task)
	if len(matches) != 1 || matches[0].AttachmentCount != 1 {
		t.Fatal(matches)
	}
	saved := run("task", request{ID: id}).(todo.Task)
	if len(saved.Attachments) != 1 || saved.Attachments[0].Data != nil {
		t.Fatal("detail loaded attachment bytes")
	}
	saved.Urgent = true
	run("saveTask", request{Task: saved})
	run("nextStep", request{ID: id})
	run("state", request{ID: id, State: todo.Done})
	snapshot := filepath.Join(dir, "backup.zip")
	run("backup", request{Path: snapshot})
	run("delete", request{ID: id})
	run("restore", request{Path: snapshot})
	saved = run("task", request{ID: id}).(todo.Task)
	if saved.State != todo.Done || !saved.Urgent || !saved.Steps[0].Done || saved.AttachmentCount != 1 {
		t.Fatal(saved)
	}
	if len(run("tasks", request{}).([]todo.Task)) != 2 {
		t.Fatal("重复杂项任务未恢复")
	}
	dest := filepath.Join(dir, "out.bin")
	run("exportAttachment", request{ID: id, AttachmentID: saved.Attachments[0].ID, Path: dest})
	b, err := os.ReadFile(dest)
	if err != nil || !bytes.Equal(data, b) {
		t.Fatal("attachment mismatch", err)
	}
	run("exportAttachment", request{SourcePath: path, Path: dest})
	alias := filepath.Join(dir, "data-alias")
	if err := os.Symlink(db.Dir, alias); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"todox.db", "TODOX.DB-WAL", "todox.db-shm", "todox.db-journal", ".instance.lock", "backups/todox-auto-20261202-130100.zip", "backups/todox-before-restore-20261202-130100.000000000.zip"} {
		blocked := filepath.Join(alias, name)
		for _, source := range []request{
			{ID: id, AttachmentID: saved.Attachments[0].ID, Path: blocked},
			{SourcePath: path, Path: blocked},
		} {
			if _, err := source.execute("exportAttachment"); err == nil {
				t.Fatalf("attachment export replaced managed file %s", name)
			}
		}
		if _, err := (request{Path: blocked}).execute("backup"); err == nil {
			t.Fatalf("backup export replaced managed file %s", name)
		}
	}
	run("saveSettings", request{Settings: json.RawMessage(`{"theme":"dark"}`)})
	run("saveSettings", request{Settings: json.RawMessage(`{"focus_minutes":15}`)})
	s := run("settings", request{}).(todo.Settings)
	if s.Theme != "dark" || s.FocusMinutes != 15 {
		t.Fatal("settings patch discarded fields")
	}
}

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
