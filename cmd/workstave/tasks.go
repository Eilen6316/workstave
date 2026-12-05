package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"workstave/internal/daemonapi"
	"workstave/internal/store"
	"workstave/internal/workflow"
)

func cmdStatus(args []string) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	workID := fs.String("work", "", "Work identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *workID == "" {
		fmt.Fprintln(os.Stderr, "workstave status: -work is required")
		return 2
	}
	ctx := context.Background()
	var status store.WorkQueueStatus
	var err error
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		status, err = client.WorkStatus(ctx, *workID)
	} else {
		db, closeDB, openErr := openControlDB(ctx, *dbPath)
		if openErr != nil {
			fmt.Fprintf(os.Stderr, "workstave status: %v\n", openErr)
			return 1
		}
		defer closeDB()
		status, err = db.WorkQueueStatus(ctx, *workID)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave status: %v\n", err)
		return 1
	}
	fmt.Printf("work=%s revision=%d epoch=%d harness=%s paused=%t main_state=%s pending=%d unresolved_runs=%d\n",
		status.WorkID, status.Revision, status.ControllerEpoch, status.MainHarness, status.Paused, status.MainState, status.PendingCount, status.UnresolvedRunCount)
	now := time.Now().UnixMilli()
	if status.ActiveItem != nil {
		a := status.ActiveItem
		fmt.Printf("active sequence=%d conversation=%s message=%s run=%s dispatch=%s elapsed_ms=%d\n",
			a.Sequence, a.ConversationID, a.MessageID, a.RunID, a.Dispatch, max(0, now-a.StartedAt))
	}
	for _, p := range status.PendingItems {
		fmt.Printf("queued sequence=%d conversation=%s message=%s wait_ms=%d\n",
			p.Sequence, p.ConversationID, p.MessageID, max(0, now-p.AcceptedAt))
	}
	for state, count := range status.TaskCounts {
		fmt.Printf("tasks_%s=%d\n", state, count)
	}
	return 0
}

func cmdEvents(args []string) int {
	fs := flag.NewFlagSet("events", flag.ContinueOnError)
	workID := fs.String("work", "", "Work identity")
	after := fs.Int64("after", 0, "return events strictly after this cursor")
	limit := fs.Int("limit", 100, "maximum events to return")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *workID == "" {
		fmt.Fprintln(os.Stderr, "workstave events: -work is required")
		return 2
	}
	ctx := context.Background()
	var events []store.WorkEvent
	var err error
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		events, err = client.WorkEvents(ctx, *workID, *after, *limit)
	} else {
		db, closeDB, openErr := openControlDB(ctx, *dbPath)
		if openErr != nil {
			fmt.Fprintf(os.Stderr, "workstave events: %v\n", openErr)
			return 1
		}
		defer closeDB()
		events, err = db.WorkEvents(ctx, *workID, *after, *limit)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave events: %v\n", err)
		return 1
	}
	for _, evt := range events {
		fmt.Printf("cursor=%d type=%s conversation=%s task=%s run=%s payload=%s\n",
			evt.Cursor, evt.EventType, evt.ConversationID, evt.TaskID, evt.RunID, evt.Payload)
	}
	return 0
}

func cmdTask(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: workstave task create|list|show|accept|cancel|reconcile [flags]")
		return 2
	}
	switch args[0] {
	case "create":
		return cmdTaskCreate(args[1:])
	case "list":
		return cmdTaskList(args[1:])
	case "show":
		return cmdTaskShow(args[1:])
	case "accept":
		return cmdTaskAccept(args[1:])
	case "cancel":
		return cmdTaskCancel(args[1:])
	case "reconcile":
		return cmdTaskReconcile(args[1:])
	default:
		fmt.Fprintf(os.Stderr, "workstave task: unknown subcommand %q\n", args[0])
		return 2
	}
}

func cmdNotifications(args []string) int {
	fs := flag.NewFlagSet("notifications", flag.ContinueOnError)
	workID := fs.String("work", "", "Work identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *workID == "" {
		fmt.Fprintln(os.Stderr, "workstave notifications: -work is required")
		return 2
	}
	ctx := context.Background()
	var notes []store.WorkNotification
	var err error
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		notes, err = client.WorkNotifications(ctx, *workID)
	} else {
		db, closeDB, openErr := openControlDB(ctx, *dbPath)
		if openErr != nil {
			fmt.Fprintf(os.Stderr, "workstave notifications: %v\n", openErr)
			return 1
		}
		defer closeDB()
		notes, err = db.WorkNotifications(ctx, *workID)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave notifications: %v\n", err)
		return 1
	}
	for _, n := range notes {
		fmt.Printf("kind=%s task=%s run=%s message=%s summary=%s\n", n.Kind, n.TaskID, n.RunID, n.MessageID, n.Summary)
	}
	return 0
}

