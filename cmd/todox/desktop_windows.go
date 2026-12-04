package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"unsafe"

	"github.com/vivaui/viva/app"
	"golang.org/x/sys/windows"
	"todox/internal/desktop"
	"todox/internal/todo"
)

const desktopName = "Windows"

var credentialService = todoAppName() + " AI"

func (m *model) loadAISecret(profile todo.AIProfile, suffix string) ([]byte, error) {
	return app.LoadSecret(credentialService, credentialAccount(profile)+suffix)
}

func (m *model) saveAISecret(profile todo.AIProfile, suffix, value string) error {
	return app.StoreSecret(credentialService, credentialAccount(profile)+suffix, []byte(value))
}

func (m *model) deleteAISecret(profile todo.AIProfile, suffix string) error {
	return app.DeleteSecret(credentialService, credentialAccount(profile)+suffix)
}

type desktopInstance struct {
	dir        string
	mutex      windows.Handle
	activation *workbenchActivation
	register   bool
}

func prepareDesktop(dir string) (*desktopInstance, error) {
	// WARP uses less resident memory for TodoX's mostly static interface.
	if os.Getenv("VIVA_SOFTWARE_RENDERING") == "" {
		if err := os.Setenv("VIVA_SOFTWARE_RENDERING", "1"); err != nil {
			return nil, err
		}
	}
	if dir == "" {
		dir = defaultTodoDataDir()
	}
	dir, err := absoluteDataDir(dir)
	if err != nil {
		return nil, err
	}
	mutexID := sha256.Sum256([]byte(strings.ToLower(dir)))
	mutex, err := windows.CreateMutex(nil, false, windows.StringToUTF16Ptr(fmt.Sprintf(`Local\TodoX-%x`, mutexID[:12])))
	if err != nil {
		if mutex != 0 {
			windows.CloseHandle(mutex)
		}
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
			return nil, errors.New(todoAppName() + " 已在使用这个数据目录，请从系统托盘打开。")
		}
		return nil, err
	}
	instance := &desktopInstance{dir: dir, mutex: mutex}
	defaultDir, defaultDirErr := absoluteDataDir(defaultTodoDataDir())
	instance.register = !isPreviewBuild() && defaultDirErr == nil && strings.EqualFold(dir, defaultDir)
	if instance.register {
		instance.activation, err = newWorkbenchActivation()
		if err != nil {
			log.Printf("无法注册工作台唤起事件：%v", err)
		}
	}
	return instance, nil
}

func (instance *desktopInstance) configureStore(*todo.Store) {}

func (instance *desktopInstance) started(state *model, previous string) {
	if instance.activation != nil {
		instance.activation.listen(state.application, func() { state.switchWindow(false, nil) })
	}
	if instance.register {
		state.workers.Go(registerCurrentTodoXCommand)
	}
	if previous != "" {
		state.workers.Go(func() { cleanPreviousTodoExecutable(previous) })
	}
}

func (instance *desktopInstance) close() {
	if instance.activation != nil {
		instance.activation.close()
	}
	windows.CloseHandle(instance.mutex)
}

func finishDesktopUpdate(update *installedTodoUpdate, dir string, result error) error {
	if result != nil {
		return errors.Join(result, os.Rename(update.previous, update.executable))
	}
	return update.restart(dir)
}

func reportStartupError(err error) {
	log.Print(err)
	box := windows.NewLazySystemDLL("user32.dll").NewProc("MessageBoxW")
	box.Call(0, uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(err.Error()))), uintptr(unsafe.Pointer(windows.StringToUTF16Ptr(todoAppName()))), 0x10)
}

func loadBallPlacement(store *todo.Store) (placement desktop.Placement, err error) {
	err = store.GetJSON("ball_position", &placement)
	return
}
