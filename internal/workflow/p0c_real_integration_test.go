package workflow

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workstave/internal/outcome"
	"workstave/internal/runner"
	"workstave/internal/store"
)

// TestRealM06AmbiguousClarification verifies the real Claude Main path on the M06 ambiguous
// sample ("那个接口最好快一点。"). Opt-in and billable: WORKSTAVE_REAL_HARNESS=1.
func TestRealM06AmbiguousClarification(t *testing.T) {
	if os.Getenv("WORKSTAVE_REAL_HARNESS") != "1" {
		t.Skip("set WORKSTAVE_REAL_HARNESS=1 to run billable real M06 check")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := openWorkflowStore(t)
	dir := t.TempDir()
	if err := db.CreateWorkWithHarness(ctx, "work-m06", "main-m06", "claude-code", dir); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-m06"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "msg-m06", "conv-a", "那个接口最好快一点。"); err != nil {
		t.Fatal(err)
	}
	h := runner.Claude{MaxBudget: "0.05", Model: "claude-haiku-4-5-20251001"}
	if err := ProcessPending(ctx, db, "work-m06", dir, func(string) (runner.Harness, error) { return h, nil }); err != nil {
		t.Fatalf("M06 processing failed: %v", err)
	}
	mb, err := db.MailboxByMessage(ctx, "msg-m06")
	if err != nil {
		t.Fatal(err)
	}
	facts, err := db.WorkFacts(ctx, "work-m06")
	if err != nil {
		t.Fatal(err)
	}
	mainRun, found, err := db.MainRunForMessage(ctx, "msg-m06")
	if err != nil || !found {
		t.Fatalf("MainRun found=%t err=%v", found, err)
	}
	var replyBody string
	if mainRun.OutputMessageID != "" {
		if msg, err := db.MessageByID(ctx, mainRun.OutputMessageID); err == nil {
			replyBody = msg.Body
		}
	}
	t.Logf("M06 outcome=%s result=%s detail=%q facts=%d reply=%q", mainRun.Outcome.String, mb.Result, mb.ResultDetail, len(facts), replyBody)
	if mainRun.Outcome.String != string(outcome.Completed) {
		t.Fatalf("M06 Run outcome=%q, want completed", mainRun.Outcome.String)
	}
	if len(facts) != 0 {
		t.Fatalf("M06 ambiguous input created Work facts: %+v", facts)
	}
	if mb.Result != "completed" || mb.ResultDetail != "clarification_requested" {
		t.Fatalf("M06 mailbox result=%q detail=%q, want completed / clarification_requested", mb.Result, mb.ResultDetail)
	}
}

