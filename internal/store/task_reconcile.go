package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// WorkNotification represents an actionable Work-level item (such as a completed Worker awaiting
// acceptance, a Task needing reconciliation/revalidation, or an unresolved Unknown Main Run)
// without forging a user message in any Conversation (Engineering Contracts C4.1).
type WorkNotification struct {
	Kind      string `json:"kind"` // task_pending_acceptance, task_needs_reconciliation, task_needs_revalidation, task_failed, main_run_unknown
	WorkID    string `json:"work_id"`
	TaskID    string `json:"task_id,omitempty"`
	RunID     string `json:"run_id,omitempty"`
	MessageID string `json:"message_id,omitempty"`
	Summary   string `json:"summary"`
	UpdatedAt int64  `json:"updated_at"`
}

// ReconcileTask records an explicit evidence-based resolution for a Task stuck in
// needs_reconciliation after an Unknown Run. Historical unknown Run records are preserved.
// Supported resolutions: "retry" (reset to pending for a fresh attempt), "cancel", or
// "pending_acceptance" (when external verification confirmed the work succeeded).
func (d *DB) ReconcileTask(ctx context.Context, taskID, resolution, note string, controllerEpoch int64) (Task, error) {
	return d.reconcile(ctx, taskID, "", resolution, note, controllerEpoch)
}

// ConfirmRun guards against a second Unknown attempt replacing the one whose
// terminal evidence was retrieved while the controller stayed unchanged.
func (d *DB) ConfirmRun(ctx context.Context, taskID, runID, note string, epoch int64) (Task, error) {
	if runID == "" || strings.TrimSpace(note) == "" {
		return Task{}, fmt.Errorf("store: run and evidence required")
	}
	return d.reconcile(ctx, taskID, runID, "pending_acceptance", note, epoch)
}

