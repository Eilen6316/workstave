package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

// SetTaskWorktree records the isolated Git worktree directory and branch assigned to a Task.
func (d *DB) SetTaskWorktree(ctx context.Context, taskID, worktreePath, worktreeBranch string) error {
	worktreePath = strings.TrimSpace(worktreePath)
	worktreeBranch = strings.TrimSpace(worktreeBranch)
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin worktree update for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID string
	if err := tx.QueryRowContext(ctx, `SELECT work_id FROM tasks WHERE id = ?`, taskID).Scan(&workID); err != nil {
		return fmt.Errorf("store: task %q: %w", taskID, err)
	}
	now := nowMS()
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET worktree_path = ?, worktree_branch = ?, updated_at = ? WHERE id = ?`,
		worktreePath, worktreeBranch, now, taskID); err != nil {
		return fmt.Errorf("store: save worktree for task %q: %w", taskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.worktree_assigned", map[string]any{
		"worktree_path":   worktreePath,
		"worktree_branch": worktreeBranch,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit worktree update for task %q: %w", taskID, err)
	}
	return nil
}

// RecordTaskWorktreeMerged appends a durable task.worktree_merged event after a Worker's
// isolated Git worktree branch has been merged into the Work's main repository.
func (d *DB) RecordTaskWorktreeMerged(ctx context.Context, taskID, branch, targetBranch, mergeCommit string, worktreeRemoved bool) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin worktree merge event for task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()
	var workID string
	if err := tx.QueryRowContext(ctx, `SELECT work_id FROM tasks WHERE id = ?`, taskID).Scan(&workID); err != nil {
		return fmt.Errorf("store: task %q: %w", taskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.worktree_merged", map[string]any{
		"branch":           branch,
		"target_branch":    targetBranch,
		"merge_commit":     mergeCommit,
		"worktree_removed": worktreeRemoved,
	}); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit worktree merge event for task %q: %w", taskID, err)
	}
	return nil
}

// DispatchableTasks returns pending runnable tasks that fit within each Work's
// max_concurrent_workers cap and the optional globalLimit across all Works (0 = no global cap).
func (d *DB) DispatchableTasks(ctx context.Context, workID string, globalLimit int) ([]Task, error) {
	tx, err := d.sql.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, fmt.Errorf("store: begin dispatchable tasks read: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	runningByWork := make(map[string]int)
	totalRunning := 0
	runRows, err := tx.QueryContext(ctx, `SELECT work_id, COUNT(*) FROM tasks WHERE state = 'running' GROUP BY work_id`)
	if err != nil {
		return nil, fmt.Errorf("store: count running tasks: %w", err)
	}
	for runRows.Next() {
		var wID string
		var cnt int
		if err := runRows.Scan(&wID, &cnt); err != nil {
			_ = runRows.Close()
			return nil, fmt.Errorf("store: scan running task count: %w", err)
		}
		runningByWork[wID] = cnt
		totalRunning += cnt
	}
	if err := runRows.Close(); err != nil {
		return nil, fmt.Errorf("store: close running task counts: %w", err)
	}
	if err := runRows.Err(); err != nil {
		return nil, fmt.Errorf("store: read running task counts: %w", err)
	}
	if globalLimit > 0 && totalRunning >= globalLimit {
		if err := tx.Commit(); err != nil {
			return nil, fmt.Errorf("store: commit dispatchable tasks read: %w", err)
		}
		return []Task{}, nil
	}

	limitByWork := make(map[string]int)
	workRows, err := tx.QueryContext(ctx, `SELECT id, max_concurrent_workers FROM works WHERE archived_at IS NULL`)
	if err != nil {
		return nil, fmt.Errorf("store: read work concurrency limits: %w", err)
	}
	for workRows.Next() {
		var wID string
		var capVal int
		if err := workRows.Scan(&wID, &capVal); err != nil {
			_ = workRows.Close()
			return nil, fmt.Errorf("store: scan work concurrency limit: %w", err)
		}
		if capVal <= 0 {
			capVal = DefaultMaxConcurrentWorkers
		}
		limitByWork[wID] = capVal
	}
	if err := workRows.Close(); err != nil {
		return nil, fmt.Errorf("store: close work concurrency limits: %w", err)
	}
	if err := workRows.Err(); err != nil {
		return nil, fmt.Errorf("store: read work concurrency limits: %w", err)
	}

	query := `SELECT t.id, t.work_id FROM tasks t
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

	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: query dispatchable tasks: %w", err)
	}
	type candidate struct{ id, workID string }
	var candidates []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.id, &c.workID); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("store: scan dispatchable task: %w", err)
		}
		candidates = append(candidates, c)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("store: close dispatchable tasks: %w", err)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: read dispatchable tasks: %w", err)
	}

	selectedIDs := make([]string, 0, len(candidates))
	for _, c := range candidates {
		if globalLimit > 0 && totalRunning >= globalLimit {
			break
		}
		workCap := limitByWork[c.workID]
		if workCap <= 0 {
			workCap = DefaultMaxConcurrentWorkers
		}
		if runningByWork[c.workID] >= workCap {
			continue
		}
		selectedIDs = append(selectedIDs, c.id)
		runningByWork[c.workID]++
		totalRunning++
	}

	tasks := make([]Task, 0, len(selectedIDs))
	for _, id := range selectedIDs {
		task, err := loadTaskTx(ctx, tx, id)
		if err != nil {
			return nil, err
		}
		tasks = append(tasks, task)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("store: commit dispatchable tasks read: %w", err)
	}
	return tasks, nil
}
