package daemonapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// HarnessInfo describes one supported Harness CLI and its locally configured models without
// reading any API keys, tokens, or credentials.
type HarnessInfo struct {
	ID           string   `json:"id"`
	Installed    bool     `json:"installed"`
	DefaultModel string   `json:"default_model,omitempty"`
	Models       []string `json:"models"`
}

func (s *Server) handleListHarnesses(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
	defer cancel()
	home, _ := os.UserHomeDir()
	harnesses := []HarnessInfo{
		inspectClaudeHarness(home),
		inspectCodexHarness(home),
		inspectPiHarness(ctx),
	}
	for _, id := range s.db.CustomHarnesses() {
		harnesses = append(harnesses, HarnessInfo{ID: id, Installed: true, Models: []string{}})
	}
	writeJSON(w, http.StatusOK, map[string]any{"harnesses": harnesses})
}

func (s *Server) handleUpdateWorkModel(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	var req struct {
		Model string `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.db.SetWorkMainModel(r.Context(), workID, req.Model); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	work, err := s.db.Work(r.Context(), workID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, work)
}

func (s *Server) handleSwitchWorkHarness(w http.ResponseWriter, r *http.Request) {
	workID := r.PathValue("workID")
	var req struct {
		Harness string `json:"harness"`
		Model   string `json:"model"`
	}
	if err := decodeJSON(r, &req); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.db.SwitchWorkMainHarness(r.Context(), workID, req.Harness, req.Model)
	if err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func inspectClaudeHarness(home string) HarnessInfo {
	_, err := exec.LookPath("claude")
	info := HarnessInfo{ID: "claude-code", Installed: err == nil, Models: []string{}}
	seen := make(map[string]bool)
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m != "" && !seen[m] {
			seen[m] = true
			info.Models = append(info.Models, m)
		}
	}
	if home != "" {
		raw, err := os.ReadFile(filepath.Join(home, ".claude", "settings.json"))
		if err == nil {
			// Parse ONLY the non-secret model and modelSettings keys.
			var cfg struct {
				Model         string                     `json:"model"`
				ModelSettings map[string]json.RawMessage `json:"modelSettings"`
			}
			if json.Unmarshal(raw, &cfg) == nil {
				info.DefaultModel = strings.TrimSpace(cfg.Model)
				add(info.DefaultModel)
				var extra []string
				for k := range cfg.ModelSettings {
					extra = append(extra, k)
				}
				slices.Sort(extra)
				for _, k := range extra {
					add(k)
				}
			}
		}
	}
	for _, alias := range []string{"opus", "sonnet", "haiku"} {
		add(alias)
	}
	return info
}

func inspectCodexHarness(home string) HarnessInfo {
	_, err := exec.LookPath("codex")
	info := HarnessInfo{ID: "codex", Installed: err == nil, Models: []string{}}
	seen := make(map[string]bool)
	add := func(m string) {
		m = strings.TrimSpace(m)
		if m != "" && !seen[m] {
			seen[m] = true
			info.Models = append(info.Models, m)
		}
	}
	if home != "" {
		// Read ONLY top-level `model = "..."` from config.toml; never read keys or provider secrets.
		if raw, err := os.ReadFile(filepath.Join(home, ".codex", "config.toml")); err == nil {
			for _, line := range strings.Split(string(raw), "\n") {
				s := strings.TrimSpace(line)
				if strings.HasPrefix(s, "[") {
					// Stop at the first table header so we only inspect top-level default model.
					break
				}
				if rest, ok := strings.CutPrefix(s, "model"); ok {
					rest = strings.TrimSpace(rest)
					if val, ok := strings.CutPrefix(rest, "="); ok {
						val = strings.TrimSpace(val)
						val = strings.Trim(val, `"'`)
						if val != "" {
							info.DefaultModel = val
							add(val)
							break
						}
					}
				}
			}
		}
		if raw, err := os.ReadFile(filepath.Join(home, ".codex", "models_cache.json")); err == nil {
			var cache struct {
				Models []struct {
					Slug string `json:"slug"`
				} `json:"models"`
			}
			if json.Unmarshal(raw, &cache) == nil {
				for _, m := range cache.Models {
					add(m.Slug)
				}
			}
		}
	}
	return info
}

func inspectPiHarness(ctx context.Context) HarnessInfo {
	bin, err := exec.LookPath("pi")
	info := HarnessInfo{ID: "pi", Installed: err == nil, Models: []string{}}
	if err != nil {
		return info
	}
	cmd := exec.CommandContext(ctx, bin, "--list-models")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return info
	}
	seen := make(map[string]bool)
	for i, line := range strings.Split(out.String(), "\n") {
		fields := strings.Fields(line)
		if i == 0 || len(fields) < 2 {
			continue
		}
		if fields[0] == "provider" && fields[1] == "model" {
			continue
		}
		full := fields[0] + "/" + fields[1]
		if !seen[full] {
			seen[full] = true
			info.Models = append(info.Models, full)
			if info.DefaultModel == "" {
				info.DefaultModel = full
			}
		}
	}
	return info
}
