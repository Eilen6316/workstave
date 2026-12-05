// Package worktree manages isolated Git worktrees and retained artifact commit refs for
// parallel Workers modifying the same repository (Engineering Contracts C2.5, C3.3).
// Worktrees provide collaboration isolation, not security sandboxing.
package worktree

import (
	"bytes"
	"context"
	"fmt"
	"os/exec"
	"strings"
)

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
