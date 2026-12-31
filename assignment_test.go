package workstave_test

import (
	"context"
	"testing"
	"time"

	"github.com/Eilen6316/workstave"
)

type observer struct {
	fixture
	seen chan workstave.ExecutionToken
}

func (o observer) Execute(ctx context.Context, req workstave.Request, ack func(string)) (workstave.Execution, error) {
	select {
	case o.seen <- req.Worker:
	case <-ctx.Done():
		return workstave.Execution{}, ctx.Err()
	}
	return o.fixture.Execute(ctx, req, ack)
}

func TestWorkerReceivesDurableRunIdentity(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	o := observer{seen: make(chan workstave.ExecutionToken, 1)}
	cfg := config(t, fixture{})
	cfg.NewHarness = func(string) (workstave.Harness, error) { return o, nil }
	rt := start(t, cfg)
	if err := rt.CreateWork(ctx, "w", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	task, _, err := rt.CreateTask(ctx, workstave.TaskRequest{WorkID: "w", Title: "test", Goal: "inspect", Harness: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case id := <-o.seen:
		runs, err := rt.Runs(ctx, task.ID)
		if err != nil || len(runs) != 1 || runs[0].RunID != id.RunID || id.WorkID != "w" || id.TaskID != task.ID || id.OpID == "" || id.IntentHash == "" {
			t.Fatalf("token %+v, runs %+v, err %v", id, runs, err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}
