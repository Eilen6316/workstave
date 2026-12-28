package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func seedConfirmedFact(t *testing.T, db *DB, workID, convID, msgID, kind, key, value string, expectedRev int64) int64 {
	t.Helper()
	ctx := context.Background()
	if _, err := db.AcceptUserMessage(ctx, msgID, convID, value, nil); err != nil {
		t.Fatal(err)
	}
	if err := db.ApplyUserWorkChanges(ctx, workID, msgID, []WorkChange{{
		Kind: kind, Key: key, Value: value, Status: "confirmed",
		Basis: "explicit_user_statement", Evidence: value, ExpectedRevision: expectedRev,
	}}); err != nil {
		t.Fatal(err)
	}
	fact, found, err := db.WorkFactByKey(ctx, workID, kind, key)
	if err != nil || !found {
		t.Fatalf("seeded fact %s/%s found=%t err=%v", kind, key, found, err)
	}
	return fact.Revision
}

func TestTaskCreationIdempotencyEpochAndDependencies(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWorkWithHarness(ctx, "work-1", "main-1", "claude-code", "/repo"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	authRev := seedConfirmedFact(t, db, "work-1", "conv-a", "msg-auth", "requirement", "auth_method", "JWT", 0)

	// Stale controller epoch rejected.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-bad-epoch", WorkID: "work-1", OpID: "op-bad-epoch",
		Title: "Bad", Goal: "Reject", Harness: "codex", WorkerSessionID: "w-bad",
		ControllerEpoch: 99,
	}); err == nil {
		t.Fatal("stale controller epoch was accepted")
	}

	// Stale input fact revision rejected.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-stale-ref", WorkID: "work-1", OpID: "op-stale-ref",
		Title: "Stale", Goal: "Reject", Harness: "codex", WorkerSessionID: "w-stale",
		ControllerEpoch: 1,
		InputRefs:       []TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: authRev + 1}},
	}); err == nil {
		t.Fatal("stale input ref was accepted")
	}

	spec := TaskSpec{
		ID: "task-1", WorkID: "work-1", OpID: "op-task-1",
		Title: "Implement auth", Goal: "Build JWT middleware",
		AcceptanceCriteria: "Unit tests pass", Harness: "codex",
		WorkerSessionID: "worker-1", ControllerEpoch: 1,
		InputRefs: []TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: authRev}},
	}
	createdTask, created, err := db.CreateTask(ctx, spec)
	if err != nil || !created || createdTask.State != TaskPending {
		t.Fatalf("first CreateTask=%+v created=%t err=%v", createdTask, created, err)
	}

	// Idempotent retry with same op_id + same intent returns existing Task.
	retrySpec := spec
	retrySpec.ID = "task-1-retry"
	retrySpec.WorkerSessionID = "worker-1-retry"
	existing, created, err := db.CreateTask(ctx, retrySpec)
	if err != nil || created || existing.ID != "task-1" {
		t.Fatalf("idempotent retry=%+v created=%t err=%v", existing, created, err)
	}

	// Conflicting intent with same op_id rejected.
	conflictSpec := spec
	conflictSpec.Goal = "Different goal"
	conflictSpec.WorkerSessionID = "worker-conflict"
	if _, _, err := db.CreateTask(ctx, conflictSpec); err == nil {
		t.Fatal("conflicting intent reused op_id")
	}

	// Downstream Join task starts as waiting_deps.
	downstream, created, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-2", WorkID: "work-1", OpID: "op-task-2",
		Title: "Integration tests", Goal: "Test auth end-to-end",
		Harness: "claude-code", WorkerSessionID: "worker-2", ControllerEpoch: 1,
		DependsOn: []string{"task-1"},
	})
	if err != nil || !created || downstream.State != TaskWaitingDeps {
		t.Fatalf("downstream task=%+v created=%t err=%v", downstream, created, err)
	}

	// Only task-1 is runnable until task-1 is accepted.
	runnable, err := db.RunnableTasks(ctx, "work-1")
	if err != nil || len(runnable) != 1 || runnable[0].ID != "task-1" {
		t.Fatalf("runnable=%+v err=%v", runnable, err)
	}

	// Execute and accept task-1 -> promotes task-2 to pending!
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-1", RunID: "r-1", OpID: "op-run-1", Harness: "codex",
		WorkingDir: "/repo", NativeID: "thread-1", IntentHash: "h-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-1", "r-1", outcome.Completed, "Implemented JWT middleware."); err != nil {
		t.Fatal(err)
	}
	if err := db.AcceptTask(ctx, "task-1", 1); err != nil {
		t.Fatal(err)
	}
	unblocked, err := db.Task(ctx, "task-2")
	if err != nil || unblocked.State != TaskPending {
		t.Fatalf("unblocked downstream task=%+v err=%v, want pending", unblocked, err)
	}
}

