package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"time"

	"workstave/internal/daemonapi"
	"workstave/internal/lock"
	"workstave/internal/runner"
	"workstave/internal/store"
	"workstave/internal/workflow"
)

func commandHarness(name string) (string, error) {
	switch name {
	case "codex":
		return "codex", nil
	case "claude", "claude-code":
		return "claude-code", nil
	case "pi":
		return "pi", nil
	default:
		return "", fmt.Errorf("Harness must be codex, claude, or pi")
	}
}

func cmdWork(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: workstave work create|archive|unarchive|delete [flags]")
		return 2
	}
	switch args[0] {
	case "archive", "unarchive":
		return cmdWorkArchive(args[1:], args[0] == "archive")
	case "delete":
		return cmdWorkDelete(args[1:])
	case "create":
	default:
		fmt.Fprintln(os.Stderr, "usage: workstave work create|archive|unarchive|delete [flags]")
		return 2
	}
	fs := flag.NewFlagSet("work create", flag.ContinueOnError)
	workID := fs.String("id", "", "Work identity")
	harnessName := fs.String("harness", "codex", "initial Main Harness")
	workingDir := fs.String("dir", "", "Work directory; defaults to the current directory")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	harness, err := commandHarness(*harnessName)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave work create: %v\n", err)
		return 2
	}
	dir := *workingDir
	if dir == "" {
		dir, err = os.Getwd()
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave work create: %v\n", err)
			return 1
		}
	}
	dir, err = filepath.Abs(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave work create: %v\n", err)
		return 1
	}
	id := *workID
	if id == "" {
		id = "w-" + newID()
	}
	mainSessionID := "main-" + newID()
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave work create: %v\n", err)
		return 1
	}
	defer closeDB()
	if err := db.CreateWorkWithHarness(context.Background(), id, mainSessionID, harness, dir); err != nil {
		fmt.Fprintf(os.Stderr, "workstave work create: %v\n", err)
		return 1
	}
	fmt.Printf("work=%s main_session=%s harness=%s dir=%s\n", id, mainSessionID, harness, dir)
	return 0
}

func cmdWorkArchive(args []string, archived bool) int {
	name := "archive"
	if !archived {
		name = "unarchive"
	}
	fs := flag.NewFlagSet("work "+name, flag.ContinueOnError)
	id := fs.String("id", "", "Work identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *id == "" {
		fmt.Fprintf(os.Stderr, "workstave work %s: -id is required\n", name)
		return 2
	}
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave work %s: %v\n", name, err)
		return 1
	}
	defer closeDB()
	if _, err := db.SetWorkArchived(context.Background(), *id, archived); err != nil {
		fmt.Fprintf(os.Stderr, "workstave work %s: %v\n", name, err)
		return 1
	}
	fmt.Printf("work=%s archived=%t\n", *id, archived)
	return 0
}

func cmdWorkDelete(args []string) int {
	fs := flag.NewFlagSet("work delete", flag.ContinueOnError)
	id := fs.String("id", "", "Work identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *id == "" {
		fmt.Fprintln(os.Stderr, "workstave work delete: -id is required")
		return 2
	}
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave work delete: %v\n", err)
		return 1
	}
	defer closeDB()
	if err := db.DeleteWork(context.Background(), *id); err != nil {
		fmt.Fprintf(os.Stderr, "workstave work delete: %v\n", err)
		return 1
	}
	fmt.Printf("work=%s deleted=true\n", *id)
	return 0
}

func cmdConversation(args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(os.Stderr, "usage: workstave conversation create|archive|unarchive|delete [flags]")
		return 2
	}
	switch args[0] {
	case "archive", "unarchive":
		return cmdConversationArchive(args[1:], args[0] == "archive")
	case "delete":
		return cmdConversationDelete(args[1:])
	case "create":
	default:
		fmt.Fprintln(os.Stderr, "usage: workstave conversation create|archive|unarchive|delete [flags]")
		return 2
	}
	fs := flag.NewFlagSet("conversation create", flag.ContinueOnError)
	workID := fs.String("work", "", "Work that owns this Conversation")
	conversationID := fs.String("id", "", "Conversation identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if *workID == "" {
		fmt.Fprintln(os.Stderr, "workstave conversation create: -work is required")
		return 2
	}
	id := *conversationID
	if id == "" {
		id = "c-" + newID()
	}
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave conversation create: %v\n", err)
		return 1
	}
	defer closeDB()
	if err := db.CreateConversation(context.Background(), id, *workID); err != nil {
		fmt.Fprintf(os.Stderr, "workstave conversation create: %v\n", err)
		return 1
	}
	fmt.Printf("conversation=%s work=%s\n", id, *workID)
	return 0
}

