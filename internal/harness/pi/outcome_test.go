package pi

import (
	"testing"

	"github.com/Eilen6316/workstave/internal/outcome"
)

func TestOutcomeFromTerminalEventsOnly(t *testing.T) {
	tests := []struct {
		name   string
		events []Event
		exit   int
		want   outcome.Outcome
	}{
		{
			name:   "no agent_settled is unknown even with exit 0",
			events: []Event{{Type: "session", ID: "s1"}, {Type: "agent_end"}},
			exit:   0,
			want:   outcome.Unknown,
		},
		{
			name: "settled with normal assistant stop is completed",
			events: []Event{
				{Type: "session", ID: "s1"},
				{Type: "message_end", Message: AssistantMessage{Role: "assistant", StopReason: "stop"}},
				{Type: "agent_settled", Aborted: false},
			},
			want: outcome.Completed,
		},
		{
			name: "settled with aborted true is failed",
			events: []Event{
				{Type: "session", ID: "s1"},
				{Type: "agent_settled", Aborted: true},
			},
			want: outcome.Failed,
		},
		{
			name: "settled with assistant error stopReason is failed even with exit 0",
			events: []Event{
				{Type: "session", ID: "s1"},
				{Type: "message_end", Message: AssistantMessage{Role: "assistant", StopReason: "error", ErrorMessage: "provider error"}},
				{Type: "agent_settled", Aborted: false},
			},
			exit: 0,
			want: outcome.Failed,
		},
		{
			name: "settled with length stopReason is failed",
			events: []Event{
				{Type: "session", ID: "s1"},
				{Type: "message_end", Message: AssistantMessage{Role: "assistant", StopReason: "length"}},
				{Type: "agent_settled", Aborted: false},
			},
			want: outcome.Failed,
		},
		{
			name: "retried error followed by clean stop and settled is completed",
			events: []Event{
				{Type: "session", ID: "s1"},
				{Type: "message_end", Message: AssistantMessage{Role: "assistant", StopReason: "error"}},
				{Type: "auto_retry_end", Success: true},
				{Type: "message_end", Message: AssistantMessage{Role: "assistant", StopReason: "stop"}},
				{Type: "agent_settled", Aborted: false},
			},
			want: outcome.Completed,
		},
		{
			name: "auto_retry_end failure is failed",
			events: []Event{
				{Type: "session", ID: "s1"},
				{Type: "auto_retry_end", Success: false, FinalError: "overloaded"},
				{Type: "agent_settled", Aborted: false},
			},
			want: outcome.Failed,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := Result{Events: tc.events, ExitCode: tc.exit}
			if got := res.Outcome(); got != tc.want {
				t.Fatalf("Outcome() = %q, want %q", got, tc.want)
			}
		})
	}
}