func TestTaskRunCombinationRulesAndRecovery(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-retry", WorkID: "work-1", OpID: "op-t-retry",
		Title: "Retryable", Goal: "Do work", Harness: "codex",
		WorkerSessionID: "worker-retry", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	// Run 1 fails -> Task becomes failed; retry schedules Run 2; Run 1 history stays intact.
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-retry", RunID: "r-1", OpID: "op-r1", Harness: "codex",
		WorkingDir: "/repo", NativeID: "thread-1", IntentHash: "h-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-retry", "r-1", outcome.Failed, "compile error"); err != nil {
		t.Fatal(err)
	}
	task, err := db.Task(ctx, "task-retry")
	if err != nil || task.State != TaskFailed {
		t.Fatalf("after failed run task=%+v err=%v", task, err)
	}
	if err := db.RetryTask(ctx, "task-retry", 1); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-retry", RunID: "r-2", OpID: "op-r2", Harness: "codex",
		WorkingDir: "/repo", NativeID: "thread-2", IntentHash: "h-2",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-retry", "r-2", outcome.Completed, "fixed and green"); err != nil {
		t.Fatal(err)
	}
	if err := db.AcceptTask(ctx, "task-retry", 1); err != nil {
		t.Fatal(err)
	}
	runs, err := db.TaskRuns(ctx, "task-retry")
	if err != nil || len(runs) != 2 || runs[0].Outcome != "failed" || runs[1].Outcome != "completed" {
		t.Fatalf("task run history=%+v err=%v", runs, err)
	}

	// Completed task cannot be retroactively cancelled (C2.1).
	if _, err := db.RequestCancelTask(ctx, "task-retry"); err == nil {
		t.Fatal("completed task was retroactively cancelled")
	}

	// Cancel requested while running -> Run finishes completed, Task becomes cancelled (not accepted).
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-cancel", WorkID: "work-1", OpID: "op-t-cancel",
		Title: "Cancellable", Goal: "Long work", Harness: "codex",
		WorkerSessionID: "worker-cancel", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-cancel", RunID: "r-c1", OpID: "op-rc1", Harness: "codex",
		WorkingDir: "/repo", NativeID: "thread-c1", IntentHash: "h-c1",
	}); err != nil {
		t.Fatal(err)
	}
	cancelling, err := db.RequestCancelTask(ctx, "task-cancel")
	if err != nil || cancelling.State != TaskRunning || !cancelling.CancelRequested {
		t.Fatalf("running cancel request=%+v err=%v", cancelling, err)
	}
	if err := db.CompleteTaskRun(ctx, "task-cancel", "r-c1", outcome.Completed, "late success"); err != nil {
		t.Fatal(err)
	}
	cancelled, err := db.Task(ctx, "task-cancel")
	if err != nil || cancelled.State != TaskCancelled {
		t.Fatalf("cancelled task after late run completion=%+v err=%v", cancelled, err)
	}

	// Unknown Run after crash recovery -> Task enters needs_reconciliation and blocks blind retry.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-unk", WorkID: "work-1", OpID: "op-t-unk",
		Title: "Crash", Goal: "Interrupted", Harness: "codex",
		WorkerSessionID: "worker-unk", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-unk", RunID: "r-u1", OpID: "op-ru1", Harness: "codex",
		WorkingDir: "/repo", NativeID: "thread-u1", IntentHash: "h-u1",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.RecoverOnStart(ctx); err != nil {
		t.Fatal(err)
	}
	if err := db.RecoverTasksOnStart(ctx); err != nil {
		t.Fatal(err)
	}
	unk, err := db.Task(ctx, "task-unk")
	if err != nil || unk.State != TaskNeedsReconciliation {
		t.Fatalf("recovered unknown task=%+v err=%v", unk, err)
	}
	if err := db.RetryTask(ctx, "task-unk", 1); err == nil {
		t.Fatal("needs_reconciliation task allowed blind retry")
	}
}

