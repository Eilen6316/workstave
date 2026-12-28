package workflow

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
	"github.com/Eilen6316/workstave/internal/worktree"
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
	execDir, repoRoot, baseCommit, err := prepareTaskWorktree(ctx, db, task)
	if err != nil {
		return runner.Execution{}, err
	}
	if execDir != "" && execDir != task.WorkingDir {
		task, err = db.Task(ctx, taskID)
		if err != nil {
			return runner.Execution{}, err
		}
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
		summary := fmt.Sprintf("Started Worker (%s): %s", task.Harness, task.Title)
		if task.WorktreeBranch != "" {
			summary += fmt.Sprintf(" [worktree: %s]", task.WorktreeBranch)
		}
		onActivity(task, runID, runner.ActivityEvent{
			Kind:    "status",
			Summary: summary,
		})
		actFn = func(ev runner.ActivityEvent) {
			onActivity(task, runID, ev)
		}
	}
	runDir := task.WorkingDir
	if execDir != "" {
		runDir = execDir
	}
	execRes, execErr := runner.RunWorkerTask(ctx, db, h, runner.TaskParams{
		TaskID:     task.ID,
		RunID:      runID,
		OpID:       opID,
		WorkingDir: runDir,
		Prompt:     prompt,
		OnActivity: actFn,
	})
	if execErr == nil && execRes.Outcome == outcome.Completed && repoRoot != "" && execDir != "" {
		if pinErr := pinWorktreeCommitArtifact(context.WithoutCancel(ctx), db, task, runID, repoRoot, execDir, baseCommit); pinErr != nil {
			execErr = pinErr
		}
	}
	if onActivity != nil {
		onActivity(task, runID, runner.ActivityEvent{
			Kind:    "status",
			Summary: fmt.Sprintf("Worker finished (%s)", execRes.Outcome),
		})
	}
	return execRes, execErr
}

// prepareTaskWorktree isolates a Worker Task inside a dedicated Git worktree when its WorkingDir
// resides in a Git repository with a valid HEAD commit. Non-Git directories and unborn repos
// execute directly in task.WorkingDir.
func prepareTaskWorktree(ctx context.Context, db *store.DB, task store.Task) (execDir, repoRoot, baseCommit string, err error) {
	sourceDir := strings.TrimSpace(task.WorkingDir)
	if sourceDir == "" {
		return "", "", "", nil
	}
	repoRoot, err = worktree.RepoRoot(ctx, sourceDir)
	if err != nil {
		return sourceDir, "", "", nil
	}
	headSHA, ok := worktree.HasHeadCommit(ctx, repoRoot)
	if !ok {
		return sourceDir, repoRoot, "", nil
	}
	wtPath := strings.TrimSpace(task.WorktreePath)
	wtBranch := strings.TrimSpace(task.WorktreeBranch)
	if wtPath == "" || wtBranch == "" {
		baseDir := db.Dir()
		if baseDir == "" {
			baseDir = filepath.Join(os.TempDir(), "workstave-worktrees")
		} else {
			baseDir = filepath.Join(baseDir, "worktrees")
		}
		wtPath = filepath.Join(baseDir, worktree.SanitizeName(task.WorkID), worktree.SanitizeName(task.ID))
		wtBranch = "workstave/task-" + worktree.SanitizeName(task.ID)
	}
	baseCommit, created, err := worktree.EnsureWorktree(ctx, repoRoot, wtPath, wtBranch)
	if err != nil {
		return "", "", "", fmt.Errorf("workflow: prepare worktree for task %q: %w", task.ID, err)
	}
	if baseCommit == "" {
		baseCommit = headSHA
	}
	if created || task.WorktreePath != wtPath || task.WorktreeBranch != wtBranch {
		if err := db.SetTaskWorktree(ctx, task.ID, wtPath, wtBranch); err != nil {
			return "", "", "", fmt.Errorf("workflow: record worktree for task %q: %w", task.ID, err)
		}
	}
	return wtPath, repoRoot, baseCommit, nil
}

func pinWorktreeCommitArtifact(ctx context.Context, db *store.DB, task store.Task, runID, repoRoot, wtPath, baseCommit string) error {
	afterHead, ok := worktree.HasHeadCommit(ctx, wtPath)
	if !ok || afterHead == "" || afterHead == baseCommit {
		return nil
	}
	refName := "refs/workstave/tasks/" + worktree.SanitizeName(task.ID) + "/" + worktree.SanitizeName(runID)
	if err := worktree.PinCommit(ctx, repoRoot, refName, afterHead); err != nil {
		return fmt.Errorf("workflow: pin commit for task %q run %q: %w", task.ID, runID, err)
	}
	_, err := db.RegisterTaskArtifact(ctx, store.ArtifactSpec{
		ID:        "art-" + runID + "-commit",
		TaskID:    task.ID,
		RunID:     runID,
		Kind:      "git_commit",
		Location:  repoRoot,
		Version:   afterHead,
		Retention: refName,
	})
	if err != nil {
		return fmt.Errorf("workflow: register commit artifact for task %q run %q: %w", task.ID, runID, err)
	}
	return nil
}

