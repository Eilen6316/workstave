package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"time"

	"workstave/internal/daemonapi"
	"workstave/internal/runner"
	"workstave/internal/store"
	"workstave/internal/workflow"
)

func cmdDaemon(args []string) int {
	fs := flag.NewFlagSet("daemon", flag.ContinueOnError)
	dbPath := fs.String("db", defaultDB(), "database path")
	listenAddr := fs.String("listen", "127.0.0.1:0", "loopback HTTP/SSE API address (use 'none' to disable)")
	tokenFile := fs.String("token-file", "", "optional file path (0600) to write the generated Daemon API bearer token")
	budget := fs.String("budget", "0.05", "claude only: USD cap per Run")
	maxWorkers := fs.Int("max-workers", 4, "global maximum concurrent Worker tasks across all Works (<=0 disables global cap)")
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
	activeTasksByWork := make(map[string]int)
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
		tasks, err := db.DispatchableTasks(ctx, "", *maxWorkers)
		if err != nil {
			fmt.Fprintf(os.Stderr, "workstave daemon: list dispatchable tasks: %v\n", err)
			return 1
		}
		for _, task := range tasks {
			work, workErr := db.Work(ctx, task.WorkID)
			if workErr != nil {
				continue
			}
			workCap := work.EffectiveMaxConcurrentWorkers()
			mu.Lock()
			busy := activeTasks[task.ID]
			atGlobalCap := *maxWorkers > 0 && len(activeTasks) >= *maxWorkers
			atWorkCap := activeTasksByWork[task.WorkID] >= workCap
			if !busy && !atGlobalCap && !atWorkCap {
				activeTasks[task.ID] = true
				activeTasksByWork[task.WorkID]++
			}
			mu.Unlock()
			if busy || atGlobalCap || atWorkCap {
				continue
			}
			workers.Add(1)
			go func(taskID, taskWorkID string) {
				defer workers.Done()
				defer func() {
					mu.Lock()
					delete(activeTasks, taskID)
					if activeTasksByWork[taskWorkID] > 1 {
						activeTasksByWork[taskWorkID]--
					} else {
						delete(activeTasksByWork, taskWorkID)
					}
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
				if finished, lookupErr := db.Task(context.WithoutCancel(ctx), taskID); lookupErr == nil && finished.CurrentRunID != "" && finished.SourceMessageID != "" {
					if _, _, notifyErr := workflow.NotifyMainOfTaskCompletion(context.WithoutCancel(ctx), db, finished.ID, finished.CurrentRunID); notifyErr != nil {
						fmt.Fprintf(os.Stderr, "workstave daemon: notify main for task=%s: %v\n", taskID, notifyErr)
					}
				}
			}(task.ID, task.WorkID)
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
