package store

import (
	"context"
	"os"
	osexec "os/exec"
	"path/filepath"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/worktree"
)

func TestTaskReconcileRevalidateAndNotifications(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	rev1 := seedConfirmedFact(t, db, "work-1", "conv-a", "msg-1", "requirement", "auth_method", "JWT", 0)

	// Create 3 tasks that enter needs_reconciliation after Unknown runs.
	for _, tc := range []struct {
		id, op, run, resolution, wantState string
	}{
		{"t-retry", "op-retry", "r-retry", "retry", TaskPending},
		{"t-cancel", "op-cancel", "r-cancel", "cancel", TaskCancelled},
		{"t-accept", "op-accept", "r-accept", "pending_acceptance", TaskPendingAcceptance},
	} {
		if _, _, err := db.CreateTask(ctx, TaskSpec{
			ID: tc.id, WorkID: "work-1", OpID: tc.op, Title: tc.id, Goal: "Work",
			Harness: "codex", WorkerSessionID: "w-" + tc.id, ControllerEpoch: 1,
		}); err != nil {
			t.Fatal(err)
		}
		if _, err := db.BeginTaskRun(ctx, TaskRunStart{
			TaskID: tc.id, RunID: tc.run, OpID: "op-" + tc.run, Harness: "codex",
			WorkingDir: "/repo", NativeID: "th-" + tc.id, IntentHash: "h-" + tc.id,
		}); err != nil {
			t.Fatal(err)
		}
		if err := db.CompleteTaskRun(ctx, tc.id, tc.run, outcome.Unknown, ""); err != nil {
			t.Fatal(err)
		}

		if _, err := db.RevalidateTask(ctx, tc.id, nil, true, 1); err == nil {
			t.Fatal("revalidation bypassed reconciliation")
		}
		if _, err := db.ConfirmRun(ctx, tc.id, "another-run", "verified", 1); err == nil {
			t.Fatal("accepted another Run's evidence")
		}
		// Stale controller epoch rejected.
		if _, err := db.ReconcileTask(ctx, tc.id, tc.resolution, "checked", 99); err == nil {
			t.Fatalf("stale epoch allowed reconciliation for %s", tc.id)
		}
		updated, err := db.ReconcileTask(ctx, tc.id, tc.resolution, "verified on disk", 1)
		if err != nil || updated.State != tc.wantState {
			t.Fatalf("reconcile %s (%s) = %+v err=%v, want %s", tc.id, tc.resolution, updated, err, tc.wantState)
		}
		// Historical unknown Run stays preserved.
		runs, err := db.TaskRuns(ctx, tc.id)
		if err != nil || len(runs) != 1 || runs[0].Outcome != string(outcome.Unknown) {
			t.Fatalf("reconciled task %s lost unknown run history: %+v err=%v", tc.id, runs, err)
		}
	}

	// Verify that an explicitly reconciled "retry" Task can actually dispatch Attempt 2 while
	// preserving Attempt 1's historical outcome='unknown' record!
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "t-retry", RunID: "r-retry-2", OpID: "op-r-retry-2", Harness: "codex",
		WorkingDir: "/repo", NativeID: "th-retry-2", IntentHash: "h-retry-2",
	}); err != nil {
		t.Fatalf("BeginTaskRun after explicit ReconcileTask(retry) was still blocked: %v", err)
	}
	if err := db.CompleteTaskRun(ctx, "t-retry", "r-retry-2", outcome.Completed, "succeeded on attempt 2"); err != nil {
		t.Fatal(err)
	}
	retryRuns, err := db.TaskRuns(ctx, "t-retry")
	if err != nil || len(retryRuns) != 2 || retryRuns[0].Outcome != string(outcome.Unknown) || retryRuns[1].Outcome != string(outcome.Completed) {
		t.Fatalf("retry runs=%+v err=%v, want [unknown, completed]", retryRuns, err)
	}

	// Revalidate task after input requirement revision changes.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "t-reval", WorkID: "work-1", OpID: "op-reval", Title: "Reval", Goal: "Use auth",
		Harness: "codex", WorkerSessionID: "w-reval", ControllerEpoch: 1,
		InputRefs: []TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: rev1}},
	}); err != nil {
		t.Fatal(err)
	}
	rev2 := seedConfirmedFact(t, db, "work-1", "conv-a", "msg-2", "requirement", "auth_method", "Cookie", rev1)

	notes, err := db.WorkNotifications(ctx, "work-1")
	if err != nil {
		t.Fatal(err)
	}
	foundPendingAccept := false
	foundReval := false
	for _, n := range notes {
		if n.TaskID == "t-accept" && n.Kind == "task_pending_acceptance" {
			foundPendingAccept = true
		}
		if n.TaskID == "t-reval" && n.Kind == "task_needs_revalidation" {
			foundReval = true
		}
	}
	if !foundPendingAccept || !foundReval {
		t.Fatalf("WorkNotifications missing expected items: %+v", notes)
	}

	revalidated, err := db.RevalidateTask(ctx, "t-reval", []TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: rev2}}, true, 1)
	if err != nil || revalidated.NeedsRevalidation || revalidated.State != TaskPending {
		t.Fatalf("RevalidateTask=%+v err=%v", revalidated, err)
	}
}

