package organize

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"
)

const codexHTTPProvider = `model_providers.todox={name="OpenAI",requires_openai_auth=true,wire_api="responses",supports_websockets=false}`
const cliResponseLimit = 2 << 20

var cliPrograms = map[string][]string{
	"codex-cli": {"codex"}, "claude-code-cli": {"claude"}, "opencode-cli": {"opencode", "opencode2"},
	"cursor-cli": {"agent", "cursor-agent"}, "codebuddy-cli": {"codebuddy"}, "qoder-cli": {"qodercli"},
	"grok-cli": {"grok"}, "pi-cli": {"pi"},
}

var cliModules = map[string][]string{
	"codex-cli":       {"@openai/codex/node_modules/@openai/codex-win32-x64/vendor/x86_64-pc-windows-msvc/bin/codex.exe"},
	"claude-code-cli": {"@anthropic-ai/claude-code/bin/claude.exe"},
	"opencode-cli": {"opencode-ai/bin/opencode.exe", "opencode-windows-x64/bin/opencode.exe",
		"opencode-ai/node_modules/opencode-windows-x64/bin/opencode.exe"},
	"codebuddy-cli": {"@tencent-ai/codebuddy-code/bin/codebuddy.exe", "@tencent-ai/codebuddy-code/cli.js", "@tencent-ai/codebuddy-code/dist/cli.js"},
	"pi-cli":        {"@earendil-works/pi-coding-agent/dist/bundle/cli.js", "@earendil-works/pi-coding-agent/dist/cli.js", "@mariozechner/pi-coding-agent/dist/cli.js"},
}

func IsCLI(provider string) bool { return len(cliPrograms[provider]) != 0 }

func CanListCLIModels(provider string) bool {
	return slices.Contains([]string{"codex-cli", "opencode-cli", "cursor-cli", "qoder-cli", "pi-cli"}, provider)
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

func (config ModelConfig) extractCLI(ctx context.Context, text string, now time.Time) (Draft, error) {
	if config.Model != "" && (!validModelID(config.Model) || strings.HasPrefix(config.Model, "-")) {
		return Draft{}, errors.New("请输入有效的 CLI 模型 ID")
	}
	job, err := os.MkdirTemp("", "todox-ai-")
	if err != nil {
		return Draft{}, err
	}
	defer os.RemoveAll(job)
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	instructions := draftPrompt + now.Format("2006-01-02")
	prompt := instructions + "\n\n" + text
	replyFile := filepath.Join(job, "reply.txt")
	var args, env []string
	switch config.Provider {
	case "codex-cli":
		args = []string{"--ask-for-approval", "never", "exec", "--sandbox", "read-only", "--skip-git-repo-check",
			"--ignore-user-config", "--ignore-rules", "--ephemeral", "--disable", "shell_tool", "--disable", "unified_exec",
			"--disable", "multi_agent_v2", "-c", `web_search="disabled"`, "-c", `model_provider="todox"`, "-c", codexHTTPProvider,
			"--output-last-message", replyFile}
	case "claude-code-cli", "codebuddy-cli", "qoder-cli":
		args = []string{"--print", "--output-format", "stream-json", "--input-format", "text",
			"--no-session-persistence", "--setting-sources", "", "--strict-mcp-config", "--mcp-config", `{"mcpServers":{}}`,
			"--tools", ""}
		switch config.Provider {
		case "claude-code-cli":
			args = append(args, "--verbose", "--disable-slash-commands")
		case "codebuddy-cli":
			args = append(args, "--verbose", "--permission-mode", "dontAsk")
		case "qoder-cli":
			args = append(args, "--permission-mode", "dont_ask")
		}
	case "opencode-cli":
		args = []string{"run", "--format", "json"}
		env = []string{"OPENCODE_DB=:memory:", "OPENCODE_DISABLE_PROJECT_CONFIG=1", "OPENCODE_DISABLE_AUTOUPDATE=true",
			"OPENCODE_CONFIG_CONTENT=" + `{"permission":{"*":"deny"},"plugin":[],"mcp":{},"autoupdate":false}`}
	case "cursor-cli":
		args = []string{"--print", "--mode", "ask", "--output-format", "stream-json", "--workspace", job}
	case "grok-cli":
		promptFile := filepath.Join(job, "prompt.txt")
		if err := os.WriteFile(promptFile, []byte(prompt), 0600); err != nil {
			return Draft{}, err
		}
		auth := os.Getenv("GROK_AUTH_PATH")
		if auth == "" {
			home := os.Getenv("GROK_HOME")
			if home == "" {
				profile, err := os.UserHomeDir()
				if err != nil {
					return Draft{}, err
				}
				home = filepath.Join(profile, ".grok")
			}
			auth = filepath.Join(home, "auth.json")
		}
		home := filepath.Join(job, ".grok")
		if err := os.Mkdir(home, 0700); err != nil {
			return Draft{}, err
		}
		if err := os.WriteFile(filepath.Join(home, "config.toml"), []byte("[cli]\nauto_update = false\nuse_leader = false\n"), 0600); err != nil {
			return Draft{}, err
		}
		env = []string{"GROK_HOME=" + home, "GROK_AUTH_PATH=" + auth}
		args = []string{"--no-leader", "--prompt-file", promptFile, "--output-format", "streaming-json",
			"--disable-web-search", "--no-subagents", "--no-plan", "--verbatim", "--disallowed-tools",
			"run_terminal_command,read_file,search_replace,list_dir,grep,kill_command_or_subagent,todo_write,get_command_or_subagent_output,spawn_subagent,scheduler_create,scheduler_delete,scheduler_list,monitor,search_tool,use_tool,workflow,enter_plan_mode,exit_plan_mode,ask_user_question,image_gen,image_edit,image_to_video,reference_to_video,write,bash,shell,edit,Glob,Grep"}
	case "pi-cli":
		args = []string{"--mode", "json", "--print", "--no-session", "--no-tools", "--no-extensions", "--no-skills",
			"--no-prompt-templates", "--no-context-files", "--no-approve"}
	default:
		return Draft{}, errors.New("无法识别这个 CLI 服务商")
	}
	if config.Model != "" {
		args = append(args, "--model", config.Model)
	}
	if config.Provider == "codex-cli" {
		args = append(args, "-")
	}
	cmd, err := config.cliCommand(ctx, job, args...)
	if err != nil {
		return Draft{}, err
	}
	cmd.Env = append(cmd.Env, env...)
	if config.Provider != "grok-cli" {
		cmd.Stdin = strings.NewReader(prompt)
	}
	var output limitedCLIResponse
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return Draft{}, ctx.Err()
		}
		return Draft{}, errors.New("CLI 执行失败，请检查 CLI 版本、登录状态和模型 ID")
	}
	if config.Provider == "codex-cli" {
		reply, err := os.Open(replyFile)
		if err != nil {
			return Draft{}, errors.New("Codex CLI 没有生成回复")
		}
		defer reply.Close()
		value, err := io.ReadAll(io.LimitReader(reply, cliResponseLimit+1))
		if err != nil || len(value) > cliResponseLimit {
			return Draft{}, errors.New("无法读取 Codex CLI 的回复")
		}
		return parseDraft(string(value))
	}
	reply, err := cliReply(output.Buffer.Bytes())
	if err != nil {
		return Draft{}, err
	}
	return parseDraft(reply)
}

