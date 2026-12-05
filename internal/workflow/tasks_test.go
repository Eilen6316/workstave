package workflow

import (
	"context"
	"strings"
	"testing"

	"workstave/internal/outcome"
	"workstave/internal/runner"
	"workstave/internal/store"
)

func TestCrossHarnessWorkerDelegationAndJoin(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWorkWithHarness(ctx, "work-1", "main-1", "claude-code", "/repo"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "msg-a", "conv-a", "Authentication must use JWT.\nPrivate chat note: secret-chatter."); err != nil {
		t.Fatal(err)
	}
	if err := db.ApplyUserWorkChanges(ctx, "work-1", "msg-a", []store.WorkChange{{
		Kind: "requirement", Key: "auth_method", Value: "JWT", Status: "confirmed",
		Basis: "explicit_user_statement", Evidence: "Authentication must use JWT.",
	}}); err != nil {
		t.Fatal(err)
	}

	// Main (claude-code) delegates Task A to Codex worker, and Join Task B to Claude worker.
	taskA, created, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-1", TaskID: "task-a", OpID: "op-a",
		Title: "Implement JWT middleware", Goal: "Create JWT verifier",
		AcceptanceCriteria: "go test ./auth passes",
		Harness:            "codex",
		InputRefs:          []store.TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: 1}},
	})
	if err != nil || !created || taskA.State != store.TaskPending {
		t.Fatalf("taskA=%+v created=%t err=%v", taskA, created, err)
	}
	taskB, created, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-1", TaskID: "task-b", OpID: "op-b",
		Title: "Review JWT middleware", Goal: "Audit verifier against requirements",
		Harness:   "claude-code",
		DependsOn: []string{"task-a"},
		InputRefs: []store.TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: 1}},
	})
	if err != nil || !created || taskB.State != store.TaskWaitingDeps {
		t.Fatalf("taskB=%+v created=%t err=%v", taskB, created, err)
	}

	codexWorker := &fakeHarness{
		name: "codex", ackID: "thread-worker-a",
		result: runner.Execution{Outcome: outcome.Completed, Text: "Implemented auth/jwt.go; all tests pass."},
	}
	claudeWorker := &fakeHarness{
		name: "claude-code", nativeID: "native-worker-b", ackID: "native-worker-b",
		result: runner.Execution{Outcome: outcome.Completed, Text: "Audit complete: JWT verifier matches spec."},
	}
	factory := func(name string) (runner.Harness, error) {
		if name == "codex" {
			return codexWorker, nil
		}
		return claudeWorker, nil
	}

	// First batch runs only Task A (Codex); Task B waits on Join.
	if err := ProcessRunnableTasks(ctx, db, "work-1", factory); err != nil {
		t.Fatal(err)
	}
	if codexWorker.callCount != 1 || claudeWorker.callCount != 0 {
		t.Fatalf("first batch calls codex=%d claude=%d, want 1 and 0", codexWorker.callCount, claudeWorker.callCount)
	}
	if !strings.Contains(codexWorker.requests[0].Prompt, "JWT") || strings.Contains(codexWorker.requests[0].Prompt, "secret-chatter") {
		t.Fatalf("Worker A prompt leaked Conversation chatter or missed confirmed fact:\n%s", codexWorker.requests[0].Prompt)
	}
	afterA, err := db.Task(ctx, "task-a")
	if err != nil || afterA.State != store.TaskPendingAcceptance {
		t.Fatalf("taskA after run=%+v err=%v", afterA, err)
	}

	// Accepting Task A unblocks Task B (Join).
	if err := db.AcceptTask(ctx, "task-a", 1); err != nil {
		t.Fatal(err)
	}
	if err := ProcessRunnableTasks(ctx, db, "work-1", factory); err != nil {
		t.Fatal(err)
	}
	if claudeWorker.callCount != 1 {
		t.Fatalf("second batch claude calls=%d, want 1", claudeWorker.callCount)
	}
	if !strings.Contains(claudeWorker.requests[0].Prompt, "Implemented auth/jwt.go") {
		t.Fatalf("Worker B prompt missing upstream Join summary:\n%s", claudeWorker.requests[0].Prompt)
	}
	afterB, err := db.Task(ctx, "task-b")
	if err != nil || afterB.State != store.TaskPendingAcceptance {
		t.Fatalf("taskB after run=%+v err=%v", afterB, err)
	}
}

func TestPausedWorkBlocksWorkerTaskDispatch(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-1", TaskID: "task-1", OpID: "op-1",
		Title: "Paused task", Goal: "Should not run", Harness: "codex",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWorkPaused(ctx, "work-1", true); err != nil {
		t.Fatal(err)
	}
	worker := &fakeHarness{name: "codex", ackID: "thread-1", result: runner.Execution{Outcome: outcome.Completed, Text: "ran"}}
	if err := ProcessRunnableTasks(ctx, db, "work-1", func(string) (runner.Harness, error) { return worker, nil }); err != nil {
		t.Fatal(err)
	}
	if worker.callCount != 0 {
		t.Fatalf("paused Work dispatched worker %d times", worker.callCount)
	}
}
