// Package demo provides deterministic adapters for the offline examples only.
package demo

import (
	"context"
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Eilen6316/workstave"
)

// Config uses a temporary database and never launches a real harness.
func Config(t *testing.T) workstave.Config {
	t.Helper()
	return workstave.Config{
		DBPath:              filepath.Join(t.TempDir(), "state.db"),
		AdditionalHarnesses: []string{"planner", "checker"},
		NewHarness:          Factory,
	}
}

func Factory(name string) (workstave.Harness, error) {
	switch name {
	case "planner", "checker":
		return offline(name), nil
	default:
		return nil, errors.New("demo: real adapters disabled")
	}
}

func Start(t *testing.T, cfg workstave.Config) *workstave.Runtime {
	t.Helper()
	rt, err := workstave.Start(t.Context(), cfg)
	Check(t, err)
	t.Cleanup(func() { Check(t, rt.Close()) })
	return rt
}

func Context(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func Check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

type offline string

func (h offline) Name() string        { return string(h) }
func (h offline) NewNativeID() string { return rand.Text() }

func (h offline) Execute(ctx context.Context, req workstave.Request, ack func(string)) (workstave.Execution, error) {
	if err := ctx.Err(); err != nil {
		return workstave.Execution{Outcome: workstave.Unknown}, err
	}
	ack(req.NativeID)
	reply := `{"reply":"ready","conversation_title":"","changes":[],"input_assessment":"other","delegations":[],"task_actions":[]}`
	switch {
	case h == "checker":
		reply = "id,name"
	case strings.Contains(req.Prompt, "Kernel Worker completion event"):
		// Leave the decision to the host.
	case strings.Contains(req.Prompt, "Check the header"):
		if !strings.Contains(req.OutputSchema, `"checker"`) {
			return workstave.Execution{}, errors.New("checker missing from delegation schema")
		}
		reply = `{"reply":"proposed","conversation_title":"","changes":[],"input_assessment":"other","delegations":[{"id":"check","title":"Header","goal":"Check CSV header","acceptance_criteria":"id,name","harness":"checker","depends_on":[],"input_refs":[]}],"task_actions":[]}`
	case strings.Contains(req.Prompt, "Export CSV"):
		reply = `{"reply":"saved","conversation_title":"","changes":[{"kind":"requirement","key":"export_format","value":"CSV","status":"confirmed","basis":"explicit_user_statement","evidence":"Export CSV","target":null}],"input_assessment":"explicit_requirement","delegations":[],"task_actions":[]}`
	case strings.Contains(req.Prompt, "requirement export_format, revision"):
		reply = `{"reply":"CSV","conversation_title":"","changes":[],"input_assessment":"question","delegations":[],"task_actions":[]}`
	}
	return workstave.Execution{Outcome: workstave.Completed, Text: reply}, nil
}