func cmdTaskCreate(args []string) int {
	fs := flag.NewFlagSet("task create", flag.ContinueOnError)
	workID := fs.String("work", "", "Work identity")
	taskID := fs.String("id", "", "optional Task identity")
	opID := fs.String("op", "", "optional stable operation identity")
	title := fs.String("title", "", "short task title")
	goal := fs.String("goal", "", "task goal")
	criteria := fs.String("criteria", "", "acceptance criteria")
	harnessName := fs.String("harness", "codex", "Worker harness: codex or claude")
	dir := fs.String("dir", "", "working directory")
	depends := fs.String("depends-on", "", "comma-separated upstream task IDs")
	refsRaw := fs.String("input-refs", "", "comma-separated kind/key@revision references (e.g. requirement/auth_method@1)")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *workID == "" || *title == "" || *goal == "" {
		fmt.Fprintln(os.Stderr, "workstave task create: -work, -title and -goal are required")
		return 2
	}
	harness, err := commandHarness(*harnessName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task create: %v\n", err)
		return 2
	}
	var deps []string
	if strings.TrimSpace(*depends) != "" {
		for _, part := range strings.Split(*depends, ",") {
			if p := strings.TrimSpace(part); p != "" {
				deps = append(deps, p)
			}
		}
	}
	var refs []store.TaskInputRef
	if strings.TrimSpace(*refsRaw) != "" {
		for _, part := range strings.Split(*refsRaw, ",") {
			ref, err := parseInputRef(strings.TrimSpace(part))
			if err != nil {
				fmt.Fprintf(os.Stderr, "workstave task create: %v\n", err)
				return 2
			}
			refs = append(refs, ref)
		}
	}
	ctx := context.Background()
	var task store.Task
	var created bool
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		task, created, err = client.CreateTask(ctx, *workID, daemonapi.CreateTaskRequest{
			ID:                 *taskID,
			OpID:               *opID,
			Title:              *title,
			Goal:               *goal,
			AcceptanceCriteria: *criteria,
			Harness:            harness,
			WorkingDir:         *dir,
			DependsOn:          deps,
			InputRefs:          refs,
		})
	} else {
		db, closeDB, openErr := openControlDB(ctx, *dbPath)
		if openErr != nil {
			fmt.Fprintf(os.Stderr, "workstave task create: %v\n", openErr)
			return 1
		}
		defer closeDB()
		task, created, err = workflow.DelegateTask(ctx, db, workflow.DelegateRequest{
			WorkID:             *workID,
			TaskID:             *taskID,
			OpID:               *opID,
			Title:              *title,
			Goal:               *goal,
			AcceptanceCriteria: *criteria,
			Harness:            harness,
			WorkingDir:         *dir,
			DependsOn:          deps,
			InputRefs:          refs,
		})
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task create: %v\n", err)
		return 1
	}
	fmt.Printf("task=%s work=%s op=%s harness=%s state=%s created=%t\n", task.ID, task.WorkID, task.OpID, task.Harness, task.State, created)
	return 0
}

func cmdTaskList(args []string) int {
	fs := flag.NewFlagSet("task list", flag.ContinueOnError)
	workID := fs.String("work", "", "Work identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *workID == "" {
		fmt.Fprintln(os.Stderr, "workstave task list: -work is required")
		return 2
	}
	ctx := context.Background()
	var tasks []store.Task
	var err error
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		tasks, err = client.ListTasks(ctx, *workID)
	} else {
		db, closeDB, openErr := openControlDB(ctx, *dbPath)
		if openErr != nil {
			fmt.Fprintf(os.Stderr, "workstave task list: %v\n", openErr)
			return 1
		}
		defer closeDB()
		tasks, err = db.TasksForWork(ctx, *workID)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task list: %v\n", err)
		return 1
	}
	for _, t := range tasks {
		fmt.Printf("task=%s harness=%s state=%s revalidation=%t cancel_requested=%t current_run=%s title=%s\n",
			t.ID, t.Harness, t.State, t.NeedsRevalidation, t.CancelRequested, t.CurrentRunID, t.Title)
	}
	return 0
}

func cmdTaskShow(args []string) int {
	fs := flag.NewFlagSet("task show", flag.ContinueOnError)
	taskID := fs.String("id", "", "Task identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "workstave task show: -id is required")
		return 2
	}
	ctx := context.Background()
	var task store.Task
	var check store.DependencyCheck
	var err error
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		detail, detailErr := client.GetTask(ctx, *taskID)
		task, check, err = detail.Task, detail.Dependency, detailErr
	} else {
		db, closeDB, openErr := openControlDB(ctx, *dbPath)
		if openErr != nil {
			fmt.Fprintf(os.Stderr, "workstave task show: %v\n", openErr)
			return 1
		}
		defer closeDB()
		task, err = db.Task(ctx, *taskID)
		if err == nil {
			check, err = db.CheckTaskDependencies(ctx, *taskID, false)
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task show: %v\n", err)
		return 1
	}
	fmt.Printf("task=%s work=%s harness=%s state=%s dependencies=%s revalidation=%t cancel_requested=%t current_run=%s\n",
		task.ID, task.WorkID, task.Harness, task.State, check.Status, task.NeedsRevalidation, task.CancelRequested, task.CurrentRunID)
	if task.ResultSummary != "" {
		fmt.Println(task.ResultSummary)
	}
	return 0
}

