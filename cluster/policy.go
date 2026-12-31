package cluster

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"
)

// Limits caps simultaneous reservations for a tenant and each Work.
// Time and the prepaid resource ceilings apply to one run. Zero means unlimited.
type Limits struct {
	Active, PerWork           int
	Timeout                   time.Duration
	Tokens, CostMicros, Tools int64
}

// Configure changes admission for future claims. Existing leases keep the
// limits in force at admission.
func (q *Queue) Configure(ctx context.Context, p Limits) error {
	if p.Active < 0 || p.PerWork < 0 || p.Timeout < 0 || p.Tokens < 0 || p.CostMicros < 0 || p.Tools < 0 {
		return errors.New("cluster: negative limit")
	}
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx, `INSERT INTO workstave_limits(tenant,policy) VALUES($1,$2)
 ON CONFLICT(tenant) DO UPDATE SET policy=excluded.policy`, q.tenant, data)
	return err
}

// Reserve debits a worst-case token and cost estimate before a model call.
// The gateway must enforce that bound. Lost calls are not refunded.
func (q *Queue) Reserve(ctx context.Context, l Lease, tokens, costMicros int64) error {
	if tokens < 0 || costMicros < 0 {
		return errors.New("cluster: negative reservation")
	}
	return q.owned(ctx, l, func(tx *sql.Tx) error { return q.charge(ctx, tx, l, tokens, costMicros, 0) })
}

var ErrBudget = errors.New("cluster: run budget exceeded")

func (q *Queue) charge(ctx context.Context, tx *sql.Tx, l Lease, tokens, cost, tools int64) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO workstave_budget(tenant,run_id) VALUES($1,$2) ON CONFLICT DO NOTHING`, q.tenant, l.Token.RunID); err != nil {
		return err
	}
	p := l.limits
	res, err := tx.ExecContext(ctx, `UPDATE workstave_budget SET tokens=tokens+$3,cost_micros=cost_micros+$4,tools=tools+$5
 WHERE tenant=$1 AND run_id=$2
 AND ($6::bigint=0 OR tokens+$3<=$6)
 AND ($7::bigint=0 OR cost_micros+$4<=$7)
 AND ($8::bigint=0 OR tools+$5<=$8)`, q.tenant, l.Token.RunID, tokens, cost, tools, p.Tokens, p.CostMicros, p.Tools)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrBudget
	}
	return nil
}

// Tenant identifies the originating queue to a shared worker.
func (l Lease) Tenant() string { return l.queue.tenant }

// Queue returns the originating queue for checkpoint, budget and effect calls.
func (l Lease) Queue() *Queue { return l.queue }

// Limits returns the policy captured at admission.
func (l Lease) Limits() Limits { return l.limits }
