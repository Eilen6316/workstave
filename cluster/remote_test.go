package cluster

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	ws "github.com/Eilen6316/workstave"
)

// Drop the host's observation after PostgreSQL settled the job. The kernel
// must not silently conclude success, even though another process saw it.
type disconnected struct{ ws.Harness }

func (d disconnected) Execute(ctx context.Context, r ws.Request, ack func(string)) (ws.Execution, error) {
	result, err := d.Harness.Execute(ctx, r, ack)
	if err != nil {
		return result, err
	}
	return ws.Execution{}, errors.New("lost observation")
}

func TestWorkerProcessRecovery(t *testing.T) {
	if tenant := os.Getenv("WORKSTAVE_CHILD_TENANT"); tenant != "" {
		db, err := sql.Open("postgres", os.Getenv("WORKSTAVE_TEST_POSTGRES"))
		check(t, err)
		defer func() { check(t, db.Close()) }()
		q, err := New(db, tenant, 5*time.Second)
		check(t, err)
		ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
		defer stop()
		l, err := q.claim(ctx, "second-process", "codex")
		check(t, err)
		check(t, q.run(ctx, l, func(ctx context.Context, l Lease, ack func(string)) (ws.Execution, error) {
			ack("remote-session")
			return ws.Execution{Outcome: ws.Completed, Text: "done"}, nil
		}))
		return
	}
	q := queue(t)
	ctx, stop := context.WithTimeout(t.Context(), 30*time.Second)
	defer stop()
	rt, err := ws.Start(ctx, ws.Config{DBPath: filepath.Join(t.TempDir(), "work.db"), NewHarness: func(string) (ws.Harness, error) {
		return disconnected{q.Route(host{})}, nil
	}})
	check(t, err)
	defer func() { check(t, rt.Close()) }()
	check(t, rt.CreateWork(ctx, "w", "codex", t.TempDir()))
	task, _, err := rt.CreateTask(ctx, ws.TaskRequest{WorkID: "w", Title: "test", Goal: "verify", Harness: "codex"})
	check(t, err)
	for {
		var ready bool
		check(t, q.db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM workstave_jobs WHERE tenant=$1 AND state='queued')", q.tenant).Scan(&ready))
		if ready {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestWorkerProcessRecovery$")
	cmd.Env = append(os.Environ(), "WORKSTAVE_CHILD_TENANT="+q.tenant)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("worker process: %v %s", err, out)
	}
	task, err = rt.WaitTask(ctx, task.ID)
	check(t, err)
	if task.State != "needs_reconciliation" {
		t.Fatal(task.State)
	}
	recovered, err := q.RecoverCompleted(ctx, rt, task.ID, task.CurrentRunID, task.ControllerEpoch)
	check(t, err)
	if recovered.State != "pending_acceptance" {
		t.Fatal(recovered.State)
	}
	runs, err := rt.Runs(ctx, task.ID)
	check(t, err)
	if len(runs) != 1 || runs[0].Outcome != "unknown" {
		t.Fatal(runs)
	}
}
