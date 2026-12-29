package conformance

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/store"
)

func (s scenario) create(id string, deps []string, refs []store.TaskInputRef) {
	_, created, err := s.db.CreateTask(s.Context(), store.TaskSpec{
		ID: id, WorkID: "w", OpID: "op-" + id, Title: id, Goal: "Check",
		Harness: "codex", WorkerSessionID: "worker-" + id, ControllerEpoch: 1,
		DependsOn: deps, InputRefs: refs,
	})
	s.check(err)
	s.require(created)
}

func (s scenario) get(id string) store.Task {
	task, err := s.db.Task(s.Context(), id)
	s.check(err)
	return task
}

func (s scenario) begin(task, run string) error {
	_, err := s.db.BeginTaskRun(s.Context(), store.TaskRunStart{
		TaskID: task, RunID: run, OpID: "op-" + run, Harness: "codex",
		NativeID: "thread-" + run, IntentHash: "intent-" + run,
	})
	return err
}

func (s scenario) fact(key, value, status string, revision int64) int64 {
	f, err := s.db.ApplyDirectUserFact(s.Context(), "w", "c", "requirement", key, value, status, revision)
	s.check(err)
	return f.Revision
}

func (s scenario) task() {
	ctx := s.Context()
	var refs []store.TaskInputRef
	switch s.id {
	case "candidate":
		rev := s.fact("format", "CSV", "confirmed", 0)
		s.fact("format", "JSON", "candidate", rev)
		facts, err := s.db.WorkFacts(ctx, "w")
		s.check(err)
		s.require(len(facts) == 2 && facts[0].Value == "CSV" && facts[0].Status == "confirmed")
		s.require(facts[1].Value == "JSON" && facts[1].Status == "candidate")
		return
	case "stale-input", "independent-input":
		s.fact("language", "en", "confirmed", 0)
		rev := s.fact("format", "CSV", "confirmed", 0)
		s.require(rev == 2)
		refs = []store.TaskInputRef{{Kind: "requirement", Key: "format", FactRevision: rev}}
	}
	s.create("A", nil, refs)
	s.check(s.begin("A", "r1"))
	switch s.id {
	case "pause":
		s.create("B", nil, nil)
		s.check(s.db.SetWorkPaused(ctx, "w", true))
		s.require(s.begin("B", "r2") != nil)
		s.require(s.get("A").State == store.TaskRunning && s.get("B").State == store.TaskPending)
		s.check(s.db.CompleteTaskRun(ctx, "A", "r1", outcome.Completed, "ok"))
		return
	case "lost", "resolution":
		s.check(s.db.CompleteTaskRun(ctx, "A", "r1", outcome.Unknown, ""))
		s.require(s.get("A").State == store.TaskNeedsReconciliation)
		s.require(s.db.RetryTask(ctx, "A", 1) != nil)
		if s.id == "resolution" {
			task, err := s.db.ReconcileTask(ctx, "A", "pending_acceptance", "checked output", 1)
			s.check(err)
			s.require(task.State == store.TaskPendingAcceptance)
		}
		runs, err := s.db.TaskRuns(ctx, "A")
		s.check(err)
		s.require(len(runs) == 1 && runs[0].Outcome == "unknown")
		return
	case "late-run":
		s.check(s.db.CompleteTaskRun(ctx, "A", "r1", outcome.Failed, "failed"))
		s.check(s.db.RetryTask(ctx, "A", 1))
		s.check(s.begin("A", "r2"))
		// Simulate a late terminal observation for a superseded attempt.
		s.inject("UPDATE runs SET outcome=NULL, ended_at=NULL WHERE id='r1'")
		s.check(s.db.CompleteTaskRun(ctx, "A", "r1", outcome.Completed, "late"))
		task := s.get("A")
		s.require(task.State == store.TaskRunning && task.CurrentRunID == "r2")
		return
	}

	s.check(s.db.CompleteTaskRun(ctx, "A", "r1", outcome.Completed, "done"))
	switch s.id {
	case "join":
		s.create("B", []string{"A"}, nil)
		s.require(s.get("B").State == store.TaskWaitingDeps)
		s.check(s.db.AcceptTask(ctx, "A", 1))
		s.require(s.get("B").State == store.TaskPending)
	case "artifact":
		path := filepath.Join(s.TempDir(), "report")
		s.check(os.WriteFile(path, []byte("original"), 0o600))
		_, err := s.db.RegisterTaskArtifact(ctx, store.ArtifactSpec{
			ID: "file", TaskID: "A", RunID: "r1", Kind: "file", Location: path,
			Version: fmt.Sprintf("%x", sha256.Sum256([]byte("original"))),
		})
		s.check(err)
		s.check(os.WriteFile(path, []byte("changed"), 0o600))
		s.require(s.db.AcceptTask(ctx, "A", 1) != nil && s.get("A").NeedsRevalidation)
	case "independent-input", "stale-input":
		s.fact("language", "zh", "confirmed", 1)
		if s.id == "stale-input" {
			s.require(s.fact("format", "JSON", "confirmed", 2) == 4)
			s.require(s.db.AcceptTask(ctx, "A", 1) != nil && s.get("A").NeedsRevalidation)
		} else {
			s.require(!s.get("A").NeedsRevalidation)
			s.check(s.db.AcceptTask(ctx, "A", 1))
		}
	}
}
