package worktree

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInspectDiffAndSafeMergeLifecycle(t *testing.T) {
	ctx := context.Background()
	repo := initTestRepo(t)
	wtDir := filepath.Join(t.TempDir(), "wt-merge")
	branch := "workstave/task-merge-1"

	if _, _, err := EnsureWorktree(ctx, repo, wtDir, branch); err != nil {
		t.Fatal(err)
	}

	// Initially: 0 commits ahead -> CanMerge is false.
	d0, err := InspectDiff(ctx, repo, wtDir, branch)
	if err != nil || !d0.HasWorktree || d0.CommitsAhead != 0 || d0.CanMerge {
		t.Fatalf("initial diff=%+v err=%v", d0, err)
	}

	// Worker writes and commits feature.go, plus leaves an uncommitted note.
	if err := os.WriteFile(filepath.Join(wtDir, "feature.go"), []byte("package main\n// worker feature\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, wtDir, "add", "feature.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, wtDir, "commit", "-m", "Add worker feature"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wtDir, "scratch.tmp"), []byte("wip\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	d1, err := InspectDiff(ctx, repo, wtDir, branch)
	if err != nil {
		t.Fatal(err)
	}
	if d1.CommitsAhead != 1 || len(d1.UncommittedFiles) != 1 || d1.CanMerge {
		t.Fatalf("diff with uncommitted=%+v, want commits=1 uncommitted=1 canMerge=false", d1)
	}
	if !strings.Contains(d1.Patch, "worker feature") {
		t.Fatalf("expected patch to include committed diff, got:\n%s", d1.Patch)
	}

	// Clean up uncommitted file in worktree; make main repo dirty and verify merge is blocked.
	if err := os.Remove(filepath.Join(wtDir, "scratch.tmp")); err != nil {
		t.Fatal(err)
	}
	dirtyFile := filepath.Join(repo, "dirty.txt")
	if err := os.WriteFile(dirtyFile, []byte("local edit\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d2, err := InspectDiff(ctx, repo, wtDir, branch)
	if err != nil || !d2.TargetDirty || d2.CanMerge {
		t.Fatalf("dirty target diff=%+v err=%v", d2, err)
	}
	if _, err := MergeBranch(ctx, repo, wtDir, branch, true); err == nil {
		t.Fatal("MergeBranch succeeded while main repo was dirty")
	}

	// Clean main repo -> InspectDiff reports CanMerge=true -> MergeBranch succeeds and cleans worktree.
	if err := os.Remove(dirtyFile); err != nil {
		t.Fatal(err)
	}
	d3, err := InspectDiff(ctx, repo, wtDir, branch)
	if err != nil || !d3.CanMerge || d3.CommitsAhead != 1 {
		t.Fatalf("ready diff=%+v err=%v", d3, err)
	}
	res, err := MergeBranch(ctx, repo, wtDir, branch, true)
	if err != nil {
		t.Fatalf("MergeBranch: %v", err)
	}
	if !res.Merged || !res.WorktreeRemoved || len(res.MergeCommit) != 40 {
		t.Fatalf("unexpected MergeResult: %+v", res)
	}
	if _, err := os.Stat(filepath.Join(repo, "feature.go")); err != nil {
		t.Fatalf("merged feature.go missing in main repo: %v", err)
	}
	if _, err := os.Stat(wtDir); !os.IsNotExist(err) {
		t.Fatalf("worktree dir %q still exists after cleanup", wtDir)
	}
}

func TestMergeBranchConflictAbortsCleanly(t *testing.T) {
	ctx := context.Background()
	repo := initTestRepo(t)
	wtDir := filepath.Join(t.TempDir(), "wt-conflict")
	branch := "workstave/task-conflict"

	if _, _, err := EnsureWorktree(ctx, repo, wtDir, branch); err != nil {
		t.Fatal(err)
	}
	// Diverge README.txt on both main repo and worker branch.
	if err := os.WriteFile(filepath.Join(wtDir, "README.txt"), []byte("worker version\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, wtDir, "add", "README.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, wtDir, "commit", "-m", "Worker change README"); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(repo, "README.txt"), []byte("main version\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, repo, "add", "README.txt"); err != nil {
		t.Fatal(err)
	}
	if _, err := runGit(ctx, repo, "commit", "-m", "Main change README"); err != nil {
		t.Fatal(err)
	}

	if _, err := MergeBranch(ctx, repo, wtDir, branch, true); err == nil {
		t.Fatal("expected merge conflict error, got nil")
	}
	// Main repo must be completely clean (merge aborted cleanly).
	statusOut, err := runGit(ctx, repo, "status", "--porcelain")
	if err != nil || strings.TrimSpace(statusOut) != "" {
		t.Fatalf("main repo left dirty after conflicted merge: status=%q err=%v", statusOut, err)
	}
	_ = Remove(ctx, repo, wtDir)
}
