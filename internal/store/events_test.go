package store

import (
	"context"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestWorkEventsAndQueueStatusTrackLifecycle(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWorkWithHarness(ctx, "work-1", "main-1", "codex", "/work"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	status, err := db.WorkQueueStatus(ctx, "work-1")
	if err != nil || status.MainState != "idle" || status.PendingCount != 0 || status.Paused {
		t.Fatalf("initial status=%+v err=%v", status, err)
	}

	first, err := db.AcceptUserMessage(ctx, "msg-1", "conv-a", "First input.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptUserMessage(ctx, "msg-2", "conv-a", "Second input.", nil); err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-1"); err != nil || !found {
		t.Fatalf("claim first found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "run-1", OpID: first.OpID, WorkID: "work-1", MainSessionID: "main-1",
		ConversationID: "conv-a", MailboxSequence: first.Sequence, SourceMessageID: first.MessageID,
		Harness: "codex", NativeID: "thread-1", IntentHash: "intent-1", InputSnapshot: `{"context":{"WorkID":"work-1","Revision":0}}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWorkPaused(ctx, "work-1", true); err != nil {
		t.Fatal(err)
	}

	activeStatus, err := db.WorkQueueStatus(ctx, "work-1")
	if err != nil {
		t.Fatal(err)
	}
	if activeStatus.MainState != "processing" || !activeStatus.Paused || activeStatus.PendingCount != 1 || activeStatus.ActiveItem == nil || activeStatus.ActiveItem.MessageID != "msg-1" || activeStatus.ActiveItem.RunID != "run-1" {
		t.Fatalf("processing status=%+v", activeStatus)
	}

	if err := db.CompleteMainRun(ctx, "run-1", MainCompletion{
		ReplyID: "reply-1", Reply: "Done.", Result: "completed",
	}, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	events, err := db.WorkEvents(ctx, "work-1", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	wantTypes := []string{"mailbox.accepted", "mailbox.accepted", "mailbox.processing", "work.paused", "main_run.completed"}
	if len(events) != len(wantTypes) {
		t.Fatalf("events len=%d, want %d (%+v)", len(events), len(wantTypes), events)
	}
	for i, want := range wantTypes {
		if events[i].EventType != want {
			t.Fatalf("event[%d] type=%q, want %q", i, events[i].EventType, want)
		}
	}

	// Cursor pagination returns strictly newer events.
	afterCursor := events[2].Cursor
	tail, err := db.WorkEvents(ctx, "work-1", afterCursor, 50)
	if err != nil || len(tail) != 2 || tail[0].EventType != "work.paused" || tail[1].EventType != "main_run.completed" {
		t.Fatalf("tail events=%+v err=%v", tail, err)
	}
}

func TestWorkQueueStatusReportsBlockedUnknown(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	item, err := db.AcceptUserMessage(ctx, "msg-1", "conv-a", "Trigger unknown.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-1"); err != nil || !found {
		t.Fatalf("claim found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "run-1", OpID: item.OpID, WorkID: "work-1", MainSessionID: "main-1",
		ConversationID: "conv-a", MailboxSequence: item.Sequence, SourceMessageID: item.MessageID,
		Harness: "codex", NativeID: "thread-1", IntentHash: "intent-1", InputSnapshot: `{}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "run-1", MainCompletion{}, outcome.Unknown); err != nil {
		t.Fatal(err)
	}
	status, err := db.WorkQueueStatus(ctx, "work-1")
	if err != nil || status.MainState != "blocked_unknown" || status.UnresolvedRunCount != 1 {
		t.Fatalf("unknown status=%+v err=%v", status, err)
	}
}
