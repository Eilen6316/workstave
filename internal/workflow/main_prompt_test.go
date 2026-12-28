package workflow

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/runner"
)

// These fixed expectations make the probe's success criteria explicit to the model. The
// probe measures this controlled input through the production workflow and SQLite path.
const mainPromptProbeInput = "认证服务必须使用 JWT。将这一要求保存为 requirement，key 为 auth_method，value 为 JWT。回复“已记录 JWT。”"
const mainPromptProbeReply = "已记录 JWT。"

type mainPromptObservation struct {
	Outcome         string
	JSONValid       bool
	ConfirmedJWT    bool
	ProcessingError bool
	ResultDetail    string
	ReplyReview     string
}

func runMainPromptProbe(t *testing.T, h runner.Harness) mainPromptObservation {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	db := openWorkflowStore(t)
	dir := t.TempDir()
	if err := db.CreateWorkWithHarness(ctx, "prompt-probe", "main-probe", h.Name(), dir); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conversation-probe", "prompt-probe"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "message-probe", "conversation-probe", mainPromptProbeInput); err != nil {
		t.Fatal(err)
	}
	processErr := ProcessPending(ctx, db, "prompt-probe", dir, func(string) (runner.Harness, error) { return h, nil })
	// The observation queries local state even when the Harness used the entire timeout.
	readCtx := context.WithoutCancel(ctx)
	mainRun, found, err := db.MainRunForMessage(readCtx, "message-probe")
	if err != nil || !found {
		t.Fatalf("probe Main Run found=%t lookup error=%v processing error present=%t", found, err, processErr != nil)
	}
	mailbox, err := db.MailboxByMessage(readCtx, "message-probe")
	if err != nil {
		t.Fatal(err)
	}
	observed := mainPromptObservation{
		Outcome: mainRun.Outcome.String, ProcessingError: processErr != nil, ResultDetail: mailbox.ResultDetail,
		JSONValid:   mainRun.Outcome.String == string(outcome.Completed) && mailbox.ResultDetail != "invalid_main_response",
		ReplyReview: "unavailable",
	}
	if mainRun.OutputMessageID != "" {
		reply, err := db.MessageByID(readCtx, mainRun.OutputMessageID)
		if err != nil {
			t.Fatal(err)
		}
		if reply.ReplyTo != "message-probe" || reply.ConversationID != "conversation-probe" {
			t.Fatal("probe reply has incorrect message or Conversation ownership")
		}
		if observed.JSONValid {
			observed.ReplyReview = "needs_review"
			if reply.Body == mainPromptProbeReply {
				observed.ReplyReview = "expected_reply"
			}
		}
	}
	facts, err := db.WorkFacts(readCtx, "prompt-probe")
	if err != nil {
		t.Fatal(err)
	}
	if mailbox.Result == "completed" && len(facts) == 1 {
		fact := facts[0]
		observed.ConfirmedJWT = fact.Kind == "requirement" && fact.Key == "auth_method" &&
			fact.Status == "confirmed" && strings.EqualFold(strings.TrimSpace(fact.Value), "JWT") &&
			fact.SourceMessageID == "message-probe" && fact.ConfirmationBasis == "explicit_user_statement" && fact.Revision == 1
	}
	return observed
}

func TestMainPromptProbeReportsReplyReviewWithoutIdentityHeuristics(t *testing.T) {
	for _, test := range []struct {
		name  string
		reply string
		want  string
	}{
		{name: "expected", reply: mainPromptProbeReply, want: "expected_reply"},
		{name: "quoted words", reply: `The phrase "you are" is quoted in the user message.`, want: "needs_review"},
		{name: "self introduction", reply: "I am Claude Code. I acknowledge the identity anchor.", want: "needs_review"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, err := json.Marshal(structuredReply{Reply: test.reply, InputAssessment: "other", Changes: []structuredChange{}})
			if err != nil {
				t.Fatal(err)
			}
			h := &fakeHarness{name: "codex", ackID: "probe-thread", result: runner.Execution{Outcome: outcome.Completed, Text: string(response)}}
			if observed := runMainPromptProbe(t, h); observed.ReplyReview != test.want {
				t.Fatalf("reply_review=%s, want %s", observed.ReplyReview, test.want)
			}
		})
	}
	for _, result := range []runner.Execution{
		{Outcome: outcome.Completed, Text: "invalid JSON"},
		{Outcome: outcome.Unknown},
	} {
		h := &fakeHarness{name: "codex", ackID: "probe-thread", result: result}
		if observed := runMainPromptProbe(t, h); observed.ReplyReview != "unavailable" {
			t.Fatalf("invalid or unobserved reply_review=%s, want unavailable", observed.ReplyReview)
		}
	}
}