// NotifyMainOfTaskCompletion idempotently enqueues a worker_event Mailbox item so the Work's
// logical Main wakes up to review, accept, retry, or report a finished Worker Task in its
// originating Conversation.
func NotifyMainOfTaskCompletion(ctx context.Context, db *store.DB, taskID, runID string) (store.MailboxItem, bool, error) {
	return db.EnqueueTaskCompletionReview(ctx, taskID, runID)
}

// InspectTaskDiff inspects committed and uncommitted changes on a Task's isolated Git worktree
// branch relative to the Work repository's current HEAD.
func InspectTaskDiff(ctx context.Context, db *store.DB, taskID string) (worktree.DiffSummary, error) {
	task, err := db.Task(ctx, taskID)
	if err != nil {
		return worktree.DiffSummary{}, err
	}
	if task.WorktreeBranch == "" {
		return worktree.DiffSummary{}, nil
	}
	repoDir := task.WorkingDir
	if repoDir == "" {
		if w, err := db.Work(ctx, task.WorkID); err == nil {
			repoDir = w.WorkingDir
		}
	}
	return worktree.InspectDiff(ctx, repoDir, task.WorktreePath, task.WorktreeBranch)
}

// MergeTaskWorktree safely merges a finished Task's isolated Git worktree branch into the Work
// repository's current HEAD, aborting cleanly on conflict, and records a durable merge event.
func MergeTaskWorktree(ctx context.Context, db *store.DB, taskID string, cleanupWorktree bool) (worktree.MergeResult, error) {
	task, err := db.Task(ctx, taskID)
	if err != nil {
		return worktree.MergeResult{}, err
	}
	if task.State != store.TaskCompleted && task.State != store.TaskPendingAcceptance {
		return worktree.MergeResult{}, fmt.Errorf("workflow: task %q must be completed or pending_acceptance to merge, got %s", taskID, task.State)
	}
	if task.WorktreeBranch == "" {
		return worktree.MergeResult{}, fmt.Errorf("workflow: task %q has no isolated Git worktree branch", taskID)
	}
	repoDir := task.WorkingDir
	if repoDir == "" {
		if w, err := db.Work(ctx, task.WorkID); err == nil {
			repoDir = w.WorkingDir
		}
	}
	res, err := worktree.MergeBranch(ctx, repoDir, task.WorktreePath, task.WorktreeBranch, cleanupWorktree)
	if err != nil {
		return res, err
	}
	if err := db.RecordTaskWorktreeMerged(ctx, task.ID, res.Branch, res.TargetBranch, res.MergeCommit, res.WorktreeRemoved); err != nil {
		return res, err
	}
	return res, nil
}

// DeleteTask deletes a non-running, reconciled Task record and removes its isolated Git worktree
// directory if one was created for it. Any pinned git_commit artifacts remain verifiable via refs/.
func DeleteTask(ctx context.Context, db *store.DB, taskID string) error {
	task, err := db.Task(ctx, taskID)
	if err != nil {
		return err
	}
	if err := db.DeleteTask(ctx, taskID); err != nil {
		return err
	}
	if task.WorktreePath == "" {
		return nil
	}
	if _, statErr := os.Stat(task.WorktreePath); os.IsNotExist(statErr) {
		return nil
	}
	repoRoot, err := worktree.RepoRoot(ctx, task.WorkingDir)
	if err != nil {
		return nil
	}
	if err := worktree.Remove(ctx, repoRoot, task.WorktreePath); err != nil {
		return fmt.Errorf("workflow: remove worktree for deleted task %q: %w", taskID, err)
	}
	return nil
}

// ProcessRunnableTasks dispatches currently dispatchable tasks for a Work (or all Works when
// workID is empty) across independent Worker sessions while respecting each Work's
// max_concurrent_workers cap, waiting for this batch to finish before returning.
func ProcessRunnableTasks(ctx context.Context, db *store.DB, workID string, harness func(name string) (runner.Harness, error)) error {
	tasks, err := db.DispatchableTasks(ctx, workID, 0)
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
	if task.WorktreeBranch != "" {
		fmt.Fprintf(&b, "Isolated Git worktree branch: %s (directory: %s)\n", task.WorktreeBranch, task.WorktreePath)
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
