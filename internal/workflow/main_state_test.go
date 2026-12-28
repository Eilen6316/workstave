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

func TestRejectedMainReplyCarriesProcessingResultIntoContext(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-a", "conversation-a", "Use JWT."); err != nil {
		t.Fatal(err)
	}
	h := &fakeHarness{name: "codex", ackID: "thread-a", result: runner.Execution{
		Outcome: outcome.Completed,
		Text:    `{"reply":"Recorded JWT.","input_assessment":"explicit_requirement","changes":[{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"Use JWT."}]}`,
	}}
	h.during = func() {
		if _, err := Accept(ctx, db, "message-control", "conversation-a", "Use Passkeys."); err != nil {
			t.Fatal(err)
		}
		if err := db.ApplyUserWorkChanges(ctx, "work-1", "message-control", []store.WorkChange{{
			Kind: "requirement", Key: "auth_method", Value: "Passkeys", Status: "confirmed",
			Basis: "explicit_user_statement", Evidence: "Use Passkeys.",
		}}); err != nil {
			t.Fatal(err)
		}
	}
	if err := ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return h, nil }); err == nil {
		t.Fatal("stale proposal was accepted")
	}
	control, err := db.MailboxByMessage(ctx, "message-control")
	if err != nil {
		t.Fatal(err)
	}
	state, err := db.MainContext(ctx, "work-1", "conversation-a", control.Sequence)
	if err != nil {
		t.Fatal(err)
	}
	prompt := compilePrompt(inputSnapshot{Context: state, ConversationID: "conversation-a", CurrentInput: control.Body})
	if !strings.Contains(prompt, "Kernel processing result failed, detail stale_work_state") || !strings.Contains(prompt, "Recorded JWT.") {
		t.Fatalf("recovery prompt lost the rejected reply or processing conclusion: %s", prompt)
	}
}

func TestMainReplyRedactsSupportedCredentialsBeforePersistence(t *testing.T) {
	for _, prefix := range []string{"sk-", "ghp_", "github_pat_", "Bearer "} {
		t.Run(prefix, func(t *testing.T) {
			ctx := context.Background()
			db := openWorkflowStore(t)
			if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
				t.Fatal(err)
			}
			if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
				t.Fatal(err)
			}
			if _, err := Accept(ctx, db, "message-a", "conversation-a", "Report the result."); err != nil {
				t.Fatal(err)
			}
			response, err := json.Marshal(structuredReply{
				Reply: prefix + strings.Repeat("example", 8), InputAssessment: "other", Changes: []structuredChange{},
			})
			if err != nil {
				t.Fatal(err)
			}
			harness := &fakeHarness{name: "codex", ackID: "thread-a", result: runner.Execution{Outcome: outcome.Completed, Text: string(response)}}
			if err := ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return harness, nil }); err != nil {
				t.Fatal(err)
			}
			mainRun, found, err := db.MainRunForMessage(ctx, "message-a")
			if err != nil || !found {
				t.Fatalf("Main Run found=%t err=%v", found, err)
			}
			reply, err := db.MessageByID(ctx, mainRun.OutputMessageID)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(reply.Body, "example") || !strings.Contains(reply.Body, "<redacted>") {
				t.Fatal("persisted reply retained a synthetic credential")
			}
		})
	}
}

func TestInvalidStructuredMainResponseIsConsumedAsVisibleFailure(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-a", "conversation-a", "Please record the authentication requirement."); err != nil {
		t.Fatal(err)
	}
	harness := &fakeHarness{name: "codex", ackID: "thread-a", result: runner.Execution{Outcome: outcome.Completed, Text: "unstructured response"}}
	if err := ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return harness, nil }); err == nil {
		t.Fatal("invalid Main response was not reported")
	}
	mailbox, err := db.MailboxByMessage(ctx, "message-a")
	if err != nil || mailbox.State != "completed" || mailbox.Result != "failed" || mailbox.ResultDetail != "invalid_main_response" {
		t.Fatalf("invalid response conclusion=%+v err=%v", mailbox, err)
	}
	mainRun, found, err := db.MainRunForMessage(ctx, "message-a")
	if err != nil || !found || mainRun.Outcome.String != string(outcome.Completed) || mainRun.OutputMessageID == "" {
		t.Fatalf("Main Run for invalid response=%+v found=%v err=%v", mainRun, found, err)
	}
	if facts, err := db.WorkFacts(ctx, "work-1"); err != nil || len(facts) != 0 {
		t.Fatalf("invalid response changed Work State: facts=%+v err=%v", facts, err)
	}
}

