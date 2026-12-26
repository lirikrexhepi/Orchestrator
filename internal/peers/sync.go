package peers

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"composer/internal/remote"
)

const (
	// MaxSyncBytes caps the uncompressed/packed snapshot sent for hybrid offloading.
	MaxSyncBytes = 25 << 20 // 25 MiB
	// MaxUntrackedFiles limits untracked file count in one offload snapshot.
	MaxUntrackedFiles = 2000
	// ProbeSHALimit bounds how many recent commit SHAs are sent during worktree-probe.
	ProbeSHALimit = 64
	// OffloadRetention is how long finished disposable offload worktrees stay on disk.
	OffloadRetention = 2 * time.Hour
)

// isExcludedSyncPath enforces hard security and bloat exclusions for working-tree offloading.
func isExcludedSyncPath(relSlash string) bool {
	clean := strings.TrimPrefix(strings.ToLower(strings.ReplaceAll(relSlash, "\\", "/")), "./")
	if clean == "" {
		return true
	}
	parts := strings.Split(clean, "/")
	for _, seg := range parts {
		if seg == ".git" || seg == "node_modules" || seg == ".." || seg == "" {
			return true
		}
	}
	base := parts[len(parts)-1]
	switch {
	case base == ".env", strings.HasPrefix(base, ".env."):
		return true
	case strings.HasSuffix(base, ".pem"), strings.HasSuffix(base, ".key"):
		return true
	case strings.HasPrefix(base, "id_rsa"), strings.HasPrefix(base, "id_ed25519"):
		return true
	}
	return false
}

// isCrossOSUnsafePath rejects paths that would escape or fail on Windows/POSIX filesystems.
func isCrossOSUnsafePath(relSlash string) error {
	if strings.HasPrefix(relSlash, "/") || strings.Contains(relSlash, "\x00") {
		return fmt.Errorf("unsafe path %q", relSlash)
	}
	if strings.ContainsAny(relSlash, `:*?"<>|`) {
		return fmt.Errorf("cross-OS illegal characters in path %q", relSlash)
	}
	for _, seg := range strings.Split(relSlash, "/") {
		if seg == ".." || seg == "." || seg == "" {
			return fmt.Errorf("invalid path segment in %q", relSlash)
		}
	}
	return nil
}

// RepoRecentSHAs returns up to limit recent commit SHAs on HEAD for merge-base negotiation.
func RepoRecentSHAs(ctx context.Context, repoDir string, limit int) (defaultBranch string, shas []string, err error) {
	if limit <= 0 {
		limit = ProbeSHALimit
	}
	branchOut, berr := gitCmd(ctx, repoDir, "rev-parse", "--abbrev-ref", "HEAD")
	if berr == nil {
		defaultBranch = strings.TrimSpace(string(branchOut))
	}
	out, err := gitCmd(ctx, repoDir, "rev-list", fmt.Sprintf("-n%d", limit), "HEAD")
	if err != nil {
		return defaultBranch, nil, fmt.Errorf("repository has no commits or is not a git repo: %w", err)
	}
	for _, line := range strings.Split(string(out), "\n") {
		sha := strings.TrimSpace(line)
		if sha != "" {
			shas = append(shas, sha)
		}
	}
	return defaultBranch, shas, nil
}

