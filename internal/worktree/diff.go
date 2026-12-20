package worktree

import (
	"context"
	"fmt"
	"os"
	"strings"
)

const maxPatchBytes = 64 * 1024

// DiffSummary describes committed and uncommitted changes produced inside a Worker's isolated
// Git worktree relative to the main repository's current HEAD.
type DiffSummary struct {
	HasWorktree      bool     `json:"has_worktree"`
	Branch           string   `json:"branch"`
	TargetBranch     string   `json:"target_branch"`
	TargetDirty      bool     `json:"target_dirty"`
	BranchHead       string   `json:"branch_head,omitempty"`
	CommitsAhead     int      `json:"commits_ahead"`
	CommitSummaries  []string `json:"commit_summaries,omitempty"`
	UncommittedFiles []string `json:"uncommitted_files,omitempty"`
	Stat             string   `json:"stat,omitempty"`
	Patch            string   `json:"patch,omitempty"`
	PatchTruncated   bool     `json:"patch_truncated,omitempty"`
	CanMerge         bool     `json:"can_merge"`
	MergeBlockedNote string   `json:"merge_blocked_note,omitempty"`
}

// MergeResult reports the outcome of merging a Worker worktree branch into the main repository.
type MergeResult struct {
	Merged          bool   `json:"merged"`
	Branch          string `json:"branch"`
	TargetBranch    string `json:"target_branch"`
	MergeCommit     string `json:"merge_commit"`
	WorktreeRemoved bool   `json:"worktree_removed"`
}

// InspectDiff inspects a Worker branch and optional worktree directory against repoDir's HEAD.
func InspectDiff(ctx context.Context, repoDir, worktreeDir, branchName string) (DiffSummary, error) {
	summary := DiffSummary{Branch: strings.TrimSpace(branchName)}
	if strings.TrimSpace(repoDir) == "" || summary.Branch == "" {
		return summary, nil
	}
	root, err := RepoRoot(ctx, repoDir)
	if err != nil {
		return summary, nil
	}
	if _, err := runGit(ctx, root, "show-ref", "--verify", "--quiet", "refs/heads/"+summary.Branch); err != nil {
		return summary, nil
	}
	summary.HasWorktree = true

	if out, err := runGit(ctx, root, "rev-parse", "--abbrev-ref", "HEAD"); err == nil {
		summary.TargetBranch = strings.TrimSpace(out)
	}
	if out, err := runGit(ctx, root, "status", "--porcelain"); err == nil && strings.TrimSpace(out) != "" {
		summary.TargetDirty = true
	}
	if out, err := runGit(ctx, root, "rev-parse", "--verify", "refs/heads/"+summary.Branch); err == nil {
		summary.BranchHead = strings.TrimSpace(out)
	}

	if logOut, err := runGit(ctx, root, "log", "--oneline", "HEAD.."+summary.Branch); err == nil {
		for _, line := range strings.Split(strings.TrimSpace(logOut), "\n") {
			line = strings.TrimSpace(line)
			if line != "" {
				summary.CommitSummaries = append(summary.CommitSummaries, line)
			}
		}
		summary.CommitsAhead = len(summary.CommitSummaries)
	}

	if worktreeDir != "" {
		if info, err := os.Stat(worktreeDir); err == nil && info.IsDir() {
			if statusOut, err := runGit(ctx, worktreeDir, "status", "--porcelain"); err == nil {
				for _, line := range strings.Split(strings.TrimRight(statusOut, "\r\n"), "\n") {
					if strings.TrimSpace(line) != "" {
						summary.UncommittedFiles = append(summary.UncommittedFiles, strings.TrimSpace(line))
					}
				}
			}
		}
	}

	var statParts []string
	var patchParts []string
	if summary.CommitsAhead > 0 {
		if statOut, err := runGit(ctx, root, "diff", "--stat", "HEAD..."+summary.Branch); err == nil && strings.TrimSpace(statOut) != "" {
			statParts = append(statParts, strings.TrimSpace(statOut))
		}
		if patchOut, err := runGit(ctx, root, "diff", "HEAD..."+summary.Branch); err == nil && strings.TrimSpace(patchOut) != "" {
			patchParts = append(patchParts, patchOut)
		}
	}
	if len(summary.UncommittedFiles) > 0 && worktreeDir != "" {
		if statOut, err := runGit(ctx, worktreeDir, "diff", "--stat", "HEAD"); err == nil && strings.TrimSpace(statOut) != "" {
			statParts = append(statParts, "[uncommitted]\n"+strings.TrimSpace(statOut))
		}
		if patchOut, err := runGit(ctx, worktreeDir, "diff", "HEAD"); err == nil && strings.TrimSpace(patchOut) != "" {
			patchParts = append(patchParts, "# Uncommitted worktree changes\n"+patchOut)
		}
	}
	summary.Stat = strings.Join(statParts, "\n\n")
	fullPatch := strings.Join(patchParts, "\n")
	if len(fullPatch) > maxPatchBytes {
		summary.Patch = fullPatch[:maxPatchBytes]
		summary.PatchTruncated = true
	} else {
		summary.Patch = fullPatch
	}

	switch {
	case summary.TargetDirty:
		summary.MergeBlockedNote = "main repository has uncommitted changes"
	case len(summary.UncommittedFiles) > 0:
		summary.MergeBlockedNote = "worktree has uncommitted changes; commit them before merging"
	case summary.CommitsAhead == 0:
		summary.MergeBlockedNote = "branch has no new commits ahead of HEAD"
	default:
		summary.CanMerge = true
	}
	return summary, nil
}

