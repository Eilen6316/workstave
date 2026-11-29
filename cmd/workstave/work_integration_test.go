package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"workstave/internal/outcome"
	"workstave/internal/procgroup"
	"workstave/internal/redact"
	"workstave/internal/store"
)

func buildWorkstaveCLI(t *testing.T) string {
	t.Helper()
	goTool := filepath.Join(runtime.GOROOT(), "bin", "go")
	if runtime.GOOS == "windows" {
		goTool += ".exe"
	}
	binary := filepath.Join(t.TempDir(), "workstave.exe")
	if output, err := exec.Command(goTool, "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v %s", err, redact.String(string(output)))
	}
	return binary
}

func startCLIDaemon(t *testing.T, ctx context.Context, binary, dbPath string, env []string) func() {
	t.Helper()
	daemon := exec.Command(binary, "daemon", "-db", dbPath)
	daemon.Env = env
	var daemonErrors bytes.Buffer
	daemon.Stderr = &daemonErrors
	stdout, err := daemon.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	procgroup.Configure(daemon)
	if err := daemon.Start(); err != nil {
		t.Fatal(err)
	}
	if err := procgroup.Attach(daemon.Process.Pid); err != nil {
		_ = daemon.Process.Kill()
		_ = daemon.Wait()
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- daemon.Wait() }()
	stopped := false
	stopDaemon := func() {
		if stopped {
			return
		}
		stopped = true
		select {
		case err := <-done:
			t.Errorf("Daemon exited before its owner stopped it: %v", err)
		default:
			if err := procgroup.Kill(daemon.Process.Pid); err != nil {
				t.Errorf("stop owned Daemon tree: %v", err)
			}
			<-done
		}
		procgroup.Release(daemon.Process.Pid)
		if daemonErrors.Len() != 0 {
			t.Logf("daemon_stderr=%s", redact.String(daemonErrors.String()))
		}
	}
	t.Cleanup(stopDaemon)
	ready := make(chan bool, 1)
	go func() {
		line, err := bufio.NewReader(stdout).ReadString('\n')
		ready <- err == nil && line == "daemon=ready\n"
	}()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("Daemon exited before its ready receipt")
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	return stopDaemon
}