func cmdConversationArchive(args []string, archived bool) int {
	name := "archive"
	if !archived {
		name = "unarchive"
	}
	fs := flag.NewFlagSet("conversation "+name, flag.ContinueOnError)
	id := fs.String("id", "", "Conversation identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *id == "" {
		fmt.Fprintf(os.Stderr, "workstave conversation %s: -id is required\n", name)
		return 2
	}
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave conversation %s: %v\n", name, err)
		return 1
	}
	defer closeDB()
	if _, err := db.SetConversationArchived(context.Background(), *id, archived); err != nil {
		fmt.Fprintf(os.Stderr, "workstave conversation %s: %v\n", name, err)
		return 1
	}
	fmt.Printf("conversation=%s archived=%t\n", *id, archived)
	return 0
}

func cmdConversationDelete(args []string) int {
	fs := flag.NewFlagSet("conversation delete", flag.ContinueOnError)
	id := fs.String("id", "", "Conversation identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *id == "" {
		fmt.Fprintln(os.Stderr, "workstave conversation delete: -id is required")
		return 2
	}
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave conversation delete: %v\n", err)
		return 1
	}
	defer closeDB()
	if err := db.DeleteConversation(context.Background(), *id); err != nil {
		fmt.Fprintf(os.Stderr, "workstave conversation delete: %v\n", err)
		return 1
	}
	fmt.Printf("conversation=%s deleted=true\n", *id)
	return 0
}

func cmdAsk(args []string) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	return cmdAskContext(ctx, args)
}

func cmdAskContext(ctx context.Context, args []string) int {
	fs := flag.NewFlagSet("ask", flag.ContinueOnError)
	conversationID := fs.String("conversation", "", "Conversation to reply in")
	messageID := fs.String("message", "", "Stable request identity; reuse it after a lost acceptance receipt")
	prompt := fs.String("prompt", "", "natural-language message")
	wait := fs.Bool("wait", false, "wait for the persisted result from an active daemon; Ctrl+C ends waiting")
	experimentHarness := fs.String("experiment-harness", "", "explicitly rebuild Main on codex or claude")
	budget := fs.String("budget", "0.05", "claude only: USD cap per Run")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *conversationID == "" || *prompt == "" {
		fmt.Fprintln(os.Stderr, "workstave ask: -conversation and -prompt are required")
		return 2
	}
	var experiment string
	if *experimentHarness != "" {
		var err error
		experiment, err = commandHarness(*experimentHarness)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave ask: %v\n", err)
			return 2
		}
	}
	id := *messageID
	if id == "" {
		id = "msg-" + newID()
	}
	if experiment == "" {
		if client := tryDaemonClient(ctx, *dbPath); client != nil {
			return askViaDaemonAPI(ctx, client, *conversationID, id, *prompt, *wait)
		}
	}
	db, closeDB, err := openDB(ctx, *dbPath)
	busy := false
	if errors.Is(err, lock.ErrHeld) {
		db, err = store.OpenControl(ctx, *dbPath)
		busy = err == nil
		if err == nil {
			closeDB = func() { _ = db.Close() }
		}
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave ask: %v\n", err)
		return 1
	}
	defer closeDB()
	if *wait && !busy {
		fmt.Fprintln(os.Stderr, "workstave ask: -wait requires a running daemon for this database; start workstave daemon -db PATH first")
		return 1
	}
	if !busy {
		if _, err := recoverAtOwnerStart(ctx, db); err != nil {
			fmt.Fprintf(os.Stderr, "workstave ask: runtime recovery: %v\n", err)
			return 1
		}
	}
	var accepted store.MailboxItem
	if experiment != "" {
		accepted, err = workflow.AcceptCrossHarnessExperiment(ctx, db, id, *conversationID, experiment, *prompt)
	} else {
		accepted, err = workflow.Accept(ctx, db, id, *conversationID, *prompt)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave ask: accept message: %v\n", err)
		return 1
	}
	fmt.Printf("accepted message=%s operation=%s sequence=%d\n", accepted.MessageID, accepted.OpID, accepted.Sequence)
	if !busy {
		conversation, err := db.Conversation(ctx, *conversationID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave ask: %v\n", err)
			return 1
		}
		processErr := workflow.ProcessPending(ctx, db, conversation.WorkID, "", func(name string) (runner.Harness, error) {
			return makeHarness(name, *budget)
		})
		if processErr != nil {
			fmt.Fprintf(os.Stderr, "workstave ask: process message %s: %v\n", accepted.MessageID, processErr)
			item, lookupErr := db.MailboxByMessage(ctx, accepted.MessageID)
			if lookupErr != nil {
				fmt.Fprintf(os.Stderr, "workstave ask: read message state: %v\n", lookupErr)
				return 1
			}
			if item.Result != "failed" && item.Result != "unknown" {
				return 1
			}
		}
	}
	var tick <-chan time.Time
	if *wait {
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		tick = ticker.C
	}
	var item store.MailboxItem
	for {
		item, err = db.MailboxByMessage(ctx, accepted.MessageID)
		if err != nil || !*wait || item.State == "completed" || item.State == "unknown" {
			break
		}
		select {
		case <-ctx.Done():
			err = ctx.Err()
		case <-tick:
			continue
		}
		break
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave ask: read acceptance result: %v\n", err)
		if *wait && errors.Is(err, context.Canceled) {
			return 130
		}
		return 1
	}
	fmt.Printf("message=%s operation=%s state=%s result=%s\n", item.MessageID, item.OpID, item.State, item.Result)
	if item.ResultDetail != "" {
		fmt.Printf("detail=%s\n", item.ResultDetail)
	}
	if item.Result == "failed" || item.Result == "unknown" {
		return 1
	}
	if mainRun, found, err := db.MainRunForMessage(ctx, accepted.MessageID); err != nil {
		fmt.Fprintf(os.Stderr, "workstave ask: read Main Run: %v\n", err)
		return 1
	} else if found && mainRun.OutputMessageID != "" {
		reply, err := db.MessageByID(ctx, mainRun.OutputMessageID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave ask: read reply: %v\n", err)
			return 1
		}
		fmt.Println(reply.Body)
	}
	return 0
}

