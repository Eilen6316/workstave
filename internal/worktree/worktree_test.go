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

func TestEnsureWorktreeAndRepoDetection(t *testing.T) {
	ctx := context.Background()
	nonGit := t.TempDir()
	if _, err := RepoRoot(ctx, nonGit); err == nil {
		t.Fatal("RepoRoot succeeded on non-git directory")
	}

	repo := initTestRepo(t)
	subDir := filepath.Join(repo, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	root, err := RepoRoot(ctx, subDir)
	if err != nil {
		t.Fatalf("RepoRoot(subDir): %v", err)
	}
	if filepath.Clean(root) != filepath.Clean(repo) {
		t.Fatalf("RepoRoot=%q, want %q", root, repo)
	}
	head, ok := HasHeadCommit(ctx, repo)
	if !ok || len(head) != 40 {
		t.Fatalf("HasHeadCommit=(%q,%v), want valid 40-char SHA", head, ok)
	}

	wtDir := filepath.Join(t.TempDir(), "nested", "wt-task-a")
	branch := "workstave/task-" + SanitizeName("task/a:1")
	base1, created1, err := EnsureWorktree(ctx, repo, wtDir, branch)
	if err != nil || !created1 || base1 != head {
		t.Fatalf("first EnsureWorktree=(%q,%v,%v), want (%q,true,nil)", base1, created1, err, head)
	}
	// Reusing existing worktree succeeds without recreating.
	base2, created2, err := EnsureWorktree(ctx, repo, wtDir, branch)
	if err != nil || created2 || base2 != head {
		t.Fatalf("second EnsureWorktree=(%q,%v,%v), want (%q,false,nil)", base2, created2, err, head)
	}
	// Removing worktree while keeping branch, then calling EnsureWorktree reattaches the branch.
	if err := Remove(ctx, repo, wtDir); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	base3, created3, err := EnsureWorktree(ctx, repo, wtDir, branch)
	if err != nil || !created3 || base3 != head {
		t.Fatalf("reattach EnsureWorktree=(%q,%v,%v), want (%q,true,nil)", base3, created3, err, head)
	}
	if err := Remove(ctx, repo, wtDir); err != nil {
		t.Fatalf("final Remove: %v", err)
	}
}