// TestRealDaemonCLISharedWork runs the built CLI and an independently owned Daemon.
// Each subtest makes seven billable calls using the production Main path.
// Free-form fact values and replies in the test log require semantic review.
func TestRealDaemonCLISharedWork(t *testing.T) {
	if os.Getenv("WORKSTAVE_REAL_HARNESS") != "1" {
		t.Skip("set WORKSTAVE_REAL_HARNESS=1 to run the billable Daemon/CLI experiment")
	}
	binary := buildWorkstaveCLI(t)
	for _, harness := range []string{"claude", "codex"} {
		t.Run(harness+"/shared", func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
			defer cancel()
			dir := t.TempDir()
			dbPath := filepath.Join(dir, "workstave.db")
			env := os.Environ()
			if harness == "claude" {
				env = append(env, "ANTHROPIC_MODEL=claude-haiku-4-5-20251001")
			}
			cli := func(args ...string) string {
				t.Helper()
				cmd := exec.CommandContext(ctx, binary, append(args, "-db", dbPath)...)
				cmd.Env = env
				started := time.Now()
				output, err := cmd.CombinedOutput()
				if err != nil {
					t.Fatalf("CLI %s: %v %s", args[0], err, redact.String(string(output)))
				}
				t.Logf("command=%s elapsed_ms=%d", args[0], time.Since(started).Milliseconds())
				return redact.String(string(output))
			}
			cli("work", "create", "-id", "work-a", "-harness", harness, "-dir", dir)
			cli("conversation", "create", "-work", "work-a", "-id", "conversation-a")
			cli("conversation", "create", "-work", "work-a", "-id", "conversation-b")
			stopDaemon := startCLIDaemon(t, ctx, binary, dbPath, env)
			db, err := store.OpenControl(ctx, dbPath)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			waitRun := func(id string, terminal bool) store.MainRun {
				t.Helper()
				waitCtx, stop := context.WithTimeout(ctx, 2*time.Minute)
				defer stop()
				ticker := time.NewTicker(20 * time.Millisecond)
				defer ticker.Stop()
				for {
					run, found, err := db.MainRunForMessage(waitCtx, id)
					if err != nil {
						t.Fatal(err)
					}
					if found && (!terminal || run.Outcome.Valid) {
						return run
					}
					select {
					case <-waitCtx.Done():
						t.Fatalf("wait for %s terminal=%t: %v", id, terminal, waitCtx.Err())
					case <-ticker.C:
					}
				}
			}
			steps := []struct {
				id, conversation, body string
			}{
				{"requirement", "conversation-a", "Login authentication must use JWT."},
				{"recall-jwt", "conversation-b", "Which login authentication scheme is the current requirement?"},
				{"discussion", "conversation-b", "Would browser Cookie sessions be a better option? This is only a comparison for now."},
				{"change", "conversation-a", "Replace the current login authentication requirement with Cookie sessions."},
				{"recall-cookie", "conversation-b", "What is our final login authentication requirement now?"},
				{"correction", "conversation-a", "Correction: the final login authentication requirement is JWT after all."},
				{"recall-correction", "conversation-b", "What login authentication requirement should I follow after the correction?"},
			}
			var confirmed store.WorkFact
			var bindingID int64
			started := time.Now()
			for i, step := range steps {
				body := step.body
				var waitedOutput string
				if i > 0 {
					waitedOutput = cli("ask", "-wait", "-conversation", step.conversation, "-message", step.id, "-prompt", body)
				} else {
					cli("ask", "-conversation", step.conversation, "-message", step.id, "-prompt", body)
				}
				if i == 0 {
					if run := waitRun(step.id, false); run.Outcome.Valid {
						t.Fatal("Main finished before the concurrent control check")
					}
					cli("pause", "-work", "work-a")
					cli("ask", "-conversation", steps[1].conversation, "-message", steps[1].id, "-prompt", steps[1].body)
					cli("state", "-work", "work-a")
					cli("history", "-conversation", "conversation-a")
					if run := waitRun(step.id, false); run.Outcome.Valid {
						t.Fatal("Main finished before the query and control commands returned")
					}
				}
				run := waitRun(step.id, true)
				item, err := db.MailboxByMessage(ctx, step.id)
				if err != nil || run.Outcome.String != string(outcome.Completed) || item.Result != "completed" {
					t.Fatalf("step=%s outcome=%s result=%s detail=%s err=%v", step.id, run.Outcome.String, item.Result, item.ResultDetail, err)
				}
				var snapshot struct {
					Context        store.MainContext `json:"context"`
					SourceMessage  string            `json:"source_message_id"`
					ConversationID string            `json:"conversation_id"`
					CurrentInput   string            `json:"current_input"`
				}
				if err := json.Unmarshal([]byte(run.InputSnapshot), &snapshot); err != nil {
					t.Fatal(err)
				}
				if snapshot.SourceMessage != step.id || snapshot.ConversationID != step.conversation || snapshot.CurrentInput != body {
					t.Fatal("persisted input lost its source, Conversation or submitted text")
				}
				if step.id == "recall-jwt" && len(snapshot.Context.History) != 0 {
					t.Fatal("B received another Conversation's history")
				}
				facts, err := db.WorkFacts(ctx, run.WorkID)
				if err != nil {
					t.Fatal(err)
				}
				var current []store.WorkFact
				for _, fact := range facts {
					if fact.Kind == "requirement" && fact.Status == "confirmed" {
						current = append(current, fact)
					}
				}
				if len(current) != 1 {
					t.Fatalf("step=%s confirmed requirements=%+v", step.id, current)
				}
				if step.conversation == "conversation-a" {
					if current[0].SourceMessageID != step.id || current[0].ConfirmationBasis != "explicit_user_statement" {
						t.Fatalf("step=%s updated requirement lost its source or confirmation basis", step.id)
					}
					if i > 0 && (current[0].Key != confirmed.Key || current[0].Revision <= confirmed.Revision) {
						t.Fatalf("step=%s update lost its identity or version", step.id)
					}
					confirmed = current[0]
				} else if current[0] != confirmed {
					t.Fatalf("step=%s question or discussion changed the confirmed requirement", step.id)
				}
				reply, err := db.MessageByID(ctx, run.OutputMessageID)
				if err != nil || reply.ReplyTo != step.id || reply.ConversationID != step.conversation {
					t.Fatalf("step=%s reply ownership differs err=%v", step.id, err)
				}
				if i > 0 && (!strings.Contains(waitedOutput, "result=completed") || !strings.Contains(waitedOutput, reply.Body)) {
					t.Fatalf("step=%s ask -wait lost its persisted conclusion or reply: %s", step.id, waitedOutput)
				}
				binding, err := db.ActiveBinding(ctx, snapshot.Context.MainSessionID)
				if err != nil {
					t.Fatal(err)
				}
				if bindingID != 0 && bindingID != binding.ID {
					t.Fatal("ordinary message replaced the Main binding")
				}
				bindingID = binding.ID
				t.Logf("step=%s compiled_facts=%+v facts=%+v reply=%q", step.id, snapshot.Context.Facts, facts, redact.String(reply.Body))
				if i == 0 {
					queued, err := db.MailboxByMessage(ctx, steps[1].id)
					if err != nil || queued.State != "pending" {
						t.Fatalf("Pause allowed a new dispatch: queued=%+v err=%v", queued, err)
					}
					if _, found, err := db.MainRunForMessage(ctx, steps[1].id); err != nil || found {
						t.Fatalf("paused input obtained dispatch authorization: found=%t err=%v", found, err)
					}
					cli("unpause", "-work", "work-a")
				}
			}
			t.Logf("mode=shared context_copies=0 copied_characters=0 elapsed_ms=%d", time.Since(started).Milliseconds())
			stopDaemon()
			cli("recover")
			cli("state", "-work", "work-a")
			cli("history", "-conversation", "conversation-b")
			for _, step := range steps {
				run, found, err := db.MainRunForMessage(ctx, step.id)
				if err != nil || !found || run.Outcome.String != string(outcome.Completed) {
					t.Fatalf("recovery changed the observed terminal result: step=%s found=%t err=%v", step.id, found, err)
				}
			}
		})
	}
}
