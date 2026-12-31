package workflow

import (
	"context"
	"crypto/sha256"
	"fmt"
	"strings"

	"github.com/Eilen6316/workstave/internal/store"
)

// ContextPolicy applies to the text sent for a Worker attempt. CountTokens
// must be deterministic and safe for concurrent calls. Nil counts UTF-8 bytes.
type ContextPolicy struct {
	ReferencedOnly bool
	MaxTokens      int
	CountTokens    func(string) int
}

func CompileWorkerContext(ctx context.Context, db *store.DB, t store.Task, p ContextPolicy) (string, store.WorkerContext, error) {
	facts, err := db.WorkFacts(ctx, t.WorkID)
	if err != nil {
		return "", store.WorkerContext{}, err
	}
	var upstream strings.Builder
	var deps []store.ContextDependency
	if len(t.DependsOn) > 0 {
		upstream.WriteString("Completed upstream dependency results:\n")
	}
	for _, id := range t.DependsOn {
		dep, err := db.Task(ctx, id)
		if err != nil {
			return "", store.WorkerContext{}, err
		}
		if dep.WorkID != t.WorkID || dep.State != store.TaskCompleted {
			return "", store.WorkerContext{}, fmt.Errorf("workflow: dependency %q is not accepted in this Work", id)
		}
		fmt.Fprintf(&upstream, "- Task %s (%s) [%s]: %s\n", dep.ID, dep.Title, dep.State, dep.ResultSummary)
		source := store.ContextDependency{TaskID: id, RunID: dep.CurrentRunID}
		artifacts, err := db.TaskArtifacts(ctx, id)
		if err != nil {
			return "", store.WorkerContext{}, err
		}
		for _, a := range artifacts {
			if a.RunID == dep.CurrentRunID && a.Verified {
				fmt.Fprintf(&upstream, "  Artifact %s: %s (%s)\n", a.ID, a.Location, a.Version)
				source.Artifacts = append(source.Artifacts, a.ID)
			}
		}
		deps = append(deps, source)
	}
	prompt, s, err := assembleContext(t, facts, upstream.String(), p)
	s.Upstream = deps
	return prompt, s, err
}

func assembleContext(t store.Task, facts []store.WorkFact, upstream string, p ContextPolicy) (string, store.WorkerContext, error) {
	s := store.WorkerContext{Required: t.InputRefs, Unit: "tokens"}
	count := p.CountTokens
	if count == nil {
		s.Unit = "bytes"
		count = func(text string) int { return len(text) }
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Task %s (%s) for Work %s.\nGoal:\n%s\n", t.ID, t.Title, t.WorkID, t.Goal)
	if t.AcceptanceCriteria != "" {
		fmt.Fprintf(&b, "Acceptance criteria:\n%s\n", t.AcceptanceCriteria)
	}
	if t.WorktreeBranch != "" {
		fmt.Fprintf(&b, "Isolated Git worktree branch: %s (directory: %s)\n", t.WorktreeBranch, t.WorktreePath)
	}
	b.WriteString("Confirmed Work facts:\n")
	suffix := upstream + "Report what was completed, concrete artifact paths or versions, verification evidence, and any unresolved issues."
	required := make(map[store.TaskInputRef]bool)
	for _, r := range t.InputRefs {
		required[r] = true
	}
	var optional []store.WorkFact
	line := func(f store.WorkFact) string {
		return fmt.Sprintf("- %s %s (revision %d): %s\n", f.Kind, f.Key, f.Revision, f.Value)
	}
	add := func(f store.WorkFact) {
		b.WriteString(line(f))
		s.Facts = append(s.Facts, store.ContextFact{TaskInputRef: store.TaskInputRef{Kind: f.Kind, Key: f.Key, FactRevision: f.Revision}, SourceMessageID: f.SourceMessageID, Basis: f.ConfirmationBasis})
	}
	for _, f := range facts {
		if f.Status != "confirmed" {
			continue
		}
		r := store.TaskInputRef{Kind: f.Kind, Key: f.Key, FactRevision: f.Revision}
		if required[r] {
			add(f)
			delete(required, r)
		} else {
			optional = append(optional, f)
		}
	}
	if len(required) != 0 {
		return "", s, fmt.Errorf("workflow: required fact missing or stale for %q", t.ID)
	}
	for _, f := range optional {
		if p.ReferencedOnly || (p.MaxTokens > 0 && count(b.String()+line(f)+suffix) > p.MaxTokens) {
			s.Omitted++
			continue
		}
		add(f)
	}
	if len(s.Facts) == 0 {
		b.WriteString("- none\n")
	}
	b.WriteString(suffix)
	prompt := b.String()
	s.Size = count(prompt)
	if s.Size <= 0 || p.MaxTokens < 0 || (p.MaxTokens > 0 && s.Size > p.MaxTokens) {
		return "", s, fmt.Errorf("workflow: task %q requires %d %s, budget %d", t.ID, s.Size, s.Unit, p.MaxTokens)
	}
	s.Digest = fmt.Sprintf("%x", sha256.Sum256([]byte(prompt)))
	return prompt, s, nil
}