// BuildWorkingTreePayload creates a read-only, non-destructive snapshot of
// unpushed commits + staged/unstaged tracked edits + safe untracked files
// relative to the newest commit shared with peerKnownSHAs.
func BuildWorkingTreePayload(ctx context.Context, repoDir string, peerKnownSHAs []string, label string) (remote.SyncWorktreeRequest, error) {
	absRepo, err := filepath.Abs(repoDir)
	if err != nil {
		return remote.SyncWorktreeRequest{}, err
	}
	headOut, err := gitCmd(ctx, absRepo, "rev-parse", "HEAD")
	if err != nil {
		return remote.SyncWorktreeRequest{}, errors.New("syncWorkingTree requires a git repository with at least one commit")
	}
	headSHA := strings.TrimSpace(string(headOut))
	branchOut, _ := gitCmd(ctx, absRepo, "rev-parse", "--abbrev-ref", "HEAD")
	branch := strings.TrimSpace(string(branchOut))
	gitRemote := ProjectGitRemote(ctx, absRepo)

	// Choose the newest ancestor commit already present on the peer.
	baseSHA := ""
	knownSet := make(map[string]bool, len(peerKnownSHAs))
	for _, s := range peerKnownSHAs {
		s = strings.TrimSpace(s)
		if s != "" {
			knownSet[s] = true
		}
	}
	if knownSet[headSHA] {
		baseSHA = headSHA
	} else if len(knownSet) > 0 {
		if logOut, lerr := gitCmd(ctx, absRepo, "rev-list", "-n256", "HEAD"); lerr == nil {
			for _, line := range strings.Split(string(logOut), "\n") {
				cand := strings.TrimSpace(line)
				if knownSet[cand] {
					baseSHA = cand
					break
				}
			}
		}
	}
	if baseSHA == "" {
		return remote.SyncWorktreeRequest{}, errors.New("no common git commit found with remote device; push your branch first")
	}

	var totalBytes int64
	var bundleB64 string
	if baseSHA != headSHA {
		tmpDir, err := os.MkdirTemp("", "orch-bundle-*")
		if err != nil {
			return remote.SyncWorktreeRequest{}, err
		}
		defer os.RemoveAll(tmpDir)
		bundlePath := filepath.Join(tmpDir, "commits.bundle")
		if _, err := gitCmd(ctx, absRepo, "bundle", "create", bundlePath, baseSHA+"..HEAD"); err != nil {
			return remote.SyncWorktreeRequest{}, fmt.Errorf("create git bundle: %w", err)
		}
		bundleBytes, err := os.ReadFile(bundlePath)
		if err != nil {
			return remote.SyncWorktreeRequest{}, err
		}
		totalBytes += int64(len(bundleBytes))
		if totalBytes > MaxSyncBytes {
			return remote.SyncWorktreeRequest{}, fmt.Errorf("sync payload exceeds %d MiB limit; push your branch first", MaxSyncBytes>>20)
		}
		bundleB64 = base64.StdEncoding.EncodeToString(bundleBytes)
	}

	diffBytes, err := gitCmd(ctx, absRepo, "diff", "--binary", "HEAD")
	if err != nil {
		return remote.SyncWorktreeRequest{}, fmt.Errorf("read git diff: %w", err)
	}
	totalBytes += int64(len(diffBytes))
	if totalBytes > MaxSyncBytes {
		return remote.SyncWorktreeRequest{}, fmt.Errorf("sync payload exceeds %d MiB limit; push your branch first", MaxSyncBytes>>20)
	}

	untrackedTarGz, untBytes, err := buildUntrackedArchive(ctx, absRepo, MaxSyncBytes-totalBytes)
	if err != nil {
		return remote.SyncWorktreeRequest{}, err
	}
	totalBytes += untBytes
	if totalBytes > MaxSyncBytes {
		return remote.SyncWorktreeRequest{}, fmt.Errorf("sync payload exceeds %d MiB limit; push your branch first", MaxSyncBytes>>20)
	}

	return remote.SyncWorktreeRequest{
		GitRemote:      gitRemote,
		BaseSHA:        baseSHA,
		HeadSHA:        headSHA,
		Branch:         branch,
		BundleBase64:   bundleB64,
		TrackedDiff:    string(diffBytes),
		UntrackedTarGz: untrackedTarGz,
		Label:          label,
	}, nil
}

func buildUntrackedArchive(ctx context.Context, absRepo string, remainingBytes int64) (string, int64, error) {
	out, err := gitCmd(ctx, absRepo, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return "", 0, err
	}
	rawPaths := strings.Split(string(out), "\x00")
	var validPaths []string
	seenFold := make(map[string]bool)
	for _, p := range rawPaths {
		if p == "" {
			continue
		}
		slash := strings.ReplaceAll(p, "\\", "/")
		if isExcludedSyncPath(slash) {
			continue
		}
		if err := isCrossOSUnsafePath(slash); err != nil {
			return "", 0, err
		}
		lower := strings.ToLower(slash)
		if seenFold[lower] {
			return "", 0, fmt.Errorf("case-insensitive filename collision for %q", slash)
		}
		seenFold[lower] = true
		validPaths = append(validPaths, slash)
	}
	if len(validPaths) == 0 {
		return "", 0, nil
	}
	if len(validPaths) > MaxUntrackedFiles {
		return "", 0, fmt.Errorf("too many untracked files (%d, max %d); commit or push first", len(validPaths), MaxUntrackedFiles)
	}

	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	var rawTotal int64

	for _, relSlash := range validPaths {
		fullPath := filepath.Join(absRepo, filepath.FromSlash(relSlash))
		linfo, err := os.Lstat(fullPath)
		if err != nil {
			continue
		}
		// Never pack symlinks or special device files.
		if linfo.Mode()&os.ModeSymlink != 0 || !linfo.Mode().IsRegular() {
			continue
		}
		rawTotal += linfo.Size()
		if rawTotal > remainingBytes {
			_ = tw.Close()
			_ = gz.Close()
			return "", 0, fmt.Errorf("untracked files exceed %d MiB sync limit; push or clean large files first", MaxSyncBytes>>20)
		}
		f, err := os.Open(fullPath)
		if err != nil {
			continue
		}
		hdr := &tar.Header{
			Name: relSlash,
			Mode: int64(linfo.Mode().Perm()),
			Size: linfo.Size(),
		}
		if err := tw.WriteHeader(hdr); err != nil {
			_ = f.Close()
			_ = tw.Close()
			_ = gz.Close()
			return "", 0, err
		}
		if _, err := io.Copy(tw, io.LimitReader(f, linfo.Size())); err != nil {
			_ = f.Close()
			_ = tw.Close()
			_ = gz.Close()
			return "", 0, err
		}
		_ = f.Close()
	}
	if err := tw.Close(); err != nil {
		return "", 0, err
	}
	if err := gz.Close(); err != nil {
		return "", 0, err
	}
	return base64.StdEncoding.EncodeToString(buf.Bytes()), rawTotal, nil
}