func TestFailedHarnessRunKeepsItsFailureInsteadOfInvalidResponse(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-a", "conversation-a", "Please record the authentication requirement."); err != nil {
		t.Fatal(err)
	}
	harness := &fakeHarness{name: "codex", ackID: "thread-a", result: runner.Execution{Outcome: outcome.Failed}}
	if err := ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return harness, nil }); err == nil {
		t.Fatal("failed Harness run was not reported")
	}
	mailbox, err := db.MailboxByMessage(ctx, "message-a")
	if err != nil || mailbox.Result != "failed" || mailbox.ResultDetail != "harness_run_failed" {
		t.Fatalf("failed run conclusion=%+v err=%v, want harness_run_failed", mailbox, err)
	}
	mainRun, found, err := db.MainRunForMessage(ctx, "message-a")
	if err != nil || !found || mainRun.Outcome.String != string(outcome.Failed) || mainRun.OutputMessageID != "" {
		t.Fatalf("Main Run for failed Harness=%+v found=%v err=%v", mainRun, found, err)
	}
	if facts, err := db.WorkFacts(ctx, "work-1"); err != nil || len(facts) != 0 {
		t.Fatalf("failed run changed Work State: facts=%+v err=%v", facts, err)
	}
}

func TestDecodeMainReplyAcceptsObservedJSONCodeFence(t *testing.T) {
	completion, err := decodeMainReply("```json\n{\"reply\":\"Recorded.\",\"changes\":[],\"input_assessment\":\"other\"}\n```")
	if err != nil || completion.Reply != "Recorded." || completion.Changes == nil || len(completion.Changes) != 0 {
		t.Fatalf("decoded fenced Main reply=%+v err=%v", completion, err)
	}
}

func TestDecodeMainReplyRequiresKnownInputAssessment(t *testing.T) {
	for _, response := range []string{
		`{"reply":"Recorded.","changes":[]}`,
		`{"reply":"Recorded.","changes":[],"input_assessment":"uncertain"}`,
	} {
		if _, err := decodeMainReply(response); err == nil {
			t.Errorf("decodeMainReply(%s) succeeded without a known input assessment", response)
		}
	}
}

func TestMainOutputSchemaIsValidJSON(t *testing.T) {
	if !json.Valid([]byte(mainOutputSchema)) {
		t.Fatal("Main output schema is not valid JSON")
	}
	if strings.Contains(mainOutputSchema, "expected_revision") || strings.Contains(compilePrompt(inputSnapshot{}), "expected_revision") {
		t.Fatal("Main output still asks the model to supply version preconditions")
	}
	var schema struct {
		Properties struct {
			Changes struct {
				Items struct {
					Properties struct {
						Kind struct {
							Enum []string `json:"enum"`
						} `json:"kind"`
					} `json:"properties"`
				} `json:"items"`
			} `json:"changes"`
			InputAssessment struct {
				Enum []string `json:"enum"`
			} `json:"input_assessment"`
		} `json:"properties"`
	}
	if err := json.Unmarshal([]byte(mainOutputSchema), &schema); err != nil {
		t.Fatal(err)
	}
	kinds := schema.Properties.Changes.Items.Properties.Kind.Enum
	if len(kinds) != 2 || kinds[0] != "requirement" || kinds[1] != "decision" {
		t.Fatalf("Main kind vocabulary=%v", kinds)
	}
	assessments := schema.Properties.InputAssessment.Enum
	if len(assessments) != 5 || assessments[0] != "explicit_requirement" || assessments[1] != "ambiguous" || assessments[2] != "discussion" || assessments[3] != "question" || assessments[4] != "other" {
		t.Fatalf("Main input_assessment vocabulary=%v", assessments)
	}
}

