package main

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"todox/internal/todo"
)

func TestMacDataRootUsesAccountHome(t *testing.T) {
	account, err := user.LookupId(strconv.Itoa(os.Getuid()))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	got, err := macAccountHome()
	if got != account.HomeDir || err != nil {
		t.Fatalf("account home = %q, %v, want %q", got, err, account.HomeDir)
	}
}

func TestMacDataRootRecoversFromDeniedParent(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("requires an unprivileged account")
	}
	home := t.TempDir()
	support := filepath.Join(home, "Library", "Application Support")
	if err := os.MkdirAll(support, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(support, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(support, 0700) })
	standard := filepath.Join(support, "TodoX")
	if err := os.MkdirAll(standard, 0700); !errors.Is(err, os.ErrPermission) {
		t.Fatalf("original startup should fail with permission denied, got %v", err)
	}
	for _, name := range []string{"TodoX", "TodoX-Preview"} {
		want := filepath.Join(home, ".local", "share", name)
		got, err := macTodoXDataRoot(home, name)
		if got != want || err != nil {
			t.Fatalf("%s alternate data location = %q, %v", name, got, err)
		}
		store, err := todo.Open(got)
		if err != nil {
			t.Fatalf("%s cannot open a database in the fallback directory: %v", name, err)
		}
		id, saveErr := store.Save(todo.Task{Title: "fallback startup"}, time.Now())
		closeErr := store.Close()
		if saveErr != nil || closeErr != nil {
			t.Fatalf("%s cannot write to the fallback database: %v, %v", name, saveErr, closeErr)
		}
		reopened, err := todo.Open(got)
		if err != nil {
			t.Fatalf("%s cannot reopen the fallback database: %v", name, err)
		}
		item, readErr := reopened.Task(id)
		closeErr = reopened.Close()
		if item.Title != "fallback startup" || readErr != nil || closeErr != nil {
			t.Fatalf("%s cannot read the saved task after reopening: %q, %v, %v", name, item.Title, readErr, closeErr)
		}
	}
	if err := os.Chmod(support, 0700); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".local", "share", "TodoX")
	if got, err := macTodoXDataRoot(home, "TodoX"); got != want || err != nil {
		t.Fatalf("subsequent data location = %q, %v", got, err)
	}
}

func TestMacDataRootKeepsExistingTodoXDirectory(t *testing.T) {
	home := t.TempDir()
	standard := filepath.Join(home, "Library", "Application Support", "TodoX")
	if err := os.MkdirAll(standard, 0700); err != nil {
		t.Fatal(err)
	}
	state := filepath.Join(standard, "todox.db")
	if err := os.WriteFile(state, []byte("existing data"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(standard, 0500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(standard, 0700) })
	if got, err := macTodoXDataRoot(home, "TodoX"); got != standard || err != nil {
		t.Fatalf("existing data location = %q, %v", got, err)
	}
	got, err := os.ReadFile(state)
	if err != nil || string(got) != "existing data" {
		t.Fatalf("existing data = %q, %v", got, err)
	}
	if err := os.MkdirAll(filepath.Join(home, ".local", "share", "TodoX"), 0700); err != nil {
		t.Fatal(err)
	}
	if got, err := macTodoXDataRoot(home, "TodoX"); got != standard || err != nil {
		t.Fatalf("an unrelated directory should not replace the standard location: %q, %v", got, err)
	}
}
