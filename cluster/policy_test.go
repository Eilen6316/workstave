package cluster

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	ws "github.com/Eilen6316/workstave"
)

func TestAdmissionAndPrepaidBudget(t *testing.T) {
	q := queue(t)
	ctx := t.Context()
	check(t, q.Configure(ctx, Limits{Active: 2, PerWork: 1, Tokens: 10, CostMicros: 15, Tools: 1}))
	for _, id := range []string{"one", "two", "three", "four"} {
		a := sample(id)
		if id == "three" || id == "four" {
			a.Token.WorkID = id
		}
		check(t, q.submit(ctx, a))
	}
	var wg sync.WaitGroup
	results := make(chan Lease, 10)
	for i := range 10 {
		wg.Go(func() {
			l, err := q.claim(ctx, fmt.Sprint(i), "codex")
			if err == nil {
				results <- l
			} else if !errors.Is(err, sql.ErrNoRows) {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if len(results) != 2 {
		t.Fatalf("admitted %d", len(results))
	}
	l := <-results
	if l.Token.WorkID == (<-results).Token.WorkID {
		t.Fatal("per-work cap exceeded")
	}
	check(t, q.start(ctx, l))
	check(t, q.Reserve(ctx, l, 8, 10))
	if !errors.Is(q.Reserve(ctx, l, 3, 0), ErrBudget) || !errors.Is(q.Reserve(ctx, l, 1, 6), ErrBudget) {
		t.Fatal("over budget")
	}
	check(t, q.Reserve(ctx, l, 2, 5))
	count := 0
	call := func(context.Context, string) (string, error) { count++; return "ok", nil }
	for _, op := range []string{"a", "a"} {
		_, err := q.Effect(ctx, l, op, "i", call)
		check(t, err)
	}
	if _, err := q.Effect(ctx, l, "b", "i", call); !errors.Is(err, ErrBudget) || count != 1 {
		t.Fatal(count, err)
	}
}

func TestFairRotationAndDeadline(t *testing.T) {
	a, b := queue(t), queue(t)
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	check(t, a.Configure(ctx, Limits{Timeout: 50 * time.Millisecond}))
	for _, q := range []*Queue{a, b} {
		for _, id := range []string{"one", "two"} {
			check(t, q.submit(ctx, sample(id)))
		}
	}
	var order []string
	w := Worker{ID: "shared", Harness: "codex", Handle: func(ctx context.Context, l Lease, _ func(string)) (ws.Execution, error) {
		order = append(order, l.Tenant())
		if l.Queue() == a {
			<-ctx.Done()
		}
		if len(order) == 4 {
			cancel()
		}
		return ws.Execution{Outcome: ws.Completed}, nil
	}}
	err := ServeFair(ctx, w, []*Queue{a, b})
	if !errors.Is(err, context.Canceled) || len(order) != 4 || order[0] != a.tenant || order[1] != b.tenant || order[2] != a.tenant || order[3] != b.tenant {
		t.Fatal(order, err)
	}
	_, e, err := a.Inspect(t.Context(), "one")
	check(t, err)
	if e.Outcome != ws.Unknown {
		t.Fatal("deadline became success")
	}
}

func BenchmarkPostgresRoundTrip(b *testing.B) {
	q := queue(b)
	ctx := b.Context()
	b.ResetTimer()
	for b.Loop() {
		a := sample(fmt.Sprint(b.N, "-", time.Now().UnixNano()))
		if err := q.submit(ctx, a); err != nil {
			b.Fatal(err)
		}
		l, err := q.claim(ctx, "slot", "codex")
		if err != nil {
			b.Fatal(err)
		}
		if err = q.start(ctx, l); err != nil {
			b.Fatal(err)
		}
		if err = q.finish(ctx, l, ws.Execution{Outcome: ws.Completed}); err != nil {
			b.Fatal(err)
		}
	}
}