func TestCompilePromptSpecifiesCanonicalFactKeysAndDelegatedValues(t *testing.T) {
	prompt := compilePrompt(inputSnapshot{})
	for _, instruction := range []string{
		"ambiguous when the message expresses a vague or underspecified request",
		"Never confirm a Work fact for an ambiguous message",
		"Use normalized canonical Work fact keys.",
		"requirement/auth_method",
		"requirement/export_format",
		"decision/access_token_ttl",
		"For revisions, preserve the existing fact key exactly.",
		"choose and record one concrete value",
		"Do not confirm vague placeholders such as standard_convention",
	} {
		if !strings.Contains(prompt, instruction) {
			t.Errorf("Main prompt is missing instruction %q", instruction)
		}
	}
}

func TestConflictingMainAssessmentCannotConfirmWorkFacts(t *testing.T) {
	for _, assessment := range []string{"ambiguous", "question", "discussion", "other"} {
		t.Run(assessment, func(t *testing.T) {
			ctx := context.Background()
			db := openWorkflowStore(t)
			if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
				t.Fatal(err)
			}
			if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
				t.Fatal(err)
			}
			if _, err := Accept(ctx, db, "message-a", "conversation-a", "Could JWT work for authentication?"); err != nil {
				t.Fatal(err)
			}
			harness := &fakeHarness{name: "codex", ackID: "thread-a", result: runner.Execution{
				Outcome: outcome.Completed,
				Text: `{"reply":"Recorded JWT.","input_assessment":"` + assessment + `","changes":[
					{"kind":"requirement","key":"auth_candidate","value":"JWT","status":"candidate","basis":"discussion","evidence":"Could JWT work for authentication?","expected_revision":0},
					{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"Could JWT work for authentication?","expected_revision":0}]}`,
			}}
			if err := ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return harness, nil }); err == nil {
				t.Fatal("conflicting input assessment was accepted")
			}
			mailbox, err := db.MailboxByMessage(ctx, "message-a")
			if err != nil || mailbox.Result != "failed" || mailbox.ResultDetail != "input_assessment_conflict" {
				t.Fatalf("conflict conclusion=%+v err=%v", mailbox, err)
			}
			if facts, err := db.WorkFacts(ctx, "work-1"); err != nil || len(facts) != 0 {
				t.Fatalf("conflicting response applied facts=%+v err=%v", facts, err)
			}
			mainRun, found, err := db.MainRunForMessage(ctx, "message-a")
			if err != nil || !found || mainRun.Outcome.String != string(outcome.Completed) || mainRun.OutputMessageID == "" {
				t.Fatalf("conflict Run=%+v found=%v err=%v", mainRun, found, err)
			}
		})
	}
}

func TestConfirmedWorkChangeMustQuoteItsSourceMessage(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-a", "conversation-a", "Could JWT work for authentication?"); err != nil {
		t.Fatal(err)
	}
	harness := &fakeHarness{name: "codex", ackID: "thread-a", result: runner.Execution{
		Outcome: outcome.Completed,
		Text:    `{"reply":"I recorded JWT as confirmed.","changes":[{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"We will use JWT.","expected_revision":0}],"input_assessment":"explicit_requirement"}`,
	}}
	if err := ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return harness, nil }); err == nil {
		t.Fatal("Main confirmed a Work change without source-message evidence")
	}
	mailbox, err := db.MailboxByMessage(ctx, "message-a")
	if err != nil || mailbox.Result != "failed" || mailbox.ResultDetail != "invalid_work_change_evidence" {
		t.Fatalf("unsupported confirmation conclusion=%+v err=%v", mailbox, err)
	}
	if facts, err := db.WorkFacts(ctx, "work-1"); err != nil || len(facts) != 0 {
		t.Fatalf("unsupported confirmation changed Work State: facts=%+v err=%v", facts, err)
	}
}

