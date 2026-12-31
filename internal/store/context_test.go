package store

import "testing"

func TestRejectChangedContextAtDispatch(t *testing.T) {
	db := openTemp(t)
	ctx := t.Context()
	if err := db.CreateWork(ctx, "w", "m"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "c", "w"); err != nil {
		t.Fatal(err)
	}
	rev := seedConfirmedFact(t, db, "w", "c", "one", "requirement", "format", "CSV", 0)
	if _, _, err := db.CreateTask(ctx, TaskSpec{ID: "t", WorkID: "w", OpID: "task", Title: "write", Goal: "report", Harness: "codex", WorkerSessionID: "worker", ControllerEpoch: 1}); err != nil {
		t.Fatal(err)
	}
	snapshot := WorkerContext{Facts: []ContextFact{{TaskInputRef: TaskInputRef{Kind: "requirement", Key: "format", FactRevision: rev}}}}
	seedConfirmedFact(t, db, "w", "c", "two", "requirement", "format", "TSV", rev)
	input := TaskRunStart{TaskID: "t", RunID: "r", OpID: "run", Harness: "codex", IntentHash: "h", NativeID: "session", Context: &snapshot}
	if _, err := db.BeginTaskRun(ctx, input); err == nil {
		t.Fatal("stale optional context authorized")
	}
	runs, err := db.TaskRuns(ctx, "t")
	if err != nil || len(runs) != 0 {
		t.Fatal("rejected prompt created a run", err)
	}
	input.Context = &WorkerContext{}
	if _, err := db.BeginTaskRun(ctx, input); err != nil {
		t.Fatal(err)
	}
}