// ApplyWorkingTreePayload creates an isolated disposable detached worktree
// under worktreeRoot without modifying targetRepoDir's working copy or branches.
func ApplyWorkingTreePayload(ctx context.Context, targetRepoDir, worktreeRoot string, req remote.SyncWorktreeRequest) (remote.SyncWorktreeResponse, error) {
	if strings.TrimSpace(req.BaseSHA) == "" {
		return remote.SyncWorktreeResponse{}, errors.New("baseSha is required")
	}
	absRepo, err := filepath.Abs(targetRepoDir)
	if err != nil {
		return remote.SyncWorktreeResponse{}, err
	}
	if _, err := gitCmd(ctx, absRepo, "cat-file", "-e", req.BaseSHA+"^{commit}"); err != nil {
		return remote.SyncWorktreeResponse{}, fmt.Errorf("base commit %s not found on remote device", req.BaseSHA)
	}

	if err := os.MkdirAll(worktreeRoot, 0o755); err != nil {
		return remote.SyncWorktreeResponse{}, err
	}
	idBytes := make([]byte, 6)
	_, _ = rand.Read(idBytes)
	wtPath := filepath.Join(worktreeRoot, "offload-"+hex.EncodeToString(idBytes))

	if _, err := gitCmd(ctx, absRepo, "worktree", "add", "--detach", wtPath, req.BaseSHA); err != nil {
		return remote.SyncWorktreeResponse{}, fmt.Errorf("create offload worktree: %w", err)
	}
	cleanupOnErr := true
	defer func() {
		if cleanupOnErr {
			_, _ = gitCmd(context.Background(), absRepo, "worktree", "remove", "--force", wtPath)
			_ = os.RemoveAll(wtPath)
		}
	}()

	if req.BundleBase64 != "" {
		bundleBytes, err := base64.StdEncoding.DecodeString(req.BundleBase64)
		if err != nil {
			return remote.SyncWorktreeResponse{}, fmt.Errorf("invalid bundle encoding: %w", err)
		}
		if int64(len(bundleBytes)) > MaxSyncBytes {
			return remote.SyncWorktreeResponse{}, errors.New("bundle exceeds sync size limit")
		}
		tmpFile, err := os.CreateTemp("", "orch-recv-*.bundle")
		if err != nil {
			return remote.SyncWorktreeResponse{}, err
		}
		tmpName := tmpFile.Name()
		_, werr := tmpFile.Write(bundleBytes)
		_ = tmpFile.Close()
		defer os.Remove(tmpName)
		if werr != nil {
			return remote.SyncWorktreeResponse{}, werr
		}
		// Fetch bundle target into detached FETCH_HEAD without updating any local branch.
		fetchTarget := req.HeadSHA
		if fetchTarget == "" {
			fetchTarget = "HEAD"
		}
		if _, err := gitCmd(ctx, wtPath, "fetch", tmpName, fetchTarget); err != nil {
			if _, err2 := gitCmd(ctx, wtPath, "fetch", tmpName, "HEAD"); err2 != nil {
				return remote.SyncWorktreeResponse{}, fmt.Errorf("fetch bundle: %w", err)
			}
		}
		if _, err := gitCmd(ctx, wtPath, "checkout", "--detach", "FETCH_HEAD"); err != nil {
			return remote.SyncWorktreeResponse{}, fmt.Errorf("checkout synced commits: %w", err)
		}
	}

	if req.TrackedDiff != "" {
		if int64(len(req.TrackedDiff)) > MaxSyncBytes {
			return remote.SyncWorktreeResponse{}, errors.New("tracked diff exceeds sync size limit")
		}
		cmd := exec.CommandContext(ctx, "git", "-C", wtPath, "apply", "--binary", "--whitespace=nowarn")
		cmd.Stdin = strings.NewReader(req.TrackedDiff)
		if out, err := cmd.CombinedOutput(); err != nil {
			return remote.SyncWorktreeResponse{}, fmt.Errorf("apply tracked diff: %s (%w)", strings.TrimSpace(string(out)), err)
		}
	}

	if req.UntrackedTarGz != "" {
		if err := extractUntrackedArchive(wtPath, req.UntrackedTarGz); err != nil {
			return remote.SyncWorktreeResponse{}, err
		}
	}

	headOut, _ := gitCmd(ctx, wtPath, "rev-parse", "HEAD")
	cleanupOnErr = false
	return remote.SyncWorktreeResponse{
		WorktreePath: wtPath,
		Branch:       "detached",
		HeadSHA:      strings.TrimSpace(string(headOut)),
	}, nil
}

