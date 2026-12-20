package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

// Task states express execution responsibility and business acceptance separately from Run facts
// (Engineering Contracts C2.1).
const (
	TaskPending             = "pending"
	TaskWaitingDeps         = "waiting_deps"
	TaskRunning             = "running"
	TaskPendingAcceptance   = "pending_acceptance"
	TaskCompleted           = "completed"
	TaskFailed              = "failed"
	TaskCancelled           = "cancelled"
	TaskNeedsReconciliation = "needs_reconciliation"
)

// Dependency check conclusions (Engineering Contracts C3.3).
const (
	DependencyValid      = "valid"
	DependencyStale      = "stale"
	DependencyUnverified = "unverified"
)

// TaskInputRef binds a Task to a specific confirmed Work fact revision.
type TaskInputRef struct {
	Kind         string `json:"kind"`
	Key          string `json:"key"`
	FactRevision int64  `json:"fact_revision"`
}

// TaskSpec describes a new Task Contract delegated under one Work.
type TaskSpec struct {
	ID                 string         `json:"id"`
	WorkID             string         `json:"work_id"`
	OpID               string         `json:"op_id"`
	Title              string         `json:"title"`
	Goal               string         `json:"goal"`
	AcceptanceCriteria string         `json:"acceptance_criteria"`
	Harness            string         `json:"harness"`
	Model              string         `json:"model,omitempty"`
	WorkingDir         string         `json:"working_dir"`
	WorkerSessionID    string         `json:"worker_session_id"`
	ControllerEpoch    int64          `json:"controller_epoch"`
	SourceMessageID    string         `json:"source_message_id"`
	DependsOn          []string       `json:"depends_on"`
	InputRefs          []TaskInputRef `json:"input_refs"`
}

// Task is the persisted Task Contract and current execution responsibility record.
type Task struct {
	ID                 string         `json:"id"`
	WorkID             string         `json:"work_id"`
	OpID               string         `json:"op_id"`
	Title              string         `json:"title"`
	Goal               string         `json:"goal"`
	AcceptanceCriteria string         `json:"acceptance_criteria"`
	Harness            string         `json:"harness"`
	Model              string         `json:"model,omitempty"`
	WorkingDir         string         `json:"working_dir"`
	WorktreePath       string         `json:"worktree_path,omitempty"`
	WorktreeBranch     string         `json:"worktree_branch,omitempty"`
	WorkerSessionID    string         `json:"worker_session_id"`
	CurrentRunID       string         `json:"current_run_id,omitempty"`
	State              string         `json:"state"`
	NeedsRevalidation  bool           `json:"needs_revalidation"`
	CancelRequested    bool           `json:"cancel_requested"`
	ApprovalPending    bool           `json:"approval_pending"`
	ControllerEpoch    int64          `json:"controller_epoch"`
	SourceMessageID    string         `json:"source_message_id,omitempty"`
	ResultSummary      string         `json:"result_summary,omitempty"`
	CreatedAt          int64          `json:"created_at"`
	UpdatedAt          int64          `json:"updated_at"`
	CompletedAt        int64          `json:"completed_at,omitempty"`
	DependsOn          []string       `json:"depends_on"`
	InputRefs          []TaskInputRef `json:"input_refs"`
	Usage              RunUsage       `json:"usage"`
	RunCount           int            `json:"run_count"`
}

// DependencyCheck is the structured prerequisite evaluation for one Task.
type DependencyCheck struct {
	Status  string   `json:"status"` // valid, stale, unverified
	Details []string `json:"details,omitempty"`
}

