package main

import (
	"errors"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"testing"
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
		if got, err := macTodoXDataRoot(home, name); got != want || err != nil {
			t.Fatalf("%s alternate data location = %q, %v", name, got, err)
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
