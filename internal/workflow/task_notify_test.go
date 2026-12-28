package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
)

func TestWorkerCompletionWakesMainToAcceptAndUnblockJoin(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWorkWithHarness(ctx, "work-loop", "main-loop", "claude-code", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-loop"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "msg-user-1", "conv-a", "Delegate spec drafting to Codex and follow up with review."); err != nil {
		t.Fatal(err)
	}

	mainTurn := 0
	var reviewPrompt string
	mainHarness := &callbackHarness{
		name: "claude-code",
		fn: func(ctx context.Context, req runner.Request, onAck func(string)) (runner.Execution, error) {
			mainTurn++
			onAck("claude-main-1")
			if mainTurn == 1 {
				resp, _ := json.Marshal(map[string]any{
					"reply":              "Delegated spec drafting to Codex and queued downstream review.",
					"conversation_title": "Spec Delegation",
					"changes":            []any{},
					"input_assessment":   "other",
					"delegations": []map[string]any{
						{
							"id":                  "task-spec",
							"title":               "Draft spec",
							"goal":                "Write TSV header spec",
							"acceptance_criteria": "Must specify TSV headers",
							"harness":             "codex",
							"depends_on":          []string{},
							"input_refs":          []any{},
						},
						{
							"id":                  "task-audit",
							"title":               "Audit spec",
							"goal":                "Review drafted spec",
							"acceptance_criteria": "No gaps",
							"harness":             "codex",
							"depends_on":          []string{"task-spec"},
							"input_refs":          []any{},
						},
					},
					"task_actions": []any{},
				})
				return runner.Execution{Outcome: outcome.Completed, Text: string(resp)}, nil
			}
			// Second turn: Main woke up from worker_event and accepts task-spec.
			reviewPrompt = req.Prompt
			resp, _ := json.Marshal(map[string]any{
				"reply":              "Accepted Draft spec (task-spec); downstream Audit spec is now unblocked.",
				"conversation_title": "",
				"changes":            []any{},
				"input_assessment":   "other",
				"delegations":        []any{},
				"task_actions": []map[string]any{
					{"action": "accept", "task_id": "task-spec"},
				},
			})
			return runner.Execution{Outcome: outcome.Completed, Text: string(resp)}, nil
		},
	}

	codexWorker := &callbackHarness{
		name: "codex",
		fn: func(ctx context.Context, req runner.Request, onAck func(string)) (runner.Execution, error) {
			onAck("codex-worker-1")
			return runner.Execution{Outcome: outcome.Completed, Text: "TSV headers: id\\ttitle\\tstatus"}, nil
		},
	}

	factory := func(name string) (runner.Harness, error) {
		if name == "claude-code" {
			return mainHarness, nil
		}
		return codexWorker, nil
	}

	// Turn 1: Main delegates task-spec and join task-audit.
	if err := ProcessPending(ctx, db, "work-loop", "", factory); err != nil {
		t.Fatal(err)
	}
	// Run Worker for task-spec.
	if _, err := RunTask(ctx, db, "task-spec", factory); err != nil {
		t.Fatal(err)
	}
	afterWorker, err := db.Task(ctx, "task-spec")
	if err != nil || afterWorker.State != store.TaskPendingAcceptance {
		t.Fatalf("task-spec after worker=%+v err=%v", afterWorker, err)
	}

	// Notify Main of task-spec completion and process Mailbox.
	item, enqueued, err := NotifyMainOfTaskCompletion(ctx, db, afterWorker.ID, afterWorker.CurrentRunID)
	if err != nil || !enqueued || item.SourceKind != "worker_event" {
		t.Fatalf("NotifyMainOfTaskCompletion=(%+v,%v,%v)", item, enqueued, err)
	}
	if err := ProcessPending(ctx, db, "work-loop", "", factory); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(reviewPrompt, "Kernel Worker completion event") || !strings.Contains(reviewPrompt, "task-spec") {
		t.Fatalf("expected review prompt to describe Kernel Worker completion event:\n%s", reviewPrompt)
	}

	// Kernel accepted task-spec and automatically promoted Join task-audit to pending!
	specFinal, err := db.Task(ctx, "task-spec")
	if err != nil || specFinal.State != store.TaskCompleted {
		t.Fatalf("task-spec final=%+v err=%v, want completed", specFinal, err)
	}
	auditAfter, err := db.Task(ctx, "task-audit")
	if err != nil || auditAfter.State != store.TaskPending {
		t.Fatalf("task-audit after accept=%+v err=%v, want pending", auditAfter, err)
	}

	// Conversation A has the worker_event notice + Main's progress reply.
	msgs, err := db.ConversationMessages(ctx, "conv-a")
	if err != nil {
		t.Fatal(err)
	}
	if len(msgs) != 4 {
		t.Fatalf("expected 4 messages in conv-a (user, reply, worker_event, review reply), got %d", len(msgs))
	}
	if msgs[2].SourceKind != "worker_event" {
		t.Fatalf("msgs[2].SourceKind=%q, want worker_event", msgs[2].SourceKind)
	}
	if !strings.Contains(msgs[3].Body, "Accepted Draft spec") {
		t.Fatalf("msgs[3].Body=%q, want acceptance summary", msgs[3].Body)
	}
}
