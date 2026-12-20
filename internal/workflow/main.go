// Package workflow connects persisted Conversation input to the Work's logical Main session.
package workflow

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"workstave/internal/runner"
	"workstave/internal/store"
)

var factLine = regexp.MustCompile(`(?im)^\s*(Confirmed|Candidate)\s+(requirement|decision)\s+([a-zA-Z][a-zA-Z0-9_.-]{0,63})\s*:\s*(\S.*)$`)

type inputSnapshot struct {
	Context        store.MainContext `json:"context"`
	SourceMessage  string            `json:"source_message_id"`
	SourceKind     string            `json:"source_kind,omitempty"`
	ConversationID string            `json:"conversation_id"`
	CurrentInput   string            `json:"current_input"`
}

type structuredChange struct {
	Kind     string                `json:"kind"`
	Key      string                `json:"key"`
	Value    string                `json:"value"`
	Status   string                `json:"status"`
	Basis    string                `json:"basis"`
	Evidence string                `json:"evidence"`
	Target   *store.WorkFactTarget `json:"target"`
}

type structuredReply struct {
	Reply             string                         `json:"reply"`
	ConversationTitle string                         `json:"conversation_title,omitempty"`
	Changes           []structuredChange             `json:"changes"`
	InputAssessment   string                         `json:"input_assessment"`
	Delegations       []store.TaskDelegationProposal `json:"delegations,omitempty"`
	TaskActions       []store.TaskActionProposal     `json:"task_actions,omitempty"`
}

// ConfirmedFacts parses an explicit fixture format for deterministic tests. Accept does not
// call it for ordinary user messages.
func ConfirmedFacts(body string) []store.FactProposal {
	matches := factLine.FindAllStringSubmatch(body, -1)
	proposals := make([]store.FactProposal, 0, len(matches))
	seen := make(map[string]bool)
	for _, match := range matches {
		kind := strings.ToLower(match[2])
		status := "candidate"
		if strings.EqualFold(match[1], "confirmed") {
			status = "confirmed"
		}
		key := kind + ":" + match[3]
		if seen[key] {
			continue
		}
		seen[key] = true
		proposals = append(proposals, store.FactProposal{Kind: kind, Key: match[3], Value: strings.TrimSpace(match[4]), Status: status})
	}
	return proposals
}

// Accept records one independently identified Conversation message and its Mailbox entry.
func Accept(ctx context.Context, db *store.DB, messageID, conversationID, body string) (store.MailboxItem, error) {
	return db.AcceptUserMessage(ctx, messageID, conversationID, body, nil)
}

// AcceptCrossHarnessExperiment explicitly records an input that requests a Main Harness rebuild.
func AcceptCrossHarnessExperiment(ctx context.Context, db *store.DB, messageID, conversationID, harness, body string) (store.MailboxItem, error) {
	return db.AcceptHarnessExperiment(ctx, messageID, conversationID, harness, body)
}

// StreamReplyEvent is an ephemeral incremental reply chunk for one in-flight Main Run (C4.4).
// It is never persisted; callers must replace or mark partial content once a terminal outcome commits.
type StreamReplyEvent struct {
	WorkID         string
	ConversationID string
	MessageID      string
	RunID          string
	Harness        string
	Delta          string
	Activity       *runner.ActivityEvent
	Done           bool
	Outcome        string // populated when Done==true: completed, failed, unknown
}

// ProcessPending handles queued inputs in Work sequence order. It stops on an unknown Run so
// the next input cannot be blindly applied to an unresolved Main execution.
func ProcessPending(ctx context.Context, db *store.DB, workID, workingDir string, harness func(name string) (runner.Harness, error)) error {
	return ProcessPendingWithStream(ctx, db, workID, workingDir, harness, nil)
}

