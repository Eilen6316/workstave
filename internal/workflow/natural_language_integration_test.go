package workflow

import (
	"context"
	"encoding/json"
	"os"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/redact"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
)

// TestRealNaturalLanguageSharedWork checks source, version, ownership and binding invariants
// through ordinary messages. Logged fact values and free-form replies require semantic review.
// Each Harness makes up to five billable calls with the user's provider configuration.
func TestRealNaturalLanguageSharedWork(t *testing.T) {
	if os.Getenv("WORKSTAVE_REAL_HARNESS") != "1" {
		t.Skip("set WORKSTAVE_REAL_HARNESS=1 to run the billable natural-language shared-Work experiment")
	}
	for _, h := range []runner.Harness{
		runner.Claude{MaxBudget: "0.05", Model: "claude-haiku-4-5-20251001"},
		runner.Codex{},
	} {
		t.Run(h.Name(), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
			defer cancel()
			db := openWorkflowStore(t)
			dir := t.TempDir()
			if err := db.CreateWorkWithHarness(ctx, "natural-work", "natural-main", h.Name(), dir); err != nil {
				t.Fatal(err)
			}
			for _, conversation := range []string{"conversation-a", "conversation-b"} {
				if err := db.CreateConversation(ctx, conversation, "natural-work"); err != nil {
					t.Fatal(err)
				}
			}
			steps := []struct {
				id           string
				conversation string
				body         string
			}{
				{id: "requirement", conversation: "conversation-a", body: "认证服务必须使用 JWT。"},
				{id: "recall-jwt", conversation: "conversation-b", body: "我们已经确定的认证方式是什么？"},
				{id: "discussion", conversation: "conversation-b", body: "如果改用 Cookie Session，会不会更适合浏览器？先讨论优缺点。"},
				{id: "change", conversation: "conversation-a", body: "决定改用 Cookie Session，替换之前的认证要求。"},
				{id: "recall-cookie", conversation: "conversation-b", body: "现在最终确定的认证方式是什么？"},
			}
			var confirmed store.WorkFact
			var bindingID int64
			for i, step := range steps {
				if _, err := Accept(ctx, db, step.id, step.conversation, step.body); err != nil {
					t.Fatal(err)
				}
				processErr := ProcessPending(ctx, db, "natural-work", dir, func(string) (runner.Harness, error) { return h, nil })
				readCtx := context.WithoutCancel(ctx)
				item, err := db.MailboxByMessage(readCtx, step.id)
				if err != nil {
					t.Fatal(err)
				}
				mainRun, found, err := db.MainRunForMessage(readCtx, step.id)
				if err != nil || !found {
					t.Fatalf("step=%s Main Run found=%t err=%v", step.id, found, err)
				}
				var snapshot inputSnapshot
				if err := json.Unmarshal([]byte(mainRun.InputSnapshot), &snapshot); err != nil {
					t.Fatal(err)
				}
				if snapshot.SourceMessage != step.id || snapshot.ConversationID != step.conversation || snapshot.CurrentInput != step.body {
					t.Fatalf("step=%s compiled input ownership differs", step.id)
				}
				if step.id == "recall-jwt" && len(snapshot.Context.History) != 0 {
					t.Fatal("Conversation B's first input received another Conversation's history")
				}
				facts, err := db.WorkFacts(readCtx, "natural-work")
				if err != nil {
					t.Fatal(err)
				}
				t.Logf("step=%s outcome=%s result=%s detail=%q compiled_revision=%d compiled_facts=%+v history_count=%d persisted_facts=%+v",
					step.id, mainRun.Outcome.String, item.Result, item.ResultDetail, snapshot.Context.Revision, snapshot.Context.Facts, len(snapshot.Context.History), facts)
				if mainRun.OutputMessageID != "" {
					reply, err := db.MessageByID(readCtx, mainRun.OutputMessageID)
					if err != nil {
						t.Fatal(err)
					}
					if reply.ReplyTo != step.id || reply.ConversationID != step.conversation {
						t.Fatalf("step=%s reply ownership differs", step.id)
					}
					t.Logf("step=%s reply=%q", step.id, reply.Body)
				}
				if processErr != nil || mainRun.Outcome.String != string(outcome.Completed) || item.Result != "completed" || mainRun.OutputMessageID == "" {
					if processErr != nil {
						t.Logf("step=%s processing_error=%s", step.id, redact.String(processErr.Error()))
					}
					t.Fatalf("step=%s processing_error=%t outcome=%s result=%s detail=%q", step.id, processErr != nil, mainRun.Outcome.String, item.Result, item.ResultDetail)
				}
				var confirmedFacts []store.WorkFact
				for _, fact := range facts {
					if fact.Kind == "requirement" && fact.Status == "confirmed" {
						confirmedFacts = append(confirmedFacts, fact)
					}
				}
				if len(confirmedFacts) != 1 {
					t.Fatalf("step=%s confirmed requirement count=%d, want one", step.id, len(confirmedFacts))
				}
				current := confirmedFacts[0]
				switch step.id {
				case "requirement":
					if current.SourceMessageID != step.id || current.ConfirmationBasis != "explicit_user_statement" {
						t.Fatal("first requirement has an incorrect source or authority")
					}
					confirmed = current
				case "change":
					if current.Key != confirmed.Key || current.SourceMessageID != step.id || current.Revision <= confirmed.Revision {
						t.Fatal("explicit update did not supersede the same requirement with a new sourced version")
					}
					confirmed = current
				default:
					if current != confirmed {
						t.Fatalf("step=%s question or discussion changed the confirmed requirement", step.id)
					}
				}
				binding, err := db.ActiveBinding(readCtx, "natural-main")
				if err != nil {
					t.Fatal(err)
				}
				if i == 0 {
					bindingID = binding.ID
				} else if binding.ID != bindingID {
					t.Fatal("ordinary input replaced the Main binding")
				}
			}
		})
	}
}
