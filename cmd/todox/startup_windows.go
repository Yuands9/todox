package main

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/windows/registry"
)

const loginStartupKey = `Software\Microsoft\Windows\CurrentVersion\Run`

func todoStartupName() string {
	if isPreviewBuild() {
		return "TodoX-Preview"
	}
	return "TodoX"
}

func todoLoginStartup() (bool, error) {
	key, err := registry.OpenKey(registry.CURRENT_USER, loginStartupKey, registry.QUERY_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("无法读取开机自启设置：%w", err)
	}
	defer key.Close()
	value, _, err := key.GetStringValue(todoStartupName())
	if errors.Is(err, registry.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("无法读取开机自启设置：%w", err)
	}
	return value != "", nil
}

func setTodoLoginStartup(enabled bool) error {
	executable, err := os.Executable()
	if err != nil {
		return fmt.Errorf("无法找到 TodoX 的程序文件：%w", err)
	}
	key, _, err := registry.CreateKey(registry.CURRENT_USER, loginStartupKey, registry.SET_VALUE)
	if err != nil {
		return fmt.Errorf("无法修改开机自启设置：%w", err)
	}
	defer key.Close()
	if enabled {
		err = key.SetStringValue(todoStartupName(), `"`+executable+`"`)
	} else {
		err = key.DeleteValue(todoStartupName())
		if errors.Is(err, registry.ErrNotExist) {
			return nil
		}
	}
	if err != nil {
		return fmt.Errorf("无法保存开机自启设置：%w", err)
	}
	return nil
}
