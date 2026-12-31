package workflow

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Eilen6316/workstave/internal/store"
)

func TestWorkerContextPolicy(t *testing.T) {
	task := store.Task{ID: "build", WorkID: "w", Goal: "生成报告", AcceptanceCriteria: "keep me", InputRefs: []store.TaskInputRef{{Kind: "requirement", Key: "format", FactRevision: 2}}}
	facts := []store.WorkFact{
		{Kind: "decision", Key: "other", Value: "optional", Revision: 1, Status: "confirmed"},
		{Kind: "requirement", Key: "format", Value: "old", Revision: 1, Status: "superseded"},
		{Kind: "requirement", Key: "format", Value: "CSV", Revision: 2, Status: "confirmed", SourceMessageID: "m2", ConfirmationBasis: "explicit_user_statement"},
		{Kind: "decision", Key: "guess", Value: "private", Revision: 3, Status: "candidate"},
	}
	policy := ContextPolicy{ReferencedOnly: true, CountTokens: utf8.RuneCountInString}
	prompt, s, err := assembleContext(task, facts, "accepted result\n", policy)
	if err != nil || s.Size != utf8.RuneCountInString(prompt) || len(s.Facts) != 1 || s.Facts[0].SourceMessageID != "m2" || s.Omitted != 1 || !strings.Contains(prompt, "CSV") || !strings.Contains(prompt, "keep me") || !strings.Contains(prompt, "accepted result") {
		t.Fatal(s, err)
	}
	for _, bad := range []string{"optional", "private", "old"} {
		if strings.Contains(prompt, bad) {
			t.Fatal(bad)
		}
	}
	policy.ReferencedOnly = false
	policy.MaxTokens = s.Size
	_, bounded, err := assembleContext(task, facts, "accepted result\n", policy)
	if err != nil || s.Digest != bounded.Digest {
		t.Fatal(bounded, err)
	}
	policy.MaxTokens--
	if _, _, err = assembleContext(task, facts, "accepted result\n", policy); err == nil {
		t.Fatal("truncated required content")
	}
	full, all, err := assembleContext(task, facts, "", ContextPolicy{})
	if err != nil || all.Size != len(full) || len(all.Facts) != 2 || all.Digest == s.Digest {
		t.Fatal(all, err)
	}
	task.InputRefs[0].FactRevision = 1
	if _, _, err = assembleContext(task, facts, "", ContextPolicy{}); err == nil {
		t.Fatal("stale fact used")
	}
}
