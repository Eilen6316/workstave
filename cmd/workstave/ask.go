package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"time"

	"workstave/internal/daemonapi"
	"workstave/internal/lock"
	"workstave/internal/runner"
	"workstave/internal/store"
	"workstave/internal/workflow"
)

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
