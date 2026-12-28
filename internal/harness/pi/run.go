// Package pi drives the Pi CLI (`pi --mode json`) and reports what was observed on the wire.
// It uses strict LF JSONL framing and classifies outcomes from terminal events only, never exit codes.
package pi

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/Eilen6316/workstave/internal/procgroup"
	"github.com/Eilen6316/workstave/internal/redact"
)

// ContentBlock represents one block inside a Pi assistant message_end content array.
type ContentBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// WireUsage mirrors Pi's message usage object from JSON mode events.
type WireUsage struct {
	Input      int64 `json:"input"`
	Output     int64 `json:"output"`
	CacheRead  int64 `json:"cacheRead"`
	CacheWrite int64 `json:"cacheWrite"`
	Cost       *struct {
		Total *float64 `json:"total"`
	} `json:"cost"`
}

// Usage aggregates reported token and cost metrics across assistant messages in one Pi Run.
type Usage struct {
	Reported         bool
	Model            string
	InputTokens      int64
	OutputTokens     int64
	CacheReadTokens  int64
	CacheWriteTokens int64
	HasCost          bool
	CostUSD          float64
}

// AssistantMessage holds the authoritative message fields from message_end events.
type AssistantMessage struct {
	Role         string          `json:"role"`
	Model        string          `json:"model"`
	StopReason   string          `json:"stopReason"`
	ErrorMessage string          `json:"errorMessage"`
	Usage        *WireUsage      `json:"usage"`
	RawContent   json.RawMessage `json:"content"`
}

// Text concatenates all text content blocks from the message.
func (m AssistantMessage) Text() string {
	if len(m.RawContent) == 0 {
		return ""
	}
	var plain string
	if json.Unmarshal(m.RawContent, &plain) == nil {
		return plain
	}
	var blocks []ContentBlock
	if json.Unmarshal(m.RawContent, &blocks) != nil {
		return ""
	}
	var b strings.Builder
	for _, blk := range blocks {
		if blk.Type == "text" {
			b.WriteString(blk.Text)
		}
	}
	return b.String()
}

// Event is one LF-delimited JSONL record from `pi --mode json`. Raw holds redacted bytes.
type Event struct {
	Type                  string          `json:"type"`
	ID                    string          `json:"id"`         // populated on type=="session"
	Cwd                   string          `json:"cwd"`        // populated on type=="session"
	Aborted               bool            `json:"aborted"`    // populated on type=="agent_settled"
	Success               bool            `json:"success"`    // populated on type=="auto_retry_end"
	FinalError            string          `json:"finalError"` // populated on type=="auto_retry_end"
	ToolName              string          `json:"toolName"`   // populated on tool_execution_*
	Args                  json.RawMessage `json:"args"`       // populated on tool_execution_*
	IsError               bool            `json:"isError"`    // populated on tool_execution_end
	DurationMS            int64           `json:"durationMs"` // populated on tool_execution_end
	ToolResult            json.RawMessage `json:"result"`     // populated on tool_execution_end
	Usage                 *WireUsage      `json:"usage"`      // populated on type=="message_update"
	AssistantMessageEvent *struct {
		Type  string `json:"type"`
		Delta string `json:"delta"`
	} `json:"assistantMessageEvent"` // populated on type=="message_update"
	Message   AssistantMessage `json:"message"` // populated on type=="message_end"
	TextDelta string           `json:"-"`
	Raw       json.RawMessage  `json:"-"`
}

// Options describes one `pi --mode json` invocation. User provider, credentials, extensions,
// and MCP configuration are preserved without overrides.
type Options struct {
	Bin                string // executable name or path; defaults to "pi"
	Dir                string // working directory (also scopes Pi session storage)
	SessionID          string // pre-assigned or existing session ID passed to --session-id
	Model              string // optional model pattern for --model
	AppendSystemPrompt string // optional text appended via --append-system-prompt
	Prompt             string // sent via piped stdin so multiline prompts survive Windows .cmd shims
	NoTools            bool   // when true, passes --no-tools
	OnEvent            func(Event)
	OnProcess          func(pid int)
}

// Result records what one Pi invocation actually produced on stdout and stderr.
type Result struct {
	Events      []Event
	ExitCode    int
	Stderr      string
	FailMessage string
	Usage       Usage
}

// FinalText returns the text of the last assistant message_end event observed.
func (r Result) FinalText() string {
	var text string
	for _, ev := range r.Events {
		if ev.Type == "message_end" && ev.Message.Role == "assistant" {
			if t := ev.Message.Text(); t != "" {
				text = t
			}
		}
	}
	return text
}

