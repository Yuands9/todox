package main

import (
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	todoXCommandHome         = "TODOX_HOME"
	todoXCommandRegistration = "TODOX_REGISTER_COMMAND"
	todoXCommandHomeEntry    = "%" + todoXCommandHome + "%"
	userEnvironmentKey       = "Environment"
)

func registerCurrentTodoXCommand() {
	executable, err := os.Executable()
	if err != nil {
		log.Printf("无法获取 TodoX 程序路径：%v", err)
		return
	}
	changed, err := registerTodoXCommand(registry.CURRENT_USER, executable)
	if err != nil {
		log.Printf("无法注册 TodoX 用户命令：%v", err)
	}
	if changed {
		const hwndBroadcast = 0xffff
		const wmSettingChange = 0x001a
		const abortIfHung = 2
		var result uintptr
		name := windows.StringToUTF16Ptr(userEnvironmentKey)
		windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW").
			Call(hwndBroadcast, wmSettingChange, 0, uintptr(unsafe.Pointer(name)), abortIfHung, 500, uintptr(unsafe.Pointer(&result)))
	}
}

func registerTodoXCommand(root registry.Key, executable string) (bool, error) {
	if os.Getenv(todoXCommandRegistration) == "0" || !strings.EqualFold(filepath.Base(executable), updateExecutable) {
		return false, nil
	}
	directory := filepath.Dir(executable)
	if !filepath.IsAbs(directory) || strings.ContainsRune(directory, ';') {
		return false, errors.New("此目录无法加入 Windows 用户 Path")
	}
	key, _, err := registry.CreateKey(root, userEnvironmentKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return false, err
	}
	defer key.Close()

	previous, homeKind, err := key.GetStringValue(todoXCommandHome)
	if err != nil && !errors.Is(err, registry.ErrNotExist) && !errors.Is(err, registry.ErrUnexpectedType) {
		return false, fmt.Errorf("读取 %s：%w", todoXCommandHome, err)
	}
	changed := homeKind != registry.SZ || !strings.EqualFold(previous, directory)
	if changed {
		if err := key.SetStringValue(todoXCommandHome, directory); err != nil {
			return false, fmt.Errorf("写入 %s：%w", todoXCommandHome, err)
		}
	}

	path, pathKind, err := key.GetStringValue("Path")
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return changed, fmt.Errorf("读取用户 Path：%w", err)
	}
	expandable := pathKind != registry.SZ
	if pathKind == registry.SZ {
		expandable = true
		// Keep percent signs literal in other entries from an existing REG_SZ Path.
		for part := range strings.SplitSeq(path, ";") {
			if strings.ContainsRune(part, '%') && !strings.EqualFold(pathEntryValue(part), todoXCommandHomeEntry) {
				expandable = false
				break
			}
		}
	}
	updated := todoXCommandPath(path, previous, directory, expandable)
	if updated == path && (!expandable || pathKind == registry.EXPAND_SZ) {
		return changed, nil
	}
	const maxEnvironmentValue = 32767 // UTF-16 units, including the terminating NUL.
	value, err := windows.UTF16FromString(updated)
	if err != nil {
		return changed, err
	}
	if len(value) > maxEnvironmentValue {
		return changed, errors.New("Windows 用户 Path 已达到长度上限")
	}
	if expandable {
		err = key.SetExpandStringValue("Path", updated)
	} else {
		err = key.SetStringValue("Path", updated)
	}
	if err != nil {
		return changed, fmt.Errorf("写入用户 Path：%w", err)
	}
	return true, nil
}

func todoXCommandPath(path, previous, directory string, expandable bool) string {
	entry := todoXCommandHomeEntry
	if !expandable {
		entry = directory
	}
	parts := strings.Split(path, ";")
	updated := parts[:0]
	found := false
	for index, part := range parts {
		value := pathEntryValue(part)
		managed := strings.EqualFold(value, todoXCommandHomeEntry) ||
			(!expandable && index == len(parts)-1 && previous != "" && strings.EqualFold(value, previous))
		if managed {
			if !found {
				if expandable {
					updated = append(updated, part)
				} else {
					updated = append(updated, entry)
				}
				found = true
			}
			continue
		}
		if !expandable && strings.EqualFold(filepath.Clean(value), directory) {
			found = true
		}
		updated = append(updated, part)
	}
	if found {
		return strings.Join(updated, ";")
	}
	if path == "" || strings.HasSuffix(path, ";") {
		return path + entry
	}
	return path + ";" + entry
}

func pathEntryValue(entry string) string {
	return strings.Trim(strings.TrimSpace(entry), `"`)
}
