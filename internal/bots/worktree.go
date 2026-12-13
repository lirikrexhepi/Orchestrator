package bots

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

type DiffFileStat struct {
	Path      string `json:"path"`
	Status    string `json:"status"` // M, A, D, ?
	Additions int    `json:"additions"`
	Deletions int    `json:"deletions"`
}

type WorktreeDiff struct {
	WorktreePath   string         `json:"worktreePath"`
	BranchName     string         `json:"branchName"`
	Files          []DiffFileStat `json:"files"`
	TotalAdditions int            `json:"totalAdditions"`
	TotalDeletions int            `json:"totalDeletions"`
	HasChanges     bool           `json:"hasChanges"`
	Patch          string         `json:"patch"`
}

func gitCmd(ctx context.Context, dir string, args ...string) *exec.Cmd {
	fullArgs := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	hideWindow(cmd)
	return cmd
}

// InspectWorktreeDiff returns changed files, line counts, and bounded patch text for a repo bot worktree,
// covering BOTH uncommitted edits AND commits the bot made on its branch relative to repoDir's HEAD.
func InspectWorktreeDiff(ctx context.Context, repoDir, worktreePath, branchName string) (WorktreeDiff, error) {
	out := WorktreeDiff{
		WorktreePath: worktreePath,
		BranchName:   branchName,
		Files:        make([]DiffFileStat, 0),
	}
	if strings.TrimSpace(worktreePath) == "" {
		return out, fmt.Errorf("worktree path is empty")
	}

	baseRef := "HEAD"
	if strings.TrimSpace(repoDir) != "" {
		repoHeadBytes, repoErr := gitCmd(ctx, repoDir, "rev-parse", "HEAD").Output()
		wtHeadBytes, wtErr := gitCmd(ctx, worktreePath, "rev-parse", "HEAD").Output()
		repoHead := strings.TrimSpace(string(repoHeadBytes))
		wtHead := strings.TrimSpace(string(wtHeadBytes))
		if repoErr == nil && wtErr == nil && repoHead != "" && wtHead != "" {
			// If every commit on the worktree branch is already in repoDir's HEAD,
			// only uncommitted working-tree edits inside worktreePath remain unmerged.
			if err := gitCmd(ctx, worktreePath, "merge-base", "--is-ancestor", wtHead, repoHead).Run(); err == nil {
				baseRef = "HEAD"
			} else if mbBytes, mbErr := gitCmd(ctx, worktreePath, "merge-base", repoHead, "HEAD").Output(); mbErr == nil {
				if mb := strings.TrimSpace(string(mbBytes)); mb != "" {
					baseRef = mb
				} else {
					baseRef = repoHead
				}
			} else {
				baseRef = repoHead
			}
		} else if repoErr == nil && repoHead != "" {
			baseRef = repoHead
		}
	}

	statusCmd := gitCmd(ctx, worktreePath, "status", "--porcelain")
	statusBytes, err := statusCmd.Output()
	if err != nil {
		return out, fmt.Errorf("git status: %w", err)
	}

	byPath := map[string]*DiffFileStat{}
	var order []string
	for _, line := range strings.Split(strings.TrimRight(string(statusBytes), "\r\n"), "\n") {
		if len(line) < 4 {
			continue
		}
		code := strings.TrimSpace(line[:2])
		p := strings.TrimSpace(line[3:])
		if idx := strings.Index(p, " -> "); idx >= 0 {
			p = p[idx+4:]
		}
		if p == "" {
			continue
		}
		if code == "??" {
			code = "A"
		}
		if _, exists := byPath[p]; !exists {
			byPath[p] = &DiffFileStat{Path: p, Status: code}
			order = append(order, p)
		}
	}

	// Compare both committed branch changes AND uncommitted working tree edits against baseRef.
	numstatCmd := gitCmd(ctx, worktreePath, "diff", "--numstat", baseRef)
	if nsBytes, err := numstatCmd.Output(); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(string(nsBytes)), "\n") {
			fields := strings.Split(line, "\t")
			if len(fields) < 3 {
				continue
			}
			add, _ := strconv.Atoi(fields[0])
			del, _ := strconv.Atoi(fields[1])
			p := strings.TrimSpace(fields[2])
			st, exists := byPath[p]
			if !exists {
				st = &DiffFileStat{Path: p, Status: "M"}
				byPath[p] = st
				order = append(order, p)
			}
			st.Additions += add
			st.Deletions += del
		}
	}

	for _, p := range order {
		f := byPath[p]
		out.Files = append(out.Files, *f)
		out.TotalAdditions += f.Additions
		out.TotalDeletions += f.Deletions
	}
	out.HasChanges = len(out.Files) > 0

	patchCmd := gitCmd(ctx, worktreePath, "diff", baseRef)
	if patchBytes, err := patchCmd.Output(); err == nil {
		if len(patchBytes) > 128*1024 {
			patchBytes = append(patchBytes[:128*1024], []byte("\n... (diff truncated)")...)
		}
		out.Patch = string(patchBytes)
	}
	return out, nil
}

