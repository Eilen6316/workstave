package pi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestMain(m *testing.M) {
	if mode := os.Getenv("WORKSTAVE_FAKE_PI_MODE"); mode != "" {
		runFakePiCLI(mode)
		return
	}
	os.Exit(m.Run())
}

func runFakePiCLI(mode string) {
	stdinBytes, _ := io.ReadAll(os.Stdin)
	sessionID := "session-default"
	for i, arg := range os.Args {
		if arg == "--session-id" && i+1 < len(os.Args) {
			sessionID = os.Args[i+1]
		}
	}
	fmt.Printf(`{"type":"session","version":3,"id":%q,"cwd":"."}`+"\n", sessionID)
	if mode == "no-settled" {
		os.Exit(0)
	}
	reply := fmt.Sprintf("received:%s secret:sk-fake1234567890", strings.TrimSpace(string(stdinBytes)))
	msg := map[string]any{
		"type": "message_end",
		"message": map[string]any{
			"role":       "assistant",
			"stopReason": "stop",
			"content":    []map[string]string{{"type": "text", "text": reply}},
		},
	}
	raw, _ := json.Marshal(msg)
	fmt.Println(string(raw))
	fmt.Println(`{"type":"agent_settled","aborted":false}`)
	os.Exit(0)
}

func TestBuildArgsPreservesSessionModelAndAppendPrompt(t *testing.T) {
	args := buildArgs(Options{
		SessionID:          "sess-123",
		Model:              "anthropic/claude-haiku",
		AppendSystemPrompt: "Return JSON only.",
		NoTools:            true,
	})
	joined := strings.Join(args, " ")
	for _, want := range []string{"--mode json", "--session-id sess-123", "--model anthropic/claude-haiku", "--append-system-prompt Return JSON only.", "--no-tools"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("buildArgs missing %q: %v", want, args)
		}
	}
}

func TestRunParsesSessionHeaderMultilineStdinAndRedactsOutput(t *testing.T) {
	t.Setenv("WORKSTAVE_FAKE_PI_MODE", "ok")
	var ackID string
	var gotPID int
	res, err := Run(context.Background(), Options{
		Bin:       os.Args[0],
		Dir:       t.TempDir(),
		SessionID: "pi-session-1",
		Prompt:    "line-one\nline-two\nline-three",
		OnProcess: func(pid int) { gotPID = pid },
		OnEvent: func(ev Event) {
			if ev.Type == "session" {
				ackID = ev.ID
			}
		},
	})
	if err != nil {
		t.Fatalf("Run err=%v", err)
	}
	if gotPID <= 0 || ackID != "pi-session-1" {
		t.Fatalf("pid=%d ackID=%q", gotPID, ackID)
	}
	if res.Outcome() != outcome.Completed {
		t.Fatalf("outcome=%q, want completed", res.Outcome())
	}
	text := res.FinalText()
	if !strings.Contains(text, "line-one\nline-two\nline-three") {
		t.Fatalf("multiline stdin lost: %q", text)
	}
	if strings.Contains(text, "fake1234567890") || !strings.Contains(text, "sk-<redacted>") {
		t.Fatalf("secret not redacted in pi output: %q", text)
	}
}

func TestRunWithoutAgentSettledIsUnknownEvenOnZeroExit(t *testing.T) {
	t.Setenv("WORKSTAVE_FAKE_PI_MODE", "no-settled")
	res, err := Run(context.Background(), Options{
		Bin:       os.Args[0],
		Dir:       t.TempDir(),
		SessionID: "pi-session-2",
		Prompt:    "hello",
	})
	if err != nil {
		t.Fatalf("Run err=%v", err)
	}
	if res.ExitCode != 0 || res.Outcome() != outcome.Unknown {
		t.Fatalf("exit=%d outcome=%q, want exit=0 outcome=unknown", res.ExitCode, res.Outcome())
	}
}
