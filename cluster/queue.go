// Package cluster delegates authorized Worker attempts to trusted PostgreSQL
// consumers. The embedding runtime remains the sole writer of each Work.
package cluster

import (
	"context"
	"database/sql"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	ws "github.com/Eilen6316/workstave"
	"github.com/Eilen6316/workstave/internal/redact"
	_ "github.com/lib/pq"
)

//go:embed schema.sql
var schema string

// Queue uses the caller's database pool. Give trusted hosts and workers access
// to a dedicated database. Tenant is a routing key, not a SQL authorization role.
type Queue struct {
	db     *sql.DB
	tenant string
	ttl    time.Duration
	poll   time.Duration
}

// New uses the postgres driver registered by this package. Call Install once
// before serving. A zero ttl selects 30 seconds.
func New(db *sql.DB, tenant string, ttl time.Duration) (*Queue, error) {
	if ttl == 0 {
		ttl = 30 * time.Second
	}
	if db == nil || tenant == "" || ttl < time.Second || ttl > time.Hour {
		return nil, errors.New("cluster: need database, tenant and lease between 1s and 1h")
	}
	return &Queue{db: db, tenant: tenant, ttl: ttl, poll: min(ttl/6, 250*time.Millisecond)}, nil
}

// Install creates the queue tables in the current schema. Run with migration
// privileges, separately from the normal execution path.
func (q *Queue) Install(ctx context.Context) error {
	tx, err := q.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(753202631)"); err != nil {
		return err
	}
	if _, err = tx.ExecContext(ctx, schema); err != nil {
		return fmt.Errorf("cluster: install: %w", err)
	}
	return tx.Commit()
}

// Assignment contains no host callbacks. Dir requires a shared filesystem
// unless the worker maps it to its own workspace before calling a harness.
type Assignment struct {
	Token                        ws.ExecutionToken
	Harness                      string
	Dir, NativeID, Model, Prompt string
	Resume                       bool
}

// Lease binds an assignment to one holder. Epoch increases even if the same
// worker reclaims an attempt after losing a pre-start reservation.
type Lease struct {
	limits Limits
	queue  *Queue
	Assignment
	Worker string
	Epoch  int64
}

// ErrFenced reports a revoked, expired or superseded lease.
var ErrFenced = errors.New("cluster: lease no longer current")

func (q *Queue) submit(ctx context.Context, a Assignment) error {
	t := a.Token
	if t.WorkID == "" || t.TaskID == "" || t.RunID == "" || t.OpID == "" || t.IntentHash == "" || a.Harness == "" {
		return errors.New("cluster: incomplete worker identity")
	}
	payload, err := json.Marshal(a)
	if err != nil {
		return err
	}
	_, err = q.db.ExecContext(ctx, `INSERT INTO workstave_jobs(tenant,run_id,work_id,task_id,harness,payload,state,owner_until)
 VALUES($1,$2,$3,$4,$5,$6,'queued',clock_timestamp()+$7 * interval '1 millisecond')`, q.tenant, t.RunID, t.WorkID, t.TaskID, a.Harness, payload, q.ttl.Milliseconds())
	if err != nil {
		return fmt.Errorf("cluster: submit %q: %w", t.RunID, err)
	}
	return nil
}

