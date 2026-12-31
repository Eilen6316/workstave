package workstave_test

import (
	"context"
	"reflect"
	"testing"
	"time"

	ws "github.com/Eilen6316/workstave"
)

func TestReplayAcceptanceAndProvenance(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	rt := start(t, config(t, fixture{}))
	if err := rt.CreateWork(ctx, "w", "codex", t.TempDir()); err != nil {
		t.Fatal(err)
	}
	task, _, err := rt.CreateTask(ctx, ws.TaskRequest{WorkID: "w", Title: "test", Goal: "verify", Harness: "codex"})
	if err != nil {
		t.Fatal(err)
	}
	task, err = rt.WaitTask(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	before, err := rt.Replay(ctx, "w", 0)
	if err != nil {
		t.Fatal(err)
	}
	c := before.Runs[task.CurrentRunID].Context
	if c == nil || c.Digest == "" || before.Tasks[task.ID].State != "pending_acceptance" {
		t.Fatal(before)
	}
	if err = rt.AcceptTask(ctx, task.ID, task.ControllerEpoch); err != nil {
		t.Fatal(err)
	}
	after, err := rt.Replay(ctx, "w", 0)
	if err != nil || after.Tasks[task.ID].State != "completed" {
		t.Fatal(after, err)
	}
	diff, err := before.ChangedTasks(after)
	if err != nil || !reflect.DeepEqual(diff, []string{task.ID}) {
		t.Fatal(diff, err)
	}
	past, err := rt.Replay(ctx, "w", before.Cursor)
	if err != nil || !reflect.DeepEqual(past, before) {
		t.Fatal(past, err)
	}
	events, err := rt.Events(ctx, "w", 0, 500)
	if err != nil {
		t.Fatal(err)
	}
	offline, err := ws.ReplayEvents("w", events)
	if err != nil || !reflect.DeepEqual(offline, after) {
		t.Fatal(offline, err)
	}
	if events[len(events)-1].Cursor != after.Cursor {
		t.Fatal("replay wrote events")
	}
}

func TestReplayFencesAndGaps(t *testing.T) {
	events := []ws.WorkEvent{
		{WorkID: "w", TaskID: "t", Cursor: 1, EventType: "task.created", Payload: `{"state":"pending"}`},
		{WorkID: "w", TaskID: "t", Cursor: 5, EventType: "task.dispatched", RunID: "new"},
		{WorkID: "w", TaskID: "t", Cursor: 6, EventType: "task.run_finished", RunID: "old", Payload: `{"task_state":"completed","outcome":"completed","is_current_run":false}`},
		{WorkID: "w", TaskID: "t", Cursor: 7, EventType: "task.revalidation_required"},
	}
	trace, err := ws.ReplayEvents("w", events)
	if err != nil || trace.Tasks["t"].State != "running" || !trace.Tasks["t"].NeedsRevalidation || trace.Runs["old"].Outcome != "completed" {
		t.Fatal(trace, err)
	}
	for _, extra := range []ws.WorkEvent{{WorkID: "w", Cursor: 6}, {WorkID: "x", Cursor: 8}, {WorkID: "w", Cursor: 8, Payload: "{"}} {
		if _, err := ws.ReplayEvents("w", append(events, extra)); err == nil {
			t.Fatal("invalid event accepted")
		}
	}
}
