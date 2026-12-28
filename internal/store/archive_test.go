package store

import (
	"context"
	"errors"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestConversationArchiveAndDeleteProvenanceGuard(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-1", "main-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-fact", "work-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-empty", "work-1"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-chat", "work-1"); err != nil {
		t.Fatal(err)
	}

	// Seed a confirmed fact sourced from conv-fact.
	item, err := db.AcceptUserMessage(ctx, "m-fact", "conv-fact", "Use JWT.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-1"); err != nil || !found {
		t.Fatalf("claim found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "r-fact", OpID: item.OpID, WorkID: "work-1", MainSessionID: "main-1",
		ConversationID: "conv-fact", MailboxSequence: item.Sequence, SourceMessageID: item.MessageID,
		Harness: "codex", NativeID: "th-1", IntentHash: "h1", InputSnapshot: `{"context":{"WorkID":"work-1","Revision":0}}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "r-fact", MainCompletion{
		ReplyID: "rep-fact", Reply: "Recorded JWT.", Result: "completed",
		Changes: []WorkChange{{Kind: "requirement", Key: "auth_method", Value: "JWT", Status: "confirmed", Basis: "explicit_user_statement", Evidence: "Use JWT."}},
	}, outcome.Completed); err != nil {
		t.Fatal(err)
	}

	// Option A: hard deleting conv-fact MUST fail with ErrConversationReferencedByFacts!
	err = db.DeleteConversation(ctx, "conv-fact")
	if !errors.Is(err, ErrConversationReferencedByFacts) {
		t.Fatalf("DeleteConversation(conv-fact) err=%v, want ErrConversationReferencedByFacts", err)
	}

	// Archiving conv-fact succeeds, hides it from default list, preserves fact, blocks new messages.
	archived, err := db.SetConversationArchived(ctx, "conv-fact", true)
	if err != nil || archived.ArchivedAt == 0 {
		t.Fatalf("SetConversationArchived=%+v err=%v", archived, err)
	}
	if _, err := db.AcceptUserMessage(ctx, "m-blocked", "conv-fact", "Should reject.", nil); err == nil {
		t.Fatal("AcceptUserMessage succeeded on archived Conversation")
	}
	activeList, err := db.ConversationsForWork(ctx, "work-1")
	if err != nil || len(activeList) != 2 {
		t.Fatalf("active conversations=%+v err=%v, want 2", activeList, err)
	}
	allList, err := db.ConversationsForWorkList(ctx, "work-1", true)
	if err != nil || len(allList) != 3 {
		t.Fatalf("all conversations=%+v err=%v, want 3", allList, err)
	}
	facts, err := db.WorkFacts(ctx, "work-1")
	if err != nil || len(facts) != 1 || facts[0].Value != "JWT" {
		t.Fatalf("archived conversation fact lost: %+v err=%v", facts, err)
	}

	// Unarchive restores it cleanly.
	restored, err := db.SetConversationArchived(ctx, "conv-fact", false)
	if err != nil || restored.ArchivedAt != 0 {
		t.Fatalf("unarchive=%+v err=%v", restored, err)
	}

	// Empty conversation deletes cleanly.
	if err := db.DeleteConversation(ctx, "conv-empty"); err != nil {
		t.Fatalf("DeleteConversation(conv-empty): %v", err)
	}

	// Ordinary completed chat without WorkFact references deletes cleanly.
	chatItem, err := db.AcceptUserMessage(ctx, "m-chat", "conv-chat", "Just saying hi.", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, found, err := db.ClaimNextMailbox(ctx, "work-1"); err != nil || !found {
		t.Fatalf("claim chat found=%t err=%v", found, err)
	}
	if _, err := db.BeginMainRun(ctx, MainRunStart{
		RunID: "r-chat", OpID: chatItem.OpID, WorkID: "work-1", MainSessionID: "main-1",
		ConversationID: "conv-chat", MailboxSequence: chatItem.Sequence, SourceMessageID: chatItem.MessageID,
		Harness: "codex", BindingID: 1, NativeID: "th-1", IntentHash: "h2", InputSnapshot: `{"context":{"WorkID":"work-1","Revision":1}}`,
	}); err != nil {
		t.Fatal(err)
	}
	if err := db.CompleteMainRun(ctx, "r-chat", MainCompletion{ReplyID: "rep-chat", Reply: "Hi!", Result: "completed"}, outcome.Completed); err != nil {
		t.Fatal(err)
	}
	if err := db.DeleteConversation(ctx, "conv-chat"); err != nil {
		t.Fatalf("DeleteConversation(conv-chat): %v", err)
	}
}

func TestWorkArchiveAndDeleteSafetyGuards(t *testing.T) {
	ctx := context.Background()
	db := openTemp(t)
	if err := db.CreateWork(ctx, "work-del", "main-del"); err != nil {
		t.Fatal(err)
	}
	if err := db.CreateConversation(ctx, "conv-1", "work-del"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := db.CreateTask(ctx, TaskSpec{
		ID: "t-run", WorkID: "work-del", OpID: "op-t-run", Title: "Running", Goal: "Do work",
		Harness: "codex", WorkerSessionID: "w-run", ControllerEpoch: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := db.BeginTaskRun(ctx, TaskRunStart{
		TaskID: "t-run", RunID: "r-run", OpID: "op-r-run", Harness: "codex",
		WorkingDir: "/repo", NativeID: "th-run", IntentHash: "hr",
	}); err != nil {
		t.Fatal(err)
	}

	// Active running task blocks BOTH archive and delete.
	if _, err := db.SetWorkArchived(ctx, "work-del", true); err == nil {
		t.Fatal("SetWorkArchived succeeded while a Task Run was active")
	}
	if err := db.DeleteWork(ctx, "work-del"); err == nil {
		t.Fatal("DeleteWork succeeded while a Task Run was active")
	}

	// Finish the run -> now archive, unarchive, and delete all work cleanly!
	if err := db.CompleteTaskRun(ctx, "t-run", "r-run", outcome.Completed, "Done."); err != nil {
		t.Fatal(err)
	}
	arch, err := db.SetWorkArchived(ctx, "work-del", true)
	if err != nil || arch.ArchivedAt == 0 {
		t.Fatalf("SetWorkArchived=%+v err=%v", arch, err)
	}
	if works, err := db.Works(ctx); err != nil || len(works) != 0 {
		t.Fatalf("active works=%+v err=%v, want 0", works, err)
	}
	if allWorks, err := db.WorksList(ctx, true); err != nil || len(allWorks) != 1 {
		t.Fatalf("all works=%+v err=%v, want 1", allWorks, err)
	}
	if _, err := db.AcceptUserMessage(ctx, "m-arch", "conv-1", "Blocked.", nil); err == nil {
		t.Fatal("AcceptUserMessage succeeded on archived Work")
	}
	if err := db.DeleteWork(ctx, "work-del"); err != nil {
		t.Fatalf("DeleteWork failed on idle Work: %v", err)
	}
	if allWorks, err := db.WorksList(ctx, true); err != nil || len(allWorks) != 0 {
		t.Fatalf("deleted Work still present: %+v err=%v", allWorks, err)
	}
}
