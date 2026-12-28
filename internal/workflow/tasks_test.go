package workflow

import (
	"context"
	"strings"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/runner"
	"github.com/Eilen6316/workstave/internal/store"
)

func TestCrossHarnessWorkerDelegationAndJoin(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWorkWithHarness(ctx, "work-1", "main-1", "claude-code", "/repo"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "msg-a", "conv-a", "Authentication must use JWT.\nPrivate chat note: secret-chatter."); err != nil {
		t.Fatal(err)
	}
	if err := db.ApplyUserWorkChanges(ctx, "work-1", "msg-a", []store.WorkChange{{
		Kind: "requirement", Key: "auth_method", Value: "JWT", Status: "confirmed",
		Basis: "explicit_user_statement", Evidence: "Authentication must use JWT.",
	}}); err != nil {
		t.Fatal(err)
	}

	// Main (claude-code) delegates Task A to Codex worker, and Join Task B to Claude worker.
	taskA, created, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-1", TaskID: "task-a", OpID: "op-a",
		Title: "Implement JWT middleware", Goal: "Create JWT verifier",
		AcceptanceCriteria: "go test ./auth passes",
		Harness:            "codex",
		InputRefs:          []store.TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: 1}},
	})
	if err != nil || !created || taskA.State != store.TaskPending {
		t.Fatalf("taskA=%+v created=%t err=%v", taskA, created, err)
	}
	taskB, created, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-1", TaskID: "task-b", OpID: "op-b",
		Title: "Review JWT middleware", Goal: "Audit verifier against requirements",
		Harness:   "claude-code",
		DependsOn: []string{"task-a"},
		InputRefs: []store.TaskInputRef{{Kind: "requirement", Key: "auth_method", FactRevision: 1}},
	})
	if err != nil || !created || taskB.State != store.TaskWaitingDeps {
		t.Fatalf("taskB=%+v created=%t err=%v", taskB, created, err)
	}

	codexWorker := &fakeHarness{
		name: "codex", ackID: "thread-worker-a",
		result: runner.Execution{Outcome: outcome.Completed, Text: "Implemented auth/jwt.go; all tests pass."},
	}
	claudeWorker := &fakeHarness{
		name: "claude-code", nativeID: "native-worker-b", ackID: "native-worker-b",
		result: runner.Execution{Outcome: outcome.Completed, Text: "Audit complete: JWT verifier matches spec."},
	}
	factory := func(name string) (runner.Harness, error) {
		if name == "codex" {
			return codexWorker, nil
		}
		return claudeWorker, nil
	}

	// First batch runs only Task A (Codex); Task B waits on Join.
	if err := ProcessRunnableTasks(ctx, db, "work-1", factory); err != nil {
		t.Fatal(err)
	}
	if codexWorker.callCount != 1 || claudeWorker.callCount != 0 {
		t.Fatalf("first batch calls codex=%d claude=%d, want 1 and 0", codexWorker.callCount, claudeWorker.callCount)
	}
	if !strings.Contains(codexWorker.requests[0].Prompt, "JWT") || strings.Contains(codexWorker.requests[0].Prompt, "secret-chatter") {
		t.Fatalf("Worker A prompt leaked Conversation chatter or missed confirmed fact:\n%s", codexWorker.requests[0].Prompt)
	}
	afterA, err := db.Task(ctx, "task-a")
	if err != nil || afterA.State != store.TaskPendingAcceptance {
		t.Fatalf("taskA after run=%+v err=%v", afterA, err)
	}

	// Accepting Task A unblocks Task B (Join).
	if err := db.AcceptTask(ctx, "task-a", 1); err != nil {
		t.Fatal(err)
	}
	if err := ProcessRunnableTasks(ctx, db, "work-1", factory); err != nil {
		t.Fatal(err)
	}
	if claudeWorker.callCount != 1 {
		t.Fatalf("second batch claude calls=%d, want 1", claudeWorker.callCount)
	}
	if !strings.Contains(claudeWorker.requests[0].Prompt, "Implemented auth/jwt.go") {
		t.Fatalf("Worker B prompt missing upstream Join summary:\n%s", claudeWorker.requests[0].Prompt)
	}
	afterB, err := db.Task(ctx, "task-b")
	if err != nil || afterB.State != store.TaskPendingAcceptance {
		t.Fatalf("taskB after run=%+v err=%v", afterB, err)
	}
}

