package runner

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/Eilen6316/workstave/internal/harness/claudecode"
	"github.com/Eilen6316/workstave/internal/harness/codex"
	"github.com/Eilen6316/workstave/internal/harness/pi"
	"github.com/Eilen6316/workstave/internal/outcome"
	"github.com/Eilen6316/workstave/internal/redact"
	"github.com/Eilen6316/workstave/internal/store"
)

// Claude adapts the Claude Code driver. It pre-assigns the session id before launch.
type Claude struct {
	MaxBudget string
	Model     string
}

func (Claude) Name() string { return "claude-code" }

func (Claude) NewNativeID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // documented to never return an error
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (c Claude) Execute(ctx context.Context, req Request, onAcknowledged func(string)) (Execution, error) {
	model := c.Model
	if req.Model != "" {
		model = req.Model
	}
	res, err := claudecode.Run(ctx, claudecode.Options{
		Dir: req.Dir, SessionID: req.NativeID, Resume: req.Resume, Prompt: req.Prompt,
		MaxBudget: c.MaxBudget, Model: model, JSONSchema: req.OutputSchema,
		AppendSystemPrompt: req.AppendSystemPrompt,
		IncludePartial:     req.OnTextDelta != nil,
		OnProcess:          req.OnProcess,
		OnEvent: func(ev claudecode.Event) {
			if ev.Type == "system" && ev.Subtype == "init" {
				onAcknowledged(ev.SessionID)
			}
			if req.OnTextDelta != nil && ev.TextDelta != "" {
				req.OnTextDelta(redact.String(ev.TextDelta))
			}
			if req.OnActivity != nil {
				for _, blk := range ev.Message.Content {
					switch blk.Type {
					case "tool_use":
						req.OnActivity(ActivityEvent{
							Kind:    "tool_start",
							Summary: truncateLive(blk.Name, 80),
							Detail:  truncateLive(redact.String(string(blk.Input)), 600),
						})
					case "tool_result":
						req.OnActivity(ActivityEvent{
							Kind:    "tool_end",
							Summary: "tool_result",
							Detail:  truncateLive(redact.String(string(blk.Content)), 800),
						})
					}
				}
			}
		},
	})
	var text string
	for _, ev := range res.Events {
		if ev.Type == "result" {
			text = ev.Result
		}
	}
	return Execution{
		Outcome: res.Outcome(),
		Text:    text,
		Usage: store.RunUsage{
			Reported:         res.Usage.Reported,
			Model:            res.Usage.Model,
			InputTokens:      res.Usage.InputTokens,
			OutputTokens:     res.Usage.OutputTokens,
			CacheReadTokens:  res.Usage.CacheReadTokens,
			CacheWriteTokens: res.Usage.CacheWriteTokens,
			HasCost:          res.Usage.HasCost,
			CostUSD:          res.Usage.CostUSD,
		},
	}, err
}

// Codex adapts the Codex exec driver. Codex reports its thread id only after creation.
type Codex struct {
	Model           string
	ConfigOverrides []string // passed via -c to override config.toml settings
}

func (Codex) Name() string { return "codex" }

func (Codex) NewNativeID() string { return "" }