func taskIntentFingerprint(spec TaskSpec) (string, error) {
	deps := slices.Clone(spec.DependsOn)
	slices.Sort(deps)
	refs := slices.Clone(spec.InputRefs)
	slices.SortFunc(refs, func(a, b TaskInputRef) int {
		if a.Kind != b.Kind {
			return strings.Compare(a.Kind, b.Kind)
		}
		if a.Key != b.Key {
			return strings.Compare(a.Key, b.Key)
		}
		if a.FactRevision < b.FactRevision {
			return -1
		}
		if a.FactRevision > b.FactRevision {
			return 1
		}
		return 0
	})
	raw, err := json.Marshal(struct {
		WorkID             string         `json:"work_id"`
		Title              string         `json:"title"`
		Goal               string         `json:"goal"`
		AcceptanceCriteria string         `json:"acceptance_criteria"`
		Harness            string         `json:"harness"`
		WorkingDir         string         `json:"working_dir"`
		SourceMessageID    string         `json:"source_message_id"`
		DependsOn          []string       `json:"depends_on"`
		InputRefs          []TaskInputRef `json:"input_refs"`
	}{
		WorkID:             spec.WorkID,
		Title:              strings.TrimSpace(spec.Title),
		Goal:               strings.TrimSpace(spec.Goal),
		AcceptanceCriteria: strings.TrimSpace(spec.AcceptanceCriteria),
		Harness:            spec.Harness,
		WorkingDir:         spec.WorkingDir,
		SourceMessageID:    spec.SourceMessageID,
		DependsOn:          deps,
		InputRefs:          refs,
	})
	if err != nil {
		return "", fmt.Errorf("store: encode task intent: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// CreateTask atomically validates controller epoch, dependencies, and input fact versions,
// creates a dedicated worker session and Task Contract, and emits a task.created event.
// Reusing op_id with the exact same intent returns the existing Task without duplicating it;
// reusing op_id with a different intent is rejected.
func (d *DB) CreateTask(ctx context.Context, spec TaskSpec) (Task, bool, error) {
	spec.Title = strings.TrimSpace(spec.Title)
	spec.Goal = strings.TrimSpace(spec.Goal)
	spec.AcceptanceCriteria = strings.TrimSpace(spec.AcceptanceCriteria)
	if spec.ID == "" || spec.WorkID == "" || spec.OpID == "" || spec.Title == "" || spec.Goal == "" || spec.WorkerSessionID == "" {
		return Task{}, false, fmt.Errorf("store: task id, work, op_id, worker session, title and goal are required")
	}
	if !IsSupportedHarness(spec.Harness) {
		return Task{}, false, fmt.Errorf("store: unsupported worker harness %q", spec.Harness)
	}
	if spec.ControllerEpoch <= 0 {
		return Task{}, false, fmt.Errorf("store: positive controller epoch is required to create task %q", spec.ID)
	}
	intentHash, err := taskIntentFingerprint(spec)
	if err != nil {
		return Task{}, false, err
	}

	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, false, fmt.Errorf("store: begin task creation %q: %w", spec.ID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var existingID, existingHash string
	err = tx.QueryRowContext(ctx, `SELECT id, intent_hash FROM tasks WHERE op_id = ?`, spec.OpID).Scan(&existingID, &existingHash)
	if err == nil {
		if existingHash != intentHash {
			return Task{}, false, fmt.Errorf("store: task op_id %q already exists with different intent", spec.OpID)
		}
		existing, err := loadTaskTx(ctx, tx, existingID)
		if err != nil {
			return Task{}, false, err
		}
		if err := tx.Commit(); err != nil {
			return Task{}, false, fmt.Errorf("store: commit idempotent task lookup %q: %w", spec.OpID, err)
		}
		return existing, false, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Task{}, false, fmt.Errorf("store: look up task op_id %q: %w", spec.OpID, err)
	}

	var currentEpoch int64
	var workDir string
	if err := tx.QueryRowContext(ctx, `SELECT controller_epoch, working_dir FROM works WHERE id = ?`, spec.WorkID).Scan(&currentEpoch, &workDir); err != nil {
		return Task{}, false, fmt.Errorf("store: load Work %q for task: %w", spec.WorkID, err)
	}
	if spec.ControllerEpoch != currentEpoch {
		return Task{}, false, fmt.Errorf("store: stale controller epoch %d for Work %q (current %d)", spec.ControllerEpoch, spec.WorkID, currentEpoch)
	}
	if spec.WorkingDir == "" {
		spec.WorkingDir = workDir
	}

	for _, ref := range spec.InputRefs {
		if (ref.Kind != "requirement" && ref.Kind != "decision") || ref.Key == "" || ref.FactRevision <= 0 {
			return Task{}, false, fmt.Errorf("store: invalid task input ref %+v", ref)
		}
		var currentRev sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(revision) FROM work_facts
			WHERE work_id = ? AND kind = ? AND fact_key = ? AND status = 'confirmed'`,
			spec.WorkID, ref.Kind, ref.Key).Scan(&currentRev); err != nil {
			return Task{}, false, fmt.Errorf("store: verify input ref %s/%s: %w", ref.Kind, ref.Key, err)
		}
		if !currentRev.Valid {
			return Task{}, false, fmt.Errorf("store: unverified input ref %s/%s: no confirmed fact exists", ref.Kind, ref.Key)
		}
		if currentRev.Int64 != ref.FactRevision {
			return Task{}, false, fmt.Errorf("store: stale input ref %s/%s revision %d (current confirmed %d)", ref.Kind, ref.Key, ref.FactRevision, currentRev.Int64)
		}
	}

	initialState := TaskPending
	seenDeps := make(map[string]struct{}, len(spec.DependsOn))
	for _, depID := range spec.DependsOn {
		if depID == "" || depID == spec.ID {
			return Task{}, false, fmt.Errorf("store: invalid task dependency %q", depID)
		}
		if _, dup := seenDeps[depID]; dup {
			continue
		}
		seenDeps[depID] = struct{}{}
		var depWorkID, depState string
		if err := tx.QueryRowContext(ctx, `SELECT work_id, state FROM tasks WHERE id = ?`, depID).Scan(&depWorkID, &depState); err != nil {
			return Task{}, false, fmt.Errorf("store: dependency task %q: %w", depID, err)
		}
		if depWorkID != spec.WorkID {
			return Task{}, false, fmt.Errorf("store: dependency task %q belongs to Work %q, not %q", depID, depWorkID, spec.WorkID)
		}
		if depState != TaskCompleted {
			initialState = TaskWaitingDeps
		}
	}

	now := nowMS()
	if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(id, work_id, role, created_at) VALUES (?,?,'worker',?)`, spec.WorkerSessionID, spec.WorkID, now); err != nil {
		return Task{}, false, fmt.Errorf("store: create worker session %q: %w", spec.WorkerSessionID, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO tasks(id, work_id, op_id, intent_hash, title, goal, acceptance_criteria,
		harness, model, working_dir, worker_session_id, state, controller_epoch, source_message_id, created_at, updated_at)
		VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		spec.ID, spec.WorkID, spec.OpID, intentHash, spec.Title, spec.Goal, spec.AcceptanceCriteria,
		spec.Harness, strings.TrimSpace(spec.Model), spec.WorkingDir, spec.WorkerSessionID, initialState, spec.ControllerEpoch, spec.SourceMessageID, now, now); err != nil {
		return Task{}, false, fmt.Errorf("store: insert task %q: %w", spec.ID, err)
	}
	for depID := range seenDeps {
		if _, err := tx.ExecContext(ctx, `INSERT INTO task_dependencies(task_id, depends_on_task_id) VALUES (?,?)`, spec.ID, depID); err != nil {
			return Task{}, false, fmt.Errorf("store: insert task dependency %q -> %q: %w", spec.ID, depID, err)
		}
	}
	for _, ref := range spec.InputRefs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO task_input_refs(task_id, kind, fact_key, fact_revision) VALUES (?,?,?,?)`,
			spec.ID, ref.Kind, ref.Key, ref.FactRevision); err != nil {
			return Task{}, false, fmt.Errorf("store: insert task input ref %s/%s: %w", ref.Kind, ref.Key, err)
		}
	}
	if err := appendWorkEventTx(ctx, tx, spec.WorkID, "", spec.ID, "", "task.created", map[string]any{
		"title":   spec.Title,
		"harness": spec.Harness,
		"state":   initialState,
		"op_id":   spec.OpID,
	}); err != nil {
		return Task{}, false, err
	}
	created, err := loadTaskTx(ctx, tx, spec.ID)
	if err != nil {
		return Task{}, false, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, false, fmt.Errorf("store: commit task %q: %w", spec.ID, err)
	}
	return created, true, nil
}

// Task returns one persisted Task with its dependencies and declared input references.
func (d *DB) Task(ctx context.Context, taskID string) (Task, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return Task{}, fmt.Errorf("store: begin task read %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()
	task, err := loadTaskTx(ctx, tx, taskID)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, fmt.Errorf("store: commit task read %q: %w", taskID, err)
	}
	return task, nil
}

// TasksForWork lists all tasks owned by a Work in creation order.
func (d *DB) TasksForWork(ctx context.Context, workID string) ([]Task, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("store: begin task list for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, `SELECT id FROM tasks WHERE work_id = ? ORDER BY created_at ASC, id ASC`, workID)
	if err != nil {
		return nil, fmt.Errorf("store: list tasks for Work %q: %w", workID, err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("store: scan task id for Work %q: %w", workID, err)
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("store: close task ids for Work %q: %w", workID, err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read task ids for Work %q: %w", workID, err)
	}
	tasks := make([]Task, 0, len(ids))
	for _, id := range ids {
		task, err := loadTaskTx(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: commit task list for Work %q: %w", workID, err)
	}
	return tasks, nil
}

// RunnableTasks returns tasks in unpaused Works that are ready to dispatch (state pending and
// not cancelled or needing revalidation).
func (d *DB) RunnableTasks(ctx context.Context, workID string) ([]Task, error) {
	query := `SELECT t.id FROM tasks t
		JOIN works w ON w.id = t.work_id
		JOIN work_pause p ON p.work_id = t.work_id
		WHERE t.state = 'pending' AND p.paused = 0 AND w.archived_at IS NULL AND t.cancel_requested = 0 AND t.needs_revalidation = 0 AND t.approval_pending = 0
		AND NOT EXISTS (
			SELECT 1 FROM task_dependencies td JOIN tasks dep ON dep.id = td.depends_on_task_id
			WHERE td.task_id = t.id AND dep.state != 'completed'
		)`
	args := []any{}
	if workID != "" {
		query += ` AND t.work_id = ?`
		args = append(args, workID)
	}
	query += ` ORDER BY t.created_at ASC, t.id ASC`
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("store: begin runnable tasks read: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: query runnable tasks: %w", err)
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("store: scan runnable task id: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("store: close runnable task ids: %w", err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read runnable task ids: %w", err)
	}
	tasks := make([]Task, 0, len(ids))
	for _, id := range ids {
		task, err := loadTaskTx(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: commit runnable tasks read: %w", err)
	}
	return tasks, nil
}
