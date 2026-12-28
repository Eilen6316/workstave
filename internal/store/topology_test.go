package store

import (
	"context"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestWorkTopologyCapturesConversationsMainAndWorkerSessions(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWorkWithHarness(ctx, "work-topo", "main-topo", "claude-code", "/repo"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWorkMainModel(ctx, "work-topo", "opus"); err != nil {
		t.Fatal(err)
	}
	for _, cid := range []string{"conv-req", "conv-dev"} {
		if err := db.CreateConversation(ctx, cid, "work-topo"); err != nil {
			t.Fatal(err)
		}
	}
	item, err := db.AcceptUserMessage(ctx, "m1", "conv-req", "Use JWT.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-topo"); err != nil || !found {
		t.Fatalf("claim found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "r-main", OpID: item.OpID, WorkID: "work-topo", MainSessionID: "main-topo",
		ConversationID: "conv-req", MailboxSequence: item.Sequence, SourceMessageID: item.MessageID,
		Harness: "claude-code", NativeID: "claude-native-1", IntentHash: "h-m", InputSnapshot: `{"context":{"WorkID":"work-topo","Revision":0}}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunUsage(ctx, "r-main", RunUsage{Reported: true, Model: "claude-opus-5-5", InputTokens: 500, OutputTokens: 120}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "r-main", MainCompletion{
		ReplyID: "rep-1", Reply: "Recorded JWT.", ConversationTitle: "JWT 认证方案", Result: "completed",
		Changes: []WorkChange{{Kind: "requirement", Key: "auth_method", Value: "JWT", Status: "confirmed", Basis: "explicit_user_statement", Evidence: "Use JWT."}},
	}, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	titledConv, err := db.Conversation(ctx, "conv-req")
	if err != nil || titledConv.Title != "JWT 认证方案" {
		t.Fatalf("Conversation auto-title=%q err=%v, want %q", titledConv.Title, err, "JWT 认证方案")
	}

	// Two cross-harness tasks with a Join dependency.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-codex", WorkID: "work-topo", OpID: "op-t1", Title: "Implement JWT", Goal: "Build",
		Harness: "codex", Model: "gpt-6.2-sol", WorkerSessionID: "worker-codex", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "task-pi", WorkID: "work-topo", OpID: "op-t2", Title: "Audit JWT", Goal: "Audit",
		Harness: "pi", WorkerSessionID: "worker-pi", ControllerEpoch: 1, DependsOn: []string{"task-codex"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "task-codex", RunID: "r-codex", OpID: "op-rc", Harness: "codex",
		WorkingDir: "/repo", NativeID: "codex-thread-9", IntentHash: "hc",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunUsage(ctx, "r-codex", RunUsage{Reported: true, InputTokens: 2000, OutputTokens: 300}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "task-codex", "r-codex", outcome.Completed, "Done."); err != nil {
		t.Fatal(err)
	}

	topo, err := db.WorkTopology(ctx, "work-topo")
	if err != nil {
		t.Fatal(err)
	}
	if topo.MainSession.SessionID != "main-topo" || topo.MainSession.ActiveNativeID != "claude-native-1" || topo.MainSession.RunCount != 1 || topo.MainSession.Usage.InputTokens != 500 {
		t.Fatalf("MainSession=%+v", topo.MainSession)
	}
	if topo.ConfirmedFacts != 1 || len(topo.Conversations) != 2 || len(topo.Workers) != 2 {
		t.Fatalf("topology summary=%+v", topo)
	}
	if topo.Workers[0].ActiveNativeID != "codex-thread-9" || topo.Workers[0].Usage.InputTokens != 2000 || topo.Workers[0].Model != "gpt-6.2-sol" {
		t.Fatalf("worker[0]=%+v", topo.Workers[0])
	}
	if topo.Workers[1].State != TaskWaitingDeps || len(topo.Workers[1].DependsOn) != 1 || topo.Workers[1].DependsOn[0] != "task-codex" {
		t.Fatalf("worker[1]=%+v", topo.Workers[1])
	}

	// Safe-point Main Harness switch succeeds when idle, bumps epoch, and deactivates prior binding.
	switched, err := db.SwitchWorkMainHarness(ctx, "work-topo", "pi", "tokenflux/gemini-4-neon")
	if err != nil {
		t.Fatalf("SwitchWorkMainHarness failed at safe point: %v", err)
	}
	if switched.MainHarness != "pi" || switched.MainModel != "tokenflux/gemini-4-neon" || switched.ControllerEpoch != 2 {
		t.Fatalf("switched Work=%+v", switched)
	}
	if _, err := db.ActiveBinding(ctx, "main-topo"); err == nil {
		t.Fatal("previous Main binding remained active after Harness switch")
	}

	// Switching while a Main Run is processing must be rejected.
	item2, err := db.AcceptUserMessage(ctx, "m2", "conv-dev", "Continue on Pi.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if item2.Harness != "pi" {
		t.Fatalf("new message harness=%q, want pi", item2.Harness)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-topo"); err != nil || !found {
		t.Fatalf("claim m2 found=%t err=%v", found, err)
	}
	if _, err := db.SwitchWorkMainHarness(ctx, "work-topo", "codex", ""); err == nil {
		t.Fatal("Main Harness switch succeeded while Mailbox was processing")
	}
}
