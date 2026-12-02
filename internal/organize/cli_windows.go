package organize

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

var cliModules = map[string][]string{
	"codex-cli":       {"@openai/codex/node_modules/@openai/codex-win32-x64/vendor/x86_64-pc-windows-msvc/bin/codex.exe"},
	"claude-code-cli": {"@anthropic-ai/claude-code/bin/claude.exe"},
	"opencode-cli": {"opencode-ai/bin/opencode.exe", "opencode-windows-x64/bin/opencode.exe",
		"opencode-ai/node_modules/opencode-windows-x64/bin/opencode.exe"},
	"codebuddy-cli": {"@tencent-ai/codebuddy-code/bin/codebuddy.exe", "@tencent-ai/codebuddy-code/cli.js", "@tencent-ai/codebuddy-code/dist/cli.js"},
	"pi-cli":        {"@earendil-works/pi-coding-agent/dist/bundle/cli.js", "@earendil-works/pi-coding-agent/dist/cli.js", "@mariozechner/pi-coding-agent/dist/cli.js"},
}

func CLIExecutable(provider, override string) (string, error) {
	if override != "" {
		ext := strings.ToLower(filepath.Ext(override))
		if !filepath.IsAbs(override) || ext != ".exe" && ext != ".js" && ext != ".mjs" {
			return "", errors.New("请填写 CLI 可执行文件的完整路径")
		}
		if file, err := os.Stat(override); err != nil || !file.Mode().IsRegular() {
			return "", errors.New("找不到指定的 CLI 文件")
		}
		return override, nil
	}
	var npmRoots []string
	if appData := os.Getenv("APPDATA"); filepath.IsAbs(appData) {
		npmRoots = append(npmRoots, filepath.Join(appData, "npm", "node_modules"))
	}
	for _, program := range cliPrograms[provider] {
		if executable, err := exec.LookPath(program + ".exe"); err == nil {
			return executable, nil
		}
		if shim, err := exec.LookPath(program + ".cmd"); err == nil {
			npmRoots = append(npmRoots, filepath.Join(filepath.Dir(shim), "node_modules"))
		}
	}
	for _, root := range npmRoots {
		for _, entry := range cliModules[provider] {
			path := filepath.Join(root, filepath.FromSlash(entry))
			if file, err := os.Stat(path); err == nil && file.Mode().IsRegular() {
				return path, nil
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
	if !strings.EqualFold(filepath.Ext(executable), ".exe") {
		node, err := exec.LookPath("node.exe")
		if err != nil {
			return nil, errors.New("运行此 CLI 需要 Node.js")
		}
		args, executable = append([]string{executable}, args...), node
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = job
	cmd.Env = append(cmd.Environ(), "TEMP="+job, "TMP="+job)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	cmd.WaitDelay = 2 * time.Second
	return cmd, nil
}
