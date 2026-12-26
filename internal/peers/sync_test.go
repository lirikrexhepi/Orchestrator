package peers

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"composer/internal/remote"
)

func runGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, string(out))
	}
	return strings.TrimSpace(string(out))
}

func setupGitPair(t *testing.T) (bareDir, laptopDir, pcDir string) {
	t.Helper()
	root := t.TempDir()
	bareDir = filepath.Join(root, "origin.git")
	laptopDir = filepath.Join(root, "laptop")
	pcDir = filepath.Join(root, "pc")

	runGit(t, root, "init", "--bare", bareDir)
	runGit(t, root, "clone", bareDir, laptopDir)
	runGit(t, laptopDir, "config", "user.email", "dev@example.com")
	runGit(t, laptopDir, "config", "user.name", "Dev")

	if err := os.WriteFile(filepath.Join(laptopDir, "base.txt"), []byte("line1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(laptopDir, "staged.txt"), []byte("orig-staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(laptopDir, "unstaged.txt"), []byte("orig-unstaged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, laptopDir, "add", ".")
	runGit(t, laptopDir, "commit", "-m", "initial")
	branch := runGit(t, laptopDir, "rev-parse", "--abbrev-ref", "HEAD")
	runGit(t, laptopDir, "push", "-u", "origin", branch)

	runGit(t, root, "clone", bareDir, pcDir)
	runGit(t, pcDir, "config", "user.email", "dev@example.com")
	runGit(t, pcDir, "config", "user.name", "Dev")
	return bareDir, laptopDir, pcDir
}

func TestWorkingTreeSyncAppliesUnpushedAndDirtyWithoutTouchingPCMain(t *testing.T) {
	ctx := context.Background()
	_, laptopDir, pcDir := setupGitPair(t)
	pcOrigHead := runGit(t, pcDir, "rev-parse", "HEAD")
	pcOrigBranch := runGit(t, pcDir, "rev-parse", "--abbrev-ref", "HEAD")

	// 1. Unpushed commit on laptop
	if err := os.WriteFile(filepath.Join(laptopDir, "committed.txt"), []byte("unpushed-commit\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, laptopDir, "add", "committed.txt")
	runGit(t, laptopDir, "commit", "-m", "unpushed feature")

	// 2. Staged tracked edit
	if err := os.WriteFile(filepath.Join(laptopDir, "staged.txt"), []byte("new-staged\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runGit(t, laptopDir, "add", "staged.txt")

	// 3. Unstaged tracked edit
	if err := os.WriteFile(filepath.Join(laptopDir, "unstaged.txt"), []byte("new-unstaged\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	// 4. Safe untracked file
	if err := os.MkdirAll(filepath.Join(laptopDir, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(laptopDir, "sub", "note.txt"), []byte("hello-untracked\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	_, pcSHAs, err := RepoRecentSHAs(ctx, pcDir, ProbeSHALimit)
	if err != nil {
		t.Fatalf("RepoRecentSHAs: %v", err)
	}
	payload, err := BuildWorkingTreePayload(ctx, laptopDir, pcSHAs, "run-tests")
	if err != nil {
		t.Fatalf("BuildWorkingTreePayload: %v", err)
	}
	if payload.BundleBase64 == "" {
		t.Fatal("expected non-empty git bundle for unpushed commit")
	}

	wtRoot := filepath.Join(t.TempDir(), "wt")
	res, err := ApplyWorkingTreePayload(ctx, pcDir, wtRoot, payload)
	if err != nil {
		t.Fatalf("ApplyWorkingTreePayload: %v", err)
	}
	if res.Branch != "detached" {
		t.Fatalf("expected detached branch, got %q", res.Branch)
	}

	for rel, want := range map[string]string{
		"committed.txt": "unpushed-commit\n",
		"staged.txt":    "new-staged\n",
		"unstaged.txt":  "new-unstaged\n",
		"sub/note.txt":  "hello-untracked\n",
	} {
		got, err := os.ReadFile(filepath.Join(res.WorktreePath, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatalf("read %s in offload worktree: %v", rel, err)
		}
		gotNorm := strings.ReplaceAll(string(got), "\r\n", "\n")
		if gotNorm != want {
			t.Fatalf("%s mismatch: got %q want %q", rel, string(got), want)
		}
	}

	// PC main checkout and branch must be completely untouched.
	if got := runGit(t, pcDir, "status", "--porcelain"); got != "" {
		t.Fatalf("PC main checkout was dirtied: %q", got)
	}
	if got := runGit(t, pcDir, "rev-parse", "HEAD"); got != pcOrigHead {
		t.Fatalf("PC HEAD moved: got %s want %s", got, pcOrigHead)
	}
	if got := runGit(t, pcDir, "rev-parse", "--abbrev-ref", "HEAD"); got != pcOrigBranch {
		t.Fatalf("PC branch changed: got %s want %s", got, pcOrigBranch)
	}
}

func TestWorkingTreeSyncExcludesSecretsNodeModulesAndSymlinks(t *testing.T) {
	ctx := context.Background()
	_, laptopDir, pcDir := setupGitPair(t)

	write := func(rel, content string) {
		full := filepath.Join(laptopDir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write(".env", "SECRET=1")
	write(".env.local", "SECRET=2")
	write("secret.key", "KEY")
	write("cert.pem", "PEM")
	write("node_modules/pkg/a.js", "module.exports = 1;")
	write("safe.txt", "ok")

	// Best-effort symlink check (may require elevated privilege on Windows).
	symlinkCreated := os.Symlink(filepath.Join(laptopDir, "base.txt"), filepath.Join(laptopDir, "link.txt")) == nil

	_, pcSHAs, err := RepoRecentSHAs(ctx, pcDir, ProbeSHALimit)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := BuildWorkingTreePayload(ctx, laptopDir, pcSHAs, "security")
	if err != nil {
		t.Fatalf("BuildWorkingTreePayload: %v", err)
	}
	wtRoot := filepath.Join(t.TempDir(), "wt")
	res, err := ApplyWorkingTreePayload(ctx, pcDir, wtRoot, payload)
	if err != nil {
		t.Fatalf("ApplyWorkingTreePayload: %v", err)
	}

	if _, err := os.Stat(filepath.Join(res.WorktreePath, "safe.txt")); err != nil {
		t.Fatalf("expected safe.txt to be synced: %v", err)
	}
	excluded := []string{".env", ".env.local", "secret.key", "cert.pem", "node_modules/pkg/a.js"}
	if symlinkCreated {
		excluded = append(excluded, "link.txt")
	}
	for _, rel := range excluded {
		if _, err := os.Stat(filepath.Join(res.WorktreePath, filepath.FromSlash(rel))); err == nil {
			t.Fatalf("excluded path %q must NOT be synced", rel)
		}
	}
}

func makeTarGzBase64(t *testing.T, name, body string) string {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(body))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(body)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes())
}

func TestWorkingTreeSyncRejectsOversizedAndUnsafePaths(t *testing.T) {
	ctx := context.Background()
	_, laptopDir, pcDir := setupGitPair(t)
	_, pcSHAs, err := RepoRecentSHAs(ctx, pcDir, ProbeSHALimit)
	if err != nil {
		t.Fatal(err)
	}

	// Oversized diff rejected.
	oversized := remote.SyncWorktreeRequest{
		BaseSHA:     pcSHAs[0],
		TrackedDiff: strings.Repeat("x", MaxSyncBytes+1),
	}
	if _, err := ApplyWorkingTreePayload(ctx, pcDir, filepath.Join(t.TempDir(), "wt1"), oversized); err == nil {
		t.Fatal("expected oversized tracked diff to be rejected")
	}

	// Oversized untracked file rejected on sender.
	bigFile := filepath.Join(laptopDir, "big.bin")
	if err := os.WriteFile(bigFile, make([]byte, MaxSyncBytes+1024), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := BuildWorkingTreePayload(ctx, laptopDir, pcSHAs, "big"); err == nil {
		t.Fatal("expected >25 MiB untracked file to be rejected")
	}
	_ = os.Remove(bigFile)

	// Path traversal and Windows-illegal filename rejected on receiver.
	for _, bad := range []string{"../evil.txt", "sub/../../evil.txt", "bad:name.txt"} {
		req := remote.SyncWorktreeRequest{
			BaseSHA:        pcSHAs[0],
			UntrackedTarGz: makeTarGzBase64(t, bad, "pwn"),
		}
		if _, err := ApplyWorkingTreePayload(ctx, pcDir, filepath.Join(t.TempDir(), "wt-bad"), req); err == nil {
			t.Fatalf("expected unsafe path %q to be rejected (GOOS=%s)", bad, runtime.GOOS)
		}
	}
}