func TestPausedWorkBlocksWorkerTaskDispatch(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-1", TaskID: "task-1", OpID: "op-1",
		Title: "Paused task", Goal: "Should not run", Harness: "codex",
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetWorkPaused(ctx, "work-1", true); err != nil {
		t.Fatal(err)
	}
	worker := &fakeHarness{name: "codex", ackID: "thread-1", result: runner.Execution{Outcome: outcome.Completed, Text: "ran"}}
	if err := ProcessRunnableTasks(ctx, db, "work-1", func(string) (runner.Harness, error) { return worker, nil }); err != nil {
		t.Fatal(err)
	}
	if worker.callCount != 0 {
		t.Fatalf("paused Work dispatched worker %d times", worker.callCount)
	}
}

func TestMainDelegationWorkerFeedbackAndAcceptanceLoop(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWorkWithHarness(ctx, "work-1", "main-1", "claude-code", "/repo"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-b", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "msg-1", "conv-a", "Use JWT for auth and delegate implementation + review."); err != nil {
		t.Fatal(err)
	}

	mainHarness := &fakeHarness{
		name: "claude-code", nativeID: "native-main", ackID: "native-main",
		responses: []runner.Execution{
			{
				Outcome: outcome.Completed,
				Text: `{
					"reply":"Confirmed JWT and delegated implementation to Codex with Claude review pending Join.",
					"input_assessment":"explicit_requirement",
					"changes":[{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"Use JWT for auth","target":null}],
					"delegations":[
						{"id":"task-impl","title":"Implement JWT","goal":"Write JWT verifier","harness":"codex","input_refs":[{"kind":"requirement","key":"auth_method"}]},
						{"id":"task-review","title":"Review JWT","goal":"Audit JWT verifier","harness":"claude-code","depends_on":["task-impl"],"input_refs":[{"kind":"requirement","key":"auth_method"}]}
					]
				}`,
			},
			{
				Outcome: outcome.Completed,
				Text: `{
					"reply":"Accepted task-impl; task-review is now unblocked.",
					"input_assessment":"other",
					"changes":[],
					"task_actions":[{"action":"accept","task_id":"task-impl"}]
				}`,
			},
		},
	}
	codexWorker := &fakeHarness{
		name: "codex", ackID: "thread-impl",
		result: runner.Execution{Outcome: outcome.Completed, Text: "Implemented jwt.go and unit tests pass."},
	}
	claudeWorker := &fakeHarness{
		name: "claude-code", nativeID: "native-review", ackID: "native-review",
		result: runner.Execution{Outcome: outcome.Completed, Text: "Audit passed."},
	}

	// Step 1: Main confirms JWT and delegates task-impl + task-review atomically.
	if err := ProcessPending(ctx, db, "work-1", "/repo", func(string) (runner.Harness, error) { return mainHarness, nil }); err != nil {
		t.Fatal(err)
	}
	implTask, err := db.Task(ctx, "task-impl")
	if err != nil || implTask.State != store.TaskPending || len(implTask.InputRefs) != 1 || implTask.InputRefs[0].FactRevision != 1 {
		t.Fatalf("delegated implTask=%+v err=%v", implTask, err)
	}
	reviewTask, err := db.Task(ctx, "task-review")
	if err != nil || reviewTask.State != store.TaskWaitingDeps {
		t.Fatalf("delegated reviewTask=%+v err=%v", reviewTask, err)
	}

	// Step 2: Worker executes task-impl on Codex.
	if err := ProcessRunnableTasks(ctx, db, "work-1", func(name string) (runner.Harness, error) {
		if name == "codex" {
			return codexWorker, nil
		}
		return claudeWorker, nil
	}); err != nil {
		t.Fatal(err)
	}
	if codexWorker.callCount != 1 || claudeWorker.callCount != 0 {
		t.Fatalf("worker calls after step 2: codex=%d claude=%d", codexWorker.callCount, claudeWorker.callCount)
	}

	// Step 3: Conversation B asks Main to review; MainContext supplies task-impl summary automatically.
	if _, err := Accept(ctx, db, "msg-2", "conv-b", "Review the worker progress and accept if ready."); err != nil {
		t.Fatal(err)
	}
	if err := ProcessPending(ctx, db, "work-1", "/repo", func(string) (runner.Harness, error) { return mainHarness, nil }); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(mainHarness.requests[1].Prompt, "task-impl") || !strings.Contains(mainHarness.requests[1].Prompt, "Implemented jwt.go") {
		t.Fatalf("Main prompt did not include Worker completion feedback:\n%s", mainHarness.requests[1].Prompt)
	}
	implAfter, err := db.Task(ctx, "task-impl")
	if err != nil || implAfter.State != store.TaskCompleted {
		t.Fatalf("implTask after Main acceptance=%+v err=%v", implAfter, err)
	}
	reviewAfter, err := db.Task(ctx, "task-review")
	if err != nil || reviewAfter.State != store.TaskPending {
		t.Fatalf("reviewTask should be unblocked by Join: %+v err=%v", reviewAfter, err)
	}

	// Step 4: Now task-review executes on Claude Worker with task-impl summary.
	if err := ProcessRunnableTasks(ctx, db, "work-1", func(name string) (runner.Harness, error) {
		if name == "codex" {
			return codexWorker, nil
		}
		return claudeWorker, nil
	}); err != nil {
		t.Fatal(err)
	}
	if claudeWorker.callCount != 1 || !strings.Contains(claudeWorker.requests[0].Prompt, "Implemented jwt.go") {
		t.Fatalf("review worker calls=%d prompt=%s", claudeWorker.callCount, claudeWorker.requests[0].Prompt)
	}
}

