package examples

import (
	"testing"

	"github.com/Eilen6316/workstave/examples/internal/demo"
)

func TestRecovery(t *testing.T) {
	ctx := demo.Context(t)
	cfg := demo.Config(t)
	first := demo.Start(t, cfg)
	demo.Check(t, first.CreateWork(ctx, "w", "planner", t.TempDir()))
	demo.Check(t, first.CreateConversation(ctx, "w", "chat"))
	demo.Check(t, first.SetPaused(ctx, "w", true))
	item, err := first.Send(ctx, "chat", "m1", "Can you resume?")
	demo.Check(t, err)
	demo.Check(t, first.Close())

	second := demo.Start(t, cfg)
	demo.Check(t, second.SetPaused(ctx, "w", false))
	answer, err := second.WaitMessage(ctx, item.MessageID)
	demo.Check(t, err)
	if answer.Item.OpID != item.OpID || answer.Reply == nil {
		t.Fatalf("lost original operation: %+v", answer)
	}
	t.Log("resumed", answer.Item.MessageID)
}
