package store

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestMainRevisionRequiresSnapshotTarget(t *testing.T) {
	for _, test := range []struct {
		name       string
		proposal   string
		wantDetail string
	}{
		{name: "existing fact without target", proposal: `{"Kind":"requirement","Key":"auth_method"}`, wantDetail: "missing_work_change_target"},
		{name: "unknown target", proposal: `{"Kind":"requirement","Key":"auth_method","Target":{"kind":"requirement","key":"missing"}}`, wantDetail: "invalid_work_change_target"},
		{name: "changed kind", proposal: `{"Kind":"decision","Key":"auth_method","Target":{"kind":"requirement","key":"auth_method"}}`, wantDetail: "invalid_work_change_target"},
		{name: "changed key", proposal: `{"Kind":"requirement","Key":"another_key","Target":{"kind":"requirement","key":"auth_method"}}`, wantDetail: "invalid_work_change_target"},
		{name: "existing snapshot target", proposal: `{"Kind":"requirement","Key":"auth_method","Target":{"kind":"requirement","key":"auth_method"}}`},
		{name: "independent new fact", proposal: `{"Kind":"decision","Key":"report_format","Target":null}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			db, input, state := prepareVersionedMainRun(t)
			var change WorkChange
			if err := json.Unmarshal([]byte(test.proposal), &change); err != nil {
				t.Fatal(err)
			}
			change.Value = "Cookie sessions"
			change.Status = "candidate"
			change.Basis = "discussion"
			change.Evidence = "Should authentication switch to Cookie sessions?"
			if err := db.CompleteMainRun(ctx, "run-second", MainCompletion{
				ReplyID: "reply-second", Reply: "Proposal recorded.", Result: "completed", Changes: []WorkChange{change},
			}, outcome.Completed); err != nil {
				t.Fatal(err)
			}
			item, err := db.MailboxByMessage(ctx, input.MessageID)
			if err != nil {
				t.Fatal(err)
			}
			wantResult := "completed"
			if test.wantDetail != "" {
				wantResult = "failed"
			}
			if item.Result != wantResult || item.ResultDetail != test.wantDetail {
				t.Fatalf("result=%s detail=%q, want %s %q", item.Result, item.ResultDetail, wantResult, test.wantDetail)
			}
			work, err := db.Work(ctx, "w1")
			if err != nil {
				t.Fatal(err)
			}
			wantRevision := state.Revision
			if wantResult == "completed" {
				wantRevision++
			}
			if work.Revision != wantRevision {
				t.Fatalf("Work revision=%d, want %d", work.Revision, wantRevision)
			}
		})
	}
}

func TestMainTargetMustHaveBeenSuppliedToRun(t *testing.T) {
	ctx := context.Background()
	db, input, _ := prepareVersionedMainRun(t)
	if err := db.ApplyUserWorkChanges(ctx, "w1", "msg-control", []WorkChange{{
		Kind: "decision", Key: "report_format", Value: "TSV", Status: "confirmed",
		Basis: "explicit_user_statement", Evidence: "choose TSV",
	}}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "run-second", MainCompletion{
		ReplyID: "reply-second", Reply: "Proposal recorded.", Result: "completed",
		Changes: []WorkChange{{Kind: "decision", Key: "report_format", Value: "Cookie sessions", Status: "candidate",
			Basis: "discussion", Evidence: "Should authentication switch to Cookie sessions?",
			Target: &WorkFactTarget{Kind: "decision", Key: "report_format"}}},
	}, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	item, err := db.MailboxByMessage(ctx, input.MessageID)
	if err != nil || item.Result != "failed" || item.ResultDetail != "invalid_work_change_target" {
		t.Fatalf("target absent from input result=%+v err=%v", item, err)
	}
}

func TestInvalidMainTargetRejectsWholeChangeBatch(t *testing.T) {
	ctx := context.Background()
	db, input, state := prepareVersionedMainRun(t)
	if err := db.CompleteMainRun(ctx, "run-second", MainCompletion{
		ReplyID: "reply-second", Reply: "Proposals recorded.", Result: "completed",
		Changes: []WorkChange{
			{Kind: "decision", Key: "new_fact", Value: "A candidate", Status: "candidate", Basis: "model_inference"},
			{Kind: "decision", Key: "auth_method", Value: "Cookie sessions", Status: "confirmed",
				Basis: "explicit_user_statement", Evidence: "Should authentication switch to Cookie sessions?",
				Target: &WorkFactTarget{Kind: "requirement", Key: "auth_method"}},
		},
	}, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	item, err := db.MailboxByMessage(ctx, input.MessageID)
	if err != nil || item.Result != "failed" || item.ResultDetail != "invalid_work_change_target" {
		t.Fatalf("invalid target result=%+v err=%v", item, err)
	}
	facts, err := db.WorkFacts(ctx, "w1")
	if err != nil || len(facts) != 1 || facts[0] != state.Facts[0] {
		t.Fatalf("failed batch changed facts=%+v err=%v", facts, err)
	}
}
