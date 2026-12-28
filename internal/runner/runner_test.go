package runner

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/store"
)

// These tests use a fake harness to check the order of persistence and the error paths of
// Create. They are not evidence about the real Claude Code or Codex behaviour.

type fake struct {
	name, preID, ackID string
	lastReq            Request
	out                outcome.Outcome
	text               string
	err                error
	during             func()
	calls              int
}

func (f *fake) Name() string        { return f.name }
func (f *fake) NewNativeID() string { return f.preID }
func (f *fake) Execute(_ context.Context, req Request, onAcknowledged func(string)) (Execution, error) {
	f.calls++
	f.lastReq = req
	if f.during != nil {
		f.during()
	}
	if f.ackID != "" {
		onAcknowledged(f.ackID)
	}
	return Execution{Outcome: f.out, Text: f.text}, f.err
}

var params = Params{SessionID: "s1", RunID: "r1", OpID: "op1", Dir: "/x", Prompt: "p"}

func open(t *testing.T) *store.DB {
	t.Helper()
	db, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "ws.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.CreateSession(context.Background(), "s1", "w1", "worker"); err != nil {
		t.Fatal(err)
	}
	return db
}

func storedOutcome(t *testing.T, db *store.DB) string {
	t.Helper()
	r, ok, err := db.RunForOp(context.Background(), "op1")
	if err != nil || !ok {
		t.Fatalf("run for op1: ok=%v err=%v", ok, err)
	}
	return r.Outcome.String
}

func TestRunAndPreassignedIDAreRecordedBeforeLaunch(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	f := &fake{name: "claude-code", preID: "native-pre", ackID: "native-pre", out: outcome.Completed}
	f.during = func() {
		if open, err := db.UnfinishedRuns(ctx); err != nil || len(open) != 1 {
			t.Errorf("run not persisted before launch: runs=%d err=%v", len(open), err)
		}
		if id, err := db.NativeID(ctx, 1); err != nil || id != "native-pre" {
			t.Errorf("pre-assigned id not persisted before launch: id=%q err=%v", id, err)
		}
	}
	got, err := Create(ctx, db, f, params)
	if err != nil || got != outcome.Completed {
		t.Fatalf("got %s err=%v", got, err)
	}
	if s := storedOutcome(t, db); s != string(outcome.Completed) {
		t.Fatalf("stored outcome %q", s)
	}
	if s, err := db.DispatchState(ctx, "r1"); err != nil || s != store.DispatchAcknowledged {
		t.Fatalf("dispatch after correlated acknowledgement = %q err=%v, want acknowledged", s, err)
	}
}

func TestHarnessAssignedIDIsRecordedWhenReported(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	f := &fake{name: "codex", ackID: "thread-1", out: outcome.Completed}
	f.during = func() {
		if id, err := db.NativeID(ctx, 1); err != nil || id != "" {
			t.Errorf("native id should be unknown before the harness reports it: id=%q err=%v", id, err)
		}
	}
	if _, err := Create(ctx, db, f, params); err != nil {
		t.Fatal(err)
	}
	if id, err := db.NativeID(ctx, 1); err != nil || id != "thread-1" {
		t.Fatalf("native id %q err=%v, want thread-1", id, err)
	}
	if s, err := db.DispatchState(ctx, "r1"); err != nil || s != store.DispatchAcknowledged {
		t.Fatalf("dispatch after correlated acknowledgement = %q err=%v, want acknowledged", s, err)
	}
}

func TestMismatchedNativeIDMakesRunUnknown(t *testing.T) {
	db := open(t)
	h := &fake{name: "claude-code", preID: "native-expected", ackID: "native-reported", out: outcome.Completed}
	got, err := Create(context.Background(), db, h, params)
	if err == nil || got != outcome.Unknown {
		t.Fatalf("mismatched native id got %q err=%v, want unknown and an error", got, err)
	}
	if storedOutcome(t, db) != string(outcome.Unknown) {
		t.Fatalf("stored outcome = %q, want unknown", storedOutcome(t, db))
	}
}

