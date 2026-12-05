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

	"workstave/internal/outcome"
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

// CheckTaskDependencies evaluates declared input references against current confirmed Work facts.
// Unrelated Work Revision increments leave the check Valid. If requireRefs is true and the Task
// has no declared input references, the conclusion is Unverified rather than Valid.
func (d *DB) CheckTaskDependencies(ctx context.Context, taskID string, requireRefs bool) (DependencyCheck, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return DependencyCheck{}, fmt.Errorf("store: begin dependency check for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()
	check, err := checkTaskDependenciesTx(ctx, tx, taskID, requireRefs)
	if err != nil {
		return DependencyCheck{}, err
	}
	if err := tx.Commit(); err != nil {
		return DependencyCheck{}, fmt.Errorf("store: commit dependency check for task %q: %w", taskID, err)
	}
	return check, nil
}

func checkTaskDependenciesTx(ctx context.Context, tx *sql.Tx, taskID string, requireRefs bool) (DependencyCheck, error) {
	var workID string
	if err := tx.QueryRowContext(ctx, `SELECT work_id FROM tasks WHERE id = ?`, taskID).Scan(&workID); err != nil {
		return DependencyCheck{}, fmt.Errorf("store: task %q for dependency check: %w", taskID, err)
	}
	refs, err := loadTaskInputRefsTx(ctx, tx, taskID)
	if err != nil {
		return DependencyCheck{}, err
	}
	if len(refs) == 0 {
		if requireRefs {
			return DependencyCheck{Status: DependencyUnverified, Details: []string{"task has no declared requirement or decision input references"}}, nil
		}
		return DependencyCheck{Status: DependencyValid}, nil
	}
	var staleDetails, unverifiedDetails []string
	for _, ref := range refs {
		var currentRev sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(revision) FROM work_facts
			WHERE work_id = ? AND kind = ? AND fact_key = ? AND status = 'confirmed'`,
			workID, ref.Kind, ref.Key).Scan(&currentRev); err != nil {
			return DependencyCheck{}, fmt.Errorf("store: inspect fact %s/%s for task %q: %w", ref.Kind, ref.Key, taskID, err)
		}
		if !currentRev.Valid {
			unverifiedDetails = append(unverifiedDetails, fmt.Sprintf("%s/%s has no confirmed version", ref.Kind, ref.Key))
		} else if currentRev.Int64 != ref.FactRevision {
			staleDetails = append(staleDetails, fmt.Sprintf("%s/%s expected revision %d, current confirmed %d", ref.Kind, ref.Key, ref.FactRevision, currentRev.Int64))
		}
	}
	if len(staleDetails) > 0 {
		return DependencyCheck{Status: DependencyStale, Details: staleDetails}, nil
	}
	if len(unverifiedDetails) > 0 {
		return DependencyCheck{Status: DependencyUnverified, Details: unverifiedDetails}, nil
	}
	return DependencyCheck{Status: DependencyValid}, nil
}

// RecoverTasksOnStart reconciles running tasks after RecoverOnStart has inspected Run processes.
// Tasks whose current Run became unknown enter needs_reconciliation so they are never blindly retried.
func (d *DB) RecoverTasksOnStart(ctx context.Context) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin task startup recovery: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	now := nowMS()
	rows, err := tx.QueryContext(ctx, `SELECT t.id, t.work_id, t.current_run_id, COALESCE(r.outcome, '')
		FROM tasks t JOIN runs r ON r.id = t.current_run_id
		WHERE t.state = 'running' AND r.outcome IS NOT NULL`)
	if err != nil {
		return fmt.Errorf("store: query running tasks for recovery: %w", err)
	}
	type recoveredTask struct {
		id, workID, runID, runOutcome string
	}
	var list []recoveredTask
	for rows.Next() {
		var rt recoveredTask
		if err := rows.Scan(&rt.id, &rt.workID, &rt.runID, &rt.runOutcome); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: scan task for recovery: %w", err)
		}
		list = append(list, rt)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("store: close task recovery rows: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read task recovery rows: %w", err)
	}
	for _, rt := range list {
		newState := TaskNeedsReconciliation
		if rt.runOutcome == string(outcome.Failed) {
			newState = TaskFailed
		} else if rt.runOutcome == string(outcome.Completed) {
			newState = TaskPendingAcceptance
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, updated_at = ? WHERE id = ?`, newState, now, rt.id); err != nil {
			return fmt.Errorf("store: update recovered task %q: %w", rt.id, err)
		}
		if err := appendWorkEventTx(ctx, tx, rt.workID, "", rt.id, rt.runID, "task.recovered", map[string]any{
			"run_outcome": rt.runOutcome,
			"task_state":  newState,
		}); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit task startup recovery: %w", err)
	}
	return nil
}

