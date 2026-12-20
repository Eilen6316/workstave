// Package worktree manages isolated Git worktrees and retained artifact commit refs for
// parallel Workers modifying the same repository (Engineering Contracts C2.5, C3.3).
// Worktrees provide collaboration isolation, not security sandboxing.
package worktree

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SanitizeName turns an arbitrary Work, Task, or Run identifier into a safe path/branch token.
func SanitizeName(id string) string {
	var b strings.Builder
	b.Grow(len(id))
	for _, r := range id {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' || r == '.' {
			b.WriteRune(r)
		} else {
			b.WriteByte('-')
		}
	}
	out := strings.Trim(b.String(), ".-")
	if out == "" {
		return "work"
	}
	return out
}

// RepoRoot returns the top-level Git repository directory containing dir.
func RepoRoot(ctx context.Context, dir string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", fmt.Errorf("worktree: dir is required")
	}
	out, err := runGit(ctx, dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("worktree: inspect git root for %q: %w", dir, err)
	}
	// Git prints slash-separated paths even on Windows. Preserve spaces in names.
	root := filepath.FromSlash(strings.TrimSuffix(strings.TrimSuffix(out, "\n"), "\r"))
	if root == "" {
		return "", fmt.Errorf("worktree: empty git root for %q", dir)
	}
	physical, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("worktree: resolve git root %q: %w", root, err)
	}
	return physical, nil
}

// HasHeadCommit reports whether repoDir has a valid HEAD commit and returns its SHA.
func HasHeadCommit(ctx context.Context, repoDir string) (string, bool) {
	sha, err := HeadCommit(ctx, repoDir)
	if err != nil || sha == "" {
		return "", false
	}
	return sha, true
}

// EnsureWorktree creates or reuses an isolated Git worktree at worktreeDir on branchName.
// If worktreeDir is already a valid Git work tree, it is reused without recreating it.
// If branchName already exists in repoDir, the worktree attaches to that branch; otherwise
// a new branch is created from HEAD.
func EnsureWorktree(ctx context.Context, repoDir, worktreeDir, branchName string) (baseCommit string, created bool, err error) {
	if repoDir == "" || worktreeDir == "" || branchName == "" {
		return "", false, fmt.Errorf("worktree: repoDir, worktreeDir, and branchName are required")
	}
	if info, statErr := os.Stat(worktreeDir); statErr == nil && info.IsDir() {
		if out, gitErr := runGit(ctx, worktreeDir, "rev-parse", "--is-inside-work-tree"); gitErr == nil && strings.TrimSpace(out) == "true" {
			sha, err := HeadCommit(ctx, worktreeDir)
			if err != nil {
				return "", false, err
			}
			return sha, false, nil
		}
	}
	baseCommit, err = HeadCommit(ctx, repoDir)
	if err != nil {
		return "", false, err
	}
	if err := os.MkdirAll(filepath.Dir(worktreeDir), 0o755); err != nil {
		return "", false, fmt.Errorf("worktree: create parent directory for %q: %w", worktreeDir, err)
	}
	if _, branchErr := runGit(ctx, repoDir, "show-ref", "--verify", "--quiet", "refs/heads/"+branchName); branchErr == nil {
		if _, err := runGit(ctx, repoDir, "worktree", "add", worktreeDir, branchName); err != nil {
			return "", false, fmt.Errorf("worktree: attach %q to existing branch %q: %w", worktreeDir, branchName, err)
		}
		sha, err := HeadCommit(ctx, worktreeDir)
		if err != nil {
			return "", false, err
		}
		return sha, true, nil
	}
	if err := Create(ctx, repoDir, worktreeDir, branchName, baseCommit); err != nil {
		return "", false, err
	}
	return baseCommit, true, nil
}

// Create adds a new Git worktree at worktreeDir on a new branch created from startPoint
// (defaulting to HEAD when startPoint is empty).
func Create(ctx context.Context, repoDir, worktreeDir, branchName, startPoint string) error {
	if repoDir == "" || worktreeDir == "" || branchName == "" {
		return fmt.Errorf("worktree: repoDir, worktreeDir, and branchName are required")
	}
	args := []string{"worktree", "add", "-b", branchName, worktreeDir}
	if startPoint != "" {
		args = append(args, startPoint)
	}
	if _, err := runGit(ctx, repoDir, args...); err != nil {
		return fmt.Errorf("worktree: create %q on branch %q: %w", worktreeDir, branchName, err)
	}
	return nil
}

// Remove force-removes a previously created Git worktree directory and prunes its metadata.
func Remove(ctx context.Context, repoDir, worktreeDir string) error {
	if repoDir == "" || worktreeDir == "" {
		return fmt.Errorf("worktree: repoDir and worktreeDir are required")
	}
	if _, err := runGit(ctx, repoDir, "worktree", "remove", "--force", worktreeDir); err != nil {
		return fmt.Errorf("worktree: remove %q: %w", worktreeDir, err)
	}
	return nil
}

// HeadCommit returns the full 40-character SHA of HEAD in repoDir.
func HeadCommit(ctx context.Context, repoDir string) (string, error) {
	out, err := runGit(ctx, repoDir, "rev-parse", "--verify", "HEAD")
	if err != nil {
		return "", fmt.Errorf("worktree: read HEAD of %q: %w", repoDir, err)
	}
	return strings.TrimSpace(out), nil
}

// PinCommit updates a retained Git reference (such as refs/workstave/artifacts/<id>) to point
// at commitSHA so the commit object is protected from garbage collection (C3.3).
func PinCommit(ctx context.Context, repoDir, refName, commitSHA string) error {
	if !strings.HasPrefix(refName, "refs/") {
		return fmt.Errorf("worktree: refName %q must start with refs/", refName)
	}
	if commitSHA == "" {
		return fmt.Errorf("worktree: commitSHA is required")
	}
	if _, err := runGit(ctx, repoDir, "update-ref", refName, commitSHA); err != nil {
		return fmt.Errorf("worktree: pin %s -> %s: %w", refName, commitSHA, err)
	}
	return nil
}

// VerifyCommit checks that commitSHA exists as a readable commit object in repoDir. When
// refName starts with refs/, it also verifies that the retained reference resolves to commitSHA.
func VerifyCommit(ctx context.Context, repoDir, commitSHA, refName string) (resolved string, err error) {
	objType, err := runGit(ctx, repoDir, "cat-file", "-t", commitSHA)
	if err != nil {
		return "", fmt.Errorf("commit object missing or unreadable: %w", err)
	}
	if strings.TrimSpace(objType) != "commit" {
		return "", fmt.Errorf("object %q has type %q, want commit", commitSHA, strings.TrimSpace(objType))
	}
	full, err := runGit(ctx, repoDir, "rev-parse", "--verify", commitSHA+"^{commit}")
	if err != nil {
		return "", fmt.Errorf("resolve commit %q: %w", commitSHA, err)
	}
	resolved = strings.TrimSpace(full)
	if strings.HasPrefix(refName, "refs/") {
		refOut, err := runGit(ctx, repoDir, "rev-parse", "--verify", refName)
		if err != nil {
			return resolved, fmt.Errorf("retained ref %q missing: %w", refName, err)
		}
		if strings.TrimSpace(refOut) != resolved {
			return resolved, fmt.Errorf("retained ref %q points to %s, want %s", refName, strings.TrimSpace(refOut), resolved)
		}
	}
	return resolved, nil
}

func runGit(ctx context.Context, dir string, args ...string) (string, error) {
	cmdArgs := append([]string{"-C", dir}, args...)
	cmd := exec.CommandContext(ctx, "git", cmdArgs...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	return stdout.String(), nil
}
