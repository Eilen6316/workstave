package workflow

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"workstave/internal/runner"
	"workstave/internal/store"
)

// DelegateRequest defines the caller-supplied fields to create a Worker Task under a Work.
type DelegateRequest struct {
	WorkID             string
	TaskID             string
	OpID               string
	Title              string
	Goal               string
	AcceptanceCriteria string
	Harness            string
	Model              string
	WorkingDir         string
	SourceMessageID    string
	ControllerEpoch    int64
	DependsOn          []string
	InputRefs          []store.TaskInputRef
}

// DelegateTask creates an idempotent Task Contract under the Work's current controller epoch.
// If TaskID or OpID are empty, stable random identities are assigned before persisting.
func DelegateTask(ctx context.Context, db *store.DB, req DelegateRequest) (store.Task, bool, error) {
	work, err := db.Work(ctx, req.WorkID)
	if err != nil {
		return store.Task{}, false, err
	}
	taskID := req.TaskID
	if taskID == "" {
		taskID, err = newID("task-")
		if err != nil {
			return store.Task{}, false, err
		}
	}
	opID := req.OpID
	if opID == "" {
		opID, err = newID("op-")
		if err != nil {
			return store.Task{}, false, err
		}
	}
	workerSessionID, err := newID("worker-")
	if err != nil {
		return store.Task{}, false, err
	}
	epoch := req.ControllerEpoch
	if epoch == 0 {
		epoch = work.ControllerEpoch
	}
	dir := req.WorkingDir
	if dir == "" {
		dir = work.WorkingDir
	}
	return db.CreateTask(ctx, store.TaskSpec{
		ID:                 taskID,
		WorkID:             req.WorkID,
		OpID:               opID,
		Title:              req.Title,
		Goal:               req.Goal,
		AcceptanceCriteria: req.AcceptanceCriteria,
		Harness:            req.Harness,
		Model:              req.Model,
		WorkingDir:         dir,
		WorkerSessionID:    workerSessionID,
		ControllerEpoch:    epoch,
		SourceMessageID:    req.SourceMessageID,
		DependsOn:          req.DependsOn,
		InputRefs:          req.InputRefs,
	})
}

// RunTask compiles a scoped Worker prompt from the Task Contract, confirmed Work facts, and
// completed upstream Join dependencies, then executes one Worker Run on the Task's Harness.
func RunTask(ctx context.Context, db *store.DB, taskID string, harness func(name string) (runner.Harness, error)) (runner.Execution, error) {
	return RunTaskWithActivity(ctx, db, taskID, harness, nil)
}

// RunTaskWithActivity is RunTask with an optional ephemeral callback for live tool/command activity.
func RunTaskWithActivity(ctx context.Context, db *store.DB, taskID string, harness func(name string) (runner.Harness, error), onActivity func(task store.Task, runID string, ev runner.ActivityEvent)) (runner.Execution, error) {
	task, err := db.Task(ctx, taskID)
	if err != nil {
		return runner.Execution{}, err
	}
	h, err := harness(task.Harness)
	if err != nil {
		return runner.Execution{}, err
	}
	prompt, err := compileWorkerPrompt(ctx, db, task)
	if err != nil {
		return runner.Execution{}, err
	}
	runID, err := newID("r-")
	if err != nil {
		return runner.Execution{}, err
	}
	opID, err := newID("op-")
	if err != nil {
		return runner.Execution{}, err
	}
	var actFn func(runner.ActivityEvent)
	if onActivity != nil {
		onActivity(task, runID, runner.ActivityEvent{
			Kind:    "status",
			Summary: fmt.Sprintf("Started Worker (%s): %s", task.Harness, task.Title),
		})
		actFn = func(ev runner.ActivityEvent) {
			onActivity(task, runID, ev)
		}
	}
	execRes, execErr := runner.RunWorkerTask(ctx, db, h, runner.TaskParams{
		TaskID:     task.ID,
		RunID:      runID,
		OpID:       opID,
		WorkingDir: task.WorkingDir,
		Prompt:     prompt,
		OnActivity: actFn,
	})
	if onActivity != nil {
		onActivity(task, runID, runner.ActivityEvent{
			Kind:    "status",
			Summary: fmt.Sprintf("Worker finished (%s)", execRes.Outcome),
		})
	}
	return execRes, execErr
}

// ProcessRunnableTasks dispatches all currently eligible tasks for a Work (or all Works when
// workID is empty) asynchronously across independent Worker sessions, waiting for this batch
// to finish before returning.
func ProcessRunnableTasks(ctx context.Context, db *store.DB, workID string, harness func(name string) (runner.Harness, error)) error {
	tasks, err := db.RunnableTasks(ctx, workID)
	if err != nil || len(tasks) == 0 {
		return err
	}
	var wg sync.WaitGroup
	errCh := make(chan error, len(tasks))
	for _, task := range tasks {
		wg.Add(1)
		go func(taskID string) {
			defer wg.Done()
			if _, err := RunTask(ctx, db, taskID, harness); err != nil {
				errCh <- fmt.Errorf("workflow: run task %q: %w", taskID, err)
			}
		}(task.ID)
	}
	wg.Wait()
	close(errCh)
	var firstErr error
	for err := range errCh {
		if firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func compileWorkerPrompt(ctx context.Context, db *store.DB, task store.Task) (string, error) {
	facts, err := db.WorkFacts(ctx, task.WorkID)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Task %s (%s) for Work %s.\n", task.ID, task.Title, task.WorkID)
	fmt.Fprintf(&b, "Goal:\n%s\n", task.Goal)
	if task.AcceptanceCriteria != "" {
		fmt.Fprintf(&b, "Acceptance criteria:\n%s\n", task.AcceptanceCriteria)
	}
	b.WriteString("Confirmed Work facts:\n")
	hasFact := false
	for _, fact := range facts {
		if fact.Status != "confirmed" {
			continue
		}
		hasFact = true
		fmt.Fprintf(&b, "- %s %s (revision %d): %s\n", fact.Kind, fact.Key, fact.Revision, fact.Value)
	}
	if !hasFact {
		b.WriteString("- none\n")
	}
	if len(task.DependsOn) > 0 {
		b.WriteString("Completed upstream dependency results:\n")
		for _, depID := range task.DependsOn {
			dep, err := db.Task(ctx, depID)
			if err != nil {
				return "", err
			}
			fmt.Fprintf(&b, "- Task %s (%s) [%s]: %s\n", dep.ID, dep.Title, dep.State, dep.ResultSummary)
		}
	}
	b.WriteString("Report what was completed, concrete artifact paths or versions, verification evidence, and any unresolved issues.")
	return b.String(), nil
}