// ProcessPendingWithStream is ProcessPending with an optional ephemeral streaming callback
// for incremental Main reply text (C4.4).
func ProcessPendingWithStream(ctx context.Context, db *store.DB, workID, workingDir string, harness func(name string) (runner.Harness, error), onStream func(StreamReplyEvent)) error {
	work, err := db.Work(ctx, workID)
	if err != nil {
		return err
	}
	if work.WorkingDir != "" {
		workingDir = work.WorkingDir
	}
	for {
		item, found, err := db.ClaimNextMailbox(ctx, workID)
		if err != nil || !found {
			return err
		}
		state, err := db.MainContext(ctx, workID, item.ConversationID, item.Sequence)
		if err != nil {
			return errorsReturnPending(ctx, db, item.Sequence, err)
		}
		snapshot := inputSnapshot{
			Context: state, SourceMessage: item.MessageID, SourceKind: item.SourceKind, ConversationID: item.ConversationID, CurrentInput: item.Body,
		}
		encoded, err := json.Marshal(snapshot)
		if err != nil {
			return errorsReturnPending(ctx, db, item.Sequence, fmt.Errorf("workflow: encode Main input: %w", err))
		}
		h, err := harness(item.Harness)
		if err != nil {
			return errorsReturnPending(ctx, db, item.Sequence, err)
		}
		runID, err := newID("r-")
		if err != nil {
			return errorsReturnPending(ctx, db, item.Sequence, err)
		}
		prompt := compilePrompt(snapshot)
		outputSchema := ""
		appendSystemPrompt := ""
		if item.Harness == "codex" {
			outputSchema = mainOutputSchema
		} else if item.Harness == "claude-code" || item.Harness == "pi" {
			// Supply the Main output constraints through appended system prompt.
			appendSystemPrompt = mainAppendPrompt
		}
		var deltaFn func(string)
		var activityFn func(runner.ActivityEvent)
		if onStream != nil {
			var extractor ReplyStreamExtractor
			deltaFn = func(chunk string) {
				if text := extractor.Feed(chunk); text != "" {
					onStream(StreamReplyEvent{
						WorkID:         workID,
						ConversationID: item.ConversationID,
						MessageID:      item.MessageID,
						RunID:          runID,
						Harness:        item.Harness,
						Delta:          text,
					})
				}
			}
			activityFn = func(act runner.ActivityEvent) {
				copyAct := act
				onStream(StreamReplyEvent{
					WorkID:         workID,
					ConversationID: item.ConversationID,
					MessageID:      item.MessageID,
					RunID:          runID,
					Harness:        item.Harness,
					Activity:       &copyAct,
				})
			}
		}
		execRes, err := runner.ProcessMainMessage(ctx, db, h, runner.MainParams{
			WorkID: workID, ConversationID: item.ConversationID, MailboxSequence: item.Sequence,
			MessageID: item.MessageID, ReplyID: "reply-" + item.MessageID,
			RunID: runID, OpID: item.OpID, WorkingDir: workingDir, Model: work.MainModel, OutputSchema: outputSchema,
			AppendSystemPrompt: appendSystemPrompt,
			OnTextDelta:        deltaFn,
			OnActivity:         activityFn,
			InputSnapshot:      string(encoded), ContextRevision: state.Revision, Prompt: prompt,
			DecodeReply:            decodeMainReply,
			CrossHarnessExperiment: item.CrossHarnessExperiment,
		})
		if onStream != nil {
			endOutcome := string(execRes.Outcome)
			if endOutcome == "" {
				endOutcome = "unknown"
			}
			onStream(StreamReplyEvent{
				WorkID:         workID,
				ConversationID: item.ConversationID,
				MessageID:      item.MessageID,
				RunID:          runID,
				Harness:        item.Harness,
				Done:           true,
				Outcome:        endOutcome,
			})
		}
		if err != nil {
			mainRun, found, lookupErr := db.MainRunForMessage(ctx, item.MessageID)
			if lookupErr != nil {
				return fmt.Errorf("workflow: process message %q: %v; inspect persisted Main Run: %w", item.MessageID, err, lookupErr)
			}
			if found {
				return fmt.Errorf("workflow: Main Run %q for message %q is persisted with outcome %q; input remains unreplayed: %w", mainRun.RunID, item.MessageID, mainRun.Outcome.String, err)
			}
			return errorsReturnPending(ctx, db, item.Sequence, err)
		}
		// Read the persisted processing conclusion before consuming the next input.
		mailbox, err := db.MailboxByMessage(ctx, item.MessageID)
		if err != nil {
			return err
		}
		if mailbox.State == "unknown" {
			return fmt.Errorf("workflow: Main Run for message %q is unknown; later messages remain queued", item.MessageID)
		}
		if mailbox.Result == "failed" {
			return fmt.Errorf("workflow: message %q was consumed with failure %q; later messages remain queued", item.MessageID, mailbox.ResultDetail)
		}
	}
}

