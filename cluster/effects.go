package cluster

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/Eilen6316/workstave/internal/redact"
)

// ErrUnconfirmed means an external operation may already have happened.
// Inspect it using the provider's read API before making any decision.
var ErrUnconfirmed = errors.New("cluster: external effect needs verification")

// owned locks the exact live attempt for a short metadata mutation. Never
// hold this transaction open across a tool call or workspace I/O.
func (q *Queue) owned(ctx context.Context, l Lease, apply func(*sql.Tx) error) error {
	if l.queue != q {
		return ErrFenced
	}
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	t := l.Token
	var ok bool
	err = tx.QueryRowContext(ctx, `SELECT true FROM workstave_jobs WHERE tenant=$1 AND run_id=$2
 AND work_id=$3 AND task_id=$4 AND worker=$5 AND epoch=$6 AND state='started'
 AND lease_until>clock_timestamp() AND owner_until>clock_timestamp() FOR UPDATE`,
		q.tenant, t.RunID, t.WorkID, t.TaskID, l.Worker, l.Epoch).Scan(&ok)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrFenced
	}
	if err != nil {
		return err
	}
	if err = apply(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// Effect records intent before invoking a tool. Use the same globally unique
// operation ID at the provider across retries. Intent is a stable non-secret
// digest of the parameters. Return only a non-sensitive reference as receipt.
// An error, crash or empty receipt leaves the operation blocked across Runs.
func (q *Queue) Effect(ctx context.Context, l Lease, operation, intent string, call func(context.Context, string) (string, error)) (string, error) {
	if operation == "" || intent == "" || call == nil {
		return "", errors.New("cluster: operation, intent and tool required")
	}
	t := l.Token
	var prior string
	err := q.owned(ctx, l, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO workstave_effects(tenant,work_id,task_id,operation,intent,run_id)
 VALUES($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`, q.tenant, t.WorkID, t.TaskID, operation, intent, t.RunID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err == nil && n == 1 {
			return q.charge(ctx, tx, l, 0, 0, 1)
		}
		if err != nil {
			return err
		}
		var existing string
		err = tx.QueryRowContext(ctx, `SELECT intent,COALESCE(receipt,'') FROM workstave_effects
 WHERE tenant=$1 AND work_id=$2 AND task_id=$3 AND operation=$4`, q.tenant, t.WorkID, t.TaskID, operation).Scan(&existing, &prior)
		if err != nil {
			return err
		}
		if existing != intent {
			return fmt.Errorf("cluster: conflicting effect intent for %q", operation)
		}
		if prior == "" {
			return ErrUnconfirmed
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if prior != "" {
		return prior, nil
	}
	if err := ctx.Err(); err != nil {
		return "", errors.Join(ErrUnconfirmed, err)
	}
	receipt, err := call(ctx, operation)
	if err != nil {
		return "", errors.Join(ErrUnconfirmed, err)
	}
	return q.recordReceipt(ctx, l, operation, intent, receipt)
}

// VerifyEffect uses a read-only provider lookup to resolve an uncertain
// operation. Absence of evidence never authorizes another invocation.
func (q *Queue) VerifyEffect(ctx context.Context, l Lease, operation, intent string, lookup func(context.Context, string) (string, error)) (string, error) {
	if lookup == nil {
		return "", errors.New("cluster: missing provider lookup")
	}
	receipt, err := lookup(ctx, operation)
	if err != nil {
		return "", errors.Join(ErrUnconfirmed, err)
	}
	return q.recordReceipt(ctx, l, operation, intent, receipt)
}

func (q *Queue) recordReceipt(ctx context.Context, l Lease, op, intent, receipt string) (string, error) {
	receipt = redact.String(strings.TrimSpace(receipt))
	if receipt == "" {
		return "", ErrUnconfirmed
	}
	err := q.owned(ctx, l, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE workstave_effects SET receipt=$6
 WHERE tenant=$1 AND work_id=$2 AND task_id=$3 AND operation=$4 AND intent=$5
 AND (receipt IS NULL OR receipt=$6)`, q.tenant, l.Token.WorkID, l.Token.TaskID, op, intent, receipt)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n != 1 {
			return ErrUnconfirmed
		}
		return nil
	})
	if err != nil {
		return "", errors.Join(ErrUnconfirmed, err)
	}
	return receipt, nil
}