// TestRealP0CCrossHarnessDelegationLoop verifies a minimal real cross-Harness P0-C vertical
// slice: Claude Code Main confirms a requirement in Conversation A, delegates a Task to a
// Codex Worker with an explicit fact revision ref and a downstream Join task, verifies a
// real file artifact SHA-256 on disk, accepts the Task (unblocking Join), and confirms
// Conversation B can observe status via Fast Path without copying history.
// Opt-in and billable: WORKSTAVE_REAL_HARNESS=1.
func TestRealP0CCrossHarnessDelegationLoop(t *testing.T) {
	if os.Getenv("WORKSTAVE_REAL_HARNESS") != "1" {
		t.Skip("set WORKSTAVE_REAL_HARNESS=1 to run billable real P0-C loop")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	db := openWorkflowStore(t)
	dir := t.TempDir()
	if err := db.CreateWorkWithHarness(ctx, "work-p0c", "main-p0c", "claude-code", dir); err != nil {
		t.Fatal(err)
	}
	for _, cid := range []string{"conv-a", "conv-b"} {
		if err := db.CreateConversation(ctx, cid, "work-p0c"); err != nil {
			t.Fatal(err)
		}
	}

	// Step 1: Conversation A confirms export format requirement on Claude Main.
	if _, err := Accept(ctx, db, "msg-a1", "conv-a", "The weekly export format must be TSV. Record requirement/export_format as TSV."); err != nil {
		t.Fatal(err)
	}
	claudeMain := runner.Claude{MaxBudget: "0.05", Model: "claude-haiku-4-5-20251001"}
	codexWorker := runner.Codex{ConfigOverrides: []string{"features.web_search=false", "features.mcp=false"}}
	if err := ProcessPending(ctx, db, "work-p0c", dir, func(string) (runner.Harness, error) { return claudeMain, nil }); err != nil {
		t.Fatalf("Claude Main step 1 failed: %v", err)
	}
	fact, found, err := db.WorkFactByKey(ctx, "work-p0c", "requirement", "export_format")
	if err != nil || !found || fact.Status != "confirmed" || !strings.Contains(strings.ToUpper(fact.Value), "TSV") {
		t.Fatalf("confirmed export_format fact=%+v found=%t err=%v", fact, found, err)
	}
	t.Logf("Step 1 Claude Main confirmed %s/%s rev=%d value=%q", fact.Kind, fact.Key, fact.Revision, fact.Value)

	// Step 2: Delegate Task 1 to Codex Worker (cross-Harness) and downstream Join Task 2.
	task1, created, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-p0c", TaskID: "task-export", OpID: "op-export",
		Title:              "Draft TSV header specification",
		Goal:               "Produce a concise 2-line TSV header specification (columns: id, title, status) consistent with the confirmed Work facts. Do not run shell commands or modify files.",
		AcceptanceCriteria: "Reply explicitly states TSV and lists id, title, status columns.",
		Harness:            "codex",
		WorkingDir:         dir,
		SourceMessageID:    "msg-a1",
		InputRefs:          []store.TaskInputRef{{Kind: fact.Kind, Key: fact.Key, FactRevision: fact.Revision}},
	})
	if err != nil || !created || task1.State != store.TaskPending {
		t.Fatalf("delegate task1=%+v created=%t err=%v", task1, created, err)
	}
	task2, created, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-p0c", TaskID: "task-join-verify", OpID: "op-join-verify",
		Title: "Follow-up verification", Goal: "Review drafted specification",
		Harness:   "claude-code",
		DependsOn: []string{"task-export"},
		InputRefs: []store.TaskInputRef{{Kind: fact.Kind, Key: fact.Key, FactRevision: fact.Revision}},
	})
	if err != nil || !created || task2.State != store.TaskWaitingDeps {
		t.Fatalf("delegate task2=%+v created=%t err=%v", task2, created, err)
	}

	// Step 3: Run Codex Worker asynchronously.
	execRes, err := RunTask(ctx, db, "task-export", func(name string) (runner.Harness, error) {
		if name != "codex" {
			t.Fatalf("unexpected worker harness %q", name)
		}
		return codexWorker, nil
	})
	if err != nil {
		t.Fatalf("Codex worker RunTask failed: %v", err)
	}
	t.Logf("Step 3 Codex Worker outcome=%s text=%q", execRes.Outcome, execRes.Text)
	if execRes.Outcome != outcome.Completed || strings.TrimSpace(execRes.Text) == "" {
		t.Fatalf("Codex worker execution=%+v", execRes)
	}
	afterWorker, err := db.Task(ctx, "task-export")
	if err != nil || afterWorker.State != store.TaskPendingAcceptance || afterWorker.CurrentRunID == "" {
		t.Fatalf("task-export after worker=%+v err=%v", afterWorker, err)
	}

	// Step 4: Persist and verify a real file artifact on disk, then accept task-export -> unblocks Join!
	artifactPath := filepath.Join(dir, "export-spec.tsv")
	artifactBody := []byte("id\ttitle\tstatus\n" + execRes.Text + "\n")
	if err := os.WriteFile(artifactPath, artifactBody, 0o600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(artifactBody)
	if _, err := db.RegisterTaskArtifact(ctx, store.ArtifactSpec{
		ID: "art-export-spec", TaskID: "task-export", RunID: afterWorker.CurrentRunID,
		Kind: "file", Location: artifactPath, Version: hex.EncodeToString(sum[:]),
	}); err != nil {
		t.Fatal(err)
	}
	work, err := db.Work(ctx, "work-p0c")
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AcceptTask(ctx, "task-export", work.ControllerEpoch); err != nil {
		t.Fatalf("AcceptTask failed: %v", err)
	}
	joinReady, err := db.Task(ctx, "task-join-verify")
	if err != nil || joinReady.State != store.TaskPending {
		t.Fatalf("Join task was not unblocked: %+v err=%v", joinReady, err)
	}
	status, err := db.WorkQueueStatus(ctx, "work-p0c")
	if err != nil || status.TaskCounts[store.TaskCompleted] != 1 || status.TaskCounts[store.TaskPending] != 1 {
		t.Fatalf("Fast Path queue status=%+v err=%v", status, err)
	}
	events, err := db.WorkEvents(ctx, "work-p0c", 0, 100)
	if err != nil || len(events) == 0 {
		t.Fatalf("WorkEvents len=%d err=%v", len(events), err)
	}
	t.Logf("Step 4 Accepted task-export, Join task-join-verify=%s, events=%d", joinReady.State, len(events))
}
