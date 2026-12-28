package store

import (
	"context"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestWorkUsageAggregatesPerHarnessAndTracksUnreportedRuns(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWorkWithHarness(ctx, "work-u", "main-u", "claude-code", "/repo"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-u"); err != nil {
		t.Fatal(err)
	}
	item, err := db.AcceptUserMessage(ctx, "msg-u1", "conv-a", "Use JWT.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-u"); err != nil || !found {
		t.Fatalf("claim found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "r-main", OpID: item.OpID, WorkID: "work-u", MainSessionID: "main-u",
		ConversationID: "conv-a", MailboxSequence: item.Sequence, SourceMessageID: item.MessageID,
		Harness: "claude-code", NativeID: "nat-main", IntentHash: "h-main", InputSnapshot: `{}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunUsage(ctx, "r-main", RunUsage{
		Reported: true, Model: "claude-haiku-4-5", InputTokens: 120, OutputTokens: 45, CacheReadTokens: 1000, CacheWriteTokens: 500, HasCost: true, CostUSD: 0.012,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "r-main", MainCompletion{ReplyID: "rep-1", Reply: "OK", Result: "completed"}, outcome.Completed); err != nil {
		t.Fatal(err)
	}

	// Task 1 on Codex with reported tokens (no cost).
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "t-codex", WorkID: "work-u", OpID: "op-tc", Title: "Codex task", Goal: "Build",
		Harness: "codex", WorkerSessionID: "w-codex", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "t-codex", RunID: "r-codex", OpID: "op-rc", Harness: "codex",
		WorkingDir: "/repo", NativeID: "th-1", IntentHash: "hc",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunUsage(ctx, "r-codex", RunUsage{
		Reported: true, InputTokens: 8000, OutputTokens: 300, CacheReadTokens: 2000,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "t-codex", "r-codex", outcome.Completed, "done"); err != nil {
		t.Fatal(err)
	}

	// Task 2 on Pi without reported usage -> must be counted as unreported, NOT zero cost.
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "t-pi", WorkID: "work-u", OpID: "op-tp", Title: "Pi task", Goal: "Audit",
		Harness: "pi", WorkerSessionID: "w-pi", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "t-pi", RunID: "r-pi", OpID: "op-rp", Harness: "pi",
		WorkingDir: "/repo", NativeID: "pi-1", IntentHash: "hp",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteTaskRun(ctx, "t-pi", "r-pi", outcome.Completed, "audited"); err != nil {
		t.Fatal(err)
	}

	summary, err := db.WorkUsage(ctx, "work-u")
	if err != nil {
		t.Fatal(err)
	}
	if summary.TotalRuns != 3 || summary.ReportedRuns != 2 || summary.UnreportedRuns != 1 {
		t.Fatalf("summary counts=%+v", summary)
	}
	if summary.InputTokens != 8120 || summary.OutputTokens != 345 || summary.CacheReadTokens != 3000 || summary.CacheWriteTokens != 500 || !summary.HasCost {
		t.Fatalf("summary tokens/cost=%+v", summary)
	}
	if len(summary.ByHarness) != 3 {
		t.Fatalf("ByHarness len=%d, want 3 (%+v)", len(summary.ByHarness), summary.ByHarness)
	}

	codexTask, err := db.Task(ctx, "t-codex")
	if err != nil || !codexTask.Usage.Reported || codexTask.Usage.InputTokens != 8000 || codexTask.RunCount != 1 {
		t.Fatalf("codexTask usage=%+v err=%v", codexTask, err)
	}
	piTask, err := db.Task(ctx, "t-pi")
	if err != nil || piTask.Usage.Reported || piTask.RunCount != 1 {
		t.Fatalf("piTask should have Usage.Reported=false: %+v err=%v", piTask, err)
	}
}

func TestDirectUserFactEditCreatesVersionHistoryAndInvalidatesTask(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-f", "main-f"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-f"); err != nil {
		t.Fatal(err)
	}
	f1, err := db.ApplyDirectUserFact(ctx, "work-f", "conv-a", "requirement", "auth_method", "JWT", "confirmed", 0)
	if err != nil || f1.Revision != 1 || f1.Value != "JWT" {
		t.Fatalf("f1=%+v err=%v", f1, err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "t-auth", WorkID: "work-f", OpID: "op-ta", Title: "Auth", Goal: "Build auth",
		Harness: "codex", WorkerSessionID: "w-auth", ControllerEpoch: 1,
		InputRefs: []TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: f1.Revision}},
	}); err != nil {
		t.Fatal(err)
	}
	f2, err := db.ApplyDirectUserFact(ctx, "work-f", "conv-a", "requirement", "auth_method", "Cookie", "confirmed", f1.Revision)
	if err != nil || f2.Revision != 2 || f2.Value != "Cookie" {
		t.Fatalf("f2=%+v err=%v", f2, err)
	}
	history, err := db.WorkFactHistory(ctx, "work-f", "requirement", "auth_method")
	if err != nil || len(history) != 2 || history[0].Status != "superseded" || history[1].Status != "confirmed" {
		t.Fatalf("history=%+v err=%v", history, err)
	}
	task, err := db.Task(ctx, "t-auth")
	if err != nil || !task.NeedsRevalidation {
		t.Fatalf("direct fact revision did not flag dependent task for revalidation: %+v err=%v", task, err)
	}
}