func buildArgs(o Options) []string {
	args := []string{"--mode", "json"}
	if o.SessionID != "" {
		args = append(args, "--session-id", o.SessionID)
	}
	if o.Model != "" {
		args = append(args, "--model", o.Model)
	}
	if o.AppendSystemPrompt != "" {
		args = append(args, "--append-system-prompt", o.AppendSystemPrompt)
	}
	if o.NoTools {
		args = append(args, "--no-tools")
	}
	return args
}

// Run starts `pi --mode json`, pipes Prompt via stdin, reads LF-delimited JSONL records until
// stdout closes, and waits for the process tree.
func Run(ctx context.Context, o Options) (Result, error) {
	bin := o.Bin
	if bin == "" {
		bin = "pi"
	}
	cmd := exec.CommandContext(ctx, bin, buildArgs(o)...)
	cmd.Dir = o.Dir
	procgroup.Configure(cmd)
	cmd.Cancel = func() error { return procgroup.Kill(cmd.Process.Pid) }
	cmd.Stdin = strings.NewReader(o.Prompt)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		return Result{}, fmt.Errorf("pi: stdout pipe: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return Result{}, fmt.Errorf("pi: start %q: %w", bin, err)
	}
	if err := procgroup.Attach(cmd.Process.Pid); err != nil {
		_ = procgroup.Kill(cmd.Process.Pid)
		_ = cmd.Wait()
		return Result{}, fmt.Errorf("pi: contain process tree: %w", err)
	}
	defer procgroup.Release(cmd.Process.Pid)
	if o.OnProcess != nil {
		o.OnProcess(cmd.Process.Pid)
	}

	var res Result
	var parseErrs []error
	var lastUpdateUsage *WireUsage
	// Pi docs specify strict LF record framing (strip optional trailing CR).
	reader := bufio.NewReaderSize(out, 64*1024)
	lineNo := 0
	for {
		rawLine, readErr := reader.ReadBytes('\n')
		if len(rawLine) > 0 {
			line := bytes.TrimSuffix(rawLine, []byte{'\n'})
			line = bytes.TrimSuffix(line, []byte{'\r'})
			if len(bytes.TrimSpace(line)) > 0 {
				lineNo++
				redacted := redact.Bytes(append([]byte(nil), line...))
				var ev Event
				if err := json.Unmarshal(redacted, &ev); err != nil {
					parseErrs = append(parseErrs, fmt.Errorf("pi: line %d: %w", lineNo, err))
				} else {
					ev.Raw = redacted
					if ev.Type == "message_update" && ev.AssistantMessageEvent != nil &&
						ev.AssistantMessageEvent.Type == "text_delta" {
						ev.TextDelta = ev.AssistantMessageEvent.Delta
					}
					res.Events = append(res.Events, ev)
					if ev.Type == "message_update" && ev.Usage != nil {
						lastUpdateUsage = ev.Usage
					} else if ev.Type == "message_end" && ev.Message.Role == "assistant" {
						if ev.Message.ErrorMessage != "" {
							res.FailMessage = ev.Message.ErrorMessage
						}
						if ev.Message.Model != "" {
							res.Usage.Model = ev.Message.Model
						}
						u := ev.Message.Usage
						if u == nil {
							u = lastUpdateUsage
						}
						lastUpdateUsage = nil
						if u != nil && (u.Input > 0 || u.Output > 0 || u.CacheRead > 0 || u.CacheWrite > 0) {
							res.Usage.Reported = true
							res.Usage.InputTokens += u.Input
							res.Usage.OutputTokens += u.Output
							res.Usage.CacheReadTokens += u.CacheRead
							res.Usage.CacheWriteTokens += u.CacheWrite
							if u.Cost != nil && u.Cost.Total != nil && *u.Cost.Total > 0 {
								res.Usage.HasCost = true
								res.Usage.CostUSD += *u.Cost.Total
							}
						}
					} else if ev.Type == "auto_retry_end" && !ev.Success && ev.FinalError != "" {
						res.FailMessage = ev.FinalError
					}
					if o.OnEvent != nil {
						o.OnEvent(ev)
					}
				}
			}
		}
		if readErr != nil {
			if !errors.Is(readErr, io.EOF) {
				parseErrs = append(parseErrs, fmt.Errorf("pi: read stdout: %w", readErr))
			}
			break
		}
	}

	waitErr := cmd.Wait()
	res.Stderr = redact.String(stderr.String())
	var exitErr *exec.ExitError
	switch {
	case waitErr == nil:
	case errors.As(waitErr, &exitErr):
		res.ExitCode = exitErr.ExitCode()
	default:
		return res, fmt.Errorf("pi: wait: %w", waitErr)
	}
	return res, errors.Join(parseErrs...)
}