func (c Codex) Execute(ctx context.Context, req Request, onAcknowledged func(string)) (Execution, error) {
	threadID := ""
	if req.Resume {
		threadID = req.NativeID
	}
	schemaPath := ""
	if req.OutputSchema != "" {
		schemaFile, err := os.CreateTemp("", "workstave-codex-schema-*.json")
		if err != nil {
			return Execution{}, fmt.Errorf("runner: create Codex output schema file: %w", err)
		}
		schemaPath = schemaFile.Name()
		if _, err := schemaFile.WriteString(req.OutputSchema); err != nil {
			closeErr := schemaFile.Close()
			removeErr := os.Remove(schemaPath)
			return Execution{}, errors.Join(fmt.Errorf("runner: write Codex output schema: %w", err), closeErr, removeErr)
		}
		if err := schemaFile.Close(); err != nil {
			removeErr := os.Remove(schemaPath)
			return Execution{}, errors.Join(fmt.Errorf("runner: close Codex output schema: %w", err), removeErr)
		}
	}
	model := c.Model
	if req.Model != "" {
		model = req.Model
	}
	var prevCodexText string
	res, err := codex.Run(ctx, codex.Options{
		Dir:              req.Dir,
		ThreadID:         threadID,
		Model:            model,
		ConfigOverrides:  c.ConfigOverrides,
		Prompt:           req.Prompt,
		OutputSchemaPath: schemaPath,
		OnProcess:        req.OnProcess,
		OnEvent: func(ev codex.Event) {
			if ev.Type == "thread.started" {
				onAcknowledged(ev.ThreadID)
			}
			if req.OnTextDelta != nil && (ev.ItemType == "agentMessage" || ev.ItemType == "agent_message") && ev.Text != "" {
				clean := redact.String(ev.Text)
				if len(clean) > len(prevCodexText) && clean[:len(prevCodexText)] == prevCodexText {
					req.OnTextDelta(clean[len(prevCodexText):])
					prevCodexText = clean
				} else if clean != prevCodexText {
					req.OnTextDelta(clean)
					prevCodexText = clean
				}
			}
			if req.OnActivity != nil {
				switch {
				case ev.Type == "item.started" && ev.ItemType == "command_execution":
					req.OnActivity(ActivityEvent{
						Kind:    "tool_start",
						Summary: "$ " + truncateLive(redact.String(ev.Command), 240),
					})
				case ev.Type == "item.completed" && ev.ItemType == "command_execution":
					summary := "command finished"
					if ev.ExitCode != nil {
						summary = fmt.Sprintf("exit %d", *ev.ExitCode)
					}
					req.OnActivity(ActivityEvent{
						Kind:    "tool_end",
						Summary: summary,
						Detail:  truncateLive(redact.String(ev.AggregatedOutput), 1000),
					})
				case ev.Type == "item.completed" && ev.ItemType == "reasoning" && ev.Text != "":
					req.OnActivity(ActivityEvent{
						Kind:    "thinking",
						Summary: truncateLive(redact.String(ev.Text), 320),
					})
				case ev.Type == "turn.failed":
					req.OnActivity(ActivityEvent{
						Kind:    "error",
						Summary: "turn failed",
					})
				}
			}
		},
	})
	if schemaPath != "" {
		if removeErr := os.Remove(schemaPath); removeErr != nil {
			err = errors.Join(err, fmt.Errorf("runner: remove Codex output schema file: %w", removeErr))
		}
	}
	var text string
	for _, ev := range res.Events {
		if (ev.ItemType == "agentMessage" || ev.ItemType == "agent_message") && ev.Text != "" {
			text = ev.Text
		}
	}
	execution := Execution{
		Outcome: res.Outcome(),
		Text:    text,
		Usage: store.RunUsage{
			Reported:         res.Usage.Reported,
			Model:            model,
			InputTokens:      res.Usage.InputTokens,
			OutputTokens:     res.Usage.OutputTokens,
			CacheReadTokens:  res.Usage.CacheReadTokens,
			CacheWriteTokens: res.Usage.CacheWriteTokens,
		},
	}
	if err != nil && res.Stderr != "" {
		err = fmt.Errorf("%w; codex stderr: %s", err, codex.Redact([]byte(res.Stderr)))
	} else if execution.Outcome == outcome.Failed {
		msg := res.FailMessage
		if msg == "" {
			msg = res.Stderr
		}
		if msg != "" {
			err = fmt.Errorf("codex turn failed: %s", codex.Redact([]byte(msg)))
		}
	}
	return execution, err
}

// Pi adapts the Pi CLI (`pi --mode json`). It pre-assigns a UUID session id before launch;
// `--session-id` creates the session if absent and resumes it when present in the same dir.
type Pi struct {
	Model   string
	NoTools bool
}

func (Pi) Name() string { return "pi" }

func (Pi) NewNativeID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b) // documented to never return an error
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (p Pi) Execute(ctx context.Context, req Request, onAcknowledged func(string)) (Execution, error) {
	model := p.Model
	if req.Model != "" {
		model = req.Model
	}
	res, err := pi.Run(ctx, pi.Options{
		Dir:                req.Dir,
		SessionID:          req.NativeID,
		Model:              model,
		AppendSystemPrompt: req.AppendSystemPrompt,
		Prompt:             req.Prompt,
		NoTools:            p.NoTools,
		OnProcess:          req.OnProcess,
		OnEvent: func(ev pi.Event) {
			if ev.Type == "session" && ev.ID != "" {
				onAcknowledged(ev.ID)
			}
			if req.OnTextDelta != nil && ev.TextDelta != "" {
				req.OnTextDelta(redact.String(ev.TextDelta))
			}
			if req.OnActivity != nil {
				switch ev.Type {
				case "tool_execution_start":
					req.OnActivity(ActivityEvent{
						Kind:    "tool_start",
						Summary: truncateLive(ev.ToolName, 80),
						Detail:  truncateLive(redact.String(string(ev.Args)), 600),
					})
				case "tool_execution_end":
					summary := ev.ToolName
					if ev.IsError {
						summary += " (error)"
					} else if ev.DurationMS > 0 {
						summary = fmt.Sprintf("%s (%dms)", summary, ev.DurationMS)
					}
					req.OnActivity(ActivityEvent{
						Kind:    "tool_end",
						Summary: truncateLive(summary, 120),
						Detail:  truncateLive(redact.String(string(ev.ToolResult)), 800),
					})
				}
			}
		},
	})
	execution := Execution{
		Outcome: res.Outcome(),
		Text:    res.FinalText(),
		Usage: store.RunUsage{
			Reported:         res.Usage.Reported,
			Model:            res.Usage.Model,
			InputTokens:      res.Usage.InputTokens,
			OutputTokens:     res.Usage.OutputTokens,
			CacheReadTokens:  res.Usage.CacheReadTokens,
			CacheWriteTokens: res.Usage.CacheWriteTokens,
			HasCost:          res.Usage.HasCost,
			CostUSD:          res.Usage.CostUSD,
		},
	}
	if err != nil && res.Stderr != "" {
		err = fmt.Errorf("%w; pi stderr: %s", err, redact.String(res.Stderr))
	} else if execution.Outcome == outcome.Failed {
		msg := res.FailMessage
		if msg == "" {
			msg = res.Stderr
		}
		if msg != "" {
			err = fmt.Errorf("pi run failed: %s", redact.String(msg))
		}
	}
	return execution, err
}

func truncateLive(s string, maxRunes int) string {
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return strings.TrimSpace(string(runes[:maxRunes])) + "…"
}
