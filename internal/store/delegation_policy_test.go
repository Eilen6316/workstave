package store

import (
	"context"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestDelegationPolicyEnforcesWorkerPoolAndManualApproval(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWorkWithHarness(ctx, "work-pol", "main-pol", "pi", "/repo"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-pol"); err != nil {
		t.Fatal(err)
	}
	// Restrict workers to [codex, claude-code] and require manual approval before dispatch.
	updated, err := db.SetWorkDelegationPolicy(ctx, "work-pol", []string{"codex", "claude-code"}, "manual")
	if err != nil || updated.DelegationMode != "manual" || len(updated.WorkerHarnesses) != 2 {
		t.Fatalf("SetWorkDelegationPolicy=%+v err=%v", updated, err)
	}

	// Main proposes a disallowed harness ("pi") -> Kernel rejects with disallowed_worker_harness!
	m1, err := db.AcceptUserMessage(ctx, "m1", "conv-a", "Delegate to pi.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-pol"); err != nil || !found {
		t.Fatalf("claim m1 found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "r1", OpID: m1.OpID, WorkID: "work-pol", MainSessionID: "main-pol",
		ConversationID: "conv-a", MailboxSequence: m1.Sequence, SourceMessageID: m1.MessageID,
		Harness: "pi", NativeID: "pi-1", IntentHash: "h1", InputSnapshot: `{"context":{"WorkID":"work-pol","Revision":0}}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "r1", MainCompletion{
		ReplyID: "rep1", Reply: "Trying pi.", Result: "completed",
		Delegations: []TaskDelegationProposal{{ID: "t-bad", Title: "Bad", Goal: "Test", Harness: "pi"}},
	}, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	mb1, err := db.MailboxByMessage(ctx, "m1")
	if err != nil || mb1.Result != "failed" || mb1.ResultDetail != "disallowed_worker_harness" {
		t.Fatalf("disallowed harness mailbox=%+v err=%v", mb1, err)
	}

	// Main proposes an allowed harness ("codex") -> created with approval_pending=true, NOT runnable yet!
	m2, err := db.AcceptUserMessage(ctx, "m2", "conv-a", "Check system info.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-pol"); err != nil || !found {
		t.Fatalf("claim m2 found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "r2", OpID: m2.OpID, WorkID: "work-pol", MainSessionID: "main-pol",
		ConversationID: "conv-a", MailboxSequence: m2.Sequence, SourceMessageID: m2.MessageID,
		Harness: "pi", BindingID: 1, NativeID: "pi-1", IntentHash: "h2", InputSnapshot: `{"context":{"WorkID":"work-pol","Revision":0}}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "r2", MainCompletion{
		ReplyID: "rep2", Reply: "Proposed codex check.", Result: "completed",
		Delegations: []TaskDelegationProposal{{ID: "t-ok", Title: "Check specs", Goal: "Inspect OS", Harness: "codex"}},
	}, outcome.Completed); err != nil {
		t.Fatal(err)
	}

	task, err := db.Task(ctx, "t-ok")
	if err != nil || !task.ApprovalPending || task.State != TaskPending {
		t.Fatalf("manual task=%+v err=%v", task, err)
	}
	if runnable, err := db.RunnableTasks(ctx, "work-pol"); err != nil || len(runnable) != 0 {
		t.Fatalf("unapproved task appeared in RunnableTasks: %+v err=%v", runnable, err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "t-ok", RunID: "r-unapproved", OpID: "op-unapproved", Harness: "codex",
		WorkingDir: "/repo", NativeID: "th-1", IntentHash: "hu",
	}); err == nil {
		t.Fatal("BeginTaskRun dispatched an unapproved task")
	}

	// User approves AND overrides worker harness to claude-code -> now runnable!
	approved, err := db.ApproveTask(ctx, "t-ok", "claude-code", "haiku")
	if err != nil || approved.ApprovalPending || approved.Harness != "claude-code" || approved.Model != "haiku" {
		t.Fatalf("ApproveTask=%+v err=%v", approved, err)
	}
	if runnable, err := db.RunnableTasks(ctx, "work-pol"); err != nil || len(runnable) != 1 || runnable[0].ID != "t-ok" {
		t.Fatalf("approved task not runnable: %+v err=%v", runnable, err)
	}
}
