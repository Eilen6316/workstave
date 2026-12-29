// Package conformance exercises protocol/conformance.json against the Go kernel.
package conformance

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
	"github.com/Eilen6316/workstave/internal/workflow"
)

type scenario struct {
	*testing.T
	id   string
	path string
	db   *store.DB
}

func (s scenario) check(err error) {
	s.Helper()
	if err != nil {
		s.Fatal(err)
	}
}

func (s scenario) require(ok bool) {
	s.Helper()
	if !ok {
		s.Fatal("conformance condition failed:", s.id)
	}
}

// Simulate a competing controller or delayed observation in this temporary DB.
func (s scenario) inject(query string) {
	conn, err := sql.Open("sqlite", s.path)
	s.check(err)
	defer conn.Close()
	res, err := conn.ExecContext(s.Context(), query)
	s.check(err)
	count, err := res.RowsAffected()
	s.check(err)
	s.require(count == 1)
}

func TestProtocol(t *testing.T) {
	raw, err := os.ReadFile("../protocol/conformance.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct{ ID, Given, When, Then string }
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, tc := range cases {
		if seen[tc.ID] || tc.ID == "" || tc.Given == "" || tc.When == "" || tc.Then == "" {
			t.Fatalf("invalid scenario %q", tc.ID)
		}
		seen[tc.ID] = true
		t.Run(tc.ID, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "work.db")
			db, err := store.Open(t.Context(), path)
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			s := scenario{T: t, id: tc.ID, path: path, db: db}
			s.Log(tc.Then)
			s.check(db.CreateWork(t.Context(), "w", "main"))
			s.check(db.CreateConversation(t.Context(), "c", "w"))
			switch tc.ID {
			case "message-replay", "message-conflict":
				s.message()
			case "task-replay", "task-conflict", "cancel", "resume":
				s.transport()
			case "epoch", "atomic-batch", "fact-authority", "approval", "mailbox-result":
				s.main()
			case "candidate", "stale-input", "independent-input", "pause", "join", "artifact", "lost", "resolution", "late-run":
				s.task()
			default:
				t.Fatalf("missing implementation for %s", tc.ID)
			}
		})
	}
	if len(seen) != 20 {
		t.Fatalf("expected 20 distinct scenarios, got %d", len(seen))
	}
}

func (s scenario) message() {
	ctx := s.Context()
	first, err := workflow.Accept(ctx, s.db, "m1", "c", "整理表头")
	s.check(err)
	body := "整理表头"
	if s.id == "message-conflict" {
		body = "更改文件"
	}
	second, err := workflow.Accept(ctx, s.db, "m1", "c", body)
	if s.id == "message-replay" {
		s.check(err)
		s.require(first.OpID == second.OpID && first.Sequence == second.Sequence)
	} else {
		s.require(err != nil)
	}
	state, err := s.db.WorkQueueStatus(ctx, "w")
	s.check(err)
	s.require(state.PendingCount == 1 && state.MainState == "idle")
	item, err := s.db.MailboxByMessage(ctx, "m1")
	s.check(err)
	s.require(item.Body == "整理表头")
}

type scripted struct{ scenario }

func (scripted) Name() string        { return "codex" }
func (scripted) NewNativeID() string { return "test-native" }

func (s scripted) Execute(_ context.Context, _ runner.Request, ack func(string)) (runner.Execution, error) {
	ack("test-native")
	proposal := map[string]any{
		"reply": "ok", "input_assessment": "explicit_requirement",
		"changes": []any{map[string]any{
			"kind": "requirement", "key": "format", "value": "CSV", "status": "confirmed",
			"basis": "explicit_user_statement", "evidence": "CSV", "target": nil,
		}},
	}
	switch s.id {
	case "epoch":
		s.inject("UPDATE works SET controller_epoch=3 WHERE id='w'")
	case "atomic-batch":
		proposal["task_actions"] = []any{map[string]string{"action": "accept", "task_id": "missing"}}
	case "fact-authority", "mailbox-result":
		proposal["input_assessment"] = "question"
	case "approval":
		proposal["delegations"] = []any{map[string]string{"id": "A", "title": "Check", "goal": "Check CSV", "harness": "codex"}}
	}
	raw, err := json.Marshal(proposal)
	return runner.Execution{Outcome: outcome.Completed, Text: string(raw)}, err
}

func (s scenario) main() {
	ctx := s.Context()
	if s.id == "epoch" {
		s.inject("UPDATE works SET controller_epoch=2 WHERE id='w'")
	}
	if s.id == "approval" {
		_, err := s.db.SetWorkDelegationPolicy(ctx, "w", []string{"codex"}, "manual")
		s.check(err)
	}
	_, err := workflow.Accept(ctx, s.db, "m", "c", "CSV")
	s.check(err)
	processErr := workflow.ProcessPending(ctx, s.db, "w", "", func(string) (runner.Harness, error) {
		return scripted{s}, nil
	})
	m, err := s.db.MailboxByMessage(ctx, "m")
	s.check(err)
	if s.id == "approval" {
		s.check(processErr)
		s.require(s.get("A").ApprovalPending && s.get("A").State == store.TaskPending)
		s.require(s.begin("A", "run") != nil)
		return
	}
	s.require(processErr != nil && m.State == "completed" && m.Result == "failed")
	run, found, err := s.db.MainRunForMessage(ctx, "m")
	s.check(err)
	s.require(found && run.Outcome.String == "completed")
	detail := "input_assessment_conflict"
	if s.id == "epoch" {
		detail = "stale_controller_epoch"
	} else if s.id == "atomic-batch" {
		detail = "invalid_task_action"
	}
	if m.ResultDetail != detail {
		s.Fatalf("expected %s, got %s", detail, m.ResultDetail)
	}
	facts, err := s.db.WorkFacts(ctx, "w")
	s.check(err)
	s.require(len(facts) == 0)
}
