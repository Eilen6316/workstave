package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

func applyMainWorkChangesTx(ctx context.Context, tx *sql.Tx, workID, sourceMessageID string, changes []WorkChange) (string, error) {
	if len(changes) == 0 {
		return "", nil
	}
	var sourceWorkID, sourceRole, sourceBody string
	if err := tx.QueryRowContext(ctx, `SELECT work_id, role, body FROM messages WHERE id = ?`, sourceMessageID).Scan(&sourceWorkID, &sourceRole, &sourceBody); err != nil {
		return "", fmt.Errorf("store: validate Work change source %q: %w", sourceMessageID, err)
	}
	if sourceWorkID != workID || sourceRole != "user" {
		return "invalid_change_source", nil
	}
	applied := 0
	seen := make(map[string]struct{}, len(changes))
	for _, change := range changes {
		if (change.Kind != "requirement" && change.Kind != "decision") || change.Key == "" || strings.TrimSpace(change.Value) == "" || change.ExpectedRevision < 0 {
			return "invalid_work_change", nil
		}
		if change.Status != "confirmed" && change.Status != "candidate" {
			return "invalid_work_change", nil
		}
		if change.Basis != "explicit_user_statement" && change.Basis != "discussion" && change.Basis != "model_inference" {
			return "invalid_work_change_authority", nil
		}
		if change.Status == "confirmed" && change.Basis != "explicit_user_statement" {
			return "invalid_work_change_authority", nil
		}
		if change.Basis != "model_inference" {
			evidence := strings.TrimSpace(change.Evidence)
			if evidence == "" || !strings.Contains(sourceBody, evidence) {
				return "invalid_work_change_evidence", nil
			}
		}
		key := change.Kind + "\x00" + change.Key
		if _, exists := seen[key]; exists {
			return "duplicate_work_change", nil
		}
		seen[key] = struct{}{}
		var existingValue, existingStatus, existingBasis string
		err := tx.QueryRowContext(ctx, `SELECT value, status, confirmation_basis
			FROM work_facts WHERE work_id = ? AND kind = ? AND fact_key = ? AND source_message_id = ?`,
			workID, change.Kind, change.Key, sourceMessageID).Scan(&existingValue, &existingStatus, &existingBasis)
		if err == nil {
			if existingValue != strings.TrimSpace(change.Value) || existingStatus != change.Status || existingBasis != change.Basis {
				return "operation_intent_conflict", nil
			}
			applied++
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("store: inspect prior Work change %s/%s: %w", change.Kind, change.Key, err)
		}
		var current sql.NullInt64
		if err := tx.QueryRowContext(ctx, `SELECT MAX(revision) FROM work_facts WHERE work_id = ? AND kind = ? AND fact_key = ?`, workID, change.Kind, change.Key).Scan(&current); err != nil {
			return "", fmt.Errorf("store: read current Work fact version %s/%s: %w", change.Kind, change.Key, err)
		}
		currentRevision := int64(0)
		if current.Valid {
			currentRevision = current.Int64
		}
		if currentRevision != change.ExpectedRevision {
			return "stale_work_state", nil
		}
	}
	if applied != 0 {
		if applied == len(changes) {
			return "", nil
		}
		return "partial_operation_replay", nil
	}
	for _, change := range changes {
		if change.Status == "confirmed" {
			if _, err := tx.ExecContext(ctx, `UPDATE work_facts SET status = 'superseded'
				WHERE work_id = ? AND kind = ? AND fact_key = ? AND status IN ('confirmed','candidate')`, workID, change.Kind, change.Key); err != nil {
				return "", fmt.Errorf("store: supersede Work fact %s/%s: %w", change.Kind, change.Key, err)
			}
		} else if _, err := tx.ExecContext(ctx, `UPDATE work_facts SET status = 'superseded'
			WHERE work_id = ? AND kind = ? AND fact_key = ? AND status = 'candidate'`, workID, change.Kind, change.Key); err != nil {
			return "", fmt.Errorf("store: supersede Work candidate %s/%s: %w", change.Kind, change.Key, err)
		}
		if _, err := tx.ExecContext(ctx, `UPDATE works SET revision = revision + 1 WHERE id = ?`, workID); err != nil {
			return "", fmt.Errorf("store: advance Work revision %q: %w", workID, err)
		}
		var revision int64
		if err := tx.QueryRowContext(ctx, `SELECT revision FROM works WHERE id = ?`, workID).Scan(&revision); err != nil {
			return "", fmt.Errorf("store: read Work revision %q: %w", workID, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO work_facts(work_id, kind, fact_key, revision, value, status,
			source_message_id, confirmation_basis, created_at) VALUES (?,?,?,?,?,?,?,?,?)`, workID, change.Kind,
			change.Key, revision, strings.TrimSpace(change.Value), change.Status, sourceMessageID, change.Basis, nowMS()); err != nil {
			return "", fmt.Errorf("store: persist Main Work change %s/%s: %w", change.Kind, change.Key, err)
		}
		if change.Status == "confirmed" {
			if err := markAffectedTasksForRevalidationTx(ctx, tx, workID, change.Kind, change.Key, revision); err != nil {
				return "", err
			}
		}
	}
	return "", nil
}

// ApplyUserWorkChanges applies a direct user-authorized Work correction using the same source
// and per-fact version checks as a Main proposal.
func (d *DB) ApplyUserWorkChanges(ctx context.Context, workID, sourceMessageID string, changes []WorkChange) error {
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin user Work correction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	detail, err := applyMainWorkChangesTx(ctx, tx, workID, sourceMessageID, changes)
	if err != nil {
		return err
	}
	if detail != "" {
		return fmt.Errorf("store: reject user Work correction: %s", detail)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit user Work correction: %w", err)
	}
	return nil
}

// ApplyDirectUserFact lets the user create or revise a single Work fact directly from a
// Fast Path control surface (CLI or desktop), recording a traceable audit message without
// queueing an extra Main LLM Run. Affected Tasks are automatically flagged for revalidation.
func (d *DB) ApplyDirectUserFact(ctx context.Context, workID, conversationID, kind, key, value, status string, expectedRevision int64) (WorkFact, error) {
	value = strings.TrimSpace(value)
	key = strings.TrimSpace(key)
	if workID == "" || (kind != "requirement" && kind != "decision") || key == "" || value == "" {
		return WorkFact{}, fmt.Errorf("store: work, kind (requirement|decision), key, and value are required")
	}
	if status == "" {
		status = "confirmed"
	}
	if status != "confirmed" && status != "candidate" {
		return WorkFact{}, fmt.Errorf("store: unsupported fact status %q", status)
	}
	tx, err := d.sql.BeginTx(ctx, nil)
	if err != nil {
		return WorkFact{}, fmt.Errorf("store: begin direct fact update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if conversationID == "" {
		err := tx.QueryRowContext(ctx, `SELECT id FROM conversations WHERE work_id = ? ORDER BY created_at ASC, id ASC LIMIT 1`, workID).Scan(&conversationID)
		if errors.Is(err, sql.ErrNoRows) {
			conversationID, err = randomStoreID("c-")
			if err != nil {
				return WorkFact{}, err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO conversations(id, work_id, created_at) VALUES (?,?,?)`, conversationID, workID, nowMS()); err != nil {
				return WorkFact{}, fmt.Errorf("store: create audit conversation for Work %q: %w", workID, err)
			}
		} else if err != nil {
			return WorkFact{}, fmt.Errorf("store: locate conversation for direct fact update: %w", err)
		}
	}
	msgID, err := randomStoreID("edit-")
	if err != nil {
		return WorkFact{}, err
	}
	auditBody := fmt.Sprintf("[Direct update] %s/%s = %s", kind, key, value)
	if _, err := tx.ExecContext(ctx, `INSERT INTO messages(id, work_id, conversation_id, role, body, created_at) VALUES (?,?,?,'user',?,?)`,
		msgID, workID, conversationID, auditBody, nowMS()); err != nil {
		return WorkFact{}, fmt.Errorf("store: record direct fact audit message: %w", err)
	}
	detail, err := applyMainWorkChangesTx(ctx, tx, workID, msgID, []WorkChange{{
		Kind:             kind,
		Key:              key,
		Value:            value,
		Status:           status,
		Basis:            "explicit_user_statement",
		Evidence:         value,
		ExpectedRevision: expectedRevision,
	}})
	if err != nil {
		return WorkFact{}, err
	}
	if detail != "" {
		return WorkFact{}, fmt.Errorf("store: reject direct fact update: %s", detail)
	}
	var updated WorkFact
	if err := tx.QueryRowContext(ctx, `SELECT kind, fact_key, value, status, revision, source_message_id, confirmation_basis
		FROM work_facts WHERE work_id = ? AND kind = ? AND fact_key = ? AND source_message_id = ?
		ORDER BY revision DESC LIMIT 1`, workID, kind, key, msgID).
		Scan(&updated.Kind, &updated.Key, &updated.Value, &updated.Status, &updated.Revision, &updated.SourceMessageID, &updated.ConfirmationBasis); err != nil {
		return WorkFact{}, fmt.Errorf("store: load updated fact %s/%s: %w", kind, key, err)
	}
	if err := appendWorkEventTx(ctx, tx, workID, conversationID, "", "", "work_fact.updated", map[string]any{
		"kind":     updated.Kind,
		"key":      updated.Key,
		"revision": updated.Revision,
		"status":   updated.Status,
	}); err != nil {
		return WorkFact{}, err
	}
	if err := tx.Commit(); err != nil {
		return WorkFact{}, fmt.Errorf("store: commit direct fact update: %w", err)
	}
	return updated, nil
}