// MergeBranch merges branchName into repoDir's current HEAD using --no-ff. If the merge
// conflicts, it immediately aborts the merge so repoDir stays clean and returns an error.
func MergeBranch(ctx context.Context, repoDir, worktreeDir, branchName string, cleanupWorktree bool) (MergeResult, error) {
	branchName = strings.TrimSpace(branchName)
	if strings.TrimSpace(repoDir) == "" || branchName == "" {
		return MergeResult{}, fmt.Errorf("worktree: repoDir and branchName are required for merge")
	}
	root, err := RepoRoot(ctx, repoDir)
	if err != nil {
		return MergeResult{}, err
	}
	summary, err := InspectDiff(ctx, root, worktreeDir, branchName)
	if err != nil {
		return MergeResult{}, err
	}
	if !summary.HasWorktree {
		return MergeResult{}, fmt.Errorf("worktree: branch %q does not exist in %q", branchName, root)
	}
	if !summary.CanMerge {
		return MergeResult{}, fmt.Errorf("worktree: cannot merge %q: %s", branchName, summary.MergeBlockedNote)
	}

	mergeMsg := fmt.Sprintf("Merge workstave branch %s", branchName)
	if _, err := runGit(ctx, root, "merge", "--no-ff", "-m", mergeMsg, branchName); err != nil {
		_, _ = runGit(ctx, root, "merge", "--abort")
		return MergeResult{}, fmt.Errorf("worktree: merge %q into %q failed (aborted cleanly): %w", branchName, summary.TargetBranch, err)
	}
	mergeSHA, err := HeadCommit(ctx, root)
	if err != nil {
		return MergeResult{}, err
	}

	removed := false
	if cleanupWorktree && worktreeDir != "" {
		if _, statErr := os.Stat(worktreeDir); statErr == nil {
			if err := Remove(ctx, root, worktreeDir); err != nil {
				return MergeResult{
					Merged:       true,
					Branch:       branchName,
					TargetBranch: summary.TargetBranch,
					MergeCommit:  mergeSHA,
				}, fmt.Errorf("worktree: merged %q as %s, but worktree cleanup failed: %w", branchName, mergeSHA, err)
			}
			removed = true
		}
	}

	return MergeResult{
		Merged:          true,
		Branch:          branchName,
		TargetBranch:    summary.TargetBranch,
		MergeCommit:     mergeSHA,
		WorktreeRemoved: removed,
	}, nil
}