func askViaDaemonAPI(ctx context.Context, client *daemonapi.Client, conversationID, messageID, prompt string, wait bool) int {
	accepted, err := client.AcceptMessage(ctx, conversationID, messageID, prompt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave ask: accept message: %v\n", err)
		return 1
	}
	fmt.Printf("accepted message=%s operation=%s sequence=%d\n", accepted.MessageID, accepted.OpID, accepted.Sequence)
	status, err := client.MailboxStatus(ctx, accepted.MessageID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave ask: read acceptance result: %v\n", err)
		return 1
	}
	if wait && status.Item.State != "completed" && status.Item.State != "unknown" {
		err = client.StreamEvents(ctx, accepted.WorkID, 0, func(evt store.WorkEvent) bool {
			if evt.EventType != "main_run.completed" && evt.EventType != "main_run.failed" && evt.EventType != "main_run.unknown" {
				return true
			}
			var payload struct {
				SourceMessageID string `json:"source_message_id"`
			}
			if json.Unmarshal([]byte(evt.Payload), &payload) == nil && payload.SourceMessageID == accepted.MessageID {
				return false
			}
			return true
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave ask: wait for result: %v\n", err)
			if errors.Is(err, context.Canceled) {
				return 130
			}
			return 1
		}
		status, err = client.MailboxStatus(ctx, accepted.MessageID)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave ask: read acceptance result: %v\n", err)
			return 1
		}
	}
	item := status.Item
	fmt.Printf("message=%s operation=%s state=%s result=%s\n", item.MessageID, item.OpID, item.State, item.Result)
	if item.ResultDetail != "" {
		fmt.Printf("detail=%s\n", item.ResultDetail)
	}
	if item.Result == "failed" || item.Result == "unknown" {
		return 1
	}
	if status.Reply != nil {
		fmt.Println(status.Reply.Body)
	}
	return 0
}

func cmdHistory(args []string) int {
	fs := flag.NewFlagSet("history", flag.ContinueOnError)
	conversationID := fs.String("conversation", "", "Conversation identity")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *conversationID == "" {
		fmt.Fprintln(os.Stderr, "workstave history: -conversation is required")
		return 2
	}
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave history: %v\n", err)
		return 1
	}
	defer closeDB()
	messages, err := db.ConversationMessages(context.Background(), *conversationID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave history: %v\n", err)
		return 1
	}
	for _, message := range messages {
		if message.Role == "user" {
			fmt.Printf("[%s %s %s] %s\n", message.MailboxState, message.MailboxResult, message.MailboxResultDetail, message.Body)
		} else {
			fmt.Printf("[%s %s %s] %s\n", message.Role, message.MailboxResult, message.MailboxResultDetail, message.Body)
		}
	}
	return 0
}

