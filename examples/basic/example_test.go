package examples

import (
	"testing"

	"github.com/Eilen6316/workstave/examples/internal/demo"
)

func TestBasic(t *testing.T) {
	ctx := demo.Context(t)
	rt := demo.Start(t, demo.Config(t))
	demo.Check(t, rt.CreateWork(ctx, "w", "planner", t.TempDir()))
	demo.Check(t, rt.CreateConversation(ctx, "w", "chat"))
	answer, err := rt.Ask(ctx, "chat", "msg-1", "Are you ready?")
	demo.Check(t, err)
	if answer.Reply == nil || answer.Reply.Body != "ready" {
		t.Fatalf("missing reply: %+v", answer)
	}
	t.Log(answer.Reply.Body)
}
