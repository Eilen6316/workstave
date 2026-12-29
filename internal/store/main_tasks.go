package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"strings"
)

// TaskDelegationProposal is a Main proposal to delegate a new Worker Task inside the same Work.
type TaskDelegationProposal struct {
	ID                 string         `json:"id,omitempty"`
	Title              string         `json:"title"`
	Goal               string         `json:"goal"`
	AcceptanceCriteria string         `json:"acceptance_criteria,omitempty"`
	Harness            string         `json:"harness"`
	WorkingDir         string         `json:"working_dir,omitempty"`
	DependsOn          []string       `json:"depends_on,omitempty"`
	InputRefs          []TaskInputRef `json:"input_refs,omitempty"`
}

// TaskActionProposal is a Main proposal to accept, cancel, or retry an existing Task.
type TaskActionProposal struct {
	Action string `json:"action"` // accept, cancel, retry
	TaskID string `json:"task_id"`
}

func randomStoreID(prefix string) (string, error) {
	var raw [12]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("store: generate %s identity: %w", prefix, err)
	}
	return prefix + hex.EncodeToString(raw[:]), nil
}

// verifyTaskArtifactsForActions runs disk SHA-256 verification outside the SQLite write lock
// for any Task targeted by an accept action in a Main completion.
func (d *DB) verifyTaskArtifactsForActions(ctx context.Context, actions []TaskActionProposal) (map[string]string, error) {
	failures := make(map[string]string)
	for _, action := range actions {
		if action.Action != "accept" || action.TaskID == "" {
			continue
		}
		artifacts, err := d.TaskArtifacts(ctx, action.TaskID)
		if err != nil {
			return nil, err
		}
		for _, art := range artifacts {
			if art.Kind != "file" && art.Kind != "git_commit" {
				continue
			}
			v, err := d.VerifyTaskArtifact(ctx, art.ID)
			if err != nil {
				return nil, err
			}
			if !v.Exists || !v.VersionMatch {
				failures[action.TaskID] = v.Reason
				break
			}
		}
	}
	return failures, nil
}

