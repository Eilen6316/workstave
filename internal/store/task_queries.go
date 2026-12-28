package store

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/Eilen6316/workstave/internal/outcome"
)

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
		harness, model, working_dir, worktree_path, worktree_branch, worker_session_id, COALESCE(current_run_id,''), state, needs_revalidation,
		cancel_requested, approval_pending, controller_epoch, source_message_id, result_summary, created_at, updated_at, completed_at
		FROM tasks WHERE id = ?`, taskID).
		Scan(&t.ID, &t.WorkID, &t.OpID, &t.Title, &t.Goal, &t.AcceptanceCriteria,
			&t.Harness, &t.Model, &t.WorkingDir, &t.WorktreePath, &t.WorktreeBranch, &t.WorkerSessionID, &t.CurrentRunID, &t.State, &needsRevalidation,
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