// MergeWorktree commits any pending worktree edits onto branchName, merges branchName into
// repoDir's current branch, optionally pushes, and removes the temporary worktree.
func MergeWorktree(ctx context.Context, repoDir, worktreePath, branchName, commitMsg string, push bool) error {
	if strings.TrimSpace(repoDir) == "" || strings.TrimSpace(worktreePath) == "" || strings.TrimSpace(branchName) == "" {
		return fmt.Errorf("repoDir, worktreePath, and branchName are required")
	}

	// Commit uncommitted changes inside the isolated worktree first.
	statusOut, err := gitCmd(ctx, worktreePath, "status", "--porcelain").Output()
	if err != nil {
		return fmt.Errorf("git status in worktree: %w", err)
	}
	if strings.TrimSpace(string(statusOut)) != "" {
		if out, err := gitCmd(ctx, worktreePath, "add", "-A").CombinedOutput(); err != nil {
			return fmt.Errorf("git add: %s (%w)", strings.TrimSpace(string(out)), err)
		}
		if strings.TrimSpace(commitMsg) == "" {
			commitMsg = "bot: apply changes from " + branchName
		}
		if out, err := gitCmd(ctx, worktreePath, "commit", "-m", commitMsg).CombinedOutput(); err != nil {
			return fmt.Errorf("git commit: %s (%w)", strings.TrimSpace(string(out)), err)
		}
	}

	// Refuse merge if main repo has conflicting uncommitted work.
	mainStatus, err := gitCmd(ctx, repoDir, "status", "--porcelain").Output()
	if err == nil && strings.TrimSpace(string(mainStatus)) != "" {
		return fmt.Errorf("main repository has uncommitted changes — commit or stash them before merging %s", branchName)
	}

	if out, err := gitCmd(ctx, repoDir, "merge", "--no-ff", branchName, "-m", "Merge "+branchName).CombinedOutput(); err != nil {
		_ = gitCmd(ctx, repoDir, "merge", "--abort").Run()
		return fmt.Errorf("git merge conflict (aborted cleanly): %s (%w)", strings.TrimSpace(string(out)), err)
	}

	if push {
		if out, err := gitCmd(ctx, repoDir, "push").CombinedOutput(); err != nil {
			return fmt.Errorf("merged locally, but git push failed: %s (%w)", strings.TrimSpace(string(out)), err)
		}
	}

	_ = RemoveWorktree(ctx, repoDir, worktreePath)
	_ = gitCmd(ctx, repoDir, "branch", "-d", branchName).Run()
	return nil
}

// DiscardWorktree removes the temporary worktree and force-deletes its temporary branch.
func DiscardWorktree(ctx context.Context, repoDir, worktreePath, branchName string) error {
	if err := RemoveWorktree(ctx, repoDir, worktreePath); err != nil {
		return err
	}
	if strings.TrimSpace(repoDir) != "" && strings.TrimSpace(branchName) != "" {
		_ = gitCmd(ctx, repoDir, "branch", "-D", branchName).Run()
	}
	return nil
}
