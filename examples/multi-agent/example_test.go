package examples

import (
	"testing"

	"github.com/Eilen6316/workstave/examples/internal/demo"
)

func TestMultiAgent(t *testing.T) {
	ctx := demo.Context(t)
	rt := demo.Start(t, demo.Config(t))
	demo.Check(t, rt.CreateWork(ctx, "w", "planner", t.TempDir()))
	demo.Check(t, rt.CreateConversation(ctx, "w", "chat"))
	_, err := rt.SetDelegationPolicy(ctx, "w", []string{"checker"}, "manual")
	demo.Check(t, err)
	_, err = rt.Ask(ctx, "chat", "m1", "Check the header")
	demo.Check(t, err)
	proposal, err := rt.WaitTask(ctx, "check")
	demo.Check(t, err)
	if !proposal.ApprovalPending || proposal.RunCount != 0 {
		t.Fatalf("expected a proposal: %+v", proposal)
	}
	_, err = rt.ApproveTask(ctx, proposal.ID)
	demo.Check(t, err)
	result, err := rt.WaitTask(ctx, proposal.ID)
	demo.Check(t, err)
	if result.State != "pending_acceptance" || result.ResultSummary != "id,name" {
		t.Fatalf("unexpected result: %+v", result)
	}
	demo.Check(t, rt.AcceptTask(ctx, result.ID, result.ControllerEpoch))
	t.Log("accepted", result.ResultSummary)
}
