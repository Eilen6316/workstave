package workstave_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Eilen6316/workstave"
	"github.com/Eilen6316/workstave/protocol"
)

type fixture struct {
	reply string
	block chan struct{}
}

func (fixture) Name() string        { return "codex" }
func (fixture) NewNativeID() string { return "" }

func (f fixture) Execute(ctx context.Context, req workstave.Request, ack func(string)) (workstave.Execution, error) {
	if req.NativeID == "" {
		ack("test-" + time.Now().Format("150405.000000000"))
	} else {
		ack(req.NativeID)
	}
	if req.OutputSchema != "" {
		if req.OutputSchema != protocol.MainReplySchema() {
			return workstave.Execution{Outcome: workstave.Failed}, nil
		}
		if req.Resume {
			return workstave.Execution{Outcome: workstave.Completed, Text: `{"reply":"review","changes":[],"input_assessment":"other"}`}, nil
		}
		return workstave.Execution{Outcome: workstave.Completed, Text: f.reply}, nil
	}
	if f.block != nil {
		close(f.block)
		<-ctx.Done()
		return workstave.Execution{Outcome: workstave.Unknown}, ctx.Err()
	}
	return workstave.Execution{Outcome: workstave.Completed, Text: "checked"}, nil
}

func config(t *testing.T, f fixture) workstave.Config {
	t.Helper()
	cfg := workstave.Config{DBPath: filepath.Join(t.TempDir(), "workstave.db")}
	cfg.NewHarness = func(string) (workstave.Harness, error) { return f, nil }
	return cfg
}

func start(t *testing.T, cfg workstave.Config) *workstave.Runtime {
	t.Helper()
	rt, err := workstave.Start(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := rt.Close(); err != nil {
			t.Error(err)
		}
	})
	return rt
}

func eventually(t *testing.T, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for persisted state")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestEmbeddedDelegationAndRecovery(t *testing.T) {
	ctx := t.Context()
	reply, err := os.ReadFile("protocol/examples/main-reply.json")
	if err != nil {
		t.Fatal(err)
	}
	cfg := config(t, fixture{reply: string(reply)})
	rt := start(t, cfg)
	if url, token := rt.Endpoint(); url != "" || token != "" {
		t.Fatal("API enabled without a listen address")
	}
	if other, err := workstave.Start(ctx, cfg); err == nil {
		_ = other.Close()
		t.Fatal("second owner acquired the same state directory")
	}
	if err := rt.CreateWork(ctx, "w", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := rt.SetDelegationPolicy(ctx, "w", []string{"codex"}, "manual"); err != nil {
		t.Fatal(err)
	}
	if err := rt.CreateConversation(ctx, "w", "c"); err != nil {
		t.Fatal(err)
	}
	if err := rt.SetPaused(ctx, "w", true); err != nil {
		t.Fatal(err)
	}
	const body = "导出格式必须为 CSV。请安排检查示例表头。"
	item, err := rt.Send(ctx, "c", "m", body)
	if err != nil {
		t.Fatal(err)
	}
	again, err := rt.Send(ctx, "c", "m", body)
	if err != nil || again.OpID != item.OpID {
		t.Fatalf("message replay: %+v, %v", again, err)
	}
	if _, err := rt.Send(ctx, "c", "m", "changed"); err == nil {
		t.Fatal("accepted a conflicting message")
	}
	if err := rt.Close(); err != nil {
		t.Fatal(err)
	}
	rt = start(t, cfg)
	status, err := rt.Status(ctx, "w")
	if err != nil || !status.Paused || status.PendingCount != 1 {
		t.Fatalf("restored status: %+v, %v", status, err)
	}
	if err := rt.SetPaused(ctx, "w", false); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		m, err := rt.Mailbox(ctx, "m")
		return err == nil && m.Result == "completed"
	})
	facts, err := rt.Facts(ctx, "w")
	if err != nil || len(facts) != 1 || facts[0].Value != "CSV" {
		t.Fatalf("facts: %+v, %v", facts, err)
	}
	task, err := rt.Task(ctx, "t-export")
	if err != nil || !task.ApprovalPending || task.RunCount != 0 {
		t.Fatalf("expected manual approval: %+v, %v", task, err)
	}
	if _, err := rt.ApproveTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		current, err := rt.Task(ctx, task.ID)
		return err == nil && current.State == "pending_acceptance"
	})
	if err := rt.AcceptTask(ctx, task.ID, task.ControllerEpoch+1); err == nil {
		t.Fatal("accepted stale controller epoch")
	}
	if err := rt.AcceptTask(ctx, task.ID, task.ControllerEpoch); err != nil {
		t.Fatal(err)
	}
	runs, err := rt.Runs(ctx, task.ID)
	if err != nil || len(runs) != 1 || runs[0].Outcome != "completed" {
		t.Fatalf("runs: %+v, %v", runs, err)
	}
}

func TestCancelActiveTask(t *testing.T) {
	ctx := t.Context()
	started := make(chan struct{})
	rt := start(t, config(t, fixture{block: started}))
	if err := rt.CreateWork(ctx, "w", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	task, created, err := rt.CreateTask(ctx, workstave.TaskRequest{
		WorkID: "w", OpID: "op", Title: "wait", Goal: "wait for cancellation", Harness: "codex",
	})
	if err != nil || !created {
		t.Fatalf("create task: %v, %v", created, err)
	}
	select {
	case <-started:
	case <-time.After(15 * time.Second):
		t.Fatal("worker did not start")
	}
	if _, err := rt.CancelTask(ctx, task.ID); err != nil {
		t.Fatal(err)
	}
	eventually(t, func() bool {
		current, err := rt.Task(ctx, task.ID)
		return err == nil && current.State == "cancelled"
	})
}

func TestOptionalAPIAndShutdown(t *testing.T) {
	cfg := config(t, fixture{})
	cfg.ListenAddr = "0.0.0.0:0"
	if rt, err := workstave.Start(t.Context(), cfg); err == nil {
		_ = rt.Close()
		t.Fatal("allowed a non-loopback listener")
	}
	cfg.ListenAddr = "127.0.0.1:0"
	rt := start(t, cfg)
	url, token := rt.Endpoint()
	client := &http.Client{Timeout: 10 * time.Second}
	resp, err := client.Get(url + "/v1/health")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated health: %d", resp.StatusCode)
	}
	if err := rt.CreateWork(t.Context(), "w", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url+"/v1/works/w/events/stream", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	stream, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()
	if stream.StatusCode != http.StatusOK {
		t.Fatalf("stream: %d", stream.StatusCode)
	}
	path := filepath.Join(filepath.Dir(cfg.DBPath), "daemon.json")
	raw, err := os.ReadFile(path)
	if err != nil || !json.Valid(raw) {
		t.Fatalf("runtime discovery: %v", err)
	}
	if err := rt.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := io.ReadAll(stream.Body); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("discovery file after shutdown: %v", err)
	}
}
