package cluster

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	ws "github.com/Eilen6316/workstave"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// Handler owns a single execution, including the choice of workspace and
// native session. Return only observed terminal outcomes. Honor cancellation
// and call ack synchronously when the native session ID is known.
type Handler func(ctx context.Context, l Lease, ack func(string)) (ws.Execution, error)

// Worker consumes one attempt at a time. Run one Serve loop per slot.
type Worker struct {
	// Tracer is optional. The host supplies the exporter and sampling policy.
	Tracer      trace.Tracer
	ID, Harness string
	Handle      Handler
}

func consume(ctx context.Context, w Worker, queues []*Queue) error {
	poll := queues[0].poll
	for _, q := range queues {
		poll = min(poll, q.poll)
	}
	tick := time.NewTicker(poll)
	defer tick.Stop()
	cursor := 0
	for ctx.Err() == nil {
		served := false
		for range queues {
			q := queues[cursor]
			cursor = (cursor + 1) % len(queues)
			l, err := q.claim(ctx, w.ID, w.Harness)
			if errors.Is(err, sql.ErrNoRows) {
				continue
			}
			if err != nil {
				return fmt.Errorf("cluster: claim: %w", err)
			}
			served = true
			if err := q.tracedRun(ctx, w, l); err != nil && !errors.Is(err, ErrFenced) {
				return err
			}
			break
		}
		if !served {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-tick.C:
			}
		}
	}
	return ctx.Err()
}

func (q *Queue) tracedRun(ctx context.Context, w Worker, l Lease) error {
	if w.Tracer == nil {
		return q.run(ctx, l, w.Handle)
	}
	ctx, span := w.Tracer.Start(ctx, "workstave.worker", trace.WithAttributes(attribute.String("workstave.run", l.Token.RunID), attribute.Int64("workstave.epoch", l.Epoch)))
	defer span.End()
	err := q.run(ctx, l, w.Handle)
	span.SetAttributes(attribute.Bool("workstave.fenced", errors.Is(err, ErrFenced)), attribute.Bool("workstave.settled", err == nil))
	return err
}

func (q *Queue) run(ctx context.Context, l Lease, handle Handler) error {
	if err := q.start(ctx, l); err != nil {
		return err
	}
	if l.limits.Timeout > 0 {
		var end context.CancelFunc
		ctx, end = context.WithTimeout(ctx, l.limits.Timeout)
		defer end()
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
	acknowledged := l.NativeID
	result, err := handle(exec, l, func(id string) {
		if ackErr != nil {
			return
		}
		if id == "" || (acknowledged != "" && acknowledged != id) {
			ackErr = errors.New("cluster: invalid acknowledgement")
		} else {
			acknowledged = id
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
		if result.Text == "" {
			switch {
			case ackErr != nil:
				result.Text = "Worker could not confirm the native session."
			case exec.Err() != nil:
				result.Text = "Worker lost observation during cancellation or timeout."
			default:
				result.Text = "Worker handler reported an error without a verified outcome."
			}
		}
	}
	finish, end := context.WithTimeout(context.WithoutCancel(ctx), q.ttl/3)
	defer end()
	return q.finish(finish, l, result)
}
