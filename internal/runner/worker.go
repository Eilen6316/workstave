package runner

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/store"
)

// TaskParams identifies one Worker execution attempt for a persisted Task Contract.
type TaskParams struct {
	Context    *store.WorkerContext
	TaskID     string
	RunID      string
	OpID       string
	WorkingDir string
	Prompt     string
	OnActivity func(ActivityEvent)
}

// RunWorkerTask atomically authorizes and runs one Worker attempt for a Task using the same
// Harness lifecycle, process identity capture, redaction, and terminal-event classification as
// Main Runs.
func RunWorkerTask(ctx context.Context, db *store.DB, h Harness, p TaskParams) (Execution, error) {
	a, err := authorizeWorker(ctx, db, h, p)
	if err != nil {
		return Execution{}, err
	}
	return a.execute(ctx, db, h)
}

// A single in-process assignment pairs the durable identity with local callbacks.
// Only the store can authorize a new attempt, including after a retry.
type assignment struct {
	bindingID int64
	req       Request
}

func authorizeWorker(ctx context.Context, db *store.DB, h Harness, p TaskParams) (assignment, error) {
	task, err := db.Task(ctx, p.TaskID)
	if err != nil {
		return assignment{}, err
	}
	if task.Harness != h.Name() {
		return assignment{}, fmt.Errorf("runner: task %q requires harness %q, not %q", p.TaskID, task.Harness, h.Name())
	}
	dir := p.WorkingDir
	if dir == "" {
		dir = task.WorkingDir
	}
	if dir == "" {
		if wd, err := os.Getwd(); err == nil {
			dir = wd
		}
	}
	binding, err := db.ActiveBinding(ctx, task.WorkerSessionID)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return assignment{}, err
	}
	start := store.TaskRunStart{Context: p.Context,
		TaskID:     p.TaskID,
		RunID:      p.RunID,
		OpID:       p.OpID,
		Harness:    h.Name(),
		WorkingDir: dir,
		NativeID:   h.NewNativeID(),
	}
	req := Request{Dir: dir, NativeID: start.NativeID, Model: task.Model, Prompt: p.Prompt, OnActivity: p.OnActivity}
	if err == nil && binding.Harness == h.Name() && binding.NativeID != "" {
		start.BindingID = binding.ID
		start.NativeID = binding.NativeID
		req = Request{Dir: binding.WorkingDir, NativeID: binding.NativeID, Model: task.Model, Prompt: p.Prompt, Resume: true, OnActivity: p.OnActivity}
	}
	intentHash, err := intentFingerprint("worker_task", task.WorkID, p.TaskID, h.Name(), req.Dir, req.NativeID, fmt.Sprint(req.Resume), p.Prompt)
	if err != nil {
		return assignment{}, err
	}
	start.IntentHash = intentHash
	bindingID, err := db.BeginTaskRun(ctx, start)
	if err != nil {
		return assignment{}, err
	}
	req.Worker = ExecutionToken{WorkID: task.WorkID, TaskID: p.TaskID, RunID: p.RunID, OpID: p.OpID, IntentHash: intentHash}
	return assignment{bindingID, req}, nil
}

func (a assignment) execute(ctx context.Context, db *store.DB, h Executor) (Execution, error) {
	token := a.req.Worker
	execution, runErr := runHarness(ctx, db, h, a.bindingID, token.RunID, a.req)
	if runErr != nil || execution.Outcome == "" {
		execution.Outcome = outcome.Unknown
	}
	finishErr := db.CompleteTaskRun(context.WithoutCancel(ctx), token.TaskID, token.RunID, execution.Outcome, execution.Text)
	if finishErr != nil {
		return Execution{Outcome: outcome.Unknown}, errors.Join(runErr, finishErr)
	}
	return execution, runErr
}
