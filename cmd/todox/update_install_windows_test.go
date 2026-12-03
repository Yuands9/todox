package main

import (
	"crypto/sha256"
	"debug/pe"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestWindowsUpdateAssetMatchesArchitecture(t *testing.T) {
	if name, machine := todoWindowsUpdateAsset("amd64"); name != "TodoX.exe" || machine != pe.IMAGE_FILE_MACHINE_AMD64 {
		t.Fatalf("x64 update target = %q, %#x", name, machine)
	}
	if name, machine := todoWindowsUpdateAsset("arm64"); name != "TodoX-arm64.exe" || machine != pe.IMAGE_FILE_MACHINE_ARM64 {
		t.Fatalf("ARM64 update target = %q, %#x", name, machine)
	}
}

func TestReceiveTodoUpdateAndRollback(t *testing.T) {
	testExe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	payload, err := os.ReadFile(testExe)
	if err != nil {
		t.Fatal(err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(payload)))
		_, _ = w.Write(payload)
	}))
	defer server.Close()
	dir := t.TempDir()
	staged := filepath.Join(dir, "staged.exe")
	if err := os.WriteFile(staged, nil, 0600); err != nil {
		t.Fatal(err)
	}
	asset := todoReleaseAsset{Size: int64(len(payload)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(payload))}
	if err := receiveTodoUpdate(t.Context(), server.Client(), server.URL, asset, staged, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := verifyStagedTodoUpdate(staged, asset); err != nil {
		t.Fatal(err)
	}
	bad := asset
	bad.Digest = "sha256:bad"
	if err := verifyStagedTodoUpdate(staged, bad); err == nil {
		t.Fatal("staged update with a bad digest was accepted")
	}
	current := filepath.Join(dir, "TodoX.exe")
	if err := os.WriteFile(current, []byte("previous version"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := replaceTodoExecutable(current, filepath.Join(dir, "missing.exe")); err == nil {
		t.Fatal("replacing from a missing file should fail")
	}
	if old, err := os.ReadFile(current); err != nil || string(old) != "previous version" {
		t.Fatalf("replacement failed to restore the previous version: %q %v", old, err)
	}
	if installed, err := replaceTodoExecutable(current, staged); err != nil {
		t.Fatal(err)
	} else if err := verifyStagedTodoUpdate(installed.executable, asset); err != nil {
		t.Fatal(err)
	}
}