func (d *DB) reconcile(ctx context.Context, taskID, expectedRun, resolution, note string, controllerEpoch int64) (Task, error) {
	if resolution != "retry" && resolution != "cancel" && resolution != "pending_acceptance" {
		return Task{}, fmt.Errorf("store: unsupported reconciliation resolution %q (want retry, cancel, or pending_acceptance)", resolution)
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, fmt.Errorf("store: begin reconcile for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, state, currentRunID, existingSummary string
	if err := tx.QueryRowContext(ctx, `SELECT work_id, state, COALESCE(current_run_id,''), result_summary
		FROM tasks WHERE id = ?`, taskID).Scan(&workID, &state, &currentRunID, &existingSummary); err != nil {
		return Task{}, fmt.Errorf("store: load task %q for reconciliation: %w", taskID, err)
	}
	var currentEpoch int64
	if err := tx.QueryRowContext(ctx, `SELECT controller_epoch FROM works WHERE id = ?`, workID).Scan(&currentEpoch); err != nil {
		return Task{}, fmt.Errorf("store: load controller epoch for Work %q: %w", workID, err)
	}
	if controllerEpoch != currentEpoch {
		return Task{}, fmt.Errorf("store: stale controller epoch %d for Work %q (current %d)", controllerEpoch, workID, currentEpoch)
	}
	if expectedRun != "" && currentRunID != expectedRun {
		return Task{}, fmt.Errorf("store: reconciliation evidence belongs to another Run")
	}
	if state != TaskNeedsReconciliation {
		return Task{}, fmt.Errorf("store: task %q is %s, not needs_reconciliation", taskID, state)
	}

	now := nowMS()
	summary := strings.TrimSpace(note)
	if summary == "" {
		summary = existingSummary
	}
	var newState string
	switch resolution {
	case "retry":
		newState = TaskPending
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, current_run_id = NULL, result_summary = ?, updated_at = ? WHERE id = ?`,
			newState, summary, now, taskID); err != nil {
			return Task{}, fmt.Errorf("store: reconcile task %q to retry: %w", taskID, err)
		}
	case "cancel":
		newState = TaskCancelled
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, cancel_requested = 1, result_summary = ?, updated_at = ? WHERE id = ?`,
			newState, summary, now, taskID); err != nil {
			return Task{}, fmt.Errorf("store: reconcile task %q to cancel: %w", taskID, err)
		}
	case "pending_acceptance":
		newState = TaskPendingAcceptance
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, result_summary = ?, updated_at = ? WHERE id = ?`,
			newState, summary, now, taskID); err != nil {
			return Task{}, fmt.Errorf("store: reconcile task %q to pending_acceptance: %w", taskID, err)
		}
	}
	// Mark prior unknown Runs on this Task as reconciled while preserving their 'unknown'
	// historical outcome, so an explicit "retry" can be dispatched without bypassing C6 guards.
	if _, err := tx.ExecContext(ctx, `UPDATE runs SET reconciled_at = ?
		WHERE id IN (SELECT run_id FROM task_runs WHERE task_id = ?) AND outcome = 'unknown' AND reconciled_at IS NULL`, now, taskID); err != nil {
		return Task{}, fmt.Errorf("store: mark unknown Runs reconciled for task %q: %w", taskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, currentRunID, "task.reconciled", map[string]any{
		"resolution": resolution,
		"task_state": newState,
		"note":       summary,
	}); err != nil {
		return Task{}, err
	}
	updated, err := loadTaskTx(ctx, tx, taskID)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, fmt.Errorf("store: commit reconciliation for task %q: %w", taskID, err)
	}
	return updated, nil
}

// RevalidateTask updates a Task's declared input fact references to current confirmed revisions
// and clears its needs_revalidation flag. When resetToPending is true and the Task is not
// running, completed, or cancelled, it transitions back to pending for re-execution.
func (d *DB) RevalidateTask(ctx context.Context, taskID string, newRefs []TaskInputRef, resetToPending bool, controllerEpoch int64) (Task, error) {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, fmt.Errorf("store: begin revalidation for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, state string
	if err := tx.QueryRowContext(ctx, `SELECT work_id, state FROM tasks WHERE id = ?`, taskID).Scan(&workID, &state); err != nil {
		return Task{}, fmt.Errorf("store: load task %q for revalidation: %w", taskID, err)
	}
	var currentEpoch int64
	if err := tx.QueryRowContext(ctx, `SELECT controller_epoch FROM works WHERE id = ?`, workID).Scan(&currentEpoch); err != nil {
		return Task{}, fmt.Errorf("store: load controller epoch for Work %q: %w", workID, err)
	}
	if controllerEpoch != currentEpoch {
		return Task{}, fmt.Errorf("store: stale controller epoch %d for Work %q (current %d)", controllerEpoch, workID, currentEpoch)
	}
	// Refreshing facts is not evidence about an external side effect.
	if state == TaskNeedsReconciliation && resetToPending {
		return Task{}, fmt.Errorf("store: reconcile task %q before resetting it", taskID)
	}
	for _, ref := range newRefs {
		if (ref.Kind != "requirement" && ref.Kind != "decision") || ref.Key == "" || ref.FactRevision <= 0 {
			return Task{}, fmt.Errorf("store: invalid input ref %+v", ref)
		}
		var currentRev sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(revision) FROM work_facts
			WHERE work_id = ? AND kind = ? AND fact_key = ? AND status = 'confirmed'`,
			workID, ref.Kind, ref.Key).Scan(&currentRev); err != nil {
			return Task{}, fmt.Errorf("store: verify revalidated ref %s/%s: %w", ref.Kind, ref.Key, err)
		}
		if !currentRev.Valid || currentRev.Int64 != ref.FactRevision {
			return Task{}, fmt.Errorf("store: revalidated ref %s/%s revision %d does not match current confirmed version", ref.Kind, ref.Key, ref.FactRevision)
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM task_input_refs WHERE task_id = ?`, taskID); err != nil {
		return Task{}, fmt.Errorf("store: clear old input refs for task %q: %w", taskID, err)
	}
	for _, ref := range newRefs {
		if _, err := tx.ExecContext(ctx, `INSERT INTO task_input_refs(task_id, kind, fact_key, fact_revision) VALUES (?,?,?,?)`,
			taskID, ref.Kind, ref.Key, ref.FactRevision); err != nil {
			return Task{}, fmt.Errorf("store: insert revalidated ref %s/%s: %w", ref.Kind, ref.Key, err)
		}
	}
	newState := state
	clearRun := false
	if resetToPending && state != TaskRunning && state != TaskCompleted && state != TaskCancelled {
		newState = TaskPending
		clearRun = true
	}
	now := nowMS()
	if clearRun {
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET needs_revalidation = 0, state = ?, current_run_id = NULL, updated_at = ? WHERE id = ?`,
			newState, now, taskID); err != nil {
			return Task{}, fmt.Errorf("store: revalidate task %q: %w", taskID, err)
		}
	} else {
		if _, err := tx.ExecContext(ctx, `UPDATE tasks SET needs_revalidation = 0, updated_at = ? WHERE id = ?`, now, taskID); err != nil {
			return Task{}, fmt.Errorf("store: revalidate task %q: %w", taskID, err)
		}
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.revalidated", map[string]any{
		"task_state": newState,
		"refs_count": len(newRefs),
	}); err != nil {
		return Task{}, err
	}
	updated, err := loadTaskTx(ctx, tx, taskID)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, fmt.Errorf("store: commit revalidation for task %q: %w", taskID, err)
	}
	return updated, nil
}

