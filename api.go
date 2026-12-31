package workstave

import (
	"context"
	"crypto/rand"
	"errors"
	"strings"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
	"github.com/Eilen6316/workstave/internal/workflow"
)

// Public records share the kernel's types. Mutating a returned value never
// writes to the store. Use Runtime operations to commit a transition.
type (
	Work           = store.Work
	WorkFact       = store.WorkFact
	WorkStatus     = store.WorkQueueStatus
	WorkEvent      = store.WorkEvent
	MailboxItem    = store.MailboxItem
	Message        = store.Message
	TaskRequest    = workflow.DelegateRequest
	Task           = store.Task
	TaskInputRef   = store.TaskInputRef
	TaskRun        = store.TaskRunRecord
	TaskArtifact   = store.TaskArtifact
	Harness        = runner.Harness
	Executor       = runner.Executor
	ExecutionToken = runner.ExecutionToken
	Request        = runner.Request
	Execution      = runner.Execution
	ActivityEvent  = runner.ActivityEvent
	RunUsage       = store.RunUsage
	Outcome        = outcome.Outcome
)

// Outcomes describe one execution attempt. A completed worker still needs acceptance.
const (
	Completed = outcome.Completed
	Failed    = outcome.Failed
	Unknown   = outcome.Unknown
)

// CreateWork creates a Work and assigns a fresh logical Main session.
func (rt *Runtime) CreateWork(ctx context.Context, id, harness, workingDir string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("workstave: work ID is required")
	}
	return rt.db.CreateWorkWithHarness(ctx, id, "main-"+rand.Text(), harness, workingDir)
}

// Work returns the stored Work including its controller epoch.
func (rt *Runtime) Work(ctx context.Context, id string) (Work, error) {
	return rt.db.Work(ctx, id)
}

// SetDelegationPolicy controls Main's eligible workers and auto or manual approval.
func (rt *Runtime) SetDelegationPolicy(ctx context.Context, workID string, workers []string, mode string) (Work, error) {
	return rt.db.SetWorkDelegationPolicy(ctx, workID, workers, mode)
}

// SetPaused stops or resumes new dispatch authorizations.
func (rt *Runtime) SetPaused(ctx context.Context, workID string, paused bool) error {
	return rt.db.SetWorkPaused(ctx, workID, paused)
}

// Status returns a consistent snapshot of the queue and task counts.
func (rt *Runtime) Status(ctx context.Context, workID string) (WorkStatus, error) {
	return rt.db.WorkQueueStatus(ctx, workID)
}

// Facts returns current confirmed and candidate facts.
func (rt *Runtime) Facts(ctx context.Context, workID string) ([]WorkFact, error) {
	return rt.db.WorkFacts(ctx, workID)
}

// Events lists durable events strictly after the supplied cursor.
func (rt *Runtime) Events(ctx context.Context, workID string, after int64, limit int) ([]WorkEvent, error) {
	return rt.db.WorkEvents(ctx, workID, after, limit)
}

// CreateConversation adds an independent history to an existing Work.
func (rt *Runtime) CreateConversation(ctx context.Context, workID, id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("workstave: conversation ID is required")
	}
	return rt.db.CreateConversation(ctx, id, workID)
}

// Send persists a message for asynchronous processing. Reuse the same ID,
// conversation and body to look up the original submission on retry.
func (rt *Runtime) Send(ctx context.Context, conversationID, messageID, body string) (MailboxItem, error) {
	return workflow.Accept(ctx, rt.db, messageID, conversationID, body)
}

// Mailbox reports the processing result separately from the queue state.
func (rt *Runtime) Mailbox(ctx context.Context, messageID string) (MailboxItem, error) {
	return rt.db.MailboxByMessage(ctx, messageID)
}

// History returns persisted messages in conversation order.
func (rt *Runtime) History(ctx context.Context, conversationID string) ([]Message, error) {
	return rt.db.ConversationMessages(ctx, conversationID)
}

// CreateTask directly authorizes a task. Supply a stable OpID for safe replay.
// The boolean reports whether a new task was created.
func (rt *Runtime) CreateTask(ctx context.Context, req TaskRequest) (Task, bool, error) {
	return workflow.DelegateTask(ctx, rt.db, req)
}

// Tasks lists the tasks owned by a Work.
func (rt *Runtime) Tasks(ctx context.Context, workID string) ([]Task, error) {
	return rt.db.TasksForWork(ctx, workID)
}

// Task returns a task's current state and execution identity.
func (rt *Runtime) Task(ctx context.Context, id string) (Task, error) {
	return rt.db.Task(ctx, id)
}

// Runs returns the task's execution attempts, including historical unknowns.
func (rt *Runtime) Runs(ctx context.Context, taskID string) ([]TaskRun, error) {
	return rt.db.TaskRuns(ctx, taskID)
}

// Artifacts lists the deliverables registered against the task's runs.
func (rt *Runtime) Artifacts(ctx context.Context, taskID string) ([]TaskArtifact, error) {
	return rt.db.TaskArtifacts(ctx, taskID)
}

// ApproveTask permits dispatch of a Main proposal under a manual policy.
func (rt *Runtime) ApproveTask(ctx context.Context, id string) (Task, error) {
	return rt.db.ApproveTask(ctx, id, "", "")
}

// AcceptTask validates inputs and registered artifacts before accepting the work.
func (rt *Runtime) AcceptTask(ctx context.Context, id string, epoch int64) error {
	return rt.db.AcceptTask(ctx, id, epoch)
}

// CancelTask records cancellation before signalling the active execution.
// The returned state can still be running until the stop is observed.
func (rt *Runtime) CancelTask(ctx context.Context, id string) (Task, error) {
	task, err := rt.db.RequestCancelTask(ctx, id)
	if err == nil {
		rt.active.Cancel(id)
	}
	return task, err
}

// ConfirmRun moves the exact unknown attempt to pending acceptance after
// external verification. It never accepts, retries, or rewrites Run history.
func (rt *Runtime) ConfirmRun(ctx context.Context, taskID, runID, note string, epoch int64) (Task, error) {
	return rt.db.ConfirmRun(ctx, taskID, runID, note, epoch)
}

// ReconcileTask records a verified resolution: retry, cancel or pending_acceptance.
func (rt *Runtime) ReconcileTask(ctx context.Context, id, resolution, note string, epoch int64) (Task, error) {
	return rt.db.ReconcileTask(ctx, id, resolution, note, epoch)
}

// RevalidateTask replaces the complete set of fact references after review.
func (rt *Runtime) RevalidateTask(ctx context.Context, id string, refs []TaskInputRef, reset bool, epoch int64) (Task, error) {
	return rt.db.RevalidateTask(ctx, id, refs, reset, epoch)
}

// ContextPolicy controls the Worker prompt. Zero keeps all confirmed facts.
type ContextPolicy = workflow.ContextPolicy
type WorkerContext = store.WorkerContext
type ContextFact = store.ContextFact
type ContextDependency = store.ContextDependency

// PreviewContext compiles the current task inputs without launching a Worker.
// Worktree preparation or concurrent edits can change the eventual prompt.
func (rt *Runtime) PreviewContext(ctx context.Context, taskID string) (string, WorkerContext, error) {
	task, err := rt.db.Task(ctx, taskID)
	if err != nil {
		return "", WorkerContext{}, err
	}
	return workflow.CompileWorkerContext(ctx, rt.db, task, rt.policy)
}