func cmdWorkState(args []string) int {
	fs := flag.NewFlagSet("state", flag.ContinueOnError)
	workID := fs.String("work", "", "Work identity")
	history := fs.Bool("history", false, "include superseded Work fact versions")
	dbPath := fs.String("db", defaultDB(), "database path")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if *workID == "" {
		fmt.Fprintln(os.Stderr, "workstave state: -work is required")
		return 2
	}
	db, closeDB, err := openControlDB(context.Background(), *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave state: %v\n", err)
		return 1
	}
	defer closeDB()
	work, err := db.Work(context.Background(), *workID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave state: %v\n", err)
		return 1
	}
	unresolved, err := db.UnresolvedMainRuns(context.Background(), *workID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave state: %v\n", err)
		return 1
	}
	facts, err := db.WorkFacts(context.Background(), *workID)
	if *history {
		facts, err = db.WorkFactVersions(context.Background(), *workID)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave state: %v\n", err)
		return 1
	}
	fmt.Printf("work=%s revision=%d main_harness=%s dir=%s\n", work.ID, work.Revision, work.MainHarness, work.WorkingDir)
	for _, run := range unresolved {
		outcome := run.Outcome.String
		if !run.Outcome.Valid {
			outcome = "in_progress_or_unobserved"
		}
		fmt.Printf("unresolved_run=%s operation=%s dispatch=%s outcome=%s message=%s\n", run.RunID, run.OpID, run.Dispatch, outcome, run.SourceMessageID)
	}
	for _, fact := range facts {
		fmt.Printf("%s %s revision=%d status=%s source=%s basis=%s value=%s\n", fact.Kind, fact.Key, fact.Revision, fact.Status, fact.SourceMessageID, fact.ConfirmationBasis, fact.Value)
	}
	return 0
}