func TestNaturalLanguageProposalsUseControlledFactVersions(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-jwt", "conversation-a", "The authentication service must use JWT tokens."); err != nil {
		t.Fatal(err)
	}
	if facts, err := db.WorkFacts(ctx, "work-1"); err != nil || len(facts) != 0 {
		t.Fatalf("natural input changed authority before Main proposed it: facts=%+v err=%v", facts, err)
	}
	harness := &fakeHarness{name: "codex", ackID: "thread-shared", responses: []runner.Execution{
		{Outcome: outcome.Completed, Text: `{"reply":"I recorded JWT as the authentication requirement.","changes":[{"kind":"requirement","key":"auth_method","value":"JWT tokens","status":"confirmed","basis":"explicit_user_statement","evidence":"The authentication service must use JWT tokens.","expected_revision":0}],"input_assessment":"explicit_requirement"}`},
		{Outcome: outcome.Completed, Text: `{"reply":"Cookie sessions are a discussion candidate. JWT remains the confirmed requirement.","changes":[{"kind":"requirement","key":"auth_method","value":"Cookie sessions","status":"candidate","basis":"discussion","evidence":"Could Cookie sessions work here?","target":{"kind":"requirement","key":"auth_method"},"expected_revision":1}],"input_assessment":"discussion"}`},
		{Outcome: outcome.Completed, Text: `{"reply":"The authentication requirement is now Cookie sessions.","changes":[{"kind":"requirement","key":"auth_method","value":"Cookie sessions","status":"confirmed","basis":"explicit_user_statement","evidence":"Replace the JWT requirement with Cookie sessions.","target":{"kind":"requirement","key":"auth_method"},"expected_revision":2}],"input_assessment":"explicit_requirement"}`},
	}}
	process := func() error {
		return ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return harness, nil })
	}
	if err := process(); err != nil {
		t.Fatal(err)
	}
	confirmed, found, err := db.WorkFactByKey(ctx, "work-1", "requirement", "auth_method")
	if err != nil || !found || confirmed.Status != "confirmed" || confirmed.Value != "JWT tokens" || confirmed.Revision != 1 {
		t.Fatalf("confirmed JWT fact=%+v found=%v err=%v", confirmed, found, err)
	}
	if _, err := Accept(ctx, db, "message-cookie-discussion", "conversation-a", "Could Cookie sessions work here?"); err != nil {
		t.Fatal(err)
	}
	if err := process(); err != nil {
		t.Fatal(err)
	}
	facts, err := db.WorkFacts(ctx, "work-1")
	if err != nil {
		t.Fatal(err)
	}
	confirmedValue := ""
	for _, fact := range facts {
		if fact.Kind == "requirement" && fact.Key == "auth_method" && fact.Status == "confirmed" {
			confirmedValue = fact.Value
		}
	}
	if confirmedValue != "JWT tokens" {
		t.Fatalf("discussion changed confirmed authority: facts=%+v", facts)
	}
	if candidate, found, err := db.WorkFactByKey(ctx, "work-1", "requirement", "auth_method"); err != nil || !found || candidate.Status != "candidate" || candidate.Value != "Cookie sessions" {
		t.Fatalf("discussion candidate=%+v found=%v err=%v", candidate, found, err)
	}
	if _, err := Accept(ctx, db, "message-cookie-change", "conversation-a", "Replace the JWT requirement with Cookie sessions."); err != nil {
		t.Fatal(err)
	}
	if err := process(); err != nil {
		t.Fatal(err)
	}
	current, found, err := db.WorkFactByKey(ctx, "work-1", "requirement", "auth_method")
	if err != nil || !found || current.Status != "confirmed" || current.Value != "Cookie sessions" || current.Revision != 3 || current.SourceMessageID != "message-cookie-change" {
		t.Fatalf("updated authority=%+v found=%v err=%v", current, found, err)
	}
	history, err := db.WorkFactHistory(ctx, "work-1", "requirement", "auth_method")
	if err != nil || len(history) != 3 || history[0].Status != "superseded" || history[0].Value != "JWT tokens" ||
		history[1].Status != "superseded" || history[1].Value != "Cookie sessions" || history[2].Value != "Cookie sessions" {
		t.Fatalf("fact history=%+v err=%v", history, err)
	}
}