type limitedCLIResponse struct{ bytes.Buffer }

func (output *limitedCLIResponse) Write(data []byte) (int, error) {
	if output.Len()+len(data) > cliResponseLimit {
		return 0, errors.New("CLI 响应超过 2 MB")
	}
	return output.Buffer.Write(data)
}

func cliReply(data []byte) (string, error) {
	var text strings.Builder
	var final string
	for line := range bytes.SplitSeq(data, []byte("\n")) {
		var event struct {
			Type, Result, Data    string
			IsError               bool `json:"is_error"`
			Part                  struct{ Text string }
			Event                 struct{ Delta struct{ Type, Text string } }
			Message               struct{ Content []struct{ Type, Text string } }
			AssistantMessageEvent struct{ Type, Delta string } `json:"assistantMessageEvent"`
		}
		if json.Unmarshal(line, &event) != nil {
			continue
		}
		if event.IsError || event.Type == "error" {
			return "", errors.New("CLI 返回了错误，请检查登录状态和模型 ID")
		}
		switch event.Type {
		case "result":
			if event.Result != "" {
				final = event.Result
			}
		case "assistant":
			var complete strings.Builder
			for _, content := range event.Message.Content {
				if content.Type == "text" {
					complete.WriteString(content.Text)
				}
			}
			if complete.Len() > 0 {
				final = complete.String()
			}
		case "stream_event":
			if event.Event.Delta.Type == "text_delta" {
				text.WriteString(event.Event.Delta.Text)
			}
		case "message_update":
			if event.AssistantMessageEvent.Type == "text_delta" {
				text.WriteString(event.AssistantMessageEvent.Delta)
			}
		case "text":
			text.WriteString(event.Part.Text)
			text.WriteString(event.Data)
		}
	}
	if final != "" {
		return final, nil
	}
	return text.String(), nil
}