func errorsReturnPending(ctx context.Context, db *store.DB, sequence int64, cause error) error {
	if err := db.ReturnMailboxToPending(context.WithoutCancel(ctx), sequence); err != nil {
		return fmt.Errorf("workflow: %v; release unstarted Mailbox input: %w", cause, err)
	}
	return cause
}

func compilePrompt(input inputSnapshot) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Process the current user message for Work %s and return one JSON object with keys reply, changes, and input_assessment. Set input_assessment to explicit_requirement when the current message states a clear, actionable requirement, decision, correction, or delegated choice that can update Work State now, ambiguous when the message expresses a vague or underspecified request lacking a concrete target or measurable criteria and requires clarification before updating Work State, discussion for a proposal or hypothetical, question for a question, or other when none apply. Assess the source message independently of whether a change was extracted. Never confirm a Work fact for an ambiguous message; ask clarifying questions instead. Each change must have kind, key, value, status, basis, evidence, and target. For a new fact, set target to null. For any revision or candidate alternative to an existing fact, set target to an object with that fact's kind and key exactly as supplied in the Work facts, and use that same kind and key on the change. The Kernel rejects missing, unknown, or mismatched revision targets. Use kind requirement for a work requirement or constraint, and decision for a chosen technical approach. When revising an existing fact, preserve its kind and key from the supplied Work facts so the new version supersedes that fact. An explicit decision to replace a requirement updates the existing requirement identity. Use status confirmed only for a clear user requirement or decision. Use basis explicit_user_statement for that case and set evidence to an exact quote from the current user message. Questions and discussions may create candidate changes with basis discussion and an exact quote in evidence, but never replace a confirmed fact. Use basis model_inference for unverified model conclusions and keep them candidate. The Kernel binds version preconditions from this Run's persisted input snapshot when it processes proposals. Use an empty changes array when no state change is justified. The source message is supplied by the Kernel and must not be invented.\n", input.Context.WorkID)
	fmt.Fprintf(&b, "Work revision %d. Confirmed facts:\n", input.Context.Revision)
	hasConfirmed := false
	for _, fact := range input.Context.Facts {
		if fact.Status != "confirmed" {
			continue
		}
		hasConfirmed = true
		fmt.Fprintf(&b, "- %s %s, revision %d, source message %s, basis %s: %s\n", fact.Kind, fact.Key, fact.Revision, fact.SourceMessageID, fact.ConfirmationBasis, fact.Value)
	}
	if !hasConfirmed {
		b.WriteString("- none\n")
	}
	for _, fact := range input.Context.Facts {
		if fact.Status == "candidate" {
			fmt.Fprintf(&b, "Candidate %s %s, revision %d, source message %s, basis %s: %s\n", fact.Kind, fact.Key, fact.Revision, fact.SourceMessageID, fact.ConfirmationBasis, fact.Value)
		}
	}
	if len(input.Context.Tasks) != 0 {
		b.WriteString("Current Work tasks (authoritative state):\n")
		for _, task := range input.Context.Tasks {
			fmt.Fprintf(&b, "- Task %s (%s) harness=%s state=%s needs_revalidation=%t cancel_requested=%t",
				task.ID, task.Title, task.Harness, task.State, task.NeedsRevalidation, task.CancelRequested)
			if len(task.DependsOn) > 0 {
				fmt.Fprintf(&b, " depends_on=%s", strings.Join(task.DependsOn, ","))
			}
			if task.ResultSummary != "" {
				fmt.Fprintf(&b, " summary=%q", task.ResultSummary)
			}
			b.WriteByte('\n')
		}
		b.WriteString("Optional JSON fields delegations (array of {title, goal, acceptance_criteria, harness, depends_on, input_refs}) and task_actions (array of {action: accept|cancel|retry, task_id}) may be included only when delegating or acting on tasks.\n")
	}
	if len(input.Context.WorkerHarnesses) > 0 {
		fmt.Fprintf(&b, "User delegation policy: when delegating tasks, you MUST choose harness from [%s] only.\n", strings.Join(input.Context.WorkerHarnesses, ", "))
	}
	if input.Context.DelegationMode == "manual" {
		b.WriteString("User delegation policy: delegated tasks pause for explicit user approval before running.\n")
	}
	if len(input.Context.History) != 0 {
		b.WriteString("Recent messages from this Conversation only:\n")
		b.WriteString("Use the Kernel processing result when interpreting each earlier reply and its proposed state changes.\n")
		for _, message := range input.Context.History {
			fmt.Fprintf(&b, "Message %s from %s, Kernel processing result %s, detail %s\n%s\n", message.ID, message.Role, message.MailboxResult, message.MailboxResultDetail, message.Body)
		}
	}
	if input.SourceKind == "worker_event" {
		fmt.Fprintf(&b, "Kernel Worker completion event for Conversation %s:\n%s\n", input.ConversationID, input.CurrentInput)
		b.WriteString("Review this finished Worker Task against the authoritative task list and acceptance criteria. If the task state is pending_acceptance, needs_revalidation is false, and the Worker output satisfies the acceptance criteria, propose task_actions [{\"action\":\"accept\",\"task_id\":\"<id>\"}]. If state is failed, explain the failure and propose retry only when safe. If state is needs_reconciliation, NEVER accept or retry it; clearly inform the user that manual reconciliation is required. Keep changes empty unless grounded in verified facts, set input_assessment to \"other\", and write a concise user-facing progress report in reply. Return only JSON matching the requested shape. Do not use tools for this request.")
	} else {
		fmt.Fprintf(&b, "Current user message from Conversation %s:\n%s\n", input.ConversationID, input.CurrentInput)
		b.WriteString("The reply field must contain only a direct answer to the current user message, grounded in relevant Work facts. Begin with the answer itself. Do not include a self-introduction, role confirmation, preface, or meta-commentary. Return only JSON matching the requested shape. Do not use tools for this request.")
		b.WriteString("\nUse normalized canonical Work fact keys. Use requirement/auth_method for an authentication method, requirement/export_format for an export format, and decision/access_token_ttl for an access-token lifetime. For revisions, preserve the existing fact key exactly.")
		b.WriteString("\nWhen the user delegates a decision, choose and record one concrete value. For access-token lifetime, use a specific duration such as 30 minutes or 60 minutes. Do not confirm vague placeholders such as standard_convention or an unspecified range.")
		if len(input.Context.History) == 0 {
			b.WriteString("\nAlso include conversation_title: a concise 4-14 character title in the same language as the user message that summarizes the user's intent for this conversation (no quotes or trailing punctuation).")
		}
	}
	return b.String()
}