func TestMainRevisionTargetPreservesRequirementIdentity(t *testing.T) {
	for _, kind := range []string{"requirement", "decision"} {
		t.Run(kind, func(t *testing.T) {
			ctx := context.Background()
			db := openWorkflowStore(t)
			if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
				t.Fatal(err)
			}
			if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
				t.Fatal(err)
			}
			h := &fakeHarness{name: "codex", ackID: "thread-main", responses: []runner.Execution{
				{Outcome: outcome.Completed, Text: `{"reply":"Recorded JWT.","input_assessment":"explicit_requirement","changes":[{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"Use JWT.","target":null}]}`},
				{Outcome: outcome.Completed, Text: `{"reply":"Changed to Cookie.","input_assessment":"explicit_requirement","changes":[{"kind":"` + kind + `","key":"auth_method","value":"Cookie","status":"confirmed","basis":"explicit_user_statement","evidence":"Replace JWT with Cookie.","target":{"kind":"requirement","key":"auth_method"}}]}`},
			}}
			for i, body := range []string{"Use JWT.", "Replace JWT with Cookie."} {
				id := []string{"first", "second"}[i]
				if _, err := Accept(ctx, db, id, "conversation-a", body); err != nil {
					t.Fatal(err)
				}
				err := ProcessPending(ctx, db, "work-1", "/work", func(string) (runner.Harness, error) { return h, nil })
				if (i == 0 || kind == "requirement") && err != nil {
					t.Fatal(err)
				}
				if i == 1 && kind == "decision" && err == nil {
					t.Fatal("revision changed the target's kind")
				}
			}
			facts, err := db.WorkFacts(ctx, "work-1")
			if err != nil || len(facts) != 1 || facts[0].Kind != "requirement" {
				t.Fatalf("revision split authority into multiple identities: facts=%+v err=%v", facts, err)
			}
			wantValue := "Cookie"
			if kind == "decision" {
				wantValue = "JWT"
			}
			if facts[0].Value != wantValue {
				t.Fatalf("value=%q, want %q", facts[0].Value, wantValue)
			}
		})
	}
}

func TestNormalMessagesFollowCurrentMainHarnessAfterExplicitExperiment(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWorkWithHarness(ctx, "work-1", "main-1", "claude-code", "/work"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conversation-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-a", "conversation-a", "Start on Claude."); err != nil {
		t.Fatal(err)
	}
	if _, err := AcceptCrossHarnessExperiment(ctx, db, "message-b", "conversation-a", "codex", "Explicitly rebuild on Codex for this experiment."); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-c", "conversation-a", "Continue with the current Main Harness."); err != nil {
		t.Fatal(err)
	}
	claude := &fakeHarness{name: "claude-code", nativeID: "native-claude", ackID: "native-claude", result: runner.Execution{Outcome: outcome.Completed, Text: `{"reply":"done","changes":[],"input_assessment":"other"}`}}
	codex := &fakeHarness{name: "codex", ackID: "thread-codex", result: runner.Execution{Outcome: outcome.Completed, Text: `{"reply":"done","changes":[],"input_assessment":"other"}`}}
	if err := ProcessPending(ctx, db, "work-1", "/work", func(name string) (runner.Harness, error) {
		if name == "claude-code" {
			return claude, nil
		}
		if name == "codex" {
			return codex, nil
		}
		t.Fatalf("unexpected Main Harness %q", name)
		return nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if claude.callCount != 1 || codex.callCount != 2 {
		t.Fatalf("Harness call counts Claude=%d Codex=%d, want 1 and 2", claude.callCount, codex.callCount)
	}
	message, err := db.MailboxByMessage(ctx, "message-c")
	if err != nil || message.Harness != "codex" || message.CrossHarnessExperiment {
		t.Fatalf("ordinary message after experiment=%+v err=%v", message, err)
	}
	retry, err := Accept(ctx, db, "message-c", "conversation-a", "Continue with the current Main Harness.")
	if err != nil || retry.OpID != message.OpID || retry.Sequence != message.Sequence {
		t.Fatalf("ordinary acceptance retry=%+v err=%v", retry, err)
	}
	work, err := db.Work(ctx, "work-1")
	if err != nil || work.MainHarness != "codex" {
		t.Fatalf("current Work Main Harness=%q err=%v", work.MainHarness, err)
	}
}