func TestFinishRunPersistenceFailureDoesNotReturnCompleted(t *testing.T) {
	db := open(t)
	h := &fake{name: "codex", out: outcome.Completed}
	h.during = func() {
		if err := db.Close(); err != nil {
			t.Errorf("close store during harness execution: %v", err)
		}
	}
	got, err := Create(context.Background(), db, h, params)
	if err == nil || got != outcome.Unknown {
		t.Fatalf("persistence failure got %q err=%v, want unknown and an error", got, err)
	}
}

func TestDispatchingIsCommittedBeforeLaunch(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	f := &fake{name: "codex", out: outcome.Completed}
	f.during = func() {
		if s, err := db.DispatchState(ctx, "r1"); err != nil || s != store.DispatchDispatching {
			t.Errorf("dispatch state during launch = %q err=%v, want dispatching", s, err)
		}
	}
	if _, err := Create(ctx, db, f, params); err != nil {
		t.Fatal(err)
	}
}

func TestPausedWorkDoesNotLaunchHarness(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	if err := db.SetWorkPaused(ctx, "w1", true); err != nil {
		t.Fatal(err)
	}
	f := &fake{name: "codex", ackID: "thread-should-not-start", out: outcome.Completed}
	if _, err := Create(ctx, db, f, params); err == nil {
		t.Fatal("Create succeeded for paused work")
	}
	if f.calls != 0 {
		t.Fatalf("harness launched %d times for paused work, want 0", f.calls)
	}
	if got, err := db.DispatchState(ctx, "r1"); err != nil || got != store.DispatchPending {
		t.Fatalf("dispatch for paused work = %q err=%v, want pending", got, err)
	}
}

func TestLegacyCreateAndResumeCannotBypassUnresolvedMainRun(t *testing.T) {
	for _, action := range []string{"create", "resume"} {
		t.Run(action, func(t *testing.T) {
			db := open(t)
			ctx := context.Background()
			if err := db.CreateWork(ctx, "w1", "main-1"); err != nil {
				t.Fatal(err)
			}
			if err := db.CreateConversation(ctx, "conv-1", "w1"); err != nil {
				t.Fatal(err)
			}
			item, err := db.AcceptUserMessage(ctx, "message-main", "conv-1", "first main input", nil)
			if err != nil {
				t.Fatal(err)
			}
			item, found, err := db.ClaimNextMailbox(ctx, "w1")
			if err != nil || !found {
				t.Fatalf("claim found=%v err=%v", found, err)
			}
			if _, err := db.BeginMainRun(ctx, store.MainRunStart{
				RunID: "main-run", OpID: "main-op", WorkID: "w1", MainSessionID: "main-1",
				ConversationID: "conv-1", MailboxSequence: item.Sequence, SourceMessageID: item.MessageID,
				Harness: "codex", WorkingDir: "/work", NativeID: "thread-main", IntentHash: "main-intent", InputSnapshot: `{}`,
			}); err != nil {
				t.Fatal(err)
			}

			h := &fake{name: "codex", preID: "thread-new", ackID: "thread-main", out: outcome.Completed}
			var runErr error
			if action == "create" {
				_, runErr = Create(ctx, db, h, Params{SessionID: "main-1", RunID: "legacy-create", OpID: "legacy-create-op", Dir: "/work", Prompt: "bypass"})
			} else {
				_, runErr = Resume(ctx, db, h, ResumeParams{SessionID: "main-1", RunID: "legacy-resume", OpID: "legacy-resume-op", Prompt: "bypass"})
			}
			if runErr == nil || h.calls != 0 {
				t.Fatalf("legacy %s err=%v launched=%d, want rejection before Harness", action, runErr, h.calls)
			}
			binding, err := db.ActiveBinding(ctx, "main-1")
			if err != nil || binding.NativeID != "thread-main" {
				t.Fatalf("Main binding after rejected %s = %+v err=%v", action, binding, err)
			}
			worker, err := Create(ctx, db, &fake{name: "codex", ackID: "worker-thread", out: outcome.Completed}, Params{
				SessionID: "s1", RunID: "unrelated-worker-run", OpID: "unrelated-worker-op", Dir: "/work", Prompt: "independent work",
			})
			if err != nil || worker != outcome.Completed {
				t.Fatalf("unrelated Worker was blocked by Main Run: outcome=%q err=%v", worker, err)
			}
		})
	}
}