// mainAppendPrompt supplies the output constraints through Claude Code's appended system prompt.
// Its effect on extraction quality requires real-Harness measurements with the production schema.
const mainAppendPrompt = "For this request only: return one JSON object with keys reply, changes, and input_assessment as instructed in the user message. Begin the reply field with the direct answer. Do not include a self-introduction, role description, or meta-commentary. Do not use tools."

// mainOutputSchema describes the structured Main response. A Harness that supports schema-
// validated output returns the answer in this shape instead of free text; decodeMainReply still
// validates it, because the Kernel does not trust the Harness to have enforced the schema.
const mainOutputSchema = `{"type":"object","additionalProperties":false,"properties":{"reply":{"type":"string","description":"Only the direct answer to the current user message, grounded in relevant Work facts. Do not include a self-introduction, role confirmation, or meta-commentary."},"conversation_title":{"type":"string","description":"On the first message of a conversation, a concise 4-14 character intent title in the user's language; empty string otherwise."},"changes":{"type":"array","items":{"type":"object","additionalProperties":false,"properties":{"kind":{"type":"string","enum":["requirement","decision"]},"key":{"type":"string"},"value":{"type":"string"},"status":{"type":"string"},"basis":{"type":"string"},"evidence":{"type":"string"},"target":{"anyOf":[{"type":"object","additionalProperties":false,"properties":{"kind":{"type":"string","enum":["requirement","decision"]},"key":{"type":"string"}},"required":["kind","key"]},{"type":"null"}]}},"required":["kind","key","value","status","basis","evidence","target"]}},"input_assessment":{"type":"string","enum":["explicit_requirement","ambiguous","discussion","question","other"],"description":"Assess the current user message independently of changes extraction."},"delegations":{"type":"array","items":{"type":"object","additionalProperties":false,"properties":{"id":{"type":"string"},"title":{"type":"string"},"goal":{"type":"string"},"acceptance_criteria":{"type":"string"},"harness":{"type":"string","enum":["codex","claude-code","pi"]},"depends_on":{"type":"array","items":{"type":"string"}},"input_refs":{"type":"array","items":{"type":"object","additionalProperties":false,"properties":{"kind":{"type":"string","enum":["requirement","decision"]},"key":{"type":"string"}},"required":["kind","key"]}}},"required":["id","title","goal","acceptance_criteria","harness","depends_on","input_refs"]}},"task_actions":{"type":"array","items":{"type":"object","additionalProperties":false,"properties":{"action":{"type":"string","enum":["accept","cancel","retry"]},"task_id":{"type":"string"}},"required":["action","task_id"]}}},"required":["reply","conversation_title","changes","input_assessment","delegations","task_actions"]}`

