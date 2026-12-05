package worktree

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func initTestRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
	ctx := context.Background()
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@workstave.local"},
		{"config", "user.name", "Workstave Test"},
	} {
		if _, err := runGit(ctx, repo, args...); err != nil {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "README.txt"), []byte("initial\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, repo, "add", "README.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, repo, "commit", "-m", "Initial commit"); err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestWorktreeCreatePinVerifyAndRemove(t *testing.T) {
	ctx := context.Background()
	repo := initTestRepo(t)
	wtDir := filepath.Join(t.TempDir(), "worker-1")

	if err := Create(ctx, repo, wtDir, "workstave/task-1", "HEAD"); err != nil {
		t.Fatalf("Create worktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, "auth.go"), []byte("package auth\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, wtDir, "add", "auth.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, wtDir, "commit", "-m", "Add auth package"); err != nil {
		t.Fatal(err)
	}
	sha, err := HeadCommit(ctx, wtDir)
	if err != nil || len(sha) != 40 {
		t.Fatalf("HeadCommit=%q err=%v", sha, err)
	}

	refName := "refs/workstave/artifacts/art-1"
	if err := PinCommit(ctx, repo, refName, sha); err != nil {
		t.Fatalf("PinCommit: %v", err)
	}
	resolved, err := VerifyCommit(ctx, repo, sha, refName)
	if err != nil || resolved != sha {
		t.Fatalf("VerifyCommit=%q err=%v, want %q", resolved, err, sha)
	}
	if _, err := VerifyCommit(ctx, repo, sha, "refs/workstave/artifacts/missing"); err == nil {
		t.Fatal("VerifyCommit succeeded with missing retained ref")
	}

	if err := Remove(ctx, repo, wtDir); err != nil {
		t.Fatalf("Remove worktree: %v", err)
	}
	// Pinned commit stays verifiable even after the worktree is removed.
	if _, err := VerifyCommit(ctx, repo, sha, refName); err != nil {
		t.Fatalf("pinned commit unreadable after worktree removal: %v", err)
	}
}