func TestResumeUsesSavedBindingAndCreatesANewRun(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	created, err := Create(ctx, db, &fake{name: "codex", ackID: "thread-1", out: outcome.Completed}, params)
	if err != nil || created != outcome.Completed {
		t.Fatalf("create got %q err=%v", created, err)
	}
	first, ok, err := db.RunForOp(ctx, params.OpID)
	if err != nil || !ok {
		t.Fatalf("first run: ok=%v err=%v", ok, err)
	}

	h := &fake{name: "codex", ackID: "thread-1", out: outcome.Completed}
	got, err := Resume(ctx, db, h, ResumeParams{SessionID: "s1", RunID: "r2", OpID: "op2", Prompt: "continue"})
	if err != nil || got != outcome.Completed {
		t.Fatalf("resume got %q err=%v", got, err)
	}
	if h.calls != 1 || !h.lastReq.Resume || h.lastReq.NativeID != "thread-1" || h.lastReq.Dir != params.Dir || h.lastReq.Prompt != "continue" {
		t.Fatalf("resume request/calls = %+v/%d", h.lastReq, h.calls)
	}
	second, ok, err := db.RunForOp(ctx, "op2")
	if err != nil || !ok || second.ID != "r2" || second.BindingID != first.BindingID {
		t.Fatalf("resumed run = %+v ok=%v err=%v, want new run on binding %d", second, ok, err, first.BindingID.Int64)
	}
	if _, err := Resume(ctx, db, h, ResumeParams{SessionID: "s1", RunID: "r3", OpID: "op2", Prompt: "continue"}); err == nil || h.calls != 1 {
		t.Fatalf("repeated resume op: err=%v harness calls=%d, want error and no second launch", err, h.calls)
	}
}

func TestResumeRejectsBindingWithoutNativeID(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	if _, err := Create(ctx, db, &fake{name: "codex", out: outcome.Completed}, params); err != nil {
		t.Fatal(err)
	}
	h := &fake{name: "codex", out: outcome.Completed}
	if _, err := Resume(ctx, db, h, ResumeParams{SessionID: "s1", RunID: "r2", OpID: "op2", Prompt: "continue"}); err == nil {
		t.Fatal("resume without a native id succeeded")
	}
	if h.calls != 0 {
		t.Fatalf("harness launched %d times without a native id", h.calls)
	}
}

func TestResumeRejectsMismatchedHarness(t *testing.T) {
	db := open(t)
	if _, err := Create(context.Background(), db, &fake{name: "codex", ackID: "thread-1", out: outcome.Completed}, params); err != nil {
		t.Fatal(err)
	}
	h := &fake{name: "claude-code", preID: "other-id", out: outcome.Completed}
	if _, err := Resume(context.Background(), db, h, ResumeParams{SessionID: "s1", RunID: "r2", OpID: "op2", Prompt: "continue"}); err == nil {
		t.Fatal("resume with a different harness succeeded")
	}
	if h.calls != 0 {
		t.Fatalf("mismatched harness launched %d times", h.calls)
	}
}

func TestResumeDoesNotLaunchWhenWorkIsPaused(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	if _, err := Create(ctx, db, &fake{name: "codex", ackID: "thread-1", out: outcome.Completed}, params); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWorkPaused(ctx, "w1", true); err != nil {
		t.Fatal(err)
	}
	h := &fake{name: "codex", ackID: "thread-1", out: outcome.Completed}
	if _, err := Resume(ctx, db, h, ResumeParams{SessionID: "s1", RunID: "r2", OpID: "op2", Prompt: "continue"}); err == nil {
		t.Fatal("resume on paused work succeeded")
	}
	if h.calls != 0 {
		t.Fatalf("harness launched %d times for paused work, want 0", h.calls)
	}
	if state, err := db.DispatchState(ctx, "r2"); err != nil || state != store.DispatchPending {
		t.Fatalf("paused resume dispatch = %q err=%v, want pending", state, err)
	}
}

