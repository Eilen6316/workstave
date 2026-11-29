package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workstave/internal/outcome"
	"workstave/internal/store"
)

func TestHelperAskWaitClient(t *testing.T) {
	path := os.Getenv("WORKSTAVE_WAIT_CLIENT_DB")
	if path == "" {
		t.Skip("helper process for ask -wait")
	}
	args := []string{"-wait", "-db", path, "-conversation", "conversation-a", "-message", "waiting", "-prompt", "Please review the requirement."}
	if os.Getenv("WORKSTAVE_WAIT_CANCEL") == "1" {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go func() {
			var input [1]byte
			_, _ = os.Stdin.Read(input[:])
			cancel()
		}()
		os.Exit(cmdAskContext(ctx, args))
	}
	os.Exit(cmdAsk(args))
}

// The owner uses real SQLite and the OS directory lock. It supplies terminal records directly,
// so these tests exercise client waiting and result routing without calling a real Harness.
func TestAskWaitReturnsPersistedConclusion(t *testing.T) {
	for _, test := range []struct {
		name    string
		outcome outcome.Outcome
		result  string
		detail  string
		code    int
		cancel  bool
	}{
		{name: "completed", outcome: outcome.Completed, result: "completed"},
		{name: "processing failed", outcome: outcome.Completed, result: "failed", detail: "stale_work_state", code: 1},
		{name: "unknown", outcome: outcome.Unknown, result: "unknown", detail: "terminal_outcome_unobserved", code: 1},
		{name: "client interrupted", outcome: outcome.Completed, result: "completed", code: 130, cancel: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			ctx := context.Background()
			path := filepath.Join(t.TempDir(), "workstave.db")
			db, closeDB, err := openDB(ctx, path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(closeDB)
			if err := db.CreateWork(ctx, "work-a", "main-a"); err != nil {
				t.Fatal(err)
			}
			if err := db.CreateConversation(ctx, "conversation-a", "work-a"); err != nil {
				t.Fatal(err)
			}
			if err := db.CreateConversation(ctx, "conversation-b", "work-a"); err != nil {
				t.Fatal(err)
			}
			other, err := db.AcceptUserMessage(ctx, "other", "conversation-b", "Another Conversation's request.", nil)
			if err != nil {
				t.Fatal(err)
			}
			if _, found, err := db.ClaimNextMailbox(ctx, "work-a"); err != nil || !found {
				t.Fatalf("claim other message found=%t err=%v", found, err)
			}
			bindingID, err := db.BeginMainRun(ctx, store.MainRunStart{
				RunID: "run-other", OpID: other.OpID, WorkID: "work-a", MainSessionID: "main-a",
				ConversationID: "conversation-b", MailboxSequence: other.Sequence, SourceMessageID: other.MessageID,
				Harness: "codex", NativeID: "thread-main", IntentHash: "other-intent", InputSnapshot: `{}`,
			})
			if err != nil {
				t.Fatal(err)
			}
			if err := db.CompleteMainRun(ctx, "run-other", store.MainCompletion{
				ReplyID: "reply-other", Reply: "UNRELATED_REPLY", Result: "completed",
			}, outcome.Completed); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(os.Args[0], "-test.run=^TestHelperAskWaitClient$")
			cmd.Env = append(os.Environ(), "WORKSTAVE_WAIT_CLIENT_DB="+path)
			if test.cancel {
				cmd.Env = append(cmd.Env, "WORKSTAVE_WAIT_CANCEL=1")
			}
			stdin, err := cmd.StdinPipe()
			if err != nil {
				t.Fatal(err)
			}
			defer stdin.Close()
			var output bytes.Buffer
			cmd.Stdout = &output
			cmd.Stderr = &output
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() { done <- cmd.Wait() }()
			waited := false
			t.Cleanup(func() {
				if !waited {
					_ = cmd.Process.Kill()
					<-done
				}
			})
			deadline := time.Now().Add(10 * time.Second)
			var input store.MailboxItem
			for {
				select {
				case err := <-done:
					waited = true
					t.Fatalf("waiting client exited before the input was completed: %v %s", err, output.String())
				default:
				}
				input, err = db.MailboxByMessage(ctx, "waiting")
				if err == nil {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("client did not accept the input: %v", err)
				}
				time.Sleep(10 * time.Millisecond)
			}
			select {
			case err := <-done:
				waited = true
				t.Fatalf("accepted was treated as done: %v %s", err, output.String())
			case <-time.After(150 * time.Millisecond):
			}
			if _, found, err := db.ClaimNextMailbox(ctx, "work-a"); err != nil || !found {
				t.Fatalf("claim found=%t err=%v", found, err)
			}
			if _, err := db.BeginMainRun(ctx, store.MainRunStart{
				RunID: "run-waiting", OpID: input.OpID, WorkID: "work-a", MainSessionID: "main-a",
				ConversationID: "conversation-a", MailboxSequence: input.Sequence, SourceMessageID: input.MessageID,
				Harness: "codex", BindingID: bindingID, NativeID: "thread-main", IntentHash: "waiting-intent", InputSnapshot: `{}`,
			}); err != nil {
				t.Fatal(err)
			}
			if test.cancel {
				if _, err := stdin.Write([]byte{1}); err != nil {
					t.Fatal(err)
				}
				select {
				case <-done:
					waited = true
					if cmd.ProcessState.ExitCode() != 130 {
						t.Fatalf("interrupted wait exit=%d output=%s", cmd.ProcessState.ExitCode(), output.String())
					}
				case <-time.After(10 * time.Second):
					t.Fatal("interrupted client kept waiting")
				}
				run, found, err := db.MainRunForMessage(ctx, input.MessageID)
				if err != nil || !found || run.Outcome.Valid {
					t.Fatalf("client interruption changed owner Run: found=%t outcome=%+v err=%v", found, run.Outcome, err)
				}
			}
			if err := db.CompleteMainRun(ctx, "run-waiting", store.MainCompletion{
				ReplyID: "reply-waiting", Reply: "Reviewed requirement.", Result: test.result, ResultDetail: test.detail,
			}, test.outcome); err != nil {
				t.Fatal(err)
			}
			if test.cancel {
				run, found, err := db.MainRunForMessage(ctx, input.MessageID)
				if err != nil || !found || run.Outcome.String != "completed" {
					t.Fatalf("owner could not complete after client interruption: found=%t outcome=%+v err=%v", found, run.Outcome, err)
				}
				return
			}
			select {
			case err := <-done:
				waited = true
				if cmd.ProcessState.ExitCode() != test.code {
					t.Fatalf("exit=%d want=%d err=%v output=%s", cmd.ProcessState.ExitCode(), test.code, err, output.String())
				}
			case <-time.After(10 * time.Second):
				t.Fatal("client kept waiting after the processing conclusion was persisted")
			}
			if !strings.Contains(output.String(), fmt.Sprintf("message=waiting operation=%s state=", input.OpID)) ||
				!strings.Contains(output.String(), "result="+test.result) {
				t.Fatalf("client lost the persisted result: %s", output.String())
			}
			if test.code == 0 && !strings.Contains(output.String(), "Reviewed requirement.") {
				t.Fatalf("client lost the associated reply: %s", output.String())
			}
			if test.detail != "" && !strings.Contains(output.String(), "detail="+test.detail) {
				t.Fatalf("client lost the processing failure detail: %s", output.String())
			}
			if strings.Contains(output.String(), "UNRELATED_REPLY") {
				t.Fatalf("client printed another Conversation's reply: %s", output.String())
			}
			replay := exec.Command(os.Args[0], "-test.run=^TestHelperAskWaitClient$")
			replay.Env = cmd.Env
			replayedOutput, replayErr := replay.CombinedOutput()
			if replay.ProcessState.ExitCode() != test.code || !strings.Contains(string(replayedOutput), "operation="+input.OpID) {
				t.Fatalf("repeat wait lost existing identity or conclusion: %v %s", replayErr, replayedOutput)
			}
			run, found, err := db.MainRunForMessage(ctx, input.MessageID)
			if err != nil || !found || run.RunID != "run-waiting" {
				t.Fatalf("repeat wait changed the Main Run: run=%+v found=%t err=%v", run, found, err)
			}
		})
	}
}

func TestAskWaitRequiresIndependentOwner(t *testing.T) {
	path := filepath.Join(t.TempDir(), "workstave.db")
	if code := run([]string{"work", "create", "-id", "work-a", "-db", path}); code != 0 {
		t.Fatalf("create Work exit=%d", code)
	}
	if code := run([]string{"conversation", "create", "-id", "conversation-a", "-work", "work-a", "-db", path}); code != 0 {
		t.Fatalf("create Conversation exit=%d", code)
	}
	if code := cmdAsk([]string{"-wait", "-db", path, "-conversation", "conversation-a", "-message", "waiting", "-prompt", "Review this."}); code != 1 {
		t.Fatalf("wait without independent owner exit=%d, want 1", code)
	}
	db, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	messages, err := db.ConversationMessages(context.Background(), "conversation-a")
	if err != nil || len(messages) != 0 {
		t.Fatalf("wait without owner accepted an input: messages=%+v err=%v", messages, err)
	}
}
