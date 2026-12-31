// Package examples runs an offline change-of-requirements drill with four
// scripted roles. The database, task graph, files and execution paths are real.
package examples

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	ws "github.com/Eilen6316/workstave"
	"github.com/Eilen6316/workstave/examples/internal/demo"
)

const plan = `{"reply":"planned","changes":[{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"Use JWT","target":null}],"input_assessment":"explicit_requirement","delegations":[
 {"id":"api","title":"Server","goal":"Write server contract","acceptance_criteria":"Match current requirement","harness":"backend","depends_on":[],"input_refs":[{"kind":"requirement","key":"auth_method"}]},
 {"id":"ui","title":"Client","goal":"Write client contract","acceptance_criteria":"Match current requirement","harness":"frontend","depends_on":[],"input_refs":[{"kind":"requirement","key":"auth_method"}]},
 {"id":"verify","title":"Integration","goal":"Compare contracts","acceptance_criteria":"Both use the current method","harness":"checker","depends_on":["api","ui"],"input_refs":[]}
],"task_actions":[]}`
const revise = `{"reply":"updated","changes":[{"kind":"requirement","key":"auth_method","value":"Cookie","status":"confirmed","basis":"explicit_user_statement","evidence":"Use Cookie","target":{"kind":"requirement","key":"auth_method"}}],"input_assessment":"explicit_requirement","delegations":[],"task_actions":[]}`
const review = `{"reply":"waiting for review","changes":[],"input_assessment":"other","delegations":[],"task_actions":[]}`

type role struct {
	name           string
	wrote, release chan struct{}
}

func (r role) Name() string        { return r.name }
func (r role) NewNativeID() string { return rand.Text() }
func (r role) Execute(ctx context.Context, req ws.Request, ack func(string)) (ws.Execution, error) {
	ack(req.NativeID)
	ok := func(text string) (ws.Execution, error) { return ws.Execution{Outcome: ws.Completed, Text: text}, nil }
	switch r.name {
	case "planner":
		switch {
		case strings.Contains(req.Prompt, "Kernel Worker completion event"):
			return ok(review)
		case strings.Contains(req.Prompt, "Use Cookie"):
			return ok(revise)
		case strings.Contains(req.Prompt, "Use JWT"):
			return ok(plan)
		}
	case "backend", "frontend":
		method := "JWT"
		if strings.Contains(req.Prompt, "(revision 2): Cookie") {
			method = "Cookie"
		} else if !strings.Contains(req.Prompt, "(revision 1): JWT") {
			return ws.Execution{}, errors.New("missing pinned input")
		}
		if err := os.WriteFile(filepath.Join(req.Dir, r.name), []byte(method), 0600); err != nil {
			return ws.Execution{}, err
		}
		if r.name == "backend" && method == "JWT" {
			close(r.wrote)
			select {
			case <-ctx.Done():
				return ws.Execution{}, ctx.Err()
			case <-r.release:
			}
			return ws.Execution{Outcome: ws.Unknown}, errors.New("injected loss of terminal event after write")
		}
		return ok(r.name + "=" + method)
	case "checker":
		for _, name := range []string{"frontend", "backend"} {
			file, err := os.ReadFile(filepath.Join(req.Dir, name))
			if err != nil || string(file) != "Cookie" || !strings.Contains(req.Prompt, name+"=Cookie") {
				return ws.Execution{Outcome: ws.Failed, Text: "contract mismatch"}, nil
			}
		}
		return ok("contracts agree")
	}
	return ws.Execution{}, fmt.Errorf("unexpected request for %s", r.name)
}

func TestReleaseReview(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	dir := t.TempDir()
	wrote, release := make(chan struct{}), make(chan struct{})
	cfg := demo.Config(t)
	names := []string{"backend", "frontend", "checker"}
	cfg.AdditionalHarnesses = append(names, "planner")
	cfg.WorkerContext.ReferencedOnly = true
	cfg.NewHarness = func(name string) (ws.Harness, error) { return role{name, wrote, release}, nil }
	rt := demo.Start(t, cfg)
	demo.Check(t, rt.CreateWork(ctx, "release", "planner", dir))
	demo.Check(t, rt.CreateConversation(ctx, "release", "brief"))
	_, err := rt.SetDelegationPolicy(ctx, "release", names, "auto")
	demo.Check(t, err)
	_, err = rt.Ask(ctx, "brief", "initial", "Use JWT")
	demo.Check(t, err)
	select {
	case <-wrote:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	old, err := rt.WaitTask(ctx, "ui")
	demo.Check(t, err)
	if old.State != "pending_acceptance" {
		t.Fatal(old)
	}
	before, err := rt.Replay(ctx, "release", 0)
	demo.Check(t, err)
	_, err = rt.Ask(ctx, "brief", "change", "Use Cookie")
	demo.Check(t, err)
	if rt.AcceptTask(ctx, "ui", old.ControllerEpoch) == nil {
		t.Fatal("accepted a stale contract")
	}
	close(release)
	lost, err := rt.WaitTask(ctx, "api")
	demo.Check(t, err)
	if lost.State != "needs_reconciliation" || !lost.NeedsRevalidation {
		t.Fatal(lost)
	}
	previous, err := os.ReadFile(filepath.Join(dir, "backend"))
	demo.Check(t, err)
	if string(previous) != "JWT" {
		t.Fatal("missing evidence")
	}
	t.Log("Observed JWT on disk. The writer stopped. A replacement write is safe.")
	_, err = rt.ReconcileTask(ctx, "api", "retry", "writer stopped, local JWT file verified", lost.ControllerEpoch)
	demo.Check(t, err)
	for _, id := range []string{"api", "ui"} {
		_, err = rt.RevalidateTask(ctx, id, []ws.TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: 2}}, true, old.ControllerEpoch)
		demo.Check(t, err)
	}
	for _, id := range []string{"api", "ui", "verify"} {
		task, err := rt.WaitTask(ctx, id)
		demo.Check(t, err)
		if task.State != "pending_acceptance" || task.NeedsRevalidation {
			t.Fatal(task)
		}
		demo.Check(t, rt.AcceptTask(ctx, id, task.ControllerEpoch))
		t.Log("accepted", task.ResultSummary)
	}
	after, err := rt.Replay(ctx, "release", 0)
	demo.Check(t, err)
	changes, err := before.ChangedTasks(after)
	demo.Check(t, err)
	if len(changes) != 3 || after.Runs[lost.CurrentRunID].Outcome != "unknown" || after.Tasks["verify"].State != "completed" {
		t.Fatal(changes, after)
	}
	t.Log("changed tasks", changes, "events", len(after.Timeline))
}
