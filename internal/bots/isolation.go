package bots

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

var nonSlugChars = regexp.MustCompile(`[^a-z0-9-]+`)

func slugify(name string) string {
	s := strings.ToLower(strings.TrimSpace(name))
	s = nonSlugChars.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "bot"
	}
	if len(s) > 28 {
		s = s[:28]
	}
	return s
}

// BotHomeDir returns the isolated root folder for a bot (~/.orchestrator/bots/<bot-id>).
// Normal agents never automatically read or write inside this directory.
func BotHomeDir(botsRoot, botID string) string {
	return filepath.Join(botsRoot, botID)
}

// EnsureBotHome creates the bot's isolated home, workspace, and memory.md if absent.
func EnsureBotHome(botsRoot, botID string) (homeDir, workspaceDir, memoryFile string, err error) {
	homeDir = BotHomeDir(botsRoot, botID)
	workspaceDir = filepath.Join(homeDir, "workspace")
	memoryFile = filepath.Join(homeDir, "memory.md")
	if err = os.MkdirAll(workspaceDir, 0o755); err != nil {
		return "", "", "", fmt.Errorf("create bot home: %w", err)
	}
	if _, statErr := os.Stat(memoryFile); os.IsNotExist(statErr) {
		_ = os.WriteFile(memoryFile, []byte("# Bot Memory\n\n"), 0o644)
	}
	return homeDir, workspaceDir, memoryFile, nil
}

// CreateWorktree creates an isolated git worktree for a repo bot run so the user's
// live working tree and uncommitted changes are never touched.
func CreateWorktree(ctx context.Context, repoDir, botsRoot string, bot Bot, runID string) (worktreePath, branchName string, err error) {
	if strings.TrimSpace(repoDir) == "" {
		return "", "", fmt.Errorf("repo bot requires a repository path")
	}
	if _, err := os.Stat(filepath.Join(repoDir, ".git")); err != nil {
		return "", "", fmt.Errorf("path is not a git repository: %s", repoDir)
	}
	wtRoot := filepath.Join(BotHomeDir(botsRoot, bot.ID), "worktrees")
	if err := os.MkdirAll(wtRoot, 0o755); err != nil {
		return "", "", fmt.Errorf("create worktrees dir: %w", err)
	}
	shortRun := runID
	if len(shortRun) > 8 {
		shortRun = shortRun[:8]
	}
	branchName = fmt.Sprintf("bot/%s/%s", slugify(bot.Name), shortRun)
	worktreePath = filepath.Join(wtRoot, shortRun)

	_ = gitCmd(ctx, repoDir, "worktree", "prune").Run()
	var cmd *exec.Cmd
	if err := gitCmd(ctx, repoDir, "show-ref", "--verify", "--quiet", "refs/heads/"+branchName).Run(); err == nil {
		cmd = exec.CommandContext(ctx, "git", "-C", repoDir, "worktree", "add", worktreePath, branchName)
	} else {
		cmd = exec.CommandContext(ctx, "git", "-C", repoDir, "worktree", "add", "-b", branchName, worktreePath, "HEAD")
	}
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return "", "", fmt.Errorf("git worktree add failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return worktreePath, branchName, nil
}

// RemoveWorktree cleans up an isolated git worktree after a run is merged or discarded.
func RemoveWorktree(ctx context.Context, repoDir, worktreePath string) error {
	if strings.TrimSpace(repoDir) == "" || strings.TrimSpace(worktreePath) == "" {
		return nil
	}
	cmd := exec.CommandContext(ctx, "git", "-C", repoDir, "worktree", "remove", "--force", worktreePath)
	hideWindow(cmd)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("git worktree remove failed: %s (%w)", strings.TrimSpace(string(out)), err)
	}
	return nil
}
