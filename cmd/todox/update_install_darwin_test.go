package main

import (
	"archive/zip"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestMacUpdateArchiveScope(t *testing.T) {
	for _, test := range []struct {
		name  string
		mode  os.FileMode
		valid bool
	}{
		{"TodoX.app/Contents/Info.plist", 0644, true},
		{"TodoX.app/../foreign", 0644, false}, {"Other.app/x", 0644, false},
		{"TodoX.app/Contents/link", os.ModeSymlink | 0777, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			stage := t.TempDir()
			path := filepath.Join(stage, "update.zip")
			f, err := os.Create(path)
			if err != nil {
				t.Fatal(err)
			}
			z := zip.NewWriter(f)
			h := zip.FileHeader{Name: test.name}
			h.SetMode(test.mode)
			entry, err := z.CreateHeader(&h)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = entry.Write([]byte("fixture")); err != nil {
				t.Fatal(err)
			}
			if err = z.Close(); err != nil {
				t.Fatal(err)
			}
			f.Close()
			err = extractMacUpdate(path, stage, "TodoX")
			if (err == nil) != test.valid {
				t.Fatalf("valid=%v, got %v", test.valid, err)
			}
		})
	}
}

func TestMacAsset(t *testing.T) {
	name := "TodoX-macos-" + runtime.GOARCH + ".zip"
	asset := todoReleaseAsset{Name: name, URL: todoGitHub + "/releases/download/v9.8.7/" + name, State: "uploaded", Size: 1, Digest: "sha256:" + strings.Repeat("0", 64)}
	rel := todoRelease{Tag: "v9.8.7", Assets: []todoReleaseAsset{asset}}
	if _, ok := macAsset(rel); !ok {
		t.Fatal("matching asset missing")
	}
	for _, patch := range []func(*todoReleaseAsset){
		func(a *todoReleaseAsset) { a.Digest = "sha256:bad" },
		func(a *todoReleaseAsset) { a.URL += "/unlisted" },
		func(a *todoReleaseAsset) { a.Name = "TodoX-Preview-macos-" + runtime.GOARCH + ".zip" },
	} {
		a := asset
		patch(&a)
		rel.Assets = []todoReleaseAsset{a}
		if _, ok := macAsset(rel); ok {
			t.Fatal("accepted mismatched asset")
		}
	}
}

func TestMacUpdateRestartAndRollback(t *testing.T) {
	product, id := macProduct()
	makeApp := func(dir, version string, ack bool) string {
		t.Helper()
		app := filepath.Join(dir, product+".app")
		macos := filepath.Join(app, "Contents", "MacOS")
		if err := os.MkdirAll(macos, 0755); err != nil {
			t.Fatal(err)
		}
		plist := fmt.Sprintf(`<plist version="1.0"><dict><key>CFBundleIdentifier</key><string>%s</string><key>CFBundleExecutable</key><string>%s</string><key>CFBundleShortVersionString</key><string>%s</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>`, id, product, version)
		if err := os.WriteFile(filepath.Join(app, "Contents", "Info.plist"), []byte(plist), 0644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/usr/bin/clang", "-x", "c", "-", "-o", filepath.Join(macos, product))
		code := "return 1;"
		if ack {
			code = "return write(3, \"1\", 1)!=1;"
		}
		cmd.Stdin = strings.NewReader("#include <unistd.h>\nint main(void){" + code + "}")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("compile: %s %v", out, err)
		}
		if out, err := exec.Command("/usr/bin/codesign", "--force", "--sign", "-", app).CombinedOutput(); err != nil {
			t.Fatalf("sign: %s %v", out, err)
		}
		return app
	}
	for _, ack := range []bool{true, false} {
		dir := t.TempDir()
		current := makeApp(dir, todoVersion, true)
		lock, err := lockMacStage(current, true)
		if err != nil {
			t.Fatal(err)
		}
		stage := lock.Name()
		incoming := makeApp(stage, "9.8.7", ack)
		if err := verifyMacApp(incoming, "8.0.0"); err == nil {
			t.Fatal("accepted wrong version")
		}
		original, err := os.Stat(current)
		if err != nil {
			t.Fatal(err)
		}
		pendingMacInstall = &macInstallation{stage: stage, app: current, dataDir: dir, tag: "v9.8.7", original: original, lock: lock}
		err = finishMacInstall()
		pendingMacInstall = nil
		if (err == nil) != ack {
			t.Fatalf("ack=%v, got %v", ack, err)
		}
		want := todoVersion
		if ack {
			want = "9.8.7"
		}
		if err = verifyMacApp(current, want); err != nil {
			t.Fatal(err)
		}
		if _, err = os.Stat(stage); !os.IsNotExist(err) {
			t.Fatalf("staging leak: %v", err)
		}
	}
}

func TestMacInterruptedUpdateStage(t *testing.T) {
	app := filepath.Join(t.TempDir(), "TodoX.app")
	stage := macStagePath(app)
	lock, err := lockMacStage(app, true)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "update.zip"), []byte("partial"), 0600); err != nil {
		t.Fatal(err)
	}
	if other, err := lockMacStage(app, false); err == nil {
		other.Close()
		t.Fatal("claimed a live updater's stage")
	}
	lock.Close() // An interrupted updater leaves the files and releases the lock.
	next, err := lockMacStage(app, true)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(stage, "update.zip")); !os.IsNotExist(err) {
		t.Fatalf("previous download remains: %v", err)
	}
	next.Close()
	cleaner, err := lockMacStage(app, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := removeMacStage(stage, app); err != nil {
		t.Fatal(err)
	}
	cleaner.Close()
	if _, err := os.Stat(stage); !os.IsNotExist(err) {
		t.Fatalf("staging leak: %v", err)
	}
}

func TestMacStagePreservesRecoveryAndForeignData(t *testing.T) {
	app := filepath.Join(t.TempDir(), "TodoX.app")
	stage := macStagePath(app)
	if err := os.Mkdir(stage, 0700); err != nil {
		t.Fatal(err)
	}
	backup := filepath.Join(stage, filepath.Base(app))
	if err := os.Mkdir(backup, 0755); err != nil {
		t.Fatal(err)
	}
	for _, create := range []bool{true, false} {
		if lock, err := lockMacStage(app, create); err == nil {
			lock.Close()
			t.Fatal("adopted an unmarked recovery copy")
		}
	}
	if _, err := os.Stat(backup); err != nil {
		t.Fatalf("lost recovery copy: %v", err)
	}
	if err := os.WriteFile(filepath.Join(stage, macStageMarker), nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stage, "user-note"), []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if lock, err := lockMacStage(app, true); err == nil {
		lock.Close()
		t.Fatal("adopted a directory containing foreign files")
	}
}

func TestMacUpdateRecognizesDataInsideBundle(t *testing.T) {
	root := t.TempDir()
	app := filepath.Join(root, "TodoX.app")
	data := filepath.Join(app, "Contents", "data")
	if err := os.MkdirAll(data, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(root, "alias.app")
	if err := os.Symlink(app, alias); err != nil {
		t.Fatal(err)
	}
	if !containsMacData(alias, data) || containsMacData(app, root) {
		t.Fatal("incorrect data directory containment")
	}
}
