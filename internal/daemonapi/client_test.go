package daemonapi

import (
	"context"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/store"
)

func TestRuntimeDiscoveryFileRoundTrip(t *testing.T) {
	dir := t.TempDir()
	want := RuntimeInfo{URL: "http://127.0.0.1:43210", Token: "secret-runtime-token", PID: 12345}
	if err := WriteRuntimeInfo(dir, want); err != nil {
		t.Fatal(err)
	}
	got, err := ReadRuntimeInfo(dir)
	if err != nil || got != want {
		t.Fatalf("ReadRuntimeInfo=%+v err=%v, want %+v", got, err, want)
	}
	if err := RemoveRuntimeInfo(dir); err != nil {
		t.Fatal(err)
	}
	if _, err := ReadRuntimeInfo(dir); err == nil {
		t.Fatal("ReadRuntimeInfo succeeded after removal")
	}
}

func TestClientFastPathAndSSEStream(t *testing.T) {
	srv, db, ts := openTestAPI(t)
	ctx := context.Background()
	if err := db.CreateWork(ctx, "work-c", "main-c"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-c"); err != nil {
		t.Fatal(err)
	}

	client := NewClient(RuntimeInfo{URL: ts.URL, Token: srv.Token()})
	if err := client.Health(ctx); err != nil {
		t.Fatal(err)
	}
	accepted, err := client.AcceptMessage(ctx, "conv-a", "msg-1", "Check JWT.")
	if err != nil || accepted.MessageID != "msg-1" {
		t.Fatalf("AcceptMessage=%+v err=%v", accepted, err)
	}

	// Simulate Daemon completing the Main Run asynchronously while client streams SSE.
	go func() {
		time.Sleep(50 * time.Millisecond)
		if _, found, err := db.ClaimNextMailbox(ctx, "work-c"); err != nil || !found {
			return
		}
		if _, err := db.BeginMainRun(ctx, store.MainRunStart{
			RunID: "run-1", OpID: accepted.OpID, WorkID: "work-c", MainSessionID: "main-c",
			ConversationID: "conv-a", MailboxSequence: accepted.Sequence, SourceMessageID: accepted.MessageID,
			Harness: "codex", NativeID: "thread-c", IntentHash: "intent-c", InputSnapshot: `{}`,
		}); err != nil {
			return
		}
		_ = db.CompleteMainRun(ctx, "run-1", store.MainCompletion{
			ReplyID: "reply-1", Reply: "JWT confirmed via SSE.", Result: "completed",
		}, outcome.Completed)
	}()

	streamCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	var seenTypes []string
	if err := client.StreamEvents(streamCtx, "work-c", 0, func(evt store.WorkEvent) bool {
		seenTypes = append(seenTypes, evt.EventType)
		return evt.EventType != "main_run.completed"
	}); err != nil {
		t.Fatalf("StreamEvents err=%v", err)
	}
	if len(seenTypes) == 0 || seenTypes[len(seenTypes)-1] != "main_run.completed" {
		t.Fatalf("SSE seenTypes=%v", seenTypes)
	}

	mbStatus, err := client.MailboxStatus(ctx, "msg-1")
	if err != nil || mbStatus.Item.Result != "completed" || mbStatus.Reply == nil || mbStatus.Reply.Body != "JWT confirmed via SSE." {
		t.Fatalf("MailboxStatus=%+v err=%v", mbStatus, err)
	}

	if err := client.SetPaused(ctx, "work-c", true); err != nil {
		t.Fatal(err)
	}
	ws, err := client.WorkStatus(ctx, "work-c")
	if err != nil || !ws.Paused {
		t.Fatalf("WorkStatus=%+v err=%v", ws, err)
	}

	task, created, err := client.CreateTask(ctx, "work-c", CreateTaskRequest{
		ID: "task-client", OpID: "op-client", Title: "Client task", Goal: "Verify API", Harness: "codex",
	})
	if err != nil || !created || task.ID != "task-client" {
		t.Fatalf("CreateTask=%+v created=%t err=%v", task, created, err)
	}
	detail, err := client.GetTask(ctx, "task-client")
	if err != nil || detail.Task.ID != "task-client" || detail.Dependency.Status != store.DependencyValid {
		t.Fatalf("GetTask=%+v err=%v", detail, err)
	}
	cancelRes, err := client.CancelTask(ctx, "task-client")
	if err != nil || cancelRes.Task.State != store.TaskCancelled {
		t.Fatalf("CancelTask=%+v err=%v", cancelRes, err)
	}
}
