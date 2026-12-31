package cluster

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	ws "github.com/Eilen6316/workstave"
	"github.com/lib/pq"
)

// Only this test client's new connections fail. Never stop a shared server.
type testLink struct{ down atomic.Bool }

func (d *testLink) Dial(network, addr string) (net.Conn, error) {
	return d.DialTimeout(network, addr, 3*time.Second)
}
func (d *testLink) DialTimeout(network, addr string, timeout time.Duration) (net.Conn, error) {
	if d.down.Load() {
		return nil, errors.New("simulated database link loss")
	}
	return net.DialTimeout(network, addr, timeout)
}

func TestDatabaseLossBeforeSettlement(t *testing.T) {
	q := queue(t)
	link := new(testLink)
	connector, err := pq.NewConnector(os.Getenv("WORKSTAVE_TEST_POSTGRES"))
	check(t, err)
	connector.Dialer(link)
	client := sql.OpenDB(connector)
	client.SetMaxIdleConns(0)
	defer func() { check(t, client.Close()) }()
	node, err := New(client, q.tenant, q.ttl)
	check(t, err)
	l := active(t, node, "cut")
	link.down.Store(true)
	if err = node.finish(t.Context(), l, ws.Execution{Outcome: ws.Completed}); err == nil {
		t.Fatal("settled during partition")
	}
	link.down.Store(false)
	check(t, client.PingContext(t.Context()))
	expire(t, q, "cut")
	_, err = q.Sweep(t.Context())
	check(t, err)
	state, result, err := node.Inspect(t.Context(), "cut")
	check(t, err)
	if state != "unknown" || result.Outcome != ws.Unknown {
		t.Fatalf("unobserved result: %s %+v", state, result)
	}
	if !errors.Is(node.finish(t.Context(), l, ws.Execution{Outcome: ws.Completed}), ErrFenced) {
		t.Fatal("accepted late success")
	}
}

// Crash after committing tool intent but before recording a receipt. The
// parent must observe the actual process exit before it expires the lease.
func TestProcessLossDuringEffect(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	if tenant := os.Getenv("WORKSTAVE_CRASH_CHILD"); tenant != "" {
		db, err := sql.Open("postgres", os.Getenv("WORKSTAVE_TEST_POSTGRES"))
		check(t, err)
		q, err := New(db, tenant, 10*time.Second)
		check(t, err)
		l := active(t, q, "lost")
		_, err = q.Effect(ctx, l, "publish", "v1", func(context.Context, string) (string, error) {
			os.Exit(23)
			return "", nil
		})
		t.Fatalf("child unexpectedly returned: %v", err)
	}
	q := queue(t)
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestProcessLossDuringEffect$")
	cmd.Env = append(os.Environ(), "WORKSTAVE_CRASH_CHILD="+q.tenant)
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 23 {
		t.Fatalf("crash: %v %s", err, out)
	}
	expire(t, q, "lost")
	start := time.Now()
	n, err := q.Sweep(ctx)
	check(t, err)
	if n != 1 {
		t.Fatal("did not recover lost attempt")
	}
	if _, err = q.claim(ctx, "standby", "codex"); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("automatic replay: %v", err)
	}
	// Simulate a separately authorized follow-up on a different worker.
	next := active(t, q, "follow-up")
	_, err = q.Effect(ctx, next, "publish", "v1", func(context.Context, string) (string, error) {
		t.Fatal("duplicate external call")
		return "", nil
	})
	if !errors.Is(err, ErrUnconfirmed) {
		t.Fatalf("expected an evidence check, got %v", err)
	}
	t.Logf("expiry to blocked replay: %s", time.Since(start))
}

// Keep the sample bounded even during adaptive benchmark calibration.
func BenchmarkDispatchLatency(b *testing.B) {
	q := queue(b)
	ctx := b.Context()
	samples := make([]time.Duration, 0, 10000)
	i := 0
	b.ResetTimer()
	for b.Loop() {
		start := time.Now()
		i++
		check(b, q.submit(ctx, sample(fmt.Sprint(i))))
		l, err := q.claim(ctx, "node", "codex")
		check(b, err)
		check(b, q.start(ctx, l))
		d := time.Since(start)
		if len(samples) < cap(samples) {
			samples = append(samples, d)
		} else {
			samples[(i-1)%len(samples)] = d
		}
		check(b, q.finish(ctx, l, ws.Execution{Outcome: ws.Completed}))
	}
	slices.Sort(samples)
	for _, pct := range []int{50, 95, 99} {
		b.ReportMetric(float64(samples[(len(samples)*pct+99)/100-1].Nanoseconds())/1e6, fmt.Sprintf("p%d-ms", pct))
	}
	b.ReportMetric(float64(i)/b.Elapsed().Seconds(), "runs/s")
}