func cmdDaemon(args []string) int {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	dbPath := fs.String("db", defaultDB(), "database path")
	listenAddr := fs.String("listen", "127.0.0.1:0", "loopback HTTP/SSE API address (use 'none' to disable)")
	tokenFile := fs.String("token-file", "", "optional file path (0600) to write the generated Daemon API bearer token")
	budget := fs.String("budget", "0.05", "claude only: USD cap per Run")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	db, closeDB, err := openDB(ctx, *dbPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "workstave daemon: %v\n", err)
		return 1
	}
	defer closeDB()
	if _, err := recoverAtOwnerStart(ctx, db); err != nil {
		fmt.Fprintf(os.Stderr, "workstave daemon: runtime recovery: %v\n", err)
		return 1
	}
	var workers sync.WaitGroup
	var apiServer *daemonapi.Server
	activeRuns := runner.NewActiveRuns()
	apiErrCh := make(chan error, 1)
	stateDir := filepath.Dir(*dbPath)
	if *listenAddr != "" && *listenAddr != "none" {
		srv, err := daemonapi.New(db, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave daemon: create API server: %v\n", err)
			return 1
		}
		apiServer = srv
		srv.SetTaskCanceller(activeRuns.Cancel)
		ln, err := daemonapi.ListenLoopback(*listenAddr)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave daemon: %v\n", err)
			return 1
		}
		if *tokenFile != "" {
			if err := os.WriteFile(*tokenFile, []byte(srv.Token()+"\n"), 0o600); err != nil {
				_ = ln.Close()
				fmt.Fprintf(os.Stderr, "workstave daemon: write token file: %v\n", err)
				return 1
			}
			defer func() { _ = os.Remove(*tokenFile) }()
		}
		if err := daemonapi.WriteRuntimeInfo(stateDir, daemonapi.RuntimeInfo{
			URL:   "http://" + ln.Addr().String(),
			Token: srv.Token(),
			PID:   os.Getpid(),
		}); err != nil {
			_ = ln.Close()
			fmt.Fprintf(os.Stderr, "workstave daemon: write runtime discovery file: %v\n", err)
			return 1
		}
		defer func() { _ = daemonapi.RemoveRuntimeInfo(stateDir) }()
		workers.Add(1)
		go func() {
			defer workers.Done()
			if err := srv.Serve(ctx, ln); err != nil {
				apiErrCh <- err
			}
		}()
	}
	fmt.Println("daemon=ready")
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	var mu sync.Mutex
	activeWorks := make(map[string]bool)
	activeTasks := make(map[string]bool)
	harnessFactory := func(name string) (runner.Harness, error) {
		return makeHarness(name, *budget)
	}
	for {
		workIDs, err := db.PendingWorkIDs(ctx)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave daemon: list pending work: %v\n", err)
			return 1
		}
		for _, workID := range workIDs {
			mu.Lock()
			busy := activeWorks[workID]
			if !busy {
				activeWorks[workID] = true
			}
			mu.Unlock()
			if busy {
				continue
			}
			workers.Add(1)
			go func(workID string) {
				defer workers.Done()
				defer func() {
					mu.Lock()
					delete(activeWorks, workID)
					mu.Unlock()
				}()
				var onStream func(workflow.StreamReplyEvent)
				if apiServer != nil {
					onStream = func(ev workflow.StreamReplyEvent) {
						if ev.Activity != nil {
							apiServer.PublishLive(daemonapi.LiveEvent{
								EventType:      "live.console",
								WorkID:         ev.WorkID,
								ConversationID: ev.ConversationID,
								MessageID:      ev.MessageID,
								RunID:          ev.RunID,
								Role:           "main",
								Harness:        ev.Harness,
								Kind:           ev.Activity.Kind,
								Summary:        ev.Activity.Summary,
								Detail:         ev.Activity.Detail,
							})
							return
						}
						eventType := "live.delta"
						if ev.Done {
							eventType = "live.clear"
						}
						apiServer.PublishLive(daemonapi.LiveEvent{
							EventType:      eventType,
							WorkID:         ev.WorkID,
							ConversationID: ev.ConversationID,
							MessageID:      ev.MessageID,
							RunID:          ev.RunID,
							Role:           "main",
							Harness:        ev.Harness,
							Delta:          ev.Delta,
							Outcome:        ev.Outcome,
						})
					}
				}
				if err := workflow.ProcessPendingWithStream(ctx, db, workID, "", harnessFactory, onStream); err != nil && ctx.Err() == nil {
					fmt.Fprintf(os.Stderr, "workstave daemon: work=%s: %v\n", workID, err)
				}
			}(workID)
		}
		tasks, err := db.RunnableTasks(ctx, "")
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave daemon: list runnable tasks: %v\n", err)
			return 1
		}
		for _, task := range tasks {
			mu.Lock()
			busy := activeTasks[task.ID]
			if !busy {
				activeTasks[task.ID] = true
			}
			mu.Unlock()
			if busy {
				continue
			}
			workers.Add(1)
			go func(taskID string) {
				defer workers.Done()
				defer func() {
					mu.Lock()
					delete(activeTasks, taskID)
					mu.Unlock()
				}()
				taskCtx, cancelTask := context.WithCancel(ctx)
				unregister := activeRuns.Register(taskID, cancelTask)
				defer func() {
					unregister()
					cancelTask()
				}()
				var onWorkerActivity func(task store.Task, runID string, ev runner.ActivityEvent)
				if apiServer != nil {
					onWorkerActivity = func(task store.Task, runID string, ev runner.ActivityEvent) {
						apiServer.PublishLive(daemonapi.LiveEvent{
							EventType: "live.console",
							WorkID:    task.WorkID,
							TaskID:    task.ID,
							TaskTitle: task.Title,
							RunID:     runID,
							Role:      "worker",
							Harness:   task.Harness,
							Kind:      ev.Kind,
							Summary:   ev.Summary,
							Detail:    ev.Detail,
						})
					}
				}
				if _, err := workflow.RunTaskWithActivity(taskCtx, db, taskID, harnessFactory, onWorkerActivity); err != nil && taskCtx.Err() == nil {
					fmt.Fprintf(os.Stderr, "workstave daemon: task=%s: %v\n", taskID, err)
				}
			}(task.ID)
		}
		select {
		case err := <-apiErrCh:
			fmt.Fprintf(os.Stderr, "workstave daemon: API server: %v\n", err)
			stop()
			workers.Wait()
			return 1
		case <-ctx.Done():
			workers.Wait()
			return 0
		case <-ticker.C:
		}
	}
}