func TestFineGrainedInvalidationAndArtifactVerification(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	authRev := seedConfirmedFact(t, db, "work-1", "conv-a", "msg-auth-1", "requirement", "auth_method", "JWT", 0)
	uiRev := seedConfirmedFact(t, db, "work-1", "conv-a", "msg-ui-1", "requirement", "ui_theme", "light", 0)

	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-auth", WorkID: "work-1", OpID: "op-auth",
		Title: "Auth", Goal: "Build auth", Harness: "codex",
		WorkerSessionID: "w-auth", ControllerEpoch: 1,
		InputRefs: []TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: authRev}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-ui", WorkID: "work-1", OpID: "op-ui",
		Title: "UI", Goal: "Build UI", Harness: "codex",
		WorkerSessionID: "w-ui", ControllerEpoch: 1,
		InputRefs: []TaskInputRef{{Kind: "requirement", Key: "ui_theme", FactRevision: uiRev}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-noref", WorkID: "work-1", OpID: "op-noref",
		Title: "NoRef", Goal: "Missing refs", Harness: "codex",
		WorkerSessionID: "w-noref", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}

	// Missing refs reported as Unverified when required (C3.3).
	unverified, err := db.CheckTaskDependencies(ctx, "task-noref", true)
	if err != nil || unverified.Status != DependencyUnverified {
		t.Fatalf("missing refs check=%+v err=%v", unverified, err)
	}

	// Update auth_method -> ONLY task-auth is invalidated; task-ui remains valid!
	_ = seedConfirmedFact(t, db, "work-1", "conv-a", "msg-auth-2", "requirement", "auth_method", "Cookie", authRev)

	authTask, err := db.Task(ctx, "task-auth")
	if err != nil || !authTask.NeedsRevalidation {
		t.Fatalf("auth task should require revalidation: %+v err=%v", authTask, err)
	}
	authCheck, err := db.CheckTaskDependencies(ctx, "task-auth", true)
	if err != nil || authCheck.Status != DependencyStale {
		t.Fatalf("auth dependency check=%+v err=%v, want stale", authCheck, err)
	}
	uiTask, err := db.Task(ctx, "task-ui")
	if err != nil || uiTask.NeedsRevalidation {
		t.Fatalf("unrelated UI task was falsely invalidated: %+v err=%v", uiTask, err)
	}
	uiCheck, err := db.CheckTaskDependencies(ctx, "task-ui", true)
	if err != nil || uiCheck.Status != DependencyValid {
		t.Fatalf("UI dependency check=%+v err=%v, want valid", uiCheck, err)
	}

	// Artifact verification on disk: modified file blocks acceptance.
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-ui", RunID: "r-ui-1", OpID: "op-r-ui-1", Harness: "codex",
		WorkingDir: "/repo", NativeID: "thread-ui", IntentHash: "h-ui",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-ui", "r-ui-1", outcome.Completed, "Built theme.css"); err != nil {
		t.Fatal(err)
	}
	artifactPath := filepath.Join(t.TempDir(), "theme.css")
	initialBytes := []byte("body { background: #fff; }\n")
	if err := os.WriteFile(artifactPath, initialBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(initialBytes)
	digest := hex.EncodeToString(sum[:])
	if _, err := db.RegisterTaskArtifact(ctx, ArtifactSpec{
		ID: "art-1", TaskID: "task-ui", RunID: "r-ui-1", Kind: "file",
		Location: artifactPath, Version: digest,
	}); err != nil {
		t.Fatal(err)
	}
	// Tamper with file before acceptance -> acceptance must fail and flag revalidation.
	if err := os.WriteFile(artifactPath, []byte("corrupted"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := db.AcceptTask(ctx, "task-ui", 1); err == nil {
		t.Fatal("AcceptTask succeeded despite modified file artifact")
	}
	// Restore original file, clear revalidation only via fresh task test to confirm happy path.
	if err := os.WriteFile(artifactPath, initialBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	v, err := db.VerifyTaskArtifact(ctx, "art-1")
	if err != nil || !v.Exists || !v.VersionMatch {
		t.Fatalf("VerifyTaskArtifact restored file=%+v err=%v", v, err)
	}
}
