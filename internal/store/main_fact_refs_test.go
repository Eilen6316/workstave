package store

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestMainFactRefsLinkConversationBToConversationAFacts(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "w1", "main-w1"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"conv-a", "conv-b"} {
		if err := db.CreateConversation(ctx, id, "w1"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := db.AcceptUserMessage(ctx, "message-a", "conv-a", "Use JWT and TSV.", []FactProposal{
		{Kind: "requirement", Key: "auth_method", Value: "JWT", Status: "confirmed"},
		{Kind: "decision", Key: "report_format", Value: "TSV", Status: "confirmed"},
	}); err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "w1"); err != nil || !found {
		t.Fatalf("claim A found=%t err=%v", found, err)
	}
	if err := exec(t, db, `UPDATE mailbox SET state='completed' WHERE message_id='message-a'`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptUserMessage(ctx, "message-b", "conv-b", "Which requirements apply?", nil); err != nil {
		t.Fatal(err)
	}
	input, found, err := db.ClaimNextMailbox(ctx, "w1")
	if err != nil || !found {
		t.Fatalf("claim B found=%t err=%v", found, err)
	}
	state, err := db.MainContext(ctx, "w1", "conv-b", input.Sequence)
	if err != nil || len(state.History) != 0 {
		t.Fatalf("B context=%+v err=%v", state, err)
	}
	snapshot, err := json.Marshal(struct {
		Context MainContext `json:"context"`
	}{state})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "run-b", OpID: input.OpID, WorkID: "w1", MainSessionID: "main-w1",
		ConversationID: "conv-b", MailboxSequence: input.Sequence, SourceMessageID: input.MessageID,
		Harness: "codex", NativeID: "thread-main", IntentHash: "intent-b",
		InputSnapshot: string(snapshot), ContextRevision: state.Revision,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "run-b", MainCompletion{Result: "completed"}, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	refs, err := db.FactRefsForRun(ctx, "run-b")
	var want []FactRef
	for _, fact := range state.Facts {
		want = append(want, FactRef{Kind: fact.Kind, Key: fact.Key, Revision: fact.Revision, SourceMessageID: "message-a"})
	}
	if err != nil || len(refs) != 2 || !reflect.DeepEqual(refs, want) {
		t.Fatalf("B references=%+v want=%+v err=%v", refs, want, err)
	}
}

func TestMainFactRefsPersistSuppliedVersionsForEveryConclusion(t *testing.T) {
	for _, test := range []struct {
		name    string
		outcome outcome.Outcome
		result  string
	}{
		{name: "no changes", outcome: outcome.Completed, result: "completed"},
		{name: "rejected reply", outcome: outcome.Completed, result: "failed"},
		{name: "Harness failed", outcome: outcome.Failed, result: "failed"},
		{name: "unobserved end", outcome: outcome.Unknown, result: "unknown"},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			db, _, state := prepareVersionedMainRun(t)
			refs, err := db.FactRefsForRun(ctx, "run-second")
			if err != nil || len(refs) != 0 {
				t.Fatalf("unfinished refs=%+v err=%v", refs, err)
			}
			if err := db.ApplyUserWorkChanges(ctx, "w1", "msg-control", []WorkChange{{
				Kind: "requirement", Key: "auth_method", Value: "Passkeys", Status: "confirmed",
				Basis: "explicit_user_statement", Evidence: "Use Passkeys", ExpectedRevision: 1,
			}}); err != nil {
				t.Fatal(err)
			}
			if err := db.CompleteMainRun(ctx, "run-second", MainCompletion{
				ReplyID: "reply-second", Reply: "Authentication answer.", Result: test.result, ResultDetail: "test_conclusion",
			}, test.outcome); err != nil {
				t.Fatal(err)
			}
			if err := exec(t, db, `UPDATE main_runs SET input_snapshot = '{}' WHERE run_id = 'run-second'`); err != nil {
				t.Fatal(err)
			}
			refs, err = db.FactRefsForRun(ctx, "run-second")
			fact := state.Facts[0]
			want := []FactRef{{Kind: fact.Kind, Key: fact.Key, Revision: fact.Revision, SourceMessageID: fact.SourceMessageID}}
			if err != nil || !reflect.DeepEqual(refs, want) {
				t.Fatalf("persisted refs=%+v want=%+v err=%v", refs, want, err)
			}
		})
	}
}

