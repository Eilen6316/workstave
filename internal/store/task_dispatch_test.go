package store

import (
	"context"
	"path/filepath"
	"testing"
)

func TestDispatchableTasksEnforcesWorkAndGlobalConcurrencyCaps(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if err := db.CreateWorkWithHarness(ctx, "w1", "main-1", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateWorkWithHarness(ctx, "w2", "main-2", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}

	// Default per-Work cap is DefaultMaxConcurrentWorkers (2). Create 3 tasks in w1 and 2 in w2.
	for i, id := range []string{"t1", "t2", "t3"} {
		if _, _, err := db.CreateTask(ctx, TaskSpec{
			ID: id, WorkID: "w1", OpID: "op-" + id, Title: id, Goal: "goal " + id,
			Harness: "codex", WorkerSessionID: "ws-" + id, ControllerEpoch: 1,
		}); err != nil {
			t.Fatalf("create task %d: %v", i, err)
		}
	}
	for _, id := range []string{"t4", "t5"} {
		if _, _, err := db.CreateTask(ctx, TaskSpec{
			ID: id, WorkID: "w2", OpID: "op-" + id, Title: id, Goal: "goal " + id,
			Harness: "codex", WorkerSessionID: "ws-" + id, ControllerEpoch: 1,
		}); err != nil {
			t.Fatalf("create task %s: %v", id, err)
		}
	}

	// Per-Work default cap=2 limits w1 to 2 tasks even when 3 are pending.
	batchW1, err := db.DispatchableTasks(ctx, "w1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(batchW1) != DefaultMaxConcurrentWorkers {
		t.Fatalf("DispatchableTasks(w1) returned %d tasks, want %d", len(batchW1), DefaultMaxConcurrentWorkers)
	}

	// Explicit per-Work cap=1 reduces w1 to 1 task.
	w1, err := db.SetWorkMaxConcurrentWorkers(ctx, "w1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if w1.MaxConcurrentWorkers != 1 || w1.EffectiveMaxConcurrentWorkers() != 1 {
		t.Fatalf("MaxConcurrentWorkers=%d effective=%d, want 1", w1.MaxConcurrentWorkers, w1.EffectiveMaxConcurrentWorkers())
	}
	batchW1, err = db.DispatchableTasks(ctx, "w1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(batchW1) != 1 || batchW1[0].ID != "t1" {
		t.Fatalf("DispatchableTasks(w1 cap=1) got %v, want [t1]", batchW1)
	}

	// Global limit=2 across w1 (cap 1) + w2 (cap 2) yields 2 total tasks (t1 from w1, t4 from w2).
	batchAll, err := db.DispatchableTasks(ctx, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(batchAll) != 2 {
		t.Fatalf("DispatchableTasks(global=2) returned %d tasks, want 2", len(batchAll))
	}

	// Once t1 is running, w1 has 0 remaining slots while w2 still has slots.
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "t1", RunID: "r-t1", OpID: "op-run-t1", Harness: "codex", WorkingDir: t.TempDir(), IntentHash: "h1",
	}); err != nil {
		t.Fatal(err)
	}
	batchW1, err = db.DispatchableTasks(ctx, "w1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(batchW1) != 0 {
		t.Fatalf("DispatchableTasks(w1 while t1 running) returned %d, want 0", len(batchW1))
	}
	// Global cap=2 with 1 running yields at most 1 more task (from w2).
	batchAll, err = db.DispatchableTasks(ctx, "", 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(batchAll) != 1 || batchAll[0].WorkID != "w2" {
		t.Fatalf("DispatchableTasks(global=2 with 1 running in w1) got %v, want 1 task from w2", batchAll)
	}

	// SetTaskWorktree persists worktree metadata on the Task.
	if err := db.SetTaskWorktree(ctx, "t2", "/tmp/wt/t2", "workstave/task-t2"); err != nil {
		t.Fatal(err)
	}
	got, err := db.Task(ctx, "t2")
	if err != nil {
		t.Fatal(err)
	}
	if got.WorktreePath != "/tmp/wt/t2" || got.WorktreeBranch != "workstave/task-t2" {
		t.Fatalf("worktree=(%q,%q), want (/tmp/wt/t2, workstave/task-t2)", got.WorktreePath, got.WorktreeBranch)
	}
}