func (config ModelConfig) cliModels(ctx context.Context) ([]string, error) {
	if !CanListCLIModels(config.Provider) {
		return nil, errors.New("此 CLI 可使用默认模型或直接填写模型 ID")
	}
	job, err := os.MkdirTemp("", "todox-ai-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(job)
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	if config.Provider == "codex-cli" {
		return config.codexModels(ctx, job)
	}
	args := []string{"--list-models"}
	if config.Provider == "opencode-cli" {
		args = []string{"models"}
	}
	cmd, err := config.cliCommand(ctx, job, args...)
	if err != nil {
		return nil, err
	}
	var output limitedCLIResponse
	cmd.Stdout = &output
	if err := cmd.Run(); err != nil {
		return nil, errors.New("无法获取 CLI 模型，请检查登录状态和 CLI 版本")
	}
	var models []string
	for line := range strings.SplitSeq(output.String(), "\n") {
		line = strings.TrimSpace(line)
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		var id string
		switch config.Provider {
		case "opencode-cli":
			if len(fields) == 1 && strings.Contains(line, "/") {
				id = line
			}
		case "cursor-cli":
			id, _, _ = strings.Cut(line, " - ")
			if strings.EqualFold(id, "auto") {
				id = ""
			}
		case "pi-cli":
			if len(fields) >= 3 && fields[0] != "provider" {
				id = fields[0] + "/" + fields[1]
			}
		case "qoder-cli":
			line = strings.Trim(line, "│|")
			columns := strings.FieldsFunc(line, func(r rune) bool { return r == '│' || r == '|' || r == '\t' })
			if len(columns) > 1 {
				id = strings.TrimSpace(columns[0])
			} else if strings.HasPrefix(line, "- ") {
				id = strings.TrimSpace(strings.TrimPrefix(line, "- "))
			}
		}
		if validModelID(id) && !strings.ContainsAny(id, " \t─┌└") && !strings.EqualFold(id, "model") {
			models = append(models, id)
		}
	}
	slices.Sort(models)
	return slices.Compact(models), nil
}

func (config ModelConfig) codexModels(ctx context.Context, job string) ([]string, error) {
	ctx, stop := context.WithCancel(ctx)
	defer stop()
	cmd, err := config.cliCommand(ctx, job, "app-server", "--listen", "stdio://",
		"--disable", "apps", "--disable", "plugins", "--disable", "hooks", "--disable", "shell_tool",
		"--disable", "unified_exec", "--disable", "multi_agent_v2", "-c", `web_search="disabled"`,
		"-c", `model_provider="todox"`, "-c", codexHTTPProvider)
	if err != nil {
		return nil, err
	}
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		input.Close()
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		input.Close()
		output.Close()
		return nil, err
	}
	defer func() { input.Close(); stop(); _ = cmd.Wait() }()
	encoder := json.NewEncoder(input)
	scanner := bufio.NewScanner(output)
	scanner.Buffer(make([]byte, 8192), cliResponseLimit)
	call := func(id int, method string, params any, target any) error {
		if err := encoder.Encode(map[string]any{"id": id, "method": method, "params": params}); err != nil {
			return err
		}
		for scanner.Scan() {
			var message struct {
				ID            json.RawMessage
				Method        string
				Result, Error json.RawMessage
			}
			if json.Unmarshal(scanner.Bytes(), &message) != nil {
				return errors.New("Codex CLI 返回了无效消息")
			}
			if message.Method != "" && len(message.ID) != 0 && string(message.ID) != "null" {
				if err := encoder.Encode(map[string]any{"id": message.ID, "error": map[string]any{"code": -32601, "message": "TodoX only reads the model list"}}); err != nil {
					return err
				}
				continue
			}
			if string(message.ID) != fmt.Sprint(id) {
				continue
			}
			if len(message.Error) != 0 && string(message.Error) != "null" {
				return errors.New("无法获取 Codex 模型，请检查 CLI 登录状态和版本")
			}
			if target == nil {
				return nil
			}
			return json.Unmarshal(message.Result, target)
		}
		return errors.New("Codex CLI 已关闭连接")
	}
	if err := call(1, "initialize", map[string]any{"clientInfo": map[string]string{"name": "todox", "title": "TodoX", "version": "1"},
		"capabilities": map[string]bool{"experimentalApi": true}}, nil); err != nil {
		return nil, err
	}
	if err := encoder.Encode(map[string]string{"method": "initialized"}); err != nil {
		return nil, err
	}
	var models []string
	params := map[string]any{"limit": 100, "includeHidden": false, "modelProvider": "openai"}
	for page := range 5 {
		var result struct {
			Data []struct {
				Model, ID string
				Hidden    bool
			}
			NextCursor string
		}
		if err := call(page+2, "model/list", params, &result); err != nil {
			return nil, err
		}
		for _, entry := range result.Data {
			model := entry.Model
			if model == "" {
				model = entry.ID
			}
			if !entry.Hidden && validModelID(model) && !slices.Contains(models, model) {
				models = append(models, model)
			}
		}
		if result.NextCursor == "" {
			break
		}
		params["cursor"] = result.NextCursor
	}
	return models, nil
}