func TestMainFactRefsRollBackWithCompletionAndRetry(t *testing.T) {
	ctx := context.Background()
	db, input, _ := prepareVersionedMainRun(t)
	completion := MainCompletion{ReplyID: input.MessageID, Reply: "Reply identity collision.", Result: "completed"}
	if err := db.CompleteMainRun(ctx, "run-second", completion, outcome.Completed); err == nil {
		t.Fatal("completion succeeded despite a reply identity collision")
	}
	refs, err := db.FactRefsForRun(ctx, "run-second")
	if err != nil || len(refs) != 0 {
		t.Fatalf("rolled-back refs=%+v err=%v", refs, err)
	}
	run, found, err := db.MainRunForMessage(ctx, input.MessageID)
	if err != nil || !found || run.Outcome.Valid {
		t.Fatalf("rolled-back Run=%+v found=%t err=%v", run, found, err)
	}
	completion.ReplyID = "reply-second"
	if err := db.CompleteMainRun(ctx, "run-second", completion, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	refs, err = db.FactRefsForRun(ctx, "run-second")
	if err != nil || len(refs) != 1 {
		t.Fatalf("retried refs=%+v err=%v", refs, err)
	}
	if err := db.CompleteMainRun(ctx, "run-second", completion, outcome.Completed); err == nil {
		t.Fatal("already completed Run accepted another completion")
	}
	refs, err = db.FactRefsForRun(ctx, "run-second")
	if err != nil || len(refs) != 1 {
		t.Fatalf("repeated completion refs=%+v err=%v", refs, err)
	}
}

func TestMainFactRefPersistenceFailureRollsBackWorkChanges(t *testing.T) {
	ctx := context.Background()
	db, input, _ := prepareVersionedMainRun(t)
	if err := exec(t, db, `CREATE TRIGGER fail_fact_ref BEFORE INSERT ON main_run_fact_refs
		BEGIN SELECT RAISE(ABORT, 'fact reference failure'); END`); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "run-second", MainCompletion{
		Changes: []WorkChange{{Kind: "requirement", Key: "auth_method", Value: "Cookie sessions", Status: "candidate",
			Target: &WorkFactTarget{Kind: "requirement", Key: "auth_method"},
			Basis:  "discussion", Evidence: "Should authentication switch to Cookie sessions?"}},
	}, outcome.Completed); err == nil {
		t.Fatal("completion succeeded despite fact reference persistence failure")
	}
	fact, found, err := db.WorkFactByKey(ctx, "w1", "requirement", "auth_method")
	if err != nil || !found || fact.Revision != 1 || fact.Value != "JWT" {
		t.Fatalf("rolled-back fact=%+v found=%t err=%v", fact, found, err)
	}
	item, err := db.MailboxByMessage(ctx, input.MessageID)
	if err != nil || item.State != "processing" || item.Result != "" {
		t.Fatalf("rolled-back Mailbox=%+v err=%v", item, err)
	}
	run, found, err := db.MainRunForMessage(ctx, input.MessageID)
	if err != nil || !found || run.Outcome.Valid {
		t.Fatalf("rolled-back Run=%+v found=%t err=%v", run, found, err)
	}
}

func TestOpenMigratesMainFactRefs(t *testing.T) {
	for _, version := range []string{"6", "7"} {
		t.Run("v"+version, func(t *testing.T) {
			ctx := context.Background()
			db, _, state := prepareVersionedMainRun(t)
			if err := db.CompleteMainRun(ctx, "run-second", MainCompletion{Result: "completed"}, outcome.Completed); err != nil {
				t.Fatal(err)
			}
			if err := exec(t, db, `DROP TABLE main_run_fact_refs`); err != nil {
				t.Fatal(err)
			}
			if err := exec(t, db, `PRAGMA user_version = `+version); err != nil {
				t.Fatal(err)
			}
			var sequence int
			var name, path string
			if err := db.sql.QueryRowContext(ctx, `PRAGMA database_list`).Scan(&sequence, &name, &path); err != nil {
				t.Fatal(err)
			}
			if err := db.Close(); err != nil {
				t.Fatal(err)
			}
			for attempt := 0; attempt < 2; attempt++ {
				reopened, err := Open(ctx, path)
				if err != nil {
					t.Fatal(err)
				}
				refs, err := reopened.FactRefsForRun(ctx, "run-second")
				fact := state.Facts[0]
				want := []FactRef{{Kind: fact.Kind, Key: fact.Key, Revision: fact.Revision, SourceMessageID: fact.SourceMessageID}}
				if err != nil || !reflect.DeepEqual(refs, want) {
					t.Fatalf("open %d refs=%+v want=%+v err=%v", attempt, refs, want, err)
				}
				if err := exec(t, reopened, `UPDATE main_runs SET input_snapshot = '{}' WHERE run_id = 'run-second'`); err != nil {
					t.Fatal(err)
				}
				if err := reopened.Close(); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}
