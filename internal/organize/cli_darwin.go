package organize

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// Finder launches apps with a minimal PATH, even when Homebrew is installed.
func cliPath() string {
	home, _ := os.UserHomeDir()
	return os.Getenv("PATH") + ":/opt/homebrew/bin:/usr/local/bin:" + filepath.Join(home, ".local", "bin")
}

func CLIExecutable(provider, override string) (string, error) {
	if override != "" {
		info, err := os.Stat(override)
		if !filepath.IsAbs(override) || err != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
			return "", errors.New("请选择有执行权限的 CLI 完整路径")
		}
		return override, nil
	}
	for _, name := range cliPrograms[provider] {
		for _, dir := range filepath.SplitList(cliPath()) {
			if !filepath.IsAbs(dir) {
				continue
			}
			if p, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
				return p, nil
			}
		}
	}
	return "", errors.New("未找到本机 CLI，请安装后填写完整路径")
}

func (config ModelConfig) cliCommand(ctx context.Context, job string, args ...string) (*exec.Cmd, error) {
	executable, err := CLIExecutable(config.Provider, config.CLIPath)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = job
	cmd.Env = append(cmd.Environ(), "TMPDIR="+job, "PATH="+filepath.Dir(executable)+":"+cliPath())
	// CLI wrappers can start a worker process. Cancel the whole job on timeout or quit.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
		if errors.Is(err, syscall.ESRCH) {
			return os.ErrProcessDone
		}
		return err
	}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}
