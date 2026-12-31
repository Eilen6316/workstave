package cluster

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	ws "github.com/Eilen6316/workstave"
)

// Handler owns a single execution, including the choice of workspace and
// native session. Return only observed terminal outcomes. Honor cancellation
// and call ack synchronously when the native session ID is known.
type Handler func(ctx context.Context, l Lease, ack func(string)) (ws.Execution, error)

// Worker consumes one attempt at a time. Run one Serve loop per slot.
type Worker struct {
	ID, Harness string
	Handle      Handler
}

func (q *Queue) consume(ctx context.Context, w Worker) error {
	tick := time.NewTicker(q.poll)
	defer tick.Stop()
	for ctx.Err() == nil {
		l, err := q.claim(ctx, w.ID, w.Harness)
		if errors.Is(err, sql.ErrNoRows) {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
				continue
			}
		}
		if err != nil {
			return fmt.Errorf("cluster: claim: %w", err)
		}
		if err = q.run(ctx, l, w.Handle); err != nil && !errors.Is(err, ErrFenced) {
			return err
		}
	}
	return ctx.Err()
}

func (q *Queue) run(ctx context.Context, l Lease, handle Handler) error {
	if err := q.start(ctx, l); err != nil {
		return err
	}
	exec, cancel := context.WithCancel(ctx)
	defer cancel()
	// A failed renewal must also reach a running subprocess. Join this loop
	// before publishing any terminal event.
	done := make(chan error, 1)
	stop := make(chan struct{})
	go func() {
		tick := time.NewTicker(q.ttl / 3)
		defer tick.Stop()
		for {
			select {
			case <-exec.Done():
				done <- nil
				return
			case <-stop:
				done <- nil
				return
			case <-tick.C:
				beat, end := context.WithTimeout(exec, q.ttl/3)
				err := q.heartbeat(beat, l)
				end()
				if err != nil {
					cancel()
					done <- err
					return
				}
			}
		}
	}()
	var ackErr error
	result, err := handle(exec, l, func(id string) {
		if ackErr != nil {
			return
		}
		if id == "" || (l.NativeID != "" && l.NativeID != id) {
			ackErr = errors.New("cluster: invalid acknowledgement")
		} else {
			ackErr = q.update(exec, l, "started", "native_id=$6", id)
		}
		if ackErr != nil {
			cancel()
		}
	})
	close(stop)
	if lost := <-done; lost != nil {
		return lost
	}
	if err != nil || ackErr != nil || exec.Err() != nil {
		result.Outcome = ws.Unknown
	}
	finish, end := context.WithTimeout(context.WithoutCancel(ctx), q.ttl/3)
	defer end()
	return q.finish(finish, l, result)
}