func TestGitCommitArtifactVerificationAndAcceptance(t *testing.T) {
	if _, err := osexec.LookPath("git"); err != nil {
		t.Skip("git binary not available")
	}
	ctx := context.Background()
	repo := t.TempDir()
	for _, args := range [][]string{
		{"init"},
		{"config", "user.email", "test@workstave.local"},
		{"config", "user.name", "Workstave Test"},
	} {
		cmd := osexec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	if err := os.WriteFile(filepath.Join(repo, "main.go"), []byte("package main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"add", "main.go"}, {"commit", "-m", "Add main.go"}} {
		cmd := osexec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v (%s)", args, err, out)
		}
	}
	sha, err := worktree.HeadCommit(ctx, repo)
	if err != nil {
		t.Fatal(err)
	}
	refName := "refs/workstave/artifacts/art-git-1"
	if err := worktree.PinCommit(ctx, repo, refName, sha); err != nil {
		t.Fatal(err)
	}

	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-git", "main-git"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-git", WorkID: "work-git", OpID: "op-git", Title: "Commit code", Goal: "Commit",
		Harness: "codex", WorkerSessionID: "w-git", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-git", RunID: "r-git", OpID: "op-r-git", Harness: "codex",
		WorkingDir: repo, NativeID: "th-git", IntentHash: "h-git",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-git", "r-git", outcome.Completed, "Committed main.go"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.RegisterTaskArtifact(ctx, ArtifactSpec{
		ID: "art-git-1", TaskID: "task-git", RunID: "r-git", Kind: "git_commit",
		Location: repo, Version: sha, Retention: refName,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.AcceptTask(ctx, "task-git", 1); err != nil {
		t.Fatalf("AcceptTask failed on valid pinned git commit: %v", err)
	}
}

func TestDeleteTaskGuardsRunningAndDependents(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-dt", "main-dt"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "t-base", WorkID: "work-dt", OpID: "op-base", Title: "Base", Goal: "Run",
		Harness: "codex", WorkerSessionID: "w-base", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "t-child", WorkID: "work-dt", OpID: "op-child", Title: "Child", Goal: "Join",
		Harness: "codex", WorkerSessionID: "w-child", ControllerEpoch: 1, DependsOn: []string{"t-base"},
	}); err != nil {
		t.Fatal(err)
	}
	// Cannot delete t-base while t-child depends on it.
	if err := db.DeleteTask(ctx, "t-base"); err == nil {
		t.Fatal("DeleteTask allowed deleting upstream dependency")
	}
	// Start t-base -> running task cannot be deleted.
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "t-base", RunID: "r-base", OpID: "op-r-base", Harness: "codex",
		WorkingDir: "/repo", NativeID: "th-base", IntentHash: "hb",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteTask(ctx, "t-child"); err != nil {
		t.Fatalf("DeleteTask(t-child): %v", err)
	}
	if err := db.DeleteTask(ctx, "t-base"); err == nil {
		t.Fatal("DeleteTask allowed deleting a running task")
	}
	// Finish and cancel/delete cleanly.
	if err := db.CompleteTaskRun(ctx, "t-base", "r-base", outcome.Failed, "err"); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteTask(ctx, "t-base"); err != nil {
		t.Fatalf("DeleteTask(failed t-base): %v", err)
	}
	if tasks, err := db.TasksForWork(ctx, "work-dt"); err != nil || len(tasks) != 0 {
		t.Fatalf("tasks after delete=%+v err=%v", tasks, err)
	}
}
