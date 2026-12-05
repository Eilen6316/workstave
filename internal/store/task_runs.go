package store

import (
	"context"
	"fmt"
	"strings"

	"workstave/internal/outcome"
)

// TaskRunStart holds the persisted authorization fields for one Worker execution attempt.
type TaskRunStart struct {
	TaskID     string
	RunID      string
	OpID       string
	Harness    string
	WorkingDir string
	NativeID   string
	BindingID  int64
	IntentHash string
}

// TaskRunRecord preserves one historical execution attempt of a Task.
type TaskRunRecord struct {
	RunID      string `json:"run_id"`
	TaskID     string `json:"task_id"`
	Attempt    int    `json:"attempt"`
	Dispatch   string `json:"dispatch"`
	Outcome    string `json:"outcome,omitempty"`
	OutputText string `json:"output_text,omitempty"`
	StartedAt  int64  `json:"started_at"`
	EndedAt    int64  `json:"ended_at,omitempty"`
}

// BeginTaskRun atomically checks Task eligibility, dependencies, input versions, and Work pause
// state, records the worker Run and dispatch authorization, and moves the Task to running.
func (d *DB) BeginTaskRun(ctx context.Context, p TaskRunStart) (int64, error) {
	if p.TaskID == "" || p.RunID == "" || p.OpID == "" || p.IntentHash == "" {
		return 0, fmt.Errorf("store: task, run, op_id and intent are required")
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("store: begin task Run %q: %w", p.RunID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, workerSessionID, harness, workDir, state string
	var needsRevalidation, cancelRequested int
	if err := tx.QueryRowContext(ctx, `SELECT work_id, worker_session_id, harness, working_dir, state, needs_revalidation, cancel_requested
		FROM tasks WHERE id = ?`, p.TaskID).
		Scan(&workID, &workerSessionID, &harness, &workDir, &state, &needsRevalidation, &cancelRequested); err != nil {
		return 0, fmt.Errorf("store: load task %q for Run: %w", p.TaskID, err)
	}
	if p.Harness != harness {
		return 0, fmt.Errorf("store: task %q requires harness %q, not %q", p.TaskID, harness, p.Harness)
	}
	if state != TaskPending {
		return 0, fmt.Errorf("store: task %q is %s, not pending", p.TaskID, state)
	}
	if cancelRequested == 1 {
		return 0, fmt.Errorf("store: task %q has a pending cancel request", p.TaskID)
	}
	if needsRevalidation == 1 {
		return 0, fmt.Errorf("store: task %q requires revalidation before dispatch", p.TaskID)
	}
	var incompleteDeps int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM task_dependencies td JOIN tasks dep ON dep.id = td.depends_on_task_id
		WHERE td.task_id = ? AND dep.state != 'completed'`, p.TaskID).Scan(&incompleteDeps); err != nil {
		return 0, fmt.Errorf("store: check dependencies for task %q: %w", p.TaskID, err)
	}
	if incompleteDeps > 0 {
		return 0, fmt.Errorf("store: task %q still has %d incomplete dependencies", p.TaskID, incompleteDeps)
	}
	check, err := checkTaskDependenciesTx(ctx, tx, p.TaskID, false)
	if err != nil {
		return 0, err
	}
	if check.Status != DependencyValid {
		if check.Status == DependencyStale {
			_, _ = tx.ExecContext(ctx, `UPDATE tasks SET needs_revalidation = 1, updated_at = ? WHERE id = ?`, nowMS(), p.TaskID)
		}
		return 0, fmt.Errorf("store: task %q input prerequisites are %s (%s)", p.TaskID, check.Status, strings.Join(check.Details, "; "))
	}

	var bindingID int64
	if p.BindingID != 0 {
		bindingID = p.BindingID
		var bh, bNative string
		if err := tx.QueryRowContext(ctx, `SELECT harness, COALESCE(native_id,'') FROM native_bindings
			WHERE id = ? AND session_id = ? AND active = 1`, bindingID, workerSessionID).Scan(&bh, &bNative); err != nil {
			return 0, fmt.Errorf("store: active worker binding %d: %w", bindingID, err)
		}
		if bh != harness || bNative == "" || bNative != p.NativeID {
			return 0, fmt.Errorf("store: active worker binding %d does not match requested identity", bindingID)
		}
	} else {
		dir := p.WorkingDir
		if dir == "" {
			dir = workDir
		}
		bindingID, err = bindTx(ctx, tx, workerSessionID, harness, dir, p.NativeID)
		if err != nil {
			return 0, err
		}
	}

	var attempts int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM task_runs WHERE task_id = ?`, p.TaskID).Scan(&attempts); err != nil {
		return 0, fmt.Errorf("store: count attempts for task %q: %w", p.TaskID, err)
	}
	now := nowMS()
	if _, err := tx.ExecContext(ctx, `INSERT INTO runs(id, session_id, binding_id, op_id, started_at, dispatch, intent_hash)
		VALUES (?,?,?,?,?,?,?)`, p.RunID, workerSessionID, bindingID, p.OpID, now, DispatchPending, p.IntentHash); err != nil {
		return 0, fmt.Errorf("store: insert task Run %q: %w", p.RunID, err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO task_runs(run_id, task_id, attempt) VALUES (?,?,?)`, p.RunID, p.TaskID, attempts+1); err != nil {
		return 0, fmt.Errorf("store: link task Run %q: %w", p.RunID, err)
	}
	if err := authorizeDispatchTx(ctx, tx, p.RunID); err != nil {
		return 0, err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET current_run_id = ?, state = ?, updated_at = ? WHERE id = ?`,
		p.RunID, TaskRunning, now, p.TaskID); err != nil {
		return 0, fmt.Errorf("store: mark task %q running: %w", p.TaskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", p.TaskID, p.RunID, "task.dispatched", map[string]any{
		"attempt": attempts + 1,
		"harness": harness,
	}); err != nil {
		return 0, err
	}
	if err := tx.Commit(); err != nil {
		return 0, fmt.Errorf("store: commit task Run %q: %w", p.RunID, err)
	}
	return bindingID, nil
}

// CompleteTaskRun records the actual Run outcome and updates the Task according to C2.1
// Task/Run combination rules: late old Runs never overwrite newer responsibility, and
// already completed or cancelled Tasks are never reopened.
func (d *DB) CompleteTaskRun(ctx context.Context, taskID, runID string, runOutcome outcome.Outcome, outputText string) error {
	if runOutcome != outcome.Completed && runOutcome != outcome.Failed && runOutcome != outcome.Unknown {
		return fmt.Errorf("store: invalid task Run outcome %q", runOutcome)
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin task Run completion %q: %w", runID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var linkedTaskID string
	if err := tx.QueryRowContext(ctx, `SELECT task_id FROM task_runs WHERE run_id = ?`, runID).Scan(&linkedTaskID); err != nil {
		return fmt.Errorf("store: task Run %q: %w", runID, err)
	}
	if linkedTaskID != taskID {
		return fmt.Errorf("store: Run %q belongs to task %q, not %q", runID, linkedTaskID, taskID)
	}
	now := nowMS()
	res, err := tx.ExecContext(ctx, `UPDATE runs SET outcome = ?, ended_at = ? WHERE id = ? AND outcome IS NULL`, string(runOutcome), now, runID)
	if err != nil {
		return fmt.Errorf("store: finish task Run %q: %w", runID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return fmt.Errorf("store: task Run %q not found or already finished", runID)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE task_runs SET output_text = ? WHERE run_id = ?`, outputText, runID); err != nil {
		return fmt.Errorf("store: store output for task Run %q: %w", runID, err)
	}

	var workID, currentRunID, state string
	var cancelRequested, needsRevalidation int
	if err := tx.QueryRowContext(ctx, `SELECT work_id, COALESCE(current_run_id,''), state, cancel_requested, needs_revalidation
		FROM tasks WHERE id = ?`, taskID).Scan(&workID, &currentRunID, &state, &cancelRequested, &needsRevalidation); err != nil {
		return fmt.Errorf("store: load task %q for completion: %w", taskID, err)
	}

	isCurrent := currentRunID == runID
	newState := state
	if isCurrent && state != TaskCompleted && state != TaskCancelled {
		if cancelRequested == 1 {
			newState = TaskCancelled
		} else {
			switch runOutcome {
			case outcome.Completed:
				newState = TaskPendingAcceptance
				check, err := checkTaskDependenciesTx(ctx, tx, taskID, false)
				if err != nil {
					return err
				}
				if check.Status == DependencyStale {
					needsRevalidation = 1
				}
			case outcome.Failed:
				newState = TaskFailed
			case outcome.Unknown:
				newState = TaskNeedsReconciliation
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, needs_revalidation = ?, result_summary = ?, updated_at = ? WHERE id = ?`,
			newState, needsRevalidation, outputText, now, taskID); err != nil {
			return fmt.Errorf("store: update task %q state: %w", taskID, err)
		}
	}

	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, runID, "task.run_finished", map[string]any{
		"outcome":            string(runOutcome),
		"is_current_run":     isCurrent,
		"task_state":         newState,
		"needs_revalidation": needsRevalidation == 1,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit task Run completion %q: %w", runID, err)
	}
	return nil
}

// TaskRuns lists every execution attempt recorded for a Task in attempt order.
func (d *DB) TaskRuns(ctx context.Context, taskID string) ([]TaskRunRecord, error) {
	rows, err := d.sql.QueryContext(ctx, `SELECT tr.run_id, tr.task_id, tr.attempt, r.dispatch, COALESCE(r.outcome,''), tr.output_text, r.started_at, COALESCE(r.ended_at, 0)
		FROM task_runs tr JOIN runs r ON r.id = tr.run_id
		WHERE tr.task_id = ? ORDER BY tr.attempt ASC`, taskID)
	if err != nil {
		return nil, fmt.Errorf("store: list Runs for task %q: %w", taskID, err)
	}
	defer rows.Close()
	records := make([]TaskRunRecord, 0)
	for rows.Next() {
		var rec TaskRunRecord
		if err := rows.Scan(&rec.RunID, &rec.TaskID, &rec.Attempt, &rec.Dispatch, &rec.Outcome, &rec.OutputText, &rec.StartedAt, &rec.EndedAt); err != nil {
			return nil, fmt.Errorf("store: scan Run for task %q: %w", taskID, err)
		}
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: list Runs for task %q: %w", taskID, err)
	}
	return records, nil
}

// AcceptTask verifies controller epoch, current state, declared input versions, and any registered
// file artifacts on disk before marking a Task completed and unblocking downstream Join tasks.
func (d *DB) AcceptTask(ctx context.Context, taskID string, controllerEpoch int64) error {
	artifacts, err := d.TaskArtifacts(ctx, taskID)
	if err != nil {
		return err
	}
	for _, art := range artifacts {
		if art.Kind != "file" {
			continue
		}
		v, err := d.VerifyTaskArtifact(ctx, art.ID)
		if err != nil {
			return err
		}
		if !v.Exists || !v.VersionMatch {
			_, _ = d.sql.ExecContext(ctx, `UPDATE tasks SET needs_revalidation = 1, updated_at = ? WHERE id = ?`, nowMS(), taskID)
			return fmt.Errorf("store: cannot accept task %q: artifact %q failed verification (%s)", taskID, art.ID, v.Reason)
		}
	}

	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin acceptance for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, state, currentRunID string
	var needsRevalidation, cancelRequested int
	if err := tx.QueryRowContext(ctx, `SELECT work_id, state, COALESCE(current_run_id,''), needs_revalidation, cancel_requested
		FROM tasks WHERE id = ?`, taskID).Scan(&workID, &state, &currentRunID, &needsRevalidation, &cancelRequested); err != nil {
		return fmt.Errorf("store: load task %q for acceptance: %w", taskID, err)
	}
	var currentEpoch int64
	if err := tx.QueryRowContext(ctx, `SELECT controller_epoch FROM works WHERE id = ?`, workID).Scan(&currentEpoch); err != nil {
		return fmt.Errorf("store: load controller epoch for Work %q: %w", workID, err)
	}
	if controllerEpoch != currentEpoch {
		return fmt.Errorf("store: stale controller epoch %d for Work %q (current %d)", controllerEpoch, workID, currentEpoch)
	}
	if state != TaskPendingAcceptance {
		return fmt.Errorf("store: task %q is %s, not pending_acceptance", taskID, state)
	}
	if cancelRequested == 1 {
		return fmt.Errorf("store: task %q has a cancel request and cannot be accepted", taskID)
	}
	if needsRevalidation == 1 {
		return fmt.Errorf("store: task %q requires revalidation before acceptance", taskID)
	}
	check, err := checkTaskDependenciesTx(ctx, tx, taskID, false)
	if err != nil {
		return err
	}
	if check.Status != DependencyValid {
		if check.Status == DependencyStale {
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET needs_revalidation = 1, updated_at = ? WHERE id = ?`, nowMS(), taskID); err != nil {
				return fmt.Errorf("store: flag task %q for revalidation: %w", taskID, err)
			}
			if err := tx.Commit(); err != nil {
				return fmt.Errorf("store: commit revalidation flag for task %q: %w", taskID, err)
			}
		}
		return fmt.Errorf("store: cannot accept task %q: dependencies are %s (%s)", taskID, check.Status, strings.Join(check.Details, "; "))
	}

	now := nowMS()
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, updated_at = ?, completed_at = ? WHERE id = ?`,
		TaskCompleted, now, now, taskID); err != nil {
		return fmt.Errorf("store: accept task %q: %w", taskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, currentRunID, "task.accepted", map[string]any{
		"state": TaskCompleted,
	}); err != nil {
		return err
	}

	rows, err := tx.QueryContext(ctx, `SELECT t.id FROM tasks t
		JOIN task_dependencies td ON td.task_id = t.id
		WHERE td.depends_on_task_id = ? AND t.state = 'waiting_deps' AND t.cancel_requested = 0
		AND NOT EXISTS (
			SELECT 1 FROM task_dependencies td2 JOIN tasks dep ON dep.id = td2.depends_on_task_id
			WHERE td2.task_id = t.id AND dep.state != 'completed'
		)`, taskID)
	if err != nil {
		return fmt.Errorf("store: find downstream join tasks for %q: %w", taskID, err)
	}
	var readyIDs []string
	for rows.Next() {
		var readyID string
		if err := rows.Scan(&readyID); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: scan ready join task: %w", err)
		}
		readyIDs = append(readyIDs, readyID)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("store: close ready join tasks: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("store: read ready join tasks: %w", err)
	}
	for _, readyID := range readyIDs {
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, updated_at = ? WHERE id = ?`, TaskPending, now, readyID); err != nil {
			return fmt.Errorf("store: promote join task %q: %w", readyID, err)
		}
		if err := appendWorkEventTx(ctx, tx, workID, "", readyID, "", "task.join_ready", map[string]any{
			"unblocked_by": taskID,
		}); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit acceptance for task %q: %w", taskID, err)
	}
	return nil
}

// RequestCancelTask records a cancellation request on a Task (C2.7/C2.1).
// Already completed tasks cannot be retroactively cancelled. Unstarted or pending_acceptance
// tasks transition to cancelled immediately; running tasks record cancel_requested so actual
// stop is observed separately from the request.
func (d *DB) RequestCancelTask(ctx context.Context, taskID string) (Task, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, fmt.Errorf("store: begin cancel for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, state, currentRunID string
	if err := tx.QueryRowContext(ctx, `SELECT work_id, state, COALESCE(current_run_id,'') FROM tasks WHERE id = ?`, taskID).
		Scan(&workID, &state, &currentRunID); err != nil {
		return Task{}, fmt.Errorf("store: load task %q for cancel: %w", taskID, err)
	}
	if state == TaskCompleted {
		return Task{}, fmt.Errorf("store: cannot cancel already completed task %q", taskID)
	}
	now := nowMS()
	newState := state
	eventType := "task.cancel_requested"
	if state == TaskPending || state == TaskWaitingDeps || state == TaskPendingAcceptance || state == TaskFailed {
		newState = TaskCancelled
		eventType = "task.cancelled"
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET cancel_requested = 1, state = ?, updated_at = ? WHERE id = ?`,
		newState, now, taskID); err != nil {
		return Task{}, fmt.Errorf("store: record cancel for task %q: %w", taskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, currentRunID, eventType, map[string]any{
		"state":            newState,
		"cancel_requested": true,
	}); err != nil {
		return Task{}, err
	}
	updated, err := loadTaskTx(ctx, tx, taskID)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, fmt.Errorf("store: commit cancel for task %q: %w", taskID, err)
	}
	return updated, nil
}

// RetryTask explicitly schedules a new attempt for a failed Task while preserving its identity
// and prior Run history. Tasks in needs_reconciliation cannot be blindly retried.
func (d *DB) RetryTask(ctx context.Context, taskID string, controllerEpoch int64) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin retry for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()
	var workID, state string
	if err := tx.QueryRowContext(ctx, `SELECT work_id, state FROM tasks WHERE id = ?`, taskID).Scan(&workID, &state); err != nil {
		return fmt.Errorf("store: load task %q for retry: %w", taskID, err)
	}
	var currentEpoch int64
	if err := tx.QueryRowContext(ctx, `SELECT controller_epoch FROM works WHERE id = ?`, workID).Scan(&currentEpoch); err != nil {
		return fmt.Errorf("store: load controller epoch for Work %q: %w", workID, err)
	}
	if controllerEpoch != currentEpoch {
		return fmt.Errorf("store: stale controller epoch %d for Work %q (current %d)", controllerEpoch, workID, currentEpoch)
	}
	if state != TaskFailed {
		return fmt.Errorf("store: task %q is %s; only failed tasks may be retried without reconciliation", taskID, state)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, current_run_id = NULL, updated_at = ? WHERE id = ?`,
		TaskPending, nowMS(), taskID); err != nil {
		return fmt.Errorf("store: retry task %q: %w", taskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.retry_scheduled", map[string]any{
		"state": TaskPending,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit retry for task %q: %w", taskID, err)
	}
	return nil
}
