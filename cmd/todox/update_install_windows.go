package main

import (
	"context"
	"crypto/sha256"
	"debug/pe"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"time"
)

const updateExecutable = "TodoX.exe"

func (release todoRelease) executable() (todoReleaseAsset, bool) {
	if !newerThanTodo(release.Tag) {
		return todoReleaseAsset{}, false
	}
	expected := todoGitHub + "/releases/download/" + release.Tag + "/" + updateExecutable
	for _, asset := range release.Assets {
		if asset.Name == updateExecutable && asset.State == "uploaded" && asset.URL == expected &&
			asset.Size > 0 && asset.Size <= maxUpdateBytes {
			hash, valid := strings.CutPrefix(asset.Digest, "sha256:")
			if digest, err := hex.DecodeString(hash); valid && err == nil && len(digest) == sha256.Size {
				return asset, true
			}
		}
	}
	return todoReleaseAsset{}, false
}

var cnbUpdateHTTP = updateHTTP(time.Minute, "cnb.cool", "asset.cnb.cool")

type todoUpdateDownload struct {
	tag, path string
	asset     todoReleaseAsset
	cancel    context.CancelFunc
	received  atomic.Int64
	fallback  atomic.Bool
}

func (download *todoUpdateDownload) Write(p []byte) (int, error) {
	download.received.Add(int64(len(p)))
	return len(p), nil
}

func receiveTodoUpdate(ctx context.Context, client *http.Client, target string, asset todoReleaseAsset, path string, progress io.Writer) error {
	if err := receiveVerifiedUpdate(ctx, client, target, asset, path, progress); err != nil {
		return err
	}
	return validateWindowsUpdate(path)
}

func validateWindowsUpdate(path string) error {
	file, err := pe.Open(path)
	if err != nil {
		return fmt.Errorf("更新文件不是有效的 Windows EXE：%w", err)
	}
	defer file.Close()
	_, isPE64 := file.OptionalHeader.(*pe.OptionalHeader64)
	if file.Machine != pe.IMAGE_FILE_MACHINE_AMD64 || !isPE64 ||
		file.Characteristics&pe.IMAGE_FILE_DLL != 0 || file.Characteristics&pe.IMAGE_FILE_EXECUTABLE_IMAGE == 0 {
		return errors.New("更新文件与 Windows x64 不兼容")
	}
	return nil
}

func verifyStagedTodoUpdate(path string, asset todoReleaseAsset) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	digest := sha256.New()
	size, err := io.Copy(digest, io.LimitReader(file, asset.Size+1))
	if err != nil {
		return err
	}
	if size != asset.Size || "sha256:"+hex.EncodeToString(digest.Sum(nil)) != strings.ToLower(asset.Digest) {
		return errors.New("已下载的文件发生变化，请重新下载")
	}
	return validateWindowsUpdate(path)
}

type installedTodoUpdate struct {
	executable, previous string
}

func replaceTodoExecutable(path, staged string) (installedTodoUpdate, error) {
	old, err := os.CreateTemp(filepath.Dir(path), ".todox-previous-*")
	if err != nil {
		return installedTodoUpdate{}, err
	}
	previous := old.Name()
	if err := old.Close(); err != nil {
		os.Remove(previous)
		return installedTodoUpdate{}, err
	}
	if err := os.Rename(path, previous); err != nil {
		os.Remove(previous)
		return installedTodoUpdate{}, err
	}
	if err := os.Rename(staged, path); err != nil {
		return installedTodoUpdate{}, errors.Join(err, os.Rename(previous, path))
	}
	return installedTodoUpdate{executable: path, previous: previous}, nil
}

func (update installedTodoUpdate) restart(dataDir string) error {
	cmd := exec.Command(update.executable, "-data-dir", dataDir, "-update-previous", update.previous)
	cmd.Dir = filepath.Dir(update.executable)
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("无法启动新版本：%w", errors.Join(err, os.Rename(update.previous, update.executable)))
	}
	_ = cmd.Process.Release()
	return nil
}

func cleanPreviousTodoExecutable(path string) {
	if path == "" {
		return
	}
	executable, err := os.Executable()
	if err != nil || !strings.EqualFold(filepath.Dir(executable), filepath.Dir(path)) ||
		!strings.HasPrefix(filepath.Base(path), ".todox-previous-") {
		return
	}
	if file, err := os.Lstat(path); err != nil || !file.Mode().IsRegular() || validateWindowsUpdate(path) != nil {
		return
	}
	for range 16 {
		if err := os.Remove(path); err == nil || errors.Is(err, os.ErrNotExist) {
			return
		}
		time.Sleep(250 * time.Millisecond)
	}
}