// applyMainTaskProposalsTx validates and applies Main's task delegations and task actions
// atomically inside CompleteMainRun. Any validation failure returns a non-empty detail string
// so the caller can roll back the mutation savepoint and record a visible failure.
func (d *DB) applyMainTaskProposalsTx(
	ctx context.Context,
	tx *sql.Tx,
	workID, sourceMessageID string,
	controllerEpoch int64,
	snapshotFacts []WorkFact,
	delegations []TaskDelegationProposal,
	actions []TaskActionProposal,
	artifactFailures map[string]string,
) (string, error) {
	if len(delegations) == 0 && len(actions) == 0 {
		return "", nil
	}

	var workDir, rawWorkers, delegationMode string
	if err := tx.QueryRowContext(ctx, `SELECT working_dir, worker_harnesses, delegation_mode FROM works WHERE id = ?`, workID).
		Scan(&workDir, &rawWorkers, &delegationMode); err != nil {
		return "", fmt.Errorf("store: load Work %q policy for Main task proposals: %w", workID, err)
	}
	allowedWorkers := parseWorkerHarnesses(rawWorkers)
	approvalPending := 0
	if delegationMode == "manual" {
		approvalPending = 1
	}

	// Build snapshot confirmed revision index so delegations cannot bypass stale snapshot checks.
	snapshotConfirmed := make(map[string]int64, len(snapshotFacts))
	for _, f := range snapshotFacts {
		if f.Status == "confirmed" && f.Revision > snapshotConfirmed[f.Kind+"\x00"+f.Key] {
			snapshotConfirmed[f.Kind+"\x00"+f.Key] = f.Revision
		}
	}

	now := nowMS()
	batchIDs := make(map[string]string, len(delegations)) // requested/assigned id -> state

	for _, del := range delegations {
		title := strings.TrimSpace(del.Title)
		goal := strings.TrimSpace(del.Goal)
		harness := strings.TrimSpace(del.Harness)
		if harness == "" && len(allowedWorkers) == 1 {
			harness = allowedWorkers[0]
		}
		if title == "" || goal == "" || !d.supportsHarness(harness) {
			return "invalid_task_delegation", nil
		}
		if !isHarnessAllowedByPolicy(allowedWorkers, harness) {
			return "disallowed_worker_harness", nil
		}
		del.Harness = harness
		taskID := strings.TrimSpace(del.ID)
		if taskID == "" {
			var err error
			taskID, err = randomStoreID("task-")
			if err != nil {
				return "", err
			}
		}
		if _, dup := batchIDs[taskID]; dup {
			return "invalid_task_delegation", nil
		}
		opID, err := randomStoreID("op-")
		if err != nil {
			return "", err
		}
		workerSessionID, err := randomStoreID("worker-")
		if err != nil {
			return "", err
		}

		// Validate every declared InputRef against current confirmed Work state (and snapshot when not freshly created).
		boundRefs := make([]TaskInputRef, 0, len(del.InputRefs))
		for _, ref := range del.InputRefs {
			if (ref.Kind != "requirement" && ref.Kind != "decision") || ref.Key == "" {
				return "invalid_task_delegation", nil
			}
			var currentRev sql.NullInt64
			var currentSource string
			err := tx.QueryRowContext(ctx, `SELECT revision, source_message_id FROM work_facts
				WHERE work_id = ? AND kind = ? AND fact_key = ? AND status = 'confirmed'
				ORDER BY revision DESC LIMIT 1`, workID, ref.Kind, ref.Key).Scan(&currentRev, &currentSource)
			if err == sql.ErrNoRows || !currentRev.Valid {
				return "unverified_task_input", nil
			}
			if err != nil {
				return "", fmt.Errorf("store: check delegation input %s/%s: %w", ref.Kind, ref.Key, err)
			}
			snapRev := snapshotConfirmed[ref.Kind+"\x00"+ref.Key]
			if currentSource != sourceMessageID {
				// Fact existed before this turn: it must match what Main saw in its input snapshot.
				if snapRev == 0 || snapRev != currentRev.Int64 {
					return "stale_work_state", nil
				}
			}
			if ref.FactRevision > 0 && ref.FactRevision != currentRev.Int64 {
				return "stale_work_state", nil
			}
			boundRefs = append(boundRefs, TaskInputRef{Kind: ref.Kind, Key: ref.Key, FactRevision: currentRev.Int64})
		}

		initialState := TaskPending
		seenDeps := make(map[string]struct{}, len(del.DependsOn))
		for _, depID := range del.DependsOn {
			depID = strings.TrimSpace(depID)
			if depID == "" || depID == taskID {
				return "invalid_task_delegation", nil
			}
			if _, dup := seenDeps[depID]; dup {
				continue
			}
			seenDeps[depID] = struct{}{}
			if batchState, ok := batchIDs[depID]; ok {
				if batchState != TaskCompleted {
					initialState = TaskWaitingDeps
				}
				continue
			}
			var depWorkID, depState string
			if err := tx.QueryRowContext(ctx, `SELECT work_id, state FROM tasks WHERE id = ?`, depID).Scan(&depWorkID, &depState); err != nil {
				if err == sql.ErrNoRows {
					return "invalid_task_delegation", nil
				}
				return "", fmt.Errorf("store: check delegation dependency %q: %w", depID, err)
			}
			if depWorkID != workID {
				return "invalid_task_delegation", nil
			}
			if depState != TaskCompleted {
				initialState = TaskWaitingDeps
			}
		}

		dir := del.WorkingDir
		if dir == "" {
			dir = workDir
		}
		spec := TaskSpec{
			ID: taskID, WorkID: workID, OpID: opID, Title: title, Goal: goal,
			AcceptanceCriteria: strings.TrimSpace(del.AcceptanceCriteria),
			Harness:            del.Harness, WorkingDir: dir, WorkerSessionID: workerSessionID,
			ControllerEpoch: controllerEpoch, SourceMessageID: sourceMessageID,
			DependsOn: del.DependsOn, InputRefs: boundRefs,
		}
		intentHash, err := taskIntentFingerprint(spec)
		if err != nil {
			return "", err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO sessions(id, work_id, role, created_at) VALUES (?,?,'worker',?)`,
			workerSessionID, workID, now); err != nil {
			return "", fmt.Errorf("store: create worker session %q: %w", workerSessionID, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO tasks(id, work_id, op_id, intent_hash, title, goal, acceptance_criteria,
			harness, working_dir, worker_session_id, state, approval_pending, controller_epoch, source_message_id, created_at, updated_at)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
			taskID, workID, opID, intentHash, title, goal, spec.AcceptanceCriteria,
			del.Harness, dir, workerSessionID, initialState, approvalPending, controllerEpoch, sourceMessageID, now, now); err != nil {
			return "", fmt.Errorf("store: insert Main-delegated task %q: %w", taskID, err)
		}
		for depID := range seenDeps {
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_dependencies(task_id, depends_on_task_id) VALUES (?,?)`, taskID, depID); err != nil {
				return "", fmt.Errorf("store: insert Main-delegated dependency %q -> %q: %w", taskID, depID, err)
			}
		}
		for _, ref := range boundRefs {
			if _, err := tx.ExecContext(ctx, `INSERT INTO task_input_refs(task_id, kind, fact_key, fact_revision) VALUES (?,?,?,?)`,
				taskID, ref.Kind, ref.Key, ref.FactRevision); err != nil {
				return "", fmt.Errorf("store: insert Main-delegated input ref %s/%s: %w", ref.Kind, ref.Key, err)
			}
		}
		eventType := "task.created"
		if approvalPending == 1 {
			eventType = "task.awaiting_approval"
		}
		if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", eventType, map[string]any{
			"title":             title,
			"harness":           del.Harness,
			"state":             initialState,
			"approval_pending":  approvalPending == 1,
			"op_id":             opID,
			"source_message_id": sourceMessageID,
		}); err != nil {
			return "", err
		}
		batchIDs[taskID] = initialState
	}

	for _, action := range actions {
		taskID := strings.TrimSpace(action.TaskID)
		if taskID == "" {
			return "invalid_task_action", nil
		}
		var taskWorkID, state, currentRunID string
		var needsRevalidation, cancelRequested int
		err := tx.QueryRowContext(ctx, `SELECT work_id, state, COALESCE(current_run_id,''), needs_revalidation, cancel_requested
			FROM tasks WHERE id = ?`, taskID).Scan(&taskWorkID, &state, &currentRunID, &needsRevalidation, &cancelRequested)
		if err == sql.ErrNoRows {
			return "invalid_task_action", nil
		}
		if err != nil {
			return "", fmt.Errorf("store: load task %q for Main action %q: %w", taskID, action.Action, err)
		}
		if taskWorkID != workID {
			return "invalid_task_action", nil
		}
		switch action.Action {
		case "accept":
			if _, failed := artifactFailures[taskID]; failed {
				return "invalid_task_artifact", nil
			}
			if state != TaskPendingAcceptance || cancelRequested == 1 || needsRevalidation == 1 {
				return "invalid_task_action", nil
			}
			check, err := checkTaskDependenciesTx(ctx, tx, taskID, false)
			if err != nil {
				return "", err
			}
			if check.Status != DependencyValid {
				return "stale_work_state", nil
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, updated_at = ?, completed_at = ? WHERE id = ?`,
				TaskCompleted, now, now, taskID); err != nil {
				return "", fmt.Errorf("store: Main accept task %q: %w", taskID, err)
			}
			if err := appendWorkEventTx(ctx, tx, workID, "", taskID, currentRunID, "task.accepted", map[string]any{
				"state":             TaskCompleted,
				"source_message_id": sourceMessageID,
			}); err != nil {
				return "", err
			}
			if err := promoteReadyJoinTasksTx(ctx, tx, workID, taskID, now); err != nil {
				return "", err
			}
		case "cancel":
			if state == TaskCompleted {
				return "invalid_task_action", nil
			}
			newState := state
			eventType := "task.cancel_requested"
			if state == TaskPending || state == TaskWaitingDeps || state == TaskPendingAcceptance || state == TaskFailed {
				newState = TaskCancelled
				eventType = "task.cancelled"
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET cancel_requested = 1, state = ?, updated_at = ? WHERE id = ?`,
				newState, now, taskID); err != nil {
				return "", fmt.Errorf("store: Main cancel task %q: %w", taskID, err)
			}
			if err := appendWorkEventTx(ctx, tx, workID, "", taskID, currentRunID, eventType, map[string]any{
				"state":             newState,
				"cancel_requested":  true,
				"source_message_id": sourceMessageID,
			}); err != nil {
				return "", err
			}
		case "retry":
			if state != TaskFailed {
				return "invalid_task_action", nil
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tasks SET state = ?, current_run_id = NULL, updated_at = ? WHERE id = ?`,
				TaskPending, now, taskID); err != nil {
				return "", fmt.Errorf("store: Main retry task %q: %w", taskID, err)
			}
			if err := appendWorkEventTx(ctx, tx, workID, "", taskID, "", "task.retry_scheduled", map[string]any{
				"state":             TaskPending,
				"source_message_id": sourceMessageID,
			}); err != nil {
				return "", err
			}
		default:
			return "invalid_task_action", nil
		}
	}
	return "", nil
}

func promoteReadyJoinTasksTx(ctx context.Context, tx *sql.Tx, workID, completedTaskID string, now int64) error {
	rows, err := tx.QueryContext(ctx, `SELECT t.id FROM tasks t
		JOIN task_dependencies td ON td.task_id = t.id
		WHERE td.depends_on_task_id = ? AND t.state = 'waiting_deps' AND t.cancel_requested = 0
		AND NOT EXISTS (
			SELECT 1 FROM task_dependencies td2 JOIN tasks dep ON dep.id = td2.depends_on_task_id
			WHERE td2.task_id = t.id AND dep.state != 'completed'
		)`, completedTaskID)
	if err != nil {
		return fmt.Errorf("store: find downstream join tasks for %q: %w", completedTaskID, err)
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
			"unblocked_by": completedTaskID,
		}); err != nil {
			return err
		}
	}
	return nil
}