func TestMainDelegationRejectsStaleFactAndRollsBackWholeBatch(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-a", "work-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "msg-seed", "conv-a", "Use JWT."); err != nil {
		t.Fatal(err)
	}
	seedHarness := &fakeHarness{
		name: "codex", ackID: "thread-main",
		result: runner.Execution{
			Outcome: outcome.Completed,
			Text:    `{"reply":"Recorded JWT.","input_assessment":"explicit_requirement","changes":[{"kind":"requirement","key":"auth_method","value":"JWT","status":"confirmed","basis":"explicit_user_statement","evidence":"Use JWT.","target":null}]}`,
		},
	}
	if err := ProcessPending(ctx, db, "work-1", "/repo", func(string) (runner.Harness, error) { return seedHarness, nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := Accept(ctx, db, "msg-delegate", "conv-a", "Use TSV for reports and delegate auth implementation."); err != nil {
		t.Fatal(err)
	}
	h := &fakeHarness{
		name: "codex", ackID: "thread-main",
		result: runner.Execution{
			Outcome: outcome.Completed,
			Text: `{
				"reply":"Updated report format and delegated auth.",
				"input_assessment":"explicit_requirement",
				"changes":[{"kind":"requirement","key":"export_format","value":"TSV","status":"confirmed","basis":"explicit_user_statement","evidence":"Use TSV for reports","target":null}],
				"delegations":[{"id":"task-stale","title":"Auth","goal":"Build JWT","harness":"codex","input_refs":[{"kind":"requirement","key":"auth_method"}]}]
			}`,
		},
		during: func() {
			// Concurrent update changes auth_method while Main is inferring.
			if _, err := Accept(ctx, db, "msg-concurrent", "conv-a", "Switch auth to Passkeys."); err != nil {
				t.Fatal(err)
			}
			if err := db.ApplyUserWorkChanges(ctx, "work-1", "msg-concurrent", []store.WorkChange{{
				Kind: "requirement", Key: "auth_method", Value: "Passkeys", Status: "confirmed",
				Basis: "explicit_user_statement", Evidence: "Switch auth to Passkeys.", ExpectedRevision: 1,
			}}); err != nil {
				t.Fatal(err)
			}
		},
	}
	if err := ProcessPending(ctx, db, "work-1", "/repo", func(string) (runner.Harness, error) { return h, nil }); err == nil {
		t.Fatal("stale Main delegation was accepted")
	}
	mb, err := db.MailboxByMessage(ctx, "msg-delegate")
	if err != nil || mb.Result != "failed" || mb.ResultDetail != "stale_work_state" {
		t.Fatalf("stale delegation mailbox=%+v err=%v", mb, err)
	}
	// Savepoint rollback ensures export_format fact was NOT partially committed either!
	if _, found, err := db.WorkFactByKey(ctx, "work-1", "requirement", "export_format"); err != nil || found {
		t.Fatalf("partial Work fact committed despite delegation failure: found=%t err=%v", found, err)
	}
	if tasks, err := db.TasksForWork(ctx, "work-1"); err != nil || len(tasks) != 0 {
		t.Fatalf("stale task created: tasks=%+v err=%v", tasks, err)
	}
}

type cancellableWorkerHarness struct {
	started chan struct{}
}

func (h *cancellableWorkerHarness) Name() string        { return "codex" }
func (h *cancellableWorkerHarness) NewNativeID() string { return "" }
func (h *cancellableWorkerHarness) Execute(ctx context.Context, _ runner.Request, acknowledged func(string)) (runner.Execution, error) {
	acknowledged("thread-cancel-worker")
	close(h.started)
	<-ctx.Done()
	return runner.Execution{Outcome: outcome.Unknown}, ctx.Err()
}

func TestActiveTaskCancellationSignalsRunningWorker(t *testing.T) {
	ctx := context.Background()
	db := openWorkflowStore(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := DelegateTask(ctx, db, DelegateRequest{
		WorkID: "work-1", TaskID: "task-live", OpID: "op-live",
		Title: "Long worker", Goal: "Wait until cancelled", Harness: "codex",
	}); err != nil {
		t.Fatal(err)
	}

	activeRuns := runner.NewActiveRuns()
	worker := &cancellableWorkerHarness{started: make(chan struct{})}
	taskCtx, cancelTask := context.WithCancel(ctx)
	unregister := activeRuns.Register("task-live", cancelTask)

	done := make(chan error, 1)
	go func() {
		defer unregister()
		defer cancelTask()
		_, err := RunTask(taskCtx, db, "task-live", func(string) (runner.Harness, error) { return worker, nil })
		done <- err
	}()

	<-worker.started
	requested, err := db.RequestCancelTask(ctx, "task-live")
	if err != nil || requested.State != store.TaskRunning || !requested.CancelRequested {
		t.Fatalf("cancel request on running task=%+v err=%v", requested, err)
	}
	if !activeRuns.Cancel("task-live") {
		t.Fatal("activeRuns.Cancel did not find running task")
	}
	<-done

	finalTask, err := db.Task(ctx, "task-live")
	if err != nil || finalTask.State != store.TaskCancelled {
		t.Fatalf("cancelled running task final state=%+v err=%v", finalTask, err)
	}
	runs, err := db.TaskRuns(ctx, "task-live")
	if err != nil || len(runs) != 1 || runs[0].Outcome != string(outcome.Unknown) {
		t.Fatalf("cancelled run history=%+v err=%v, want outcome=unknown", runs, err)
	}
}
