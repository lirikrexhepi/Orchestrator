package bots

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"time"
)

var secretPlaceholderRe = regexp.MustCompile(`\{\{SECRET:([A-Za-z0-9_.-]+)\}\}`)

func botAllowsSecret(bot Bot, name string) bool {
	for _, allowed := range bot.AllowedSecrets {
		if strings.EqualFold(strings.TrimSpace(allowed), strings.TrimSpace(name)) {
			return true
		}
	}
	return false
}

// ResolveBrowserTextForThread expands {{SECRET:NAME}} placeholders for blind browser typing,
// strictly enforcing that NAME is in the bot's explicit AllowedSecrets list.
func (e *Engine) ResolveBrowserTextForThread(threadID, text string) (string, error) {
	if !strings.Contains(text, "{{SECRET:") {
		return text, nil
	}
	bot, ok := e.BotForThread(threadID)
	if !ok {
		return text, nil
	}
	if e.vault == nil {
		return "", fmt.Errorf("bot secret vault unavailable")
	}

	var resolveErr error
	resolved := secretPlaceholderRe.ReplaceAllStringFunc(text, func(match string) string {
		if resolveErr != nil {
			return match
		}
		sub := secretPlaceholderRe.FindStringSubmatch(match)
		if len(sub) < 2 {
			return match
		}
		name := sub[1]
		if !botAllowsSecret(bot, name) {
			resolveErr = fmt.Errorf("bot %q is not permitted to use secret %s — enable it in Bot Inspector", bot.Name, name)
			return ""
		}
		val, exists := e.vault.Get(name)
		if !exists {
			resolveErr = fmt.Errorf("secret %s not found in Bot Secret Vault", name)
			return ""
		}
		return val
	})
	if resolveErr != nil {
		return "", resolveErr
	}
	return resolved, nil
}

// ExecWithBotSecrets runs a shell command inside the bot's workspace with ONLY that bot's
// explicitly allowed vault secrets injected as environment variables, scrubbing all secret values
// from stdout/stderr before returning.
func (e *Engine) ExecWithBotSecrets(ctx context.Context, botID, command, cwd string) (string, int, error) {
	if e == nil || e.store == nil {
		return "", -1, fmt.Errorf("bots engine unavailable")
	}
	bot, ok, err := e.store.GetBot(ctx, botID)
	if err != nil {
		return "", -1, err
	}
	if !ok {
		return "", -1, fmt.Errorf("bot not found: %s", botID)
	}
	command = strings.TrimSpace(command)
	if command == "" {
		return "", -1, fmt.Errorf("command is required")
	}
	if strings.TrimSpace(cwd) == "" {
		cwd = bot.Cwd
		if cwd == "" && e.botsRoot != "" {
			_, wsDir, _, err := EnsureBotHome(e.botsRoot, bot.ID)
			if err == nil {
				cwd = wsDir
			}
		}
	}

	execCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(execCtx, "powershell", "-NoProfile", "-NonInteractive", "-Command", command)
	} else {
		cmd = exec.CommandContext(execCtx, "sh", "-c", command)
	}
	hideWindow(cmd)
	if cwd != "" {
		cmd.Dir = cwd
	}

	env := os.Environ()
	if e.vault != nil {
		for _, name := range bot.AllowedSecrets {
			name = strings.TrimSpace(name)
			if name == "" {
				continue
			}
			if val, exists := e.vault.Get(name); exists {
				env = append(env, name+"="+val)
			}
		}
	}
	cmd.Env = env

	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	runErr := cmd.Run()
	exitCode := 0
	if runErr != nil {
		if ee, ok := runErr.(*exec.ExitError); ok {
			exitCode = ee.ExitCode()
		} else {
			exitCode = -1
		}
	}
	out := e.redactSecrets(buf.String())
	if len(out) > 32*1024 {
		out = out[:32*1024] + "\n... (output truncated)"
	}
	return out, exitCode, nil
}
