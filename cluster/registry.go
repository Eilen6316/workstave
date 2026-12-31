package cluster

import (
	"context"
	"crypto/rand"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// Serve registers a unique live slot. A replacement process must wait for
// the previous registration to expire. Job leases independently fence writes.
func (q *Queue) Serve(ctx context.Context, w Worker) (err error) {
	if w.ID == "" || w.Harness == "" || w.Handle == nil {
		return errors.New("cluster: missing worker id, harness or handler")
	}
	instance := rand.Text()
	renew := func(ctx context.Context) error {
		var id string
		err := q.db.QueryRowContext(ctx, `INSERT INTO workstave_slots(tenant,worker,harness,instance,until_at)
 VALUES($1,$2,$3,$4,clock_timestamp()+$5 * interval '1 millisecond')
 ON CONFLICT(tenant,worker) DO UPDATE SET instance=excluded.instance,harness=excluded.harness,until_at=excluded.until_at
 WHERE workstave_slots.instance=excluded.instance OR workstave_slots.until_at<=clock_timestamp()
 RETURNING instance`, q.tenant, w.ID, w.Harness, instance, q.ttl.Milliseconds()).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return fmt.Errorf("cluster: slot %q already registered", w.ID)
		}
		return err
	}
	if err = renew(ctx); err != nil {
		return err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), q.ttl/3)
		defer cancel()
		_, e := q.db.ExecContext(cleanup, "DELETE FROM workstave_slots WHERE tenant=$1 AND worker=$2 AND instance=$3", q.tenant, w.ID, instance)
		err = errors.Join(err, e)
	}()
	child, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	joined := make(chan struct{})
	go func() {
		defer close(joined)
		tick := time.NewTicker(q.ttl / 3)
		defer tick.Stop()
		for {
			select {
			case <-child.Done():
				return
			case <-tick.C:
				beat, end := context.WithTimeout(child, q.ttl/3)
				e := renew(beat)
				end()
				if e != nil {
					cancel(e)
					return
				}
			}
		}
	}()
	err = q.consume(child, w)
	cancel(err)
	<-joined
	return context.Cause(child)
}