func TestPauseAfterAuthorizationLeavesRunInFlight(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	f := &fake{name: "codex", ackID: "thread-in-flight", out: outcome.Completed}
	f.during = func() {
		if err := db.SetWorkPaused(ctx, "w1", true); err != nil {
			t.Errorf("pause while authorized run is entering harness: %v", err)
		}
	}
	got, err := Create(ctx, db, f, params)
	if err != nil || got != outcome.Completed {
		t.Fatalf("authorized run after pause got %q err=%v, want completed", got, err)
	}
	if f.calls != 1 {
		t.Fatalf("authorized run launched %d times, want 1", f.calls)
	}
	if state, err := db.DispatchState(ctx, "r1"); err != nil || state != store.DispatchAcknowledged {
		t.Fatalf("dispatch after in-flight run = %q err=%v, want acknowledged", state, err)
	}
}

func TestExecuteErrorIsRecordedAsUnknown(t *testing.T) {
	db := open(t)
	boom := errors.New("boom")
	got, err := Create(context.Background(), db, &fake{name: "codex", out: outcome.Completed, err: boom}, params)
	if !errors.Is(err, boom) || got != outcome.Unknown {
		t.Fatalf("got %s err=%v, want unknown and boom", got, err)
	}
	if s := storedOutcome(t, db); s != string(outcome.Unknown) {
		t.Fatalf("stored outcome %q, want unknown", s)
	}
}

func TestEmptyOutcomeIsRecordedAsUnknown(t *testing.T) {
	db := open(t)
	got, err := Create(context.Background(), db, &fake{name: "codex"}, params)
	if err != nil || got != outcome.Unknown {
		t.Fatalf("got %s err=%v, want unknown", got, err)
	}
	if s := storedOutcome(t, db); s != string(outcome.Unknown) {
		t.Fatalf("stored outcome %q, want unknown", s)
	}
}

func TestRepeatedOpIsNotLaunchedAgain(t *testing.T) {
	db := open(t)
	f := &fake{name: "codex", out: outcome.Completed}
	if _, err := Create(context.Background(), db, f, params); err != nil {
		t.Fatal(err)
	}
	retry := params
	retry.RunID = "r-retry"
	if _, err := Create(context.Background(), db, f, retry); err == nil {
		t.Fatal("a repeated op id was accepted")
	}
	if f.calls != 1 {
		t.Fatalf("harness launched %d times, want 1", f.calls)
	}
}

func TestPendingRunCanBeAuthorizedAfterRestartWithSameIntent(t *testing.T) {
	db := open(t)
	ctx := context.Background()
	request := params
	request.RunID = "r-retry"
	intent, err := intentFingerprint("create", request.SessionID, "codex", request.Dir, request.Prompt)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, created, err := db.BeginFirstRun(ctx, "r-pending", request.SessionID, "codex", request.Dir, "", request.OpID, intent); err != nil || !created {
		t.Fatalf("persist pending intent created=%v err=%v", created, err)
	}
	if rec, err := db.RecoverOnStart(ctx); err != nil || rec.Pending != 1 || rec.Unknown != 0 {
		t.Fatalf("pending recovery=%+v err=%v", rec, err)
	}
	h := &fake{name: "codex", ackID: "thread-pending", out: outcome.Completed}
	result, err := CreateWithOutput(ctx, db, h, request)
	if err != nil || result.Outcome != outcome.Completed || h.calls != 1 {
		t.Fatalf("pending operation outcome=%q err=%v calls=%d", result.Outcome, err, h.calls)
	}
	stored, found, err := db.RunForOp(ctx, request.OpID)
	if err != nil || !found || stored.ID != "r-pending" || stored.Outcome.String != string(outcome.Completed) {
		t.Fatalf("recovered Run=%+v found=%v err=%v", stored, found, err)
	}
}

func TestOutcomeIsRecordedAfterContextCancel(t *testing.T) {
	db := open(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f := &fake{name: "codex", out: outcome.Unknown, err: context.Canceled, during: cancel}
	if _, err := Create(ctx, db, f, params); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v, want context.Canceled", err)
	}
	if open, err := db.UnfinishedRuns(context.Background()); err != nil || len(open) != 0 {
		t.Fatalf("run left unfinished after cancel: runs=%d err=%v", len(open), err)
	}
	if s := storedOutcome(t, db); s != string(outcome.Unknown) {
		t.Fatalf("stored outcome %q, want unknown", s)
	}
}
