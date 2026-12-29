package examples

import (
	"testing"

	"github.com/Eilen6316/workstave/examples/internal/demo"
)

func TestSharedWork(t *testing.T) {
	ctx := demo.Context(t)
	rt := demo.Start(t, demo.Config(t))
	demo.Check(t, rt.CreateWork(ctx, "w", "planner", t.TempDir()))
	for _, id := range []string{"spec", "review"} {
		demo.Check(t, rt.CreateConversation(ctx, "w", id))
	}
	_, err := rt.Ask(ctx, "spec", "m1", "Export CSV")
	demo.Check(t, err)
	answer, err := rt.Ask(ctx, "review", "m2", "Which format?")
	demo.Check(t, err)
	history, err := rt.History(ctx, "review")
	demo.Check(t, err)
	if answer.Reply == nil || answer.Reply.Body != "CSV" || len(history) != 2 {
		t.Fatalf("expected shared fact and independent history: %+v", history)
	}
	t.Log(answer.Reply.Body)
}