// WorkNotifications returns actionable Work-level items requiring user or Main attention.
func (d *DB) WorkNotifications(ctx context.Context, workID string) ([]WorkNotification, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("store: begin notifications read for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()

	if err := tx.QueryRowContext(ctx, `SELECT id FROM works WHERE id = ?`, workID).Scan(new(string)); err != nil {
		return nil, fmt.Errorf("store: notifications Work %q: %w", workID, err)
	}
	notes := make([]WorkNotification, 0)

	rows, err := tx.QueryContext(ctx, `SELECT id, title, state, needs_revalidation, approval_pending, COALESCE(current_run_id,''), result_summary, updated_at
		FROM tasks WHERE work_id = ?
		AND (state IN ('pending_acceptance','needs_reconciliation','failed') OR needs_revalidation = 1 OR (approval_pending = 1 AND state IN ('pending','waiting_deps')))
		ORDER BY updated_at DESC, id ASC`, workID)
	if err != nil {
		return nil, fmt.Errorf("store: query task notifications for Work %q: %w", workID, err)
	}
	for rows.Next() {
		var id, title, state, runID, summary string
		var needsReval, approvalPending int
		var updatedAt int64
		if err := rows.Scan(&id, &title, &state, &needsReval, &approvalPending, &runID, &summary, &updatedAt); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("store: scan task notification: %w", err)
		}
		kind := "task_" + state
		if approvalPending == 1 && (state == TaskPending || state == TaskWaitingDeps) {
			kind = "task_awaiting_approval"
		} else if needsReval == 1 && state != TaskNeedsReconciliation {
			kind = "task_needs_revalidation"
		}
		text := title
		if summary != "" {
			text = title + ": " + summary
		}
		notes = append(notes, WorkNotification{
			Kind: kind, WorkID: workID, TaskID: id, RunID: runID, Summary: text, UpdatedAt: updatedAt,
		})
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("store: close task notifications: %w", err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read task notifications: %w", err)
	}

	mrRows, err := tx.QueryContext(ctx, `SELECT mr.run_id, mr.source_message_id, COALESCE(r.ended_at, mr.started_at)
		FROM main_runs mr JOIN runs r ON r.id = mr.run_id
		WHERE mr.work_id = ? AND r.outcome = 'unknown'
		ORDER BY mr.started_at DESC`, workID)
	if err != nil {
		return nil, fmt.Errorf("store: query unknown Main Run notifications for Work %q: %w", workID, err)
	}
	for mrRows.Next() {
		var runID, msgID string
		var ts int64
		if err := mrRows.Scan(&runID, &msgID, &ts); err != nil {
			_ = mrRows.Close()
			return nil, fmt.Errorf("store: scan unknown Main Run notification: %w", err)
		}
		notes = append(notes, WorkNotification{
			Kind: "main_run_unknown", WorkID: workID, RunID: runID, MessageID: msgID,
			Summary: "Unresolved Main Run requires reconciliation before further Mailbox processing.", UpdatedAt: ts,
		})
	}
	if err := mrRows.Close(); err != nil {
		return nil, fmt.Errorf("store: close unknown Main Run notifications: %w", err)
	}
	if err := mrRows.Err(); err != nil {
		return nil, fmt.Errorf("store: read unknown Main Run notifications: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: commit notifications read for Work %q: %w", workID, err)
	}
	return notes, nil
}

// DeleteTask removes a non-running, already reconciled Task record from the Tasks list while
// retaining historical `runs` rows so Work token usage totals remain accurate.
// Deletion is refused while the Task is running, in needs_reconciliation, or referenced as a
// dependency by another existing Task.
func (d *DB) DeleteTask(ctx context.Context, taskID string) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin delete task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, state string
	if err := tx.QueryRowContext(ctx, `SELECT work_id, state FROM tasks WHERE id = ?`, taskID).Scan(&workID, &state); err != nil {
		return fmt.Errorf("store: task %q: %w", taskID, err)
	}
	if state == TaskRunning || state == TaskNeedsReconciliation {
		return fmt.Errorf("store: cannot delete task %q while it is %s; cancel or reconcile it first", taskID, state)
	}
	var activeRuns int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM task_runs tr JOIN runs r ON r.id = tr.run_id
		WHERE tr.task_id = ? AND r.outcome IS NULL`, taskID).Scan(&activeRuns); err != nil {
		return fmt.Errorf("store: inspect Runs for task %q: %w", taskID, err)
	}
	if activeRuns > 0 {
		return fmt.Errorf("store: cannot delete task %q while %d Run(s) are still running", taskID, activeRuns)
	}
	var dependents int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM task_dependencies WHERE depends_on_task_id = ?`, taskID).Scan(&dependents); err != nil {
		return fmt.Errorf("store: inspect dependents for task %q: %w", taskID, err)
	}
	if dependents > 0 {
		return fmt.Errorf("store: cannot delete task %q while %d downstream task(s) depend on it", taskID, dependents)
	}

	stmts := []struct{ desc, sql string }{
		{"task_artifacts", `DELETE FROM task_artifacts WHERE task_id = ?`},
		{"task_runs", `DELETE FROM task_runs WHERE task_id = ?`},
		{"task_input_refs", `DELETE FROM task_input_refs WHERE task_id = ?`},
		{"task_dependencies", `DELETE FROM task_dependencies WHERE task_id = ?`},
		{"tasks", `DELETE FROM tasks WHERE id = ?`},
	}
	for _, s := range stmts {
		if _, err := tx.ExecContext(ctx, s.sql, taskID); err != nil {
			return fmt.Errorf("store: delete %s for task %q: %w", s.desc, taskID, err)
		}
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.deleted", map[string]any{"task_id": taskID}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit delete task %q: %w", taskID, err)
	}
	return nil
}
