package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	ws "github.com/Eilen6316/workstave"
)

// Route wraps a host harness. Main calls and native ID allocation stay on
// the host. Only authorized Worker requests cross the queue.
func (q *Queue) Route(local ws.Harness) ws.Harness { return &proxy{local, q} }

type proxy struct {
	ws.Harness
	queue *Queue
}

func (p *proxy) Execute(ctx context.Context, r ws.Request, ack func(string)) (ws.Execution, error) {
	if r.Worker == (ws.ExecutionToken{}) {
		return p.Harness.Execute(ctx, r, ack)
	}
	a := Assignment{Token: r.Worker, Harness: p.Name(), Dir: r.Dir, Model: r.Model, NativeID: r.NativeID, Resume: r.Resume, Prompt: r.Prompt}
	if err := p.queue.submit(ctx, a); err != nil {
		return ws.Execution{}, err
	}
	return p.queue.wait(ctx, a.Token.RunID, ack)
}

// Inspect retrieves retained evidence even after the original host restarted.
// Results must pass the Work's normal reconciliation and acceptance rules.
func (q *Queue) Inspect(ctx context.Context, id string) (string, ws.Execution, error) {
	var state string
	var result []byte
	err := q.db.QueryRowContext(ctx, "SELECT state,result FROM workstave_jobs WHERE tenant=$1 AND run_id=$2", q.tenant, id).Scan(&state, &result)
	if err != nil {
		return "", ws.Execution{}, err
	}
	e := ws.Execution{Outcome: ws.Unknown}
	if state == "finished" {
		err = json.Unmarshal(result, &e)
	}
	return state, e, err
}

func (q *Queue) wait(ctx context.Context, id string, ack func(string)) (e ws.Execution, err error) {
	// If the owner stops observing, revoke launch and signal the active worker.
	// An owner crash is handled by the database-clock deadline instead.
	defer func() {
		if err == nil {
			return
		}
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), q.ttl/2)
		defer cancel()
		_, stopErr := q.db.ExecContext(cleanup, `UPDATE workstave_jobs SET state='unknown'
 WHERE tenant=$1 AND run_id=$2 AND state NOT IN ('finished','unknown')`, q.tenant, id)
		err = errors.Join(err, stopErr)
	}()
	tick := time.NewTicker(q.poll)
	defer tick.Stop()
	acknowledged := false
	for {
		select {
		case <-ctx.Done():
			return ws.Execution{Outcome: ws.Unknown}, ctx.Err()
		case <-tick.C:
		}
		var native, state string
		var result []byte
		poll, cancel := context.WithTimeout(ctx, q.ttl/2)
		err = q.db.QueryRowContext(poll, `UPDATE workstave_jobs SET
 state=CASE WHEN state NOT IN ('finished','unknown') AND
 (owner_until<=clock_timestamp() OR (state='started' AND lease_until<=clock_timestamp()))
 THEN 'unknown' ELSE state END,
 owner_until=clock_timestamp()+$3 * interval '1 millisecond'
 WHERE tenant=$1 AND run_id=$2 RETURNING state,native_id,result`, q.tenant, id, q.ttl.Milliseconds()).Scan(&state, &native, &result)
		cancel()
		if err != nil {
			return ws.Execution{}, fmt.Errorf("cluster: observe: %w", err)
		}
		if !acknowledged && native != "" {
			ack(native)
			acknowledged = true
		}
		switch state {
		case "unknown":
			return ws.Execution{Outcome: ws.Unknown}, nil
		case "finished":
			if err = json.Unmarshal(result, &e); err != nil {
				return ws.Execution{}, fmt.Errorf("cluster: result: %w", err)
			}
			return e, nil
		}
	}
}

// RecoverCompleted handles the window between remote settlement and local
// commit. Only a matching durable terminal success can request acceptance.
// This cannot issue a retry, import a workspace, or mark the Task completed.
func (q *Queue) RecoverCompleted(ctx context.Context, rt *ws.Runtime, taskID, runID string, epoch int64) (ws.Task, error) {
	task, err := rt.Task(ctx, taskID)
	if err != nil {
		return ws.Task{}, err
	}
	var payload []byte
	err = q.db.QueryRowContext(ctx, `SELECT result FROM workstave_jobs
 WHERE tenant=$1 AND work_id=$2 AND task_id=$3 AND run_id=$4 AND state='finished'`,
		q.tenant, task.WorkID, taskID, runID).Scan(&payload)
	if err != nil {
		return ws.Task{}, err
	}
	var e ws.Execution
	if err = json.Unmarshal(payload, &e); err != nil {
		return ws.Task{}, err
	}
	if e.Outcome != ws.Completed {
		return ws.Task{}, errors.New("cluster: no completed execution")
	}
	return rt.ConfirmRun(ctx, taskID, runID, "Verified completed remote run "+runID, epoch)
}
