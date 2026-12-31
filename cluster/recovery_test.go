package cluster

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"testing"

	ws "github.com/Eilen6316/workstave"
)

func active(t *testing.T, q *Queue, id string) Lease {
	t.Helper()
	a := sample(id)
	a.Token.TaskID = "task"
	check(t, q.submit(t.Context(), a))
	l, err := q.claim(t.Context(), "node-"+id, a.Harness)
	check(t, err)
	check(t, q.start(t.Context(), l))
	return l
}

func TestRecoveryAcrossAttempts(t *testing.T) {
	q := queue(t)
	ctx := t.Context()
	first := active(t, q, "one")
	c := Checkpoint{Sequence: 1, Revision: "source-v1", Progress: "prepared"}
	dir := t.TempDir()
	check(t, os.WriteFile(filepath.Join(dir, "result"), []byte("artifact"), 0600))
	check(t, c.Capture(dir, "result"))
	check(t, q.Save(ctx, first, c))
	if q.Save(ctx, first, c) == nil {
		t.Fatal("overwrote checkpoint")
	}
	calls := 0
	tool := func(context.Context, string) (string, error) { calls++; return "", context.DeadlineExceeded }
	if _, err := q.Effect(ctx, first, "publish", "intent", tool); !errors.Is(err, ErrUnconfirmed) {
		t.Fatal(err)
	}
	check(t, q.finish(ctx, first, ws.Execution{Outcome: ws.Completed}))
	state, _, err := q.Inspect(ctx, "one")
	check(t, err)
	if state != "unknown" {
		t.Fatal("accepted unresolved side effect")
	}
	second := active(t, q, "two")
	if err := q.Save(ctx, first, c); !errors.Is(err, ErrFenced) {
		t.Fatal(err)
	}
	if _, err = q.Load(ctx, second, "one", "source-v2"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("stale checkpoint", err)
	}
	cp, err := q.Load(ctx, second, "one", "source-v1")
	check(t, err)
	path, err := cp.Restore(t.TempDir())
	check(t, err)
	data, err := os.ReadFile(filepath.Join(path, "result"))
	check(t, err)
	if string(data) != "artifact" || cp.Progress != "prepared" {
		t.Fatal("bad restore")
	}
	if _, err = q.Effect(ctx, second, "publish", "intent", tool); !errors.Is(err, ErrUnconfirmed) {
		t.Fatal(err)
	}
	_, err = q.VerifyEffect(ctx, second, "publish", "intent", func(context.Context, string) (string, error) { return "receipt", nil })
	check(t, err)
	receipt, err := q.Effect(ctx, second, "publish", "intent", tool)
	check(t, err)
	if _, err = q.Effect(ctx, second, "publish", "other", tool); err == nil {
		t.Fatal("conflicting request")
	}
	if calls != 1 || receipt != "receipt" {
		t.Fatal(calls, receipt)
	}
	check(t, q.finish(ctx, second, ws.Execution{Outcome: ws.Completed}))
	if err = q.finish(ctx, second, ws.Execution{Outcome: ws.Failed}); !errors.Is(err, ErrFenced) {
		t.Fatal(err)
	}
}

func TestCheckpointPaths(t *testing.T) {
	for _, name := range []string{"../outside", "/file", ".env", "a/.git/config", "C:/file", "a\\b"} {
		c := Checkpoint{Files: map[string][]byte{name: nil}}
		if _, err := c.Restore(t.TempDir()); err == nil {
			t.Fatal(name)
		}
	}
}
