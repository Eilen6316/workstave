package workstave_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Eilen6316/workstave"
)

func TestResumeWaitAfterTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	rt := start(t, config(t, fixture{reply: `{"reply":"ready","changes":[],"input_assessment":"other"}`}))
	if err := rt.CreateWork(ctx, "w", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := rt.CreateConversation(ctx, "w", "c"); err != nil {
		t.Fatal(err)
	}
	if err := rt.SetPaused(ctx, "w", true); err != nil {
		t.Fatal(err)
	}
	item, err := rt.Send(ctx, "c", "m", "Hello")
	if err != nil {
		t.Fatal(err)
	}
	short, stop := context.WithTimeout(ctx, 75*time.Millisecond)
	defer stop()
	if _, err := rt.WaitMessage(short, "m"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline while paused, got %v", err)
	}
	if err := rt.SetPaused(ctx, "w", false); err != nil {
		t.Fatal(err)
	}
	answer, err := rt.WaitMessage(ctx, "m")
	if err != nil || answer.Item.OpID != item.OpID || answer.Reply == nil || answer.Reply.Body != "ready" {
		t.Fatalf("resume: %+v, %v", answer, err)
	}
}

func TestCustomNamesAreValidatedAndScoped(t *testing.T) {
	ctx := t.Context()
	for _, names := range [][]string{{"codex"}, {"bad name"}, {"x", "x"}, {""}} {
		cfg := config(t, fixture{})
		cfg.AdditionalHarnesses = names
		if rt, err := workstave.Start(ctx, cfg); err == nil {
			_ = rt.Close()
			t.Fatalf("accepted invalid names %q", names)
		}
	}
	cfg := config(t, fixture{})
	cfg.AdditionalHarnesses = []string{"local"}
	owner := start(t, cfg)
	cfg.AdditionalHarnesses[0] = "changed"
	other := start(t, config(t, fixture{}))
	if err := owner.CreateWork(ctx, "w", "local", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := other.CreateWork(ctx, "w", "local", t.TempDir()); err == nil {
		t.Fatal("registration leaked across instances")
	}
	if _, err := owner.SetDelegationPolicy(ctx, "w", []string{"changed"}, "manual"); err == nil {
		t.Fatal("mutating config changed the active registry")
	}
}
