package pi

import "github.com/Eilen6316/workstave/internal/outcome"

// Outcome classifies a Pi JSON-mode invocation from its observed wire events only.
// Exit codes are not trusted: Pi documents that a failed or aborted assistant response in
// JSON mode does not by itself produce a nonzero exit status, while a killed run produces no
// agent_settled terminal event at all.
//
// Rules:
//   - No agent_settled event -> Unknown.
//   - agent_settled with aborted=true -> Failed.
//   - Any final assistant message_end with stopReason error/aborted/length, or an
//     auto_retry_end with success=false -> Failed.
//   - Otherwise -> Completed.
func (r Result) Outcome() outcome.Outcome {
	settled := false
	aborted := false
	failed := false
	for _, ev := range r.Events {
		switch ev.Type {
		case "message_end":
			if ev.Message.Role == "assistant" {
				switch ev.Message.StopReason {
				case "error", "aborted", "length":
					failed = true
				case "stop", "toolUse":
					// A later successful assistant message supersedes an earlier retried error.
					failed = false
				}
			}
		case "auto_retry_end":
			if !ev.Success {
				failed = true
			}
		case "agent_settled":
			settled = true
			if ev.Aborted {
				aborted = true
			}
		}
	}
	if !settled {
		return outcome.Unknown
	}
	if aborted || failed {
		return outcome.Failed
	}
	return outcome.Completed
}
