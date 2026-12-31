package cluster

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	ws "github.com/Eilen6316/workstave"
)

func queue(t testing.TB) *Queue {
	t.Helper()
	dsn := os.Getenv("WORKSTAVE_TEST_POSTGRES")
	if dsn == "" {
		t.Skip("set WORKSTAVE_TEST_POSTGRES to a disposable PostgreSQL database")
	}
	db, err := sql.Open("postgres", dsn)
	check(t, err)
	t.Cleanup(func() { check(t, db.Close()) })
	q, err := New(db, rand.Text(), 5*time.Second)
	check(t, err)
	check(t, q.Install(t.Context()))
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_, err := db.ExecContext(ctx, "DELETE FROM workstave_jobs WHERE tenant=$1", q.tenant)
		check(t, err)
		_, err = db.ExecContext(ctx, "DELETE FROM workstave_limits WHERE tenant=$1", q.tenant)
		check(t, err)
	})
	return q
}

func check(t testing.TB, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func sample(id string) Assignment {
	return Assignment{Token: ws.ExecutionToken{RunID: id, TaskID: id, WorkID: "work", OpID: "op-" + id, IntentHash: "hash"}, Harness: "codex"}
}

func expire(t *testing.T, q *Queue, id string) {
	_, err := q.db.ExecContext(t.Context(), "UPDATE workstave_jobs SET lease_until=clock_timestamp()-interval '1 minute' WHERE tenant=$1 AND run_id=$2", q.tenant, id)
	check(t, err)
}

func TestExclusiveClaimAndFencing(t *testing.T) {
	ctx := t.Context()
	q := queue(t)
	check(t, q.submit(ctx, sample("run")))
	var wg sync.WaitGroup
	got := make(chan Lease, 10)
	for i := range 10 {
		wg.Go(func() {
			l, err := q.claim(ctx, fmt.Sprint(i), "codex")
			if err == nil {
				got <- l
			} else if !errors.Is(err, sql.ErrNoRows) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(got) != 1 {
		t.Fatalf("got %d claims", len(got))
	}
	old := <-got
	expire(t, q, "run")
	next, err := q.claim(ctx, old.Worker, "codex")
	check(t, err)
	if next.Epoch <= old.Epoch || !errors.Is(q.start(ctx, old), ErrFenced) {
		t.Fatal("stale start")
	}
	check(t, q.start(ctx, next))
	if !errors.Is(q.heartbeat(ctx, old), ErrFenced) || !errors.Is(q.finish(ctx, old, ws.Execution{Outcome: ws.Completed}), ErrFenced) {
		t.Fatal("stale writer")
	}
	check(t, q.heartbeat(ctx, next))
	expire(t, q, "run")
	if _, err := q.claim(ctx, "other", "codex"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("reissued started work: %v", err)
	}
	if !errors.Is(q.finish(ctx, next, ws.Execution{Outcome: ws.Completed}), ErrFenced) {
		t.Fatal("accepted expired result")
	}
	n, err := q.Sweep(ctx)
	check(t, err)
	state, e, err := q.Inspect(ctx, "run")
	check(t, err)
	if n != 1 || state != "unknown" || e.Outcome != ws.Unknown {
		t.Fatal(n, state, e)
	}
}

type host struct{}

func (host) Name() string        { return "codex" }
func (host) NewNativeID() string { return "" }
func (host) Execute(context.Context, ws.Request, func(string)) (ws.Execution, error) {
	panic("worker ran locally")
}

func TestEmbeddedRemoteWorker(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	q := queue(t)
	q.poll = 20 * time.Millisecond
	rt, err := ws.Start(ctx, ws.Config{DBPath: filepath.Join(t.TempDir(), "work.db"), NewHarness: func(string) (ws.Harness, error) { return q.Route(host{}), nil }})
	check(t, err)
	defer func() { check(t, rt.Close()) }()
	check(t, rt.CreateWork(ctx, "w", "codex", t.TempDir()))
	task, _, err := rt.CreateTask(ctx, ws.TaskRequest{WorkID: "w", Title: "check", Goal: "test", Harness: "codex"})
	check(t, err)
	done := make(chan error, 1)
	go func() {
		done <- q.Serve(ctx, Worker{ID: "node", Harness: "codex", Handle: func(ctx context.Context, l Lease, ack func(string)) (ws.Execution, error) {
			if l.Token.TaskID != task.ID || l.Prompt == "" {
				return ws.Execution{}, errors.New("bad payload")
			}
			ack("native")
			return ws.Execution{Outcome: ws.Completed, Text: "observed"}, nil
		}})
	}()
	result, err := rt.WaitTask(ctx, task.ID)
	cancel()
	if serveErr := <-done; serveErr != nil && !errors.Is(serveErr, context.Canceled) {
		t.Fatal(serveErr)
	}
	check(t, err)
	if result.State != "pending_acceptance" {
		t.Fatalf("unexpected state %s", result.State)
	}
}

func TestRevokeActiveWorker(t *testing.T) {
	q := queue(t)
	ctx, cancel := context.WithTimeout(t.Context(), 8*time.Second)
	defer cancel()
	check(t, q.submit(ctx, sample("run")))
	l, err := q.claim(ctx, "worker", "codex")
	check(t, err)
	err = q.run(ctx, l, func(exec context.Context, l Lease, _ func(string)) (ws.Execution, error) {
		stopped, stop := context.WithCancel(ctx)
		stop()
		if _, err := q.wait(stopped, "run", func(string) {}); !errors.Is(err, context.Canceled) {
			t.Error(err)
		}
		<-exec.Done()
		return ws.Execution{Outcome: ws.Completed}, nil
	})
	if !errors.Is(err, ErrFenced) || ctx.Err() != nil {
		t.Fatalf("lost revocation: %v", err)
	}
}

func TestOwnerLossBlocksLaunchAndLateResults(t *testing.T) {
	q := queue(t)
	ctx := t.Context()
	check(t, q.submit(ctx, sample("queued")))
	l, err := q.claim(ctx, "slot", "codex")
	check(t, err)
	activeLease := active(t, q, "started")
	_, err = q.db.ExecContext(ctx, "UPDATE workstave_jobs SET owner_until=clock_timestamp() WHERE tenant=$1", q.tenant)
	check(t, err)
	if !errors.Is(q.start(ctx, l), ErrFenced) {
		t.Fatal("ownerless lease started")
	}
	if !errors.Is(q.finish(ctx, activeLease, ws.Execution{Outcome: ws.Completed}), ErrFenced) {
		t.Fatal("ownerless write accepted")
	}
	n, err := q.Sweep(ctx)
	check(t, err)
	if n != 2 {
		t.Fatalf("swept %d", n)
	}
	if _, err = q.claim(ctx, "other", "codex"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatal("orphan reissued", err)
	}
}
