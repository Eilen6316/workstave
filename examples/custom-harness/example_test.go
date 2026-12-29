package examples

import (
	"context"
	"crypto/rand"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Eilen6316/workstave"
)

type echo struct{}

func (echo) Name() string        { return "my-agent" }
func (echo) NewNativeID() string { return rand.Text() }

func (echo) Execute(ctx context.Context, r workstave.Request, ack func(string)) (workstave.Execution, error) {
	if err := ctx.Err(); err != nil {
		return workstave.Execution{Outcome: workstave.Unknown}, err
	}
	ack(r.NativeID)
	const reply = `{"reply":"hello","conversation_title":"","changes":[],"input_assessment":"other","delegations":[],"task_actions":[]}`
	return workstave.Execution{Outcome: workstave.Completed, Text: reply}, nil
}

func TestCustomHarness(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cfg := workstave.Config{DBPath: filepath.Join(t.TempDir(), "work.db")}
	cfg.AdditionalHarnesses = []string{"my-agent"}
	cfg.NewHarness = func(name string) (workstave.Harness, error) {
		if name != "my-agent" {
			return nil, fmt.Errorf("unconfigured adapter %q", name)
		}
		return echo{}, nil
	}
	rt, err := workstave.Start(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rt.Close(); err != nil {
			t.Error(err)
		}
	}()
	if err := rt.CreateWork(ctx, "w", "my-agent", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := rt.CreateConversation(ctx, "w", "chat"); err != nil {
		t.Fatal(err)
	}
	answer, err := rt.Ask(ctx, "chat", "m1", "Hello")
	if err != nil || answer.Reply == nil || answer.Reply.Body != "hello" {
		t.Fatalf("answer: %+v, err: %v", answer, err)
	}
	t.Log(answer.Reply.Body)
}
