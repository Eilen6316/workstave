package store

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestEnqueueTaskCompletionReviewIdempotencyAndFilters(t *testing.T) {
	ctx := context.Background()
	db, err := Open(ctx, filepath.Join(t.TempDir(), "notify.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()

	if err := db.CreateWorkWithHarness(ctx, "w-notify", "main-n", "claude-code", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "w-notify"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptUserMessage(ctx, "msg-origin", "conv-a", "Delegate spec draft.", nil); err != nil {
		t.Fatal(err)
	}

	// Task with originating message finishes in pending_acceptance.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-1", WorkID: "w-notify", OpID: "op-t1", Title: "Draft spec", Goal: "Write spec",
		AcceptanceCriteria: "Includes header columns", Harness: "codex", WorkerSessionID: "ws-1",
		ControllerEpoch: 1, SourceMessageID: "msg-origin",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-1", RunID: "r-1", OpID: "op-r1", Harness: "codex", WorkingDir: t.TempDir(), IntentHash: "ih-1",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-1", "r-1", outcome.Completed, "Spec drafted with TSV columns."); err != nil {
		t.Fatal(err)
	}

	item1, enqueued1, err := db.EnqueueTaskCompletionReview(ctx, "task-1", "r-1")
	if err != nil || !enqueued1 {
		t.Fatalf("first EnqueueTaskCompletionReview=(%+v,%v,%v), want enqueued=true", item1, enqueued1, err)
	}
	if item1.ConversationID != "conv-a" || item1.SourceKind != "worker_event" || !strings.Contains(item1.Body, "Draft spec") {
		t.Fatalf("unexpected review item: %+v", item1)
	}

	// Repeated call for same (taskID, runID) is idempotent.
	item2, enqueued2, err := db.EnqueueTaskCompletionReview(ctx, "task-1", "r-1")
	if err != nil || enqueued2 || item2.Sequence != item1.Sequence {
		t.Fatalf("second EnqueueTaskCompletionReview=(%+v,%v,%v), want enqueued=false seq=%d", item2, enqueued2, err, item1.Sequence)
	}

	// Standalone task with empty SourceMessageID is skipped cleanly.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-standalone", WorkID: "w-notify", OpID: "op-t2", Title: "Direct task", Goal: "Run direct task",
		Harness: "codex", WorkerSessionID: "ws-2", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-standalone", RunID: "r-2", OpID: "op-r2", Harness: "codex", WorkingDir: t.TempDir(), IntentHash: "ih-2",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-standalone", "r-2", outcome.Completed, "Done"); err != nil {
		t.Fatal(err)
	}
	_, enqueuedStandalone, err := db.EnqueueTaskCompletionReview(ctx, "task-standalone", "r-2")
	if err != nil || enqueuedStandalone {
		t.Fatalf("standalone EnqueueTaskCompletionReview=(%v,%v), want (false,nil)", enqueuedStandalone, err)
	}

	// Cancelled task is not enqueued for review.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-cancelled", WorkID: "w-notify", OpID: "op-t3", Title: "Cancelled", Goal: "Stop me",
		Harness: "codex", WorkerSessionID: "ws-3", ControllerEpoch: 1, SourceMessageID: "msg-origin",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.RequestCancelTask(ctx, "task-cancelled"); err != nil {
		t.Fatal(err)
	}
	_, enqueuedCancelled, err := db.EnqueueTaskCompletionReview(ctx, "task-cancelled", "r-3")
	if err != nil || enqueuedCancelled {
		t.Fatalf("cancelled EnqueueTaskCompletionReview=(%v,%v), want (false,nil)", enqueuedCancelled, err)
	}
}