func decodeMainReply(text string) (store.MainCompletion, error) {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "```json") && strings.HasSuffix(text, "```") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```json"), "```"))
	}
	var response structuredReply
	if err := json.Unmarshal([]byte(text), &response); err != nil {
		return store.MainCompletion{}, fmt.Errorf("workflow: decode Main response: %w", err)
	}
	if strings.TrimSpace(response.Reply) == "" {
		return store.MainCompletion{}, fmt.Errorf("workflow: Main response has no reply")
	}
	if response.Changes == nil {
		return store.MainCompletion{}, fmt.Errorf("workflow: Main response has no changes array")
	}
	switch response.InputAssessment {
	case "explicit_requirement", "ambiguous", "discussion", "question", "other":
	default:
		return store.MainCompletion{}, fmt.Errorf("workflow: Main response has invalid or missing input assessment %q", response.InputAssessment)
	}
	changes := make([]store.WorkChange, 0, len(response.Changes))
	for _, change := range response.Changes {
		if change.Status == "confirmed" && response.InputAssessment != "explicit_requirement" {
			return store.MainCompletion{Reply: response.Reply, Result: "failed", ResultDetail: "input_assessment_conflict"}, nil
		}
		changes = append(changes, store.WorkChange{
			Kind: change.Kind, Key: change.Key, Value: change.Value, Status: change.Status,
			Basis: change.Basis, Evidence: change.Evidence, Target: change.Target,
		})
	}
	completion := store.MainCompletion{
		Reply:             response.Reply,
		ConversationTitle: strings.TrimSpace(response.ConversationTitle),
		Changes:           changes,
		Delegations:       response.Delegations,
		TaskActions:       response.TaskActions,
		Result:            "completed",
	}
	if len(changes) == 0 && len(response.Delegations) == 0 && len(response.TaskActions) == 0 {
		switch response.InputAssessment {
		case "explicit_requirement":
			completion.ResultDetail = "explicit_requirement_not_extracted"
		case "ambiguous":
			completion.ResultDetail = "clarification_requested"
		}
	}
	return completion, nil
}

func newID(prefix string) (string, error) {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("workflow: generate identity: %w", err)
	}
	return prefix + hex.EncodeToString(b), nil
}