func extractUntrackedArchive(wtPath, b64 string) error {
	raw, err := base64.StdEncoding.DecodeString(b64)
	if err != nil {
		return fmt.Errorf("invalid untracked archive encoding: %w", err)
	}
	if int64(len(raw)) > MaxSyncBytes {
		return errors.New("untracked archive exceeds sync size limit")
	}
	gz, err := gzip.NewReader(bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("open untracked gzip: %w", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	var written int64
	count := 0
	seenFold := make(map[string]bool)

	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return fmt.Errorf("read untracked archive: %w", err)
		}
		count++
		if count > MaxUntrackedFiles {
			return fmt.Errorf("archive exceeds max untracked files (%d)", MaxUntrackedFiles)
		}
		if hdr.Typeflag != tar.TypeReg {
			return fmt.Errorf("archive entry %q is not a regular file", hdr.Name)
		}
		slash := strings.ReplaceAll(hdr.Name, "\\", "/")
		if err := isCrossOSUnsafePath(slash); err != nil {
			return err
		}
		if isExcludedSyncPath(slash) {
			return fmt.Errorf("archive contains excluded path %q", slash)
		}
		lower := strings.ToLower(slash)
		if seenFold[lower] {
			return fmt.Errorf("case-insensitive filename collision for %q", slash)
		}
		seenFold[lower] = true

		written += hdr.Size
		if written > MaxSyncBytes {
			return errors.New("extracted untracked files exceed 25 MiB sync limit")
		}

		dst := filepath.Join(wtPath, filepath.FromSlash(slash))
		absDst, err := filepath.Abs(dst)
		if err != nil {
			return err
		}
		absRoot, _ := filepath.Abs(wtPath)
		if !strings.HasPrefix(strings.ToLower(absDst), strings.ToLower(absRoot+string(filepath.Separator))) {
			return fmt.Errorf("path escapes worktree root: %q", slash)
		}
		if err := os.MkdirAll(filepath.Dir(absDst), 0o755); err != nil {
			return err
		}
		out, err := os.OpenFile(absDst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode)&0o755|0o600)
		if err != nil {
			return err
		}
		_, cerr := io.Copy(out, io.LimitReader(tr, MaxSyncBytes+1))
		_ = out.Close()
		if cerr != nil {
			return cerr
		}
	}
	return nil
}

// PruneOffloadWorktrees removes disposable offload-* worktrees older than
// retention that are not in the activePaths set.
func PruneOffloadWorktrees(ctx context.Context, repoDir, worktreeRoot string, activePaths map[string]bool, retention time.Duration) {
	if retention <= 0 {
		retention = OffloadRetention
	}
	entries, err := os.ReadDir(worktreeRoot)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-retention)
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), "offload-") {
			continue
		}
		full := filepath.Join(worktreeRoot, entry.Name())
		if activePaths[strings.ToLower(filepath.Clean(full))] {
			continue
		}
		info, err := entry.Info()
		if err != nil || info.ModTime().After(cutoff) {
			continue
		}
		_, _ = gitCmd(ctx, repoDir, "worktree", "remove", "--force", full)
		_ = os.RemoveAll(full)
	}
}

func gitCmd(ctx context.Context, dir string, args ...string) ([]byte, error) {
	all := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", all...)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok && len(ee.Stderr) > 0 {
			return out, fmt.Errorf("%s: %w", strings.TrimSpace(string(ee.Stderr)), err)
		}
		return out, err
	}
	return out, nil
}
