package main

import (
	"archive/zip"
	"context"
	"debug/macho"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

// The staging directory is private and on the same volume as the running app.
// Its directory lock stays on the same inode when the two apps are exchanged.
type macInstallation struct {
	stage, app, dataDir, tag string
	original                 os.FileInfo
	lock                     *os.File
}

var installMu sync.Mutex

type installedTodoUpdate = macInstallation

func extractMacUpdate(archive, stage, product string) error {
	z, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer z.Close()
	app := product + ".app"
	var total uint64
	if len(z.File) == 0 || len(z.File) > 4096 {
		return errors.New("更新包文件数无效")
	}
	for _, entry := range z.File {
		name := strings.TrimSuffix(entry.Name, "/")
		if !filepath.IsLocal(name) || filepath.Clean(name) != name || strings.ContainsAny(name, "\\:") ||
			(name != app && !strings.HasPrefix(name, app+"/")) || (!entry.Mode().IsRegular() && !entry.Mode().IsDir()) {
			return fmt.Errorf("更新包路径无效：%q", entry.Name)
		}
		if entry.UncompressedSize64 > 256<<20-total {
			return errors.New("更新包解压后过大")
		}
		total += entry.UncompressedSize64
		path := filepath.Join(stage, name)
		if entry.FileInfo().IsDir() {
			if err := os.MkdirAll(path, 0755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
		mode := os.FileMode(0644)
		if entry.Mode()&0111 != 0 {
			mode = 0755
		}
		target, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		source, err := entry.Open()
		if err != nil {
			target.Close()
			return err
		}
		_, copyErr := io.Copy(target, source)
		if err := errors.Join(copyErr, source.Close(), target.Close()); err != nil {
			return err
		}
	}
	return nil
}

func macTeam(app string) (string, error) {
	out, err := exec.Command("/usr/bin/codesign", "-dv", "--verbose=4", app).CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("无法读取应用签名：%w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		if v, ok := strings.CutPrefix(line, "TeamIdentifier="); ok && v != "" {
			return v, nil
		}
	}
	return "", errors.New("应用签名缺少团队信息")
}

func verifyMacApp(app, version string) error {
	product, id := macProduct()
	if filepath.Base(app) != product+".app" {
		return errors.New("应用包名称不匹配")
	}
	for _, field := range []struct{ key, expected string }{
		{"CFBundleIdentifier", id}, {"CFBundleExecutable", product}, {"CFBundleShortVersionString", version}, {"CFBundlePackageType", "APPL"},
	} {
		out, err := exec.Command("/usr/bin/plutil", "-extract", field.key, "raw", "-o", "-", filepath.Join(app, "Contents", "Info.plist")).Output()
		if err != nil || strings.TrimSpace(string(out)) != field.expected {
			return fmt.Errorf("应用清单 %s 不匹配", field.key)
		}
	}
	binary := filepath.Join(app, "Contents", "MacOS", product)
	if !macArchitectureMatches(binary) {
		return errors.New("更新不兼容这台 Mac 的架构")
	}
	// The designated identifier also belongs to the signed executable.
	if out, err := exec.Command("/usr/bin/codesign", "--verify", "--strict", "--all-architectures", "-R=identifier \""+id+"\"", app).CombinedOutput(); err != nil {
		return fmt.Errorf("应用签名无效：%s", strings.TrimSpace(string(out)))
	}
	return nil
}

func macArchitectureMatches(path string) bool {
	cpu := macho.CpuArm64
	if runtime.GOARCH == "amd64" {
		cpu = macho.CpuAmd64
	}
	file, err := macho.Open(path)
	if err == nil {
		defer file.Close()
		return file.Type == macho.TypeExec && file.Cpu == cpu
	}
	fat, err := macho.OpenFat(path)
	if err != nil {
		return false
	}
	defer fat.Close()
	for _, slice := range fat.Arches {
		if slice.Type == macho.TypeExec && slice.Cpu == cpu {
			return true
		}
	}
	return false
}

func runningMacApp() (string, error) {
	product, _ := macProduct()
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return "", err
	}
	app := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Base(app) != product+".app" || exe != filepath.Join(app, "Contents", "MacOS", product) {
		return "", errors.New("请从已解压的 TodoX 应用中安装更新")
	}
	return app, nil
}

const macStageMarker = ".io.github.yuands9.todox-update-v1"

func macStagePath(app string) string {
	return filepath.Join(filepath.Dir(app), "."+filepath.Base(app)+".update")
}

// Only adopt an empty private directory or a stage marked by this updater.
// A rollback that needs manual recovery leaves its stage unmarked.
func lockMacStage(app string, create bool) (*os.File, error) {
	stage := macStagePath(app)
	if create {
		if err := os.Mkdir(stage, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, fmt.Errorf("无法创建更新暂存目录，请将应用移至可写目录后重试：%w", err)
		}
	}
	fd, err := unix.Open(stage, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	lock := os.NewFile(uintptr(fd), stage)
	success := false
	defer func() {
		if !success {
			lock.Close()
		}
	}()
	if err = unix.Flock(fd, unix.LOCK_EX|unix.LOCK_NB); err != nil {
		return nil, fmt.Errorf("另一个实例正在安装更新：%w", err)
	}
	info, err := lock.Stat()
	if err != nil {
		return nil, err
	}
	current, err := os.Lstat(stage)
	if err != nil || !os.SameFile(info, current) || info.Mode().Perm() != 0700 {
		return nil, fmt.Errorf("更新暂存目录已变动或权限不符：%s", stage)
	}
	files, err := lock.ReadDir(4)
	if err != nil && err != io.EOF {
		return nil, err
	}
	marked := false
	for _, f := range files {
		switch f.Name() {
		case macStageMarker:
			marked = f.Type().IsRegular()
		case "update.zip", filepath.Base(app):
		default:
			return nil, fmt.Errorf("暂存目录含有其他文件，请检查 %s", stage)
		}
	}
	if !marked && len(files) != 0 {
		return nil, fmt.Errorf("暂存目录中可能留有恢复副本，请检查 %s", stage)
	}
	if create {
		if !marked {
			if err := os.WriteFile(filepath.Join(stage, macStageMarker), nil, 0600); err != nil {
				return nil, err
			}
		}
		if err := clearMacStageFiles(stage, app); err != nil {
			return nil, err
		}
	}
	success = true
	return lock, nil
}

func clearMacStageFiles(stage, app string) error {
	return errors.Join(os.RemoveAll(filepath.Join(stage, "update.zip")), os.RemoveAll(filepath.Join(stage, filepath.Base(app))))
}

func removeMacStage(stage, app string) error {
	// Remove the ownership marker last so an interrupted cleanup is retryable.
	if err := clearMacStageFiles(stage, app); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(stage, macStageMarker)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return os.Remove(stage)
}

func containsMacData(dir, dataDir string) bool {
	target, err := os.Stat(dir)
	if errors.Is(err, os.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	// Compare inodes: a case-insensitive volume can resolve different spellings
	// to the same bundle. runMac resolves the data directory's symlinks first.
	for {
		info, err := os.Stat(dataDir)
		if err != nil || os.SameFile(target, info) {
			return true
		}
		parent := filepath.Dir(dataDir)
		if parent == dataDir {
			return false
		}
		dataDir = parent
	}
}

func newDesktopUpdateFile() (*os.File, error) {
	return os.CreateTemp("", "todox-update-*.zip")
}

func validateDesktopUpdate(path string) error {
	archive, err := zip.OpenReader(path)
	if err != nil {
		return fmt.Errorf("更新文件不是有效的 macOS ZIP：%w", err)
	}
	return archive.Close()
}

func prepareDesktopUpdate(dataDir, tag, archive string) (*installedTodoUpdate, error) {
	installMu.Lock()
	defer installMu.Unlock()
	product, _ := macProduct()
	app, err := runningMacApp()
	if err != nil {
		return nil, err
	}
	originalApp, err := os.Stat(app)
	if err != nil {
		return nil, err
	}
	if err := verifyMacApp(app, todoVersion); err != nil {
		return nil, err
	}
	stage := macStagePath(app)
	if containsMacData(app, dataDir) || containsMacData(stage, dataDir) {
		return nil, errors.New("请先将任务数据迁移到应用包和更新暂存目录之外")
	}
	lock, err := lockMacStage(app, true)
	if err != nil {
		return nil, err
	}
	owned := false
	defer func() {
		if !owned {
			removeMacStage(stage, app)
			lock.Close()
		}
	}()
	if err = extractMacUpdate(archive, stage, product); err != nil {
		return nil, err
	}
	incoming := filepath.Join(stage, product+".app")
	if err = verifyMacApp(incoming, strings.TrimPrefix(tag, "v")); err != nil {
		return nil, err
	}
	original, err := macTeam(app)
	if err != nil {
		return nil, err
	}
	team, err := macTeam(incoming)
	if err != nil {
		return nil, err
	}
	if original != "not set" && team != original {
		return nil, errors.New("更新包签名团队与当前应用不匹配")
	}
	owned = true
	return &macInstallation{stage: stage, app: app, dataDir: dataDir, tag: tag, original: originalApp, lock: lock}, nil
}

// A successful launch requires the replacement process to open the database
// and open a Viva window. Its inherited pipe closes on any premature exit.
var launchPipe *os.File

func initMacUpdateHandshake() {
	if os.Getenv("TODOX_UPDATE_READY_FD") != "3" {
		return
	}
	os.Unsetenv("TODOX_UPDATE_READY_FD")
	var stat unix.Stat_t
	if unix.Fstat(3, &stat) != nil || stat.Mode&unix.S_IFMT != unix.S_IFIFO {
		return
	}
	unix.CloseOnExec(3)
	launchPipe = os.NewFile(3, "update ready")
}

func confirmMacUpdateStartup(dataDir string) {
	if launchPipe != nil {
		_, _ = launchPipe.Write([]byte("1"))
		launchPipe.Close()
		launchPipe = nil
		return
	}
	// A forced quit during download or extraction can leave a partial stage.
	if app, err := runningMacApp(); err == nil && !containsMacData(macStagePath(app), dataDir) {
		if lock, err := lockMacStage(app, false); err == nil {
			removeMacStage(lock.Name(), app)
			lock.Close()
		}
	}
}

func restartMacApp(app, dataDir string) error {
	product, _ := macProduct()
	read, write, err := os.Pipe()
	if err != nil {
		return err
	}
	defer read.Close()
	cmd := exec.Command(filepath.Join(app, "Contents", "MacOS", product), "-data-dir", dataDir)
	cmd.ExtraFiles = []*os.File{write}
	cmd.Env = append(os.Environ(), "TODOX_UPDATE_READY_FD=3")
	err = cmd.Start()
	write.Close()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	ready := make(chan bool, 1)
	go func() {
		var reply [1]byte
		_, err := io.ReadFull(read, reply[:])
		ready <- err == nil && reply[0] == '1'
	}()
	select {
	case ok := <-ready:
		if ok {
			return cmd.Process.Release()
		}
	case <-ctx.Done():
	}
	cmd.Process.Kill()
	cmd.Wait()
	return errors.New("应用未成功启动")
}

func finishDesktopUpdate(update *installedTodoUpdate, _ string, result error) error {
	if result != nil {
		defer update.lock.Close()
		return errors.Join(result, removeMacStage(update.stage, update.app))
	}
	return finishMacInstall(update)
}

func finishMacInstall(i *macInstallation) error {
	defer i.lock.Close()
	cleanup := true
	defer func() {
		if cleanup {
			removeMacStage(i.stage, i.app)
		}
	}()
	current, err := os.Stat(i.app)
	if err != nil || !os.SameFile(i.original, current) {
		return errors.New("应用已被另一进程替换，请重新检查更新")
	}
	incoming := filepath.Join(i.stage, filepath.Base(i.app))
	if err = verifyMacApp(incoming, strings.TrimPrefix(i.tag, "v")); err != nil {
		return err
	}
	if err = unix.RenamexNp(i.app, incoming, unix.RENAME_SWAP); err != nil {
		return fmt.Errorf("无法替换应用：%w", err)
	}
	if err = restartMacApp(i.app, i.dataDir); err == nil {
		return nil
	}
	// From here on the old bundle is a recovery copy. Keep it across future
	// launches if the swap back fails or this process dies during rollback.
	markerErr := os.Remove(filepath.Join(i.stage, macStageMarker))
	if rollback := unix.RenamexNp(i.app, incoming, unix.RENAME_SWAP); rollback != nil {
		cleanup = false
		return fmt.Errorf("回滚失败，旧版保存在 %s：%w", incoming, errors.Join(err, rollback, markerErr))
	}
	return errors.Join(err, restartMacApp(i.app, i.dataDir))
}
