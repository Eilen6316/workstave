package cluster

import (
	"context"
	"testing"

	ws "github.com/Eilen6316/workstave"
)

type capturing struct {
	host
	seen ws.Request
}

func (c *capturing) Execute(_ context.Context, r ws.Request, _ func(string)) (ws.Execution, error) {
	c.seen = r
	return ws.Execution{Outcome: ws.Completed}, nil
}

func TestAdapterChecksWorkspaceAndBudget(t *testing.T) {
	c := &capturing{}
	path := t.TempDir()
	l := Lease{Assignment: sample("first")}
	l.Dir = "host"
	l.Resume = true
	l.NativeID = "session"
	l.Prompt = "check"
	handle := Adapt(c, func(context.Context, Lease) (string, error) { return path, nil })
	l.limits.Tokens = 10
	if _, err := handle(t.Context(), l, nil); err == nil || c.seen.Dir != "" {
		t.Fatal("unmetered execution")
	}
	l.limits.Tokens = 0
	_, err := handle(t.Context(), l, nil)
	check(t, err)
	if c.seen.Dir != path || c.seen.NativeID != l.NativeID || !c.seen.Resume || c.seen.Worker != l.Token || c.seen.Prompt != l.Prompt {
		t.Fatal("lost assignment")
	}
	for _, name := range []string{"codex", "claude-code", "pi"} {
		h, err := ws.BuiltinHarnesses("")(name)
		check(t, err)
		if h.Name() != name {
			t.Fatal(h.Name())
		}
	}
}
