package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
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
