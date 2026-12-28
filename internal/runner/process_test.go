package runner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/procgroup"
	"github.com/Eilen6316/workstave/internal/store"
)

// The executable fixture emits Claude's stream shape after observing its persisted process
// identity. It exercises the real adapter and child process without a model request.
func TestMain(m *testing.M) {
	if stop := os.Getenv("WORKSTAVE_DISCOVERY_CHILD_STOP"); stop != "" {
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(stop); err == nil {
				return
			}
		}
		return
	}
	path := os.Getenv("WORKSTAVE_PROCESS_CLI_DB")
	if path == "" {
		os.Exit(m.Run())
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	db, err := store.OpenControl(ctx, path)
	if err != nil {
		os.Exit(2)
	}
	defer func() { _ = db.Close() }()
	for {
		run, found, err := db.RunForOp(ctx, "op1")
		if err != nil {
			os.Exit(3)
		}
		if found && run.ProcessID.Valid && run.ProcessStartTime != "" {
			break
		}
		if ctx.Err() != nil {
			os.Exit(4)
		}
		time.Sleep(10 * time.Millisecond)
	}
	var nativeID string
	for i, arg := range os.Args {
		if arg == "--session-id" && i+1 < len(os.Args) {
			nativeID = os.Args[i+1]
		}
	}
	encoder := json.NewEncoder(os.Stdout)
	_ = encoder.Encode(map[string]any{"type": "system", "subtype": "init", "session_id": nativeID})
	_ = encoder.Encode(map[string]any{"type": "result", "subtype": "success", "session_id": nativeID, "result": "fixture complete"})
}

func TestClaudeAdapterPersistsLaunchedProcess(t *testing.T) {
	path := filepath.Join(t.TempDir(), "adapter.db")
	// The child opens the same store to observe the launch callback's committed identity.
	db, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := db.CreateSession(context.Background(), "s1", "w1", "worker"); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	name := "claude"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	binary, err := os.ReadFile(os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), binary, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("WORKSTAVE_PROCESS_CLI_DB", path)
	p := params
	p.Dir = dir
	result, err := Create(context.Background(), db, Claude{}, p)
	if err != nil || result != outcome.Completed {
		t.Fatalf("adapter result=%s err=%v", result, err)
	}
	run, found, err := db.RunForOp(context.Background(), p.OpID)
	if err != nil || !found || !run.ProcessID.Valid || run.ProcessStartTime == "" || run.Dispatch != store.DispatchAcknowledged {
		t.Fatalf("adapter process=%+v found=%t err=%v", run, found, err)
	}
}

// The fake supplies the test process PID. This checks the persistence callback and recovery
// ordering using the real OS identity API, with no claim about a real Harness process.
func TestProcessIdentityIsStoredBeforeAcknowledgement(t *testing.T) {
	db := open(t)
	h := &fake{name: "claude-code", preID: "native-process", ackID: "native-process", out: outcome.Completed}
	h.during = func() {
		h.lastReq.OnProcess(os.Getpid())
		runs, err := db.UnfinishedRuns(context.Background())
		if err != nil || len(runs) != 1 || !runs[0].ProcessID.Valid || runs[0].ProcessID.Int64 != int64(os.Getpid()) || runs[0].ProcessStartTime == "" || runs[0].Dispatch != store.DispatchDispatching {
			t.Fatalf("launch identity before acknowledgement=%+v err=%v", runs, err)
		}
	}
	if result, err := Create(context.Background(), db, h, params); err != nil || result != outcome.Completed {
		t.Fatalf("result=%s err=%v", result, err)
	}
	run, found, err := db.RunForOp(context.Background(), params.OpID)
	if err != nil || !found || run.Dispatch != store.DispatchAcknowledged || run.ProcessStartTime == "" {
		t.Fatalf("acknowledged process=%+v found=%t err=%v", run, found, err)
	}
}

func TestProcessIdentityPersistenceFailureCannotReportSuccess(t *testing.T) {
	db := open(t)
	h := &fake{name: "claude-code", preID: "native-process", ackID: "native-process", out: outcome.Completed}
	h.during = func() { h.lastReq.OnProcess(-1) }
	result, err := Create(context.Background(), db, h, params)
	if err == nil || result != outcome.Unknown || storedOutcome(t, db) != "unknown" {
		t.Fatalf("result=%s err=%v", result, err)
	}
}

func TestStartupDiscoveryPreservesMatchingRunAndMailbox(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "discovery.db")
	db, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	if err := db.CreateWork(ctx, "w1", "main-w1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "c1", "w1"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.AcceptUserMessage(ctx, "m1", "c1", "Review requirements.", nil); err != nil {
		t.Fatal(err)
	}
	item, found, err := db.ClaimNextMailbox(ctx, "w1")
	if err != nil || !found {
		t.Fatalf("claim found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, store.MainRunStart{RunID: "live-main", OpID: item.OpID,
		WorkID: "w1", MainSessionID: "main-w1", ConversationID: "c1", MailboxSequence: item.Sequence,
		SourceMessageID: item.MessageID, Harness: "codex", NativeID: "native-main", IntentHash: "intent", InputSnapshot: `{}`}); err != nil {
		t.Fatal(err)
	}
	start, err := procgroup.StartTime(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err := db.RecordRunProcess(ctx, "live-main", os.Getpid(), start); err != nil {
		t.Fatal(err)
	}
	if err := db.MarkAcknowledged(ctx, "live-main"); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	db, err = store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	result, err := RecoverOnStart(ctx, db)
	if err != nil || result.Running != 1 || result.Unknown != 0 {
		t.Fatalf("startup recovery=%+v err=%v", result, err)
	}
	if err := db.RecoverMailboxOnStart(ctx); err != nil {
		t.Fatal(err)
	}
	mailbox, err := db.MailboxByMessage(ctx, "m1")
	if err != nil || mailbox.State != "processing" || mailbox.Result != "" {
		t.Fatalf("matching live mailbox=%+v err=%v", mailbox, err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "w1"); err != nil || found {
		t.Fatalf("live Main was dispatched again found=%t err=%v", found, err)
	}
	if err := db.CreateSession(ctx, "unrelated", "other-work", "worker"); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err := db.BeginFirstRun(ctx, "unrelated-run", "unrelated", "codex", "", "", "unrelated-op", "unrelated-intent"); err != nil {
		t.Fatalf("unrelated Session was blocked: %v", err)
	}
	if err := db.AuthorizeDispatch(ctx, "unrelated-run"); err != nil {
		t.Fatalf("unrelated dispatch was blocked: %v", err)
	}
}