func cmdTaskAccept(args []string) int {
	fs := flag.NewFlagSet("task accept", flag.ContinueOnError)
	taskID := fs.String("id", "", "Task identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "workstave task accept: -id is required")
		return 2
	}
	ctx := context.Background()
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		if _, err := client.AcceptTask(ctx, *taskID); err != nil {
			fmt.Fprintf(os.Stderr, "workstave task accept: %v\n", err)
			return 1
		}
		fmt.Printf("task=%s state=completed\n", *taskID)
		return 0
	}
	db, closeDB, err := openControlDB(ctx, *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task accept: %v\n", err)
		return 1
	}
	defer closeDB()
	task, err := db.Task(ctx, *taskID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task accept: %v\n", err)
		return 1
	}
	work, err := db.Work(ctx, task.WorkID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task accept: %v\n", err)
		return 1
	}
	if err := db.AcceptTask(ctx, *taskID, work.ControllerEpoch); err != nil {
		fmt.Fprintf(os.Stderr, "workstave task accept: %v\n", err)
		return 1
	}
	fmt.Printf("task=%s state=completed\n", *taskID)
	return 0
}

func cmdTaskCancel(args []string) int {
	fs := flag.NewFlagSet("task cancel", flag.ContinueOnError)
	taskID := fs.String("id", "", "Task identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *taskID == "" {
		fmt.Fprintln(os.Stderr, "workstave task cancel: -id is required")
		return 2
	}
	ctx := context.Background()
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		res, err := client.CancelTask(ctx, *taskID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave task cancel: %v\n", err)
			return 1
		}
		fmt.Printf("task=%s state=%s cancel_requested=%t signal_sent=%t\n", res.Task.ID, res.Task.State, res.Task.CancelRequested, res.SignalSent)
		return 0
	}
	db, closeDB, err := openControlDB(ctx, *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task cancel: %v\n", err)
		return 1
	}
	defer closeDB()
	task, err := db.RequestCancelTask(ctx, *taskID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task cancel: %v\n", err)
		return 1
	}
	fmt.Printf("task=%s state=%s cancel_requested=%t\n", task.ID, task.State, task.CancelRequested)
	return 0
}

func cmdTaskReconcile(args []string) int {
	fs := flag.NewFlagSet("task reconcile", flag.ContinueOnError)
	taskID := fs.String("id", "", "Task identity")
	resolution := fs.String("resolution", "", "retry, cancel, or pending_acceptance")
	note := fs.String("note", "", "reconciliation evidence note")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *taskID == "" || *resolution == "" {
		fmt.Fprintln(os.Stderr, "workstave task reconcile: -id and -resolution are required")
		return 2
	}
	ctx := context.Background()
	if client := tryDaemonClient(ctx, *dbPath); client != nil {
		task, err := client.ReconcileTask(ctx, *taskID, *resolution, *note)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave task reconcile: %v\n", err)
			return 1
		}
		fmt.Printf("task=%s state=%s\n", task.ID, task.State)
		return 0
	}
	db, closeDB, err := openControlDB(ctx, *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task reconcile: %v\n", err)
		return 1
	}
	defer closeDB()
	task, err := db.Task(ctx, *taskID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task reconcile: %v\n", err)
		return 1
	}
	work, err := db.Work(ctx, task.WorkID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task reconcile: %v\n", err)
		return 1
	}
	updated, err := db.ReconcileTask(ctx, *taskID, *resolution, *note, work.ControllerEpoch)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave task reconcile: %v\n", err)
		return 1
	}
	fmt.Printf("task=%s state=%s\n", updated.ID, updated.State)
	return 0
}

func parseInputRef(raw string) (store.TaskInputRef, error) {
	parts := strings.SplitN(raw, "@", 2)
	if len(parts) != 2 {
		return store.TaskInputRef{}, fmt.Errorf("invalid input ref %q: want kind/key@revision", raw)
	}
	rev, err := strconv.ParseInt(parts[1], 10, 64)
	if err != nil || rev <= 0 {
		return store.TaskInputRef{}, fmt.Errorf("invalid input ref revision in %q", raw)
	}
	kindKey := strings.SplitN(parts[0], "/", 2)
	if len(kindKey) != 2 {
		return store.TaskInputRef{}, fmt.Errorf("invalid input ref %q: want kind/key@revision", raw)
	}
	return store.TaskInputRef{Kind: kindKey[0], Key: kindKey[1], FactRevision: rev}, nil
}