// markAffectedTasksForRevalidationTx flags only tasks explicitly referencing a superseded
// confirmed (kind, key) fact. Unrelated tasks remain valid (Engineering Contracts C3.3).
func markAffectedTasksForRevalidationTx(ctx context.Context, tx *sql.Tx, workID, kind, key string, newRevision int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT t.id FROM tasks t
		JOIN task_input_refs r ON r.task_id = t.id
		WHERE t.work_id = ? AND r.kind = ? AND r.fact_key = ? AND r.fact_revision < ?
		AND t.state IN ('pending','waiting_deps','running','pending_acceptance','completed')
		AND t.needs_revalidation = 0`, workID, kind, key, newRevision)
	if err != nil {
		return fmt.Errorf("store: find tasks affected by %s/%s: %w", kind, key, err)
	}
	var affected []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: scan affected task: %w", err)
		}
		affected = append(affected, id)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("store: close affected tasks: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read affected tasks: %w", err)
	}
	now := nowMS()
	for _, taskID := range affected {
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET needs_revalidation = 1, updated_at = ? WHERE id = ?`, now, taskID); err != nil {
			return fmt.Errorf("store: mark task %q for revalidation: %w", taskID, err)
		}
		if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.revalidation_required", map[string]any{
			"kind":         kind,
			"key":          key,
			"new_revision": newRevision,
		}); err != nil {
			return err
		}
	}
	return nil
}

func loadTaskTx(ctx context.Context, tx *sql.Tx, taskID string) (Task, error) {
	var t Task
	var needsRevalidation, cancelRequested, approvalPending int
	var completedAt sql.NullInt64
	if err := tx.QueryRowContext(ctx, `SELECT id, work_id, op_id, title, goal, acceptance_criteria,
		harness, model, working_dir, worker_session_id, COALESCE(current_run_id,''), state, needs_revalidation,
		cancel_requested, approval_pending, controller_epoch, source_message_id, result_summary, created_at, updated_at, completed_at
		FROM tasks WHERE id = ?`, taskID).
		Scan(&t.ID, &t.WorkID, &t.OpID, &t.Title, &t.Goal, &t.AcceptanceCriteria,
			&t.Harness, &t.Model, &t.WorkingDir, &t.WorkerSessionID, &t.CurrentRunID, &t.State, &needsRevalidation,
			&cancelRequested, &approvalPending, &t.ControllerEpoch, &t.SourceMessageID, &t.ResultSummary, &t.CreatedAt, &t.UpdatedAt, &completedAt); err != nil {
		return Task{}, fmt.Errorf("store: task %q: %w", taskID, err)
	}
	t.NeedsRevalidation = needsRevalidation == 1
	t.CancelRequested = cancelRequested == 1
	t.ApprovalPending = approvalPending == 1
	if completedAt.Valid {
		t.CompletedAt = completedAt.Int64
	}
	depRows, err := tx.QueryContext(ctx, `SELECT depends_on_task_id FROM task_dependencies WHERE task_id = ? ORDER BY depends_on_task_id ASC`, taskID)
	if err != nil {
		return Task{}, fmt.Errorf("store: read dependencies for task %q: %w", taskID, err)
	}
	t.DependsOn = make([]string, 0)
	for depRows.Next() {
		var dep string
		if err := depRows.Scan(&dep); err != nil {
			_ = depRows.Close()
			return Task{}, fmt.Errorf("store: scan dependency for task %q: %w", taskID, err)
		}
		t.DependsOn = append(t.DependsOn, dep)
	}
	if err := depRows.Close(); err != nil {
		return Task{}, fmt.Errorf("store: close dependencies for task %q: %w", taskID, err)
	}
	if err := depRows.Err(); err != nil {
		return Task{}, fmt.Errorf("store: read dependencies for task %q: %w", taskID, err)
	}
	refs, err := loadTaskInputRefsTx(ctx, tx, taskID)
	if err != nil {
		return Task{}, err
	}
	t.InputRefs = refs
	var reportedCount, costCount int
	var totalCost float64
	if err := tx.QueryRowContext(ctx, `SELECT
		COUNT(*),
		COALESCE(SUM(CASE WHEN r.usage_reported = 1 THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(r.input_tokens), 0),
		COALESCE(SUM(r.output_tokens), 0),
		COALESCE(SUM(r.cache_read_tokens), 0),
		COALESCE(SUM(r.cache_write_tokens), 0),
		COUNT(r.cost_usd),
		COALESCE(SUM(r.cost_usd), 0.0)
		FROM task_runs tr JOIN runs r ON r.id = tr.run_id WHERE tr.task_id = ?`, taskID).
		Scan(&t.RunCount, &reportedCount, &t.Usage.InputTokens, &t.Usage.OutputTokens,
			&t.Usage.CacheReadTokens, &t.Usage.CacheWriteTokens, &costCount, &totalCost); err != nil {
		return Task{}, fmt.Errorf("store: aggregate task usage %q: %w", taskID, err)
	}
	t.Usage.Reported = reportedCount > 0
	if costCount > 0 {
		t.Usage.HasCost = true
		t.Usage.CostUSD = totalCost
	}
	return t, nil
}

func loadTaskInputRefsTx(ctx context.Context, tx *sql.Tx, taskID string) ([]TaskInputRef, error) {
	rows, err := tx.QueryContext(ctx, `SELECT kind, fact_key, fact_revision FROM task_input_refs WHERE task_id = ? ORDER BY kind ASC, fact_key ASC`, taskID)
	if err != nil {
		return nil, fmt.Errorf("store: read input refs for task %q: %w", taskID, err)
	}
	refs := make([]TaskInputRef, 0)
	for rows.Next() {
		var r TaskInputRef
		if err := rows.Scan(&r.Kind, &r.Key, &r.FactRevision); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("store: scan input ref for task %q: %w", taskID, err)
		}
		refs = append(refs, r)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("store: close input refs for task %q: %w", taskID, err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read input refs for task %q: %w", taskID, err)
	}
	return refs, nil
}
