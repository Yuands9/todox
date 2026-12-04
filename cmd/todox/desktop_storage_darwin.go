package main

/*
#include <stdlib.h>
#include "desktop_darwin.h"
*/
import "C"

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"unsafe"
)

func macDraftDirectory(dataDir string) string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("io.github.yuands9.todox.draft-%x", sha256.Sum256([]byte(dataDir))))
}

func prepareMacWorkDir(dataDir string) (string, error) {
	path := macDraftDirectory(dataDir)
	if err := os.RemoveAll(path); err != nil {
		return "", fmt.Errorf("清理暂存目录: %w", err)
	}
	return path, os.MkdirAll(path, 0700)
}

func macExportTempDir(workDir, destination string) (string, error) {
	parent, err := filepath.Abs(filepath.Dir(destination))
	if err != nil {
		return "", err
	}
	var work, target syscall.Stat_t
	if err := syscall.Stat(workDir, &work); err != nil {
		return "", err
	}
	if err := syscall.Stat(parent, &target); err != nil {
		return "", err
	}
	if work.Dev == target.Dev {
		return os.MkdirTemp(workDir, "export-")
	}
	return macReplacementDirectory(parent)
}

func macReplacementDirectory(parent string) (string, error) {
	cParent := C.CString(parent)
	defer C.free(unsafe.Pointer(cParent))
	var message *C.char
	path := C.TXReplacementDirectory(cParent, &message)
	if path == nil {
		defer C.free(unsafe.Pointer(message))
		return "", errors.New(C.GoString(message))
	}
	defer C.free(unsafe.Pointer(path))
	return C.GoString(path), nil
}
