package store

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

func parseWorkerHarnesses(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return []string{}
	}
	seen := make(map[string]bool)
	var out []string
	for _, part := range strings.Split(raw, ",") {
		p := strings.TrimSpace(part)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (d *DB) formatWorkerHarnesses(list []string) (string, error) {
	seen := make(map[string]bool)
	var clean []string
	for _, h := range list {
		h = strings.TrimSpace(h)
		if h == "" {
			continue
		}
		if !d.supportsHarness(h) {
			return "", fmt.Errorf("store: unsupported worker harness %q in delegation policy", h)
		}
		if !seen[h] {
			seen[h] = true
			clean = append(clean, h)
		}
	}
	return strings.Join(clean, ","), nil
}

// SetWorkDelegationPolicy configures which Worker Harnesses Main is permitted to delegate to
// (empty = Main chooses freely) and whether delegated tasks dispatch automatically ("auto") or
// pause for user confirmation ("manual").
func (d *DB) SetWorkDelegationPolicy(ctx context.Context, workID string, workerHarnesses []string, delegationMode string) (Work, error) {
	if delegationMode == "" {
		delegationMode = "auto"
	}
	if delegationMode != "auto" && delegationMode != "manual" {
		return Work{}, fmt.Errorf("store: unsupported delegation_mode %q (want auto or manual)", delegationMode)
	}
	encoded, err := d.formatWorkerHarnesses(workerHarnesses)
	if err != nil {
		return Work{}, err
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Work{}, fmt.Errorf("store: begin delegation policy update for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()

	res, err := tx.ExecContext(ctx, `UPDATE works SET worker_harnesses = ?, delegation_mode = ? WHERE id = ?`, encoded, delegationMode, workID)
	if err != nil {
		return Work{}, fmt.Errorf("store: update delegation policy for Work %q: %w", workID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return Work{}, fmt.Errorf("store: Work %q not found", workID)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", "", "", "work.delegation_policy_updated", map[string]any{
		"worker_harnesses": parseWorkerHarnesses(encoded),
		"delegation_mode":  delegationMode,
	}); err != nil {
		return Work{}, err
	}
	if err := tx.Commit(); err != nil {
		return Work{}, fmt.Errorf("store: commit delegation policy for Work %q: %w", workID, err)
	}
	return d.Work(ctx, workID)
}

// ApproveTask approves a Task created under manual delegation mode so the Daemon can dispatch it.
// Callers may optionally override the Worker Harness or Model before execution starts.
func (d *DB) ApproveTask(ctx context.Context, taskID, harnessOverride, modelOverride string) (Task, error) {
	harnessOverride = strings.TrimSpace(harnessOverride)
	modelOverride = strings.TrimSpace(modelOverride)
	if harnessOverride != "" && !d.supportsHarness(harnessOverride) {
		return Task{}, fmt.Errorf("store: unsupported worker harness %q", harnessOverride)
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Task{}, fmt.Errorf("store: begin approve task %q: %w", taskID, err)
	}
	defer func() { _ = tx.Rollback() }()

	var workID, state, currentHarness, currentModel string
	var approvalPending int
	if err := tx.QueryRowContext(ctx, `SELECT work_id, state, harness, model, approval_pending FROM tasks WHERE id = ?`, taskID).
		Scan(&workID, &state, &currentHarness, &currentModel, &approvalPending); err != nil {
		return Task{}, fmt.Errorf("store: load task %q for approval: %w", taskID, err)
	}
	if approvalPending == 0 {
		return Task{}, fmt.Errorf("store: task %q is not awaiting approval", taskID)
	}
	if state != TaskPending && state != TaskWaitingDeps {
		return Task{}, fmt.Errorf("store: task %q is %s and cannot be approved", taskID, state)
	}

	nextHarness := currentHarness
	nextModel := currentModel
	if harnessOverride != "" {
		nextHarness = harnessOverride
		if harnessOverride != currentHarness && modelOverride == "" {
			nextModel = ""
		}
	}
	if modelOverride != "" {
		nextModel = modelOverride
	}
	now := nowMS()
	if _, err := tx.ExecContext(ctx, `UPDATE tasks SET approval_pending = 0, harness = ?, model = ?, updated_at = ? WHERE id = ?`,
		nextHarness, nextModel, now, taskID); err != nil {
		return Task{}, fmt.Errorf("store: approve task %q: %w", taskID, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.approved", map[string]any{
		"harness": nextHarness,
		"model":   nextModel,
	}); err != nil {
		return Task{}, err
	}
	updated, err := loadTaskTx(ctx, tx, taskID)
	if err != nil {
		return Task{}, err
	}
	if err := tx.Commit(); err != nil {
		return Task{}, fmt.Errorf("store: commit approve task %q: %w", taskID, err)
	}
	return updated, nil
}

func isHarnessAllowedByPolicy(allowed []string, harness string) bool {
	if len(allowed) == 0 {
		return true
	}
	return slices.Contains(allowed, harness)
}

// SetWorkMaxConcurrentWorkers sets the per-Work concurrent Worker limit (0 restores default).
func (d *DB) SetWorkMaxConcurrentWorkers(ctx context.Context, workID string, limit int) (Work, error) {
	if limit < 0 || limit > 32 {
		return Work{}, fmt.Errorf("store: max_concurrent_workers must be between 0 and 32, got %d", limit)
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return Work{}, fmt.Errorf("store: begin worker concurrency update for Work %q: %w", workID, err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `UPDATE works SET max_concurrent_workers = ? WHERE id = ?`, limit, workID)
	if err != nil {
		return Work{}, fmt.Errorf("store: update max_concurrent_workers for Work %q: %w", workID, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return Work{}, fmt.Errorf("store: Work %q not found", workID)
	}
	if err := appendWorkEventTx(ctx, tx, workID, "", "", "", "work.concurrency_updated", map[string]any{
		"max_concurrent_workers": limit,
	}); err != nil {
		return Work{}, err
	}
	if err := tx.Commit(); err != nil {
		return Work{}, fmt.Errorf("store: commit worker concurrency update for Work %q: %w", workID, err)
	}
	return d.Work(ctx, workID)
}