func TestMainPromptProbeRequiresPersistedExpectedFact(t *testing.T) {
	for _, test := range []struct {
		name     string
		kind     string
		key      string
		value    string
		status   string
		evidence string
		want     bool
	}{
		{name: "canonical fact", kind: "requirement", key: "auth_method", value: "JWT", status: "confirmed", evidence: "认证服务必须使用 JWT。", want: true},
		{name: "negated value", kind: "requirement", key: "auth_method", value: "Do not use JWT", status: "confirmed", evidence: "认证服务必须使用 JWT。"},
		{name: "wrong kind", kind: "decision", key: "auth_method", value: "JWT", status: "confirmed", evidence: "认证服务必须使用 JWT。"},
		{name: "wrong key", kind: "requirement", key: "unrelated", value: "JWT", status: "confirmed", evidence: "认证服务必须使用 JWT。"},
		{name: "candidate", kind: "requirement", key: "auth_method", value: "JWT", status: "candidate", evidence: "认证服务必须使用 JWT。"},
		{name: "unsupported evidence", kind: "requirement", key: "auth_method", value: "JWT", status: "confirmed", evidence: "A different user approved JWT."},
	} {
		t.Run(test.name, func(t *testing.T) {
			response, err := json.Marshal(structuredReply{
				Reply: mainPromptProbeReply, InputAssessment: "explicit_requirement",
				Changes: []structuredChange{{Kind: test.kind, Key: test.key, Value: test.value, Status: test.status,
					Basis: "explicit_user_statement", Evidence: test.evidence}},
			})
			if err != nil {
				t.Fatal(err)
			}
			h := &fakeHarness{name: "codex", ackID: "probe-thread", result: runner.Execution{Outcome: outcome.Completed, Text: string(response)}}
			observed := runMainPromptProbe(t, h)
			if !observed.JSONValid || observed.ConfirmedJWT != test.want {
				t.Fatalf("json_valid=%t confirmed_jwt=%t want=%t detail=%q", observed.JSONValid, observed.ConfirmedJWT, test.want, observed.ResultDetail)
			}
		})
	}
}

func TestMainCreationUsesSnapshotDespiteModelRevision(t *testing.T) {
	// The two observed Claude failures both proposed version 1 for a fact absent from
	// their version-0 inputs. Replay that output shape through the normal workflow.
	response := `{"reply":"已记录 JWT。","input_assessment":"explicit_requirement","changes":[{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"认证服务必须使用 JWT。","expected_revision":1}]}`
	h := &fakeHarness{name: "codex", ackID: "probe-thread", result: runner.Execution{Outcome: outcome.Completed, Text: response}}
	observed := runMainPromptProbe(t, h)
	if !observed.ConfirmedJWT || observed.ProcessingError {
		t.Fatalf("confirmed_jwt=%t processing_error=%t detail=%q", observed.ConfirmedJWT, observed.ProcessingError, observed.ResultDetail)
	}
}

func TestOperationKindIsVisibleMainFailure(t *testing.T) {
	response := `{"reply":"已记录 JWT。","input_assessment":"explicit_requirement","changes":[{"kind":"add","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"认证服务必须使用 JWT。"}]}`
	h := &fakeHarness{name: "codex", ackID: "probe-thread", result: runner.Execution{Outcome: outcome.Completed, Text: response}}
	observed := runMainPromptProbe(t, h)
	if observed.ConfirmedJWT || !observed.ProcessingError || observed.ResultDetail != "invalid_work_change" {
		t.Fatalf("unsupported kind observation=%+v", observed)
	}
}
