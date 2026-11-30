package main

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

func isolatedCommandRegistry(t *testing.T) (registry.Key, registry.Key) {
	t.Helper()
	id, err := windows.GenerateGUID()
	if err != nil {
		t.Fatal(err)
	}
	path := `Software\TodoX.CommandRegistrationTest-` + id.String()
	root, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.ALL_ACCESS)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := registry.DeleteKey(root, userEnvironmentKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
			t.Error(err)
		}
		root.Close()
		if err := registry.DeleteKey(registry.CURRENT_USER, path); err != nil {
			t.Error(err)
		}
	})
	env, _, err := registry.CreateKey(root, userEnvironmentKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { env.Close() })
	return root, env
}

func TestTodoXCommandRegistration(t *testing.T) {
	root, env := isolatedCommandRegistry(t)
	t.Setenv(todoXCommandRegistration, "1")
	initialPath := `C:\bin;;"%EDITORX_HOME%";D:\工具\bin;`
	if err := env.SetExpandStringValue("Path", initialPath); err != nil {
		t.Fatal(err)
	}
	first := filepath.Join(t.TempDir(), "TodoX 旧目录")
	moved := filepath.Join(t.TempDir(), "TodoX 新目录")
	wantedPath := initialPath + todoXCommandHomeEntry

	check := func(executable, home string, wantChanged bool) {
		t.Helper()
		changed, err := registerTodoXCommand(root, executable)
		if err != nil || changed != wantChanged {
			t.Fatalf("registration changed=%v, want %v, err=%v", changed, wantChanged, err)
		}
		actual, kind, err := env.GetStringValue(todoXCommandHome)
		if err != nil || kind != registry.SZ || actual != home {
			t.Fatalf("TODOX_HOME = %q (%d), want %q, err=%v", actual, kind, home, err)
		}
		actual, kind, err = env.GetStringValue("Path")
		if err != nil || kind != registry.EXPAND_SZ || actual != wantedPath {
			t.Fatalf("Path = %q (%d), want %q, err=%v", actual, kind, wantedPath, err)
		}
	}

	check(filepath.Join(first, updateExecutable), first, true)
	check(filepath.Join(first, updateExecutable), first, false)
	check(filepath.Join(moved, updateExecutable), moved, true)
	check(filepath.Join(first, "todox.test.exe"), moved, false)
	t.Setenv(todoXCommandRegistration, "0")
	check(filepath.Join(first, updateExecutable), moved, false)

	t.Setenv(todoXCommandHome, moved)
	expanded, err := registry.ExpandString(wantedPath)
	if err != nil || !strings.HasSuffix(expanded, ";"+moved) {
		t.Fatalf("registered Path does not expand to the moved directory, err=%v", err)
	}
}

func TestTodoXCommandRegistrationKeepsLiteralPathEntries(t *testing.T) {
	root, env := isolatedCommandRegistry(t)
	t.Setenv(todoXCommandRegistration, "1")
	const literalPath = `C:\%TODOX_LITERAL_TEST%\bin;C:\bin`
	if err := env.SetStringValue("Path", literalPath); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{t.TempDir(), t.TempDir()} {
		changed, err := registerTodoXCommand(root, filepath.Join(directory, updateExecutable))
		if err != nil || !changed {
			t.Fatalf("legacy Path change=%v, err=%v", changed, err)
		}
		path, kind, err := env.GetStringValue("Path")
		if err != nil || path != literalPath+";"+directory || kind != registry.SZ {
			t.Fatalf("literal Path = %q (%d), err=%v", path, kind, err)
		}
	}
}

func TestTodoXCommandPathCoalescesExistingReferences(t *testing.T) {
	const path = `C:\bin;"%todox_home%";;%TODOX_HOME%;C:\SDK`
	const want = `C:\bin;"%todox_home%";;C:\SDK`
	if result := todoXCommandPath(path, "", `D:\TodoX`, true); result != want {
		t.Fatalf("Path = %q, want %q", result, want)
	}
}
