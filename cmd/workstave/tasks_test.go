package main

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"workstave/internal/daemonapi"
	"workstave/internal/outcome"
	"workstave/internal/store"
)

func TestCLIStatusEventsAndTasks(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workstave.db")
	if code := run([]string{"work", "create", "-id", "work-1", "-harness", "claude", "-db", path}); code != 0 {
		t.Fatalf("work create exit=%d", code)
	}
	if code := run([]string{"conversation", "create", "-work", "work-1", "-id", "conv-a", "-db", path}); code != 0 {
		t.Fatalf("conversation create exit=%d", code)
	}
	if code := run([]string{"status", "-work", "work-1", "-db", path}); code != 0 {
		t.Fatalf("status exit=%d", code)
	}
	if code := run([]string{"task", "create", "-work", "work-1", "-id", "task-1", "-op", "op-1", "-title", "Build auth", "-goal", "Implement JWT", "-harness", "codex", "-db", path}); code != 0 {
		t.Fatalf("task create exit=%d", code)
	}
	if code := run([]string{"task", "list", "-work", "work-1", "-db", path}); code != 0 {
		t.Fatalf("task list exit=%d", code)
	}
	if code := run([]string{"task", "show", "-id", "task-1", "-db", path}); code != 0 {
		t.Fatalf("task show exit=%d", code)
	}
	if code := run([]string{"events", "-work", "work-1", "-db", path}); code != 0 {
		t.Fatalf("events exit=%d", code)
	}
	if code := run([]string{"task", "cancel", "-id", "task-1", "-db", path}); code != 0 {
		t.Fatalf("task cancel exit=%d", code)
	}
}

func TestCLIUsesRunningDaemonHTTPAndSSE(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "workstave.db")
	db, closeDB, err := openDB(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(closeDB)
	if err := db.CreateWork(ctx, "work-api", "main-api"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-api", "work-api"); err != nil {
		t.Fatal(err)
	}

	srv, err := daemonapi.New(db, "")
	if err != nil {
		t.Fatal(err)
	}
	var cancelledID string
	srv.SetTaskCanceller(func(taskID string) bool {
		cancelledID = taskID
		return true
	})
	ln, err := daemonapi.ListenLoopback("127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	if err := daemonapi.WriteRuntimeInfo(dir, daemonapi.RuntimeInfo{
		URL:   "http://" + ln.Addr().String(),
		Token: srv.Token(),
		PID:   1,
	}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = daemonapi.RemoveRuntimeInfo(dir) })
	doneSrv := make(chan error, 1)
	go func() { doneSrv <- srv.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		<-doneSrv
	})

	// CLI status, pause, task create, task cancel all route through the Daemon HTTP API.
	if code := run([]string{"status", "-work", "work-api", "-db", dbPath}); code != 0 {
		t.Fatalf("status via Daemon API exit=%d", code)
	}
	if code := run([]string{"pause", "-work", "work-api", "-db", dbPath}); code != 0 {
		t.Fatalf("pause via Daemon API exit=%d", code)
	}
	if code := run([]string{"task", "create", "-work", "work-api", "-id", "task-api", "-op", "op-api", "-title", "API Task", "-goal", "Test live cancel", "-harness", "codex", "-db", dbPath}); code != 0 {
		t.Fatalf("task create via Daemon API exit=%d", code)
	}
	if code := run([]string{"task", "cancel", "-id", "task-api", "-db", dbPath}); code != 0 {
		t.Fatalf("task cancel via Daemon API exit=%d", code)
	}
	if cancelledID != "task-api" {
		t.Fatalf("Daemon canceller did not receive task-api: got %q", cancelledID)
	}

	// ask -wait routes through SSE without touching SQLite directly.
	askDone := make(chan int, 1)
	go func() {
		askDone <- cmdAskContext(ctx, []string{"-wait", "-conversation", "conv-api", "-message", "msg-sse", "-prompt", "Wait via SSE.", "-db", dbPath})
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		item, err := db.MailboxByMessage(ctx, "msg-sse")
		if err == nil {
			if _, found, err := db.ClaimNextMailbox(ctx, "work-api"); err != nil || !found {
				t.Fatalf("claim msg-sse found=%t err=%v", found, err)
			}
			if _, err := db.BeginMainRun(ctx, store.MainRunStart{
				RunID: "run-sse", OpID: item.OpID, WorkID: "work-api", MainSessionID: "main-api",
				ConversationID: "conv-api", MailboxSequence: item.Sequence, SourceMessageID: item.MessageID,
				Harness: "codex", NativeID: "thread-sse", IntentHash: "intent-sse", InputSnapshot: `{}`,
			}); err != nil {
				// Unpause work-api first since we paused it above!
				_ = db.SetWorkPaused(ctx, "work-api", false)
				if _, err := db.BeginMainRun(ctx, store.MainRunStart{
					RunID: "run-sse", OpID: item.OpID, WorkID: "work-api", MainSessionID: "main-api",
					ConversationID: "conv-api", MailboxSequence: item.Sequence, SourceMessageID: item.MessageID,
					Harness: "codex", NativeID: "thread-sse", IntentHash: "intent-sse", InputSnapshot: `{}`,
				}); err != nil {
					t.Fatal(err)
				}
			}
			if err := db.CompleteMainRun(ctx, "run-sse", store.MainCompletion{
				ReplyID: "reply-sse", Reply: "Delivered over SSE.", Result: "completed",
			}, outcome.Completed); err != nil {
				t.Fatal(err)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("ask -wait did not submit message via Daemon API: %v", err)
		}
		time.Sleep(15 * time.Millisecond)
	}
	select {
	case code := <-askDone:
		if code != 0 {
			t.Fatalf("ask -wait over SSE exit=%d, want 0", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("ask -wait over SSE timed out")
	}
}
