package main

/*
#cgo CFLAGS: -fobjc-arc
#cgo LDFLAGS: -framework Cocoa -framework ServiceManagement
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"unsafe"

	"github.com/vivaui/viva/app"
	"github.com/vivaui/viva/gfx"
	"github.com/vivaui/viva/keymap"
	"todox/internal/desktop"
	"todox/internal/todo"
)

const desktopName = "macOS"
const credentialService = "TodoX AI"

func (m *model) aiCredentialAccount(profile todo.AIProfile, suffix string) string {
	kind := "key"
	if suffix == "-headers" {
		kind = "headers"
	}
	dir, id, endpoint, purpose := C.CString(m.store.Dir), C.CString(profile.ID), C.CString(profile.Endpoint), C.CString(kind)
	defer C.free(unsafe.Pointer(dir))
	defer C.free(unsafe.Pointer(id))
	defer C.free(unsafe.Pointer(endpoint))
	defer C.free(unsafe.Pointer(purpose))
	account := C.TXCredentialAccount(dir, id, endpoint, purpose)
	defer C.free(unsafe.Pointer(account))
	return C.GoString(account)
}

type desktopInstance struct {
	dir, workDir string
	lock         *os.File
}

func init() {
	runtime.LockOSThread()
}

func prepareDesktop(dir string) (*desktopInstance, error) {
	initMacUpdateHandshake()
	if dir == "" {
		home, err := macAccountHome()
		if err != nil {
			return nil, err
		}
		name, _ := macProduct()
		dir, err = macTodoXDataRoot(home, name)
		if err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, err
	}
	dir, err := absoluteDataDir(dir)
	if err != nil {
		return nil, err
	}
	lock, err := os.OpenFile(filepath.Join(dir, ".instance.lock"), os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err = syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		lock.Close()
		if !errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, err
		}
		path := C.CString(dir)
		defer C.free(unsafe.Pointer(path))
		C.TXActivateExisting(path)
		return nil, nil
	}
	workDir, err := prepareMacWorkDir(dir)
	if err != nil {
		lock.Close()
		return nil, err
	}
	return &desktopInstance{dir: dir, workDir: workDir, lock: lock}, nil
}

func (instance *desktopInstance) configureStore(store *todo.Store) {
	store.SnapshotTempDir = instance.workDir
	store.NewExportTempDir = func(destination string) (string, error) {
		return macExportTempDir(instance.workDir, destination)
	}
}

var activeMacModel *model

func (instance *desktopInstance) started(state *model, _ string) {
	activeMacModel = state
	path := C.CString(instance.dir)
	C.TXObserveActivation(path)
	C.free(unsafe.Pointer(path))
	state.report(state.application.SetMenuBar([]app.Menu{{Title: "任务", Items: []app.MenuBarItem{
		macTaskMenuItem("新建任务", 'n', func() { state.newTask(); state.switchWindow(state.settings.Compact, nil) }),
		macTaskMenuItem("搜索待办", 'f', func() {
			state.switchWindow(false, nil)
			state.handleWorkspaceShortcut(false, gfx.KeyEvent{Modifiers: keymap.Primary, Text: "f"})
			state.repaint()
		}),
		macTaskMenuItem("工作台", '1', func() { state.switchWindow(false, nil) }),
		macTaskMenuItem("快捷面板", '2', func() { state.switchWindow(true, nil) }),
		macTaskMenuItem("设置…", ',', func() { state.switchWindow(state.settings.Compact, nil); state.openSettings(); state.repaint() }),
	}}}), "")
	confirmMacUpdateStartup(instance.dir)
}

func macTaskMenuItem(title string, key byte, selectItem func()) app.MenuBarItem {
	return app.MenuBarItem{Title: title, Shortcut: keymap.Chord{Modifiers: keymap.Primary, Char: key}, OnSelect: func() gfx.EventResult {
		selectItem()
		return gfx.EventResult{}
	}}
}

//export txReopenWorkbench
func txReopenWorkbench() {
	if state := activeMacModel; state != nil {
		state.application.Post(func() { state.switchWindow(false, nil) })
	}
}

func (instance *desktopInstance) close() {
	C.TXStopObservingActivation()
	activeMacModel = nil
	_ = os.RemoveAll(instance.workDir)
	_ = instance.lock.Close()
}

func reportStartupError(err error) {
	log.Print(err)
	if errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS) {
		err = fmt.Errorf("无法写入 TodoX 数据目录。请在 Finder 的「显示简介 → 共享与权限」中检查当前账号对该目录及其上一级目录的访问权限。原数据仍保留。\n%w", err)
	}
	message := C.CString(err.Error())
	defer C.free(unsafe.Pointer(message))
	C.TXShowStartupError(message)
}

func loadBallPlacement(store *todo.Store) (desktop.Placement, error) {
	var placement desktop.Placement
	if err := store.GetJSON("ball_position", &placement); err != nil || placement.Saved {
		return placement, err
	}
	var old *struct{ X, Y float64 }
	if err := store.GetJSON("macBallPosition", &old); err != nil || old == nil {
		return placement, err
	}
	return desktop.LegacyMacBallPlacement(old.X, old.Y), nil
}
