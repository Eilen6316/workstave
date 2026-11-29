package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workstave/internal/redact"
	"workstave/internal/store"
)

// TestRealAskWaitReleaseReview exercises a project-related acceptance review through two
// Conversations. It makes five billable Codex calls. Logs require semantic review, and the
// scripted interaction does not measure a person's effort or completion time.
func TestRealAskWaitReleaseReview(t *testing.T) {
	if os.Getenv("WORKSTAVE_REAL_HARNESS") != "1" {
		t.Skip("set WORKSTAVE_REAL_HARNESS=1 to run the billable release-review experiment")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()
	binary := buildWorkstaveCLI(t)
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "workstave.db")
	cli := func(args ...string) string {
		t.Helper()
		cmd := exec.CommandContext(ctx, binary, append(args, "-db", dbPath)...)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("CLI %s: %v %s", args[0], err, redact.String(string(output)))
		}
		return redact.String(string(output))
	}
	cli("work", "create", "-id", "release-review", "-harness", "codex", "-dir", dir)
	for _, conversation := range []string{"requirements", "acceptance"} {
		cli("conversation", "create", "-work", "release-review", "-id", conversation)
	}
	startCLIDaemon(t, ctx, binary, dbPath, os.Environ())
	db, err := store.OpenControl(ctx, dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	steps := []struct {
		id, conversation, body string
	}{
		{"requirements", "requirements", "为 Workstave 本轮发布验收制定要求。最终验收报告必须使用 Markdown。每项能力都要列出证据来源和未验证状态。未观察到终态的执行必须记为 Unknown。"},
		{"draft", "acceptance", "根据已确认的要求，为跨 Conversation 召回、暂停期间禁止新派发、客户端断开后的执行归属分别拟定验收步骤。"},
		{"discussion", "requirements", "JSON 会不会更方便 CI 汇总？先比较优缺点，暂时保留已经确定的报告格式。"},
		{"change", "requirements", "决定把本轮验收报告格式从 Markdown 改为 JSON。保留证据来源、未验证状态和 Unknown 的要求。"},
		{"revise", "acceptance", "依据当前最新要求，给出最终验收报告的结构和检查要点。"},
	}
	confirmed := make(map[string]store.WorkFact)
	var bindingID int64
	started := time.Now()
	for _, step := range steps {
		output := cli("ask", "-wait", "-conversation", step.conversation, "-message", step.id, "-prompt", step.body)
		item, err := db.MailboxByMessage(ctx, step.id)
		if err != nil || item.Result != "completed" {
			t.Fatalf("step=%s result=%s detail=%s err=%v", step.id, item.Result, item.ResultDetail, err)
		}
		run, found, err := db.MainRunForMessage(ctx, step.id)
		if err != nil || !found || run.Outcome.String != "completed" {
			t.Fatalf("step=%s Main Run found=%t outcome=%s err=%v", step.id, found, run.Outcome.String, err)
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
		if snapshot.SourceMessage != step.id || snapshot.ConversationID != step.conversation || snapshot.CurrentInput != step.body {
			t.Fatal("Run input ownership differs from the submitted message")
		}
		if step.id == "draft" && len(snapshot.Context.History) != 0 {
			t.Fatal("the first acceptance input received the requirements Conversation's history")
		}
		facts, err := db.WorkFacts(ctx, "release-review")
		if err != nil {
			t.Fatal(err)
		}
		current := make(map[string]store.WorkFact)
		revised := false
		for _, fact := range facts {
			if fact.Status != "confirmed" {
				continue
			}
			identity := fact.Kind + "/" + fact.Key
			current[identity] = fact
			if previous, exists := confirmed[identity]; exists && fact.Revision > previous.Revision {
				revised = true
			}
		}
		if len(current) == 0 {
			t.Fatalf("step=%s has no confirmed requirements or decisions", step.id)
		}
		if step.id == "change" && !revised {
			t.Fatal("explicit format change did not revise an existing fact")
		}
		if step.id == "draft" || step.id == "discussion" || step.id == "revise" {
			if len(current) != len(confirmed) {
				t.Fatalf("step=%s discussion or query changed confirmed fact count", step.id)
			}
			for identity, fact := range current {
				if fact != confirmed[identity] {
					t.Fatalf("step=%s discussion or query changed confirmed fact %s", step.id, identity)
				}
			}
		}
		confirmed = current
		reply, err := db.MessageByID(ctx, run.OutputMessageID)
		if err != nil || reply.ReplyTo != step.id || reply.ConversationID != step.conversation {
			t.Fatalf("step=%s reply ownership differs: %v", step.id, err)
		}
		if !strings.Contains(output, "result=completed") || !strings.Contains(output, reply.Body) {
			t.Fatalf("step=%s waiting client lost its persisted result or reply", step.id)
		}
		binding, err := db.ActiveBinding(ctx, snapshot.Context.MainSessionID)
		if err != nil || (bindingID != 0 && bindingID != binding.ID) {
			t.Fatalf("Main binding changed: %v", err)
		}
		bindingID = binding.ID
		t.Logf("step=%s compiled_facts=%+v facts=%+v reply=%q", step.id, snapshot.Context.Facts, facts, redact.String(reply.Body))
	}
	t.Logf("messages=%d context_copies=0 history_queries=0 elapsed_ms=%d", len(steps), time.Since(started).Milliseconds())
}