// Sweep never returns started attempts to the ready queue. Lost observation
// must be reconciled even when another node is ready to take the work.
func (q *Queue) Sweep(ctx context.Context) (int64, error) {
	res, err := q.db.ExecContext(ctx, `UPDATE workstave_jobs SET state='unknown' WHERE tenant=$1
 AND state NOT IN ('finished','unknown') AND (owner_until<=clock_timestamp()
 OR (state='started' AND lease_until<=clock_timestamp()))`, q.tenant)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (q *Queue) claim(ctx context.Context, worker, harness string) (Lease, error) {
	var l Lease
	var raw []byte
	l.Worker = worker
	l.queue = q
	// Lock only a configured tenant's admission row, and count in a later
	// READ COMMITTED statement so concurrent admissions become visible.
	tx, err := q.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return Lease{}, err
	}
	defer tx.Rollback()
	var limits []byte
	err = tx.QueryRowContext(ctx, "SELECT policy FROM workstave_limits WHERE tenant=$1 FOR UPDATE", q.tenant).Scan(&limits)
	if err == nil {
		if err = json.Unmarshal(limits, &l.limits); err != nil {
			return Lease{}, err
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return Lease{}, err
	}
	err = tx.QueryRowContext(ctx, `WITH occupied AS MATERIALIZED (
 SELECT work_id FROM workstave_jobs WHERE tenant=$1 AND state IN ('started','leased')
 AND lease_until>clock_timestamp() AND owner_until>clock_timestamp()
 ),candidate AS (
 SELECT run_id FROM workstave_jobs WHERE tenant=$1 AND harness=$2
 AND owner_until>clock_timestamp() AND (state='queued' OR (state='leased' AND lease_until<=clock_timestamp()))
 AND ($5::int=0 OR (SELECT count(*) FROM occupied)<$5)
 AND ($6::int=0 OR (SELECT count(*) FROM occupied o WHERE o.work_id=workstave_jobs.work_id)<$6)
 ORDER BY created_at,run_id FOR UPDATE SKIP LOCKED LIMIT 1)
 UPDATE workstave_jobs j SET worker=$3,epoch=j.epoch+1,state='leased',
 lease_until=clock_timestamp()+$4 * interval '1 millisecond'
 FROM candidate c WHERE j.tenant=$1 AND j.run_id=c.run_id RETURNING j.payload,j.epoch`,
		q.tenant, harness, worker, q.ttl.Milliseconds(), l.limits.Active, l.limits.PerWork).Scan(&raw, &l.Epoch)
	if err != nil {
		return Lease{}, err
	}
	if err = json.Unmarshal(raw, &l.Assignment); err != nil {
		return Lease{}, fmt.Errorf("cluster: decode assignment: %w", err)
	}
	return l, tx.Commit()
}

func (q *Queue) update(ctx context.Context, l Lease, from, change string, params ...any) error {
	args := []any{q.tenant, l.Token.RunID, l.Worker, l.Epoch, from}
	res, err := q.db.ExecContext(ctx, `UPDATE workstave_jobs SET `+change+`
 WHERE tenant=$1 AND run_id=$2 AND worker=$3 AND epoch=$4 AND state=$5
 AND lease_until>clock_timestamp() AND owner_until>clock_timestamp()`, append(args, params...)...)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err == nil && n != 1 {
		return ErrFenced
	}
	return err
}

func (q *Queue) start(ctx context.Context, l Lease) error {
	return q.update(ctx, l, "leased", "state='started',lease_until=clock_timestamp()+$6 * interval '1 millisecond'", q.ttl.Milliseconds())
}
func (q *Queue) heartbeat(ctx context.Context, l Lease) error {
	return q.update(ctx, l, "started", "lease_until=clock_timestamp()+$6 * interval '1 millisecond'", q.ttl.Milliseconds())
}
func (q *Queue) finish(ctx context.Context, l Lease, e ws.Execution) error {
	if e.Outcome != ws.Completed && e.Outcome != ws.Failed {
		e.Outcome = ws.Unknown
	}
	e.Text = redact.String(e.Text)
	payload, err := json.Marshal(e)
	if err != nil {
		return err
	}
	// Even a reported success cannot override an unverified tool operation.
	return q.owned(ctx, l, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE workstave_jobs SET state=CASE WHEN EXISTS(
 SELECT 1 FROM workstave_effects WHERE tenant=$1 AND work_id=$3 AND task_id=$4 AND receipt IS NULL
 ) THEN 'unknown' ELSE 'finished' END, result=$5
 WHERE tenant=$1 AND run_id=$2`, q.tenant, l.Token.RunID, l.Token.WorkID, l.Token.TaskID, payload)
		return err
	})
}
