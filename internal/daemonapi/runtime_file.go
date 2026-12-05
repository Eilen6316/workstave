package daemonapi

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const runtimeFileName = "daemon.json"

// RuntimeInfo describes a running local Daemon's loopback HTTP/SSE endpoint and bearer token.
type RuntimeInfo struct {
	URL   string `json:"url"`
	Token string `json:"token"`
	PID   int    `json:"pid"`
}

// RuntimeInfoPath returns the per-state-directory discovery file path.
func RuntimeInfoPath(stateDir string) string {
	return filepath.Join(stateDir, runtimeFileName)
}

// WriteRuntimeInfo atomically writes daemon.json with owner-only (0600) permissions.
func WriteRuntimeInfo(stateDir string, info RuntimeInfo) error {
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return fmt.Errorf("daemonapi: ensure state dir: %w", err)
	}
	raw, err := json.Marshal(info)
	if err != nil {
		return fmt.Errorf("daemonapi: encode runtime info: %w", err)
	}
	raw = append(raw, '\n')
	tmp, err := os.CreateTemp(stateDir, "daemon-*.tmp")
	if err != nil {
		return fmt.Errorf("daemonapi: create temp runtime file: %w", err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("daemonapi: chmod temp runtime file: %w", err)
	}
	if _, err := tmp.Write(raw); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("daemonapi: write temp runtime file: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("daemonapi: close temp runtime file: %w", err)
	}
	target := RuntimeInfoPath(stateDir)
	// On Windows os.Rename fails if target exists; remove stale target first.
	_ = os.Remove(target)
	if err := os.Rename(tmpPath, target); err != nil {
		return fmt.Errorf("daemonapi: publish runtime file: %w", err)
	}
	cleanup = false
	return nil
}

// ReadRuntimeInfo reads the active Daemon discovery file from stateDir.
func ReadRuntimeInfo(stateDir string) (RuntimeInfo, error) {
	raw, err := os.ReadFile(RuntimeInfoPath(stateDir))
	if err != nil {
		return RuntimeInfo{}, err
	}
	var info RuntimeInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return RuntimeInfo{}, fmt.Errorf("daemonapi: decode runtime info: %w", err)
	}
	if info.URL == "" || info.Token == "" {
		return RuntimeInfo{}, fmt.Errorf("daemonapi: incomplete runtime info")
	}
	return info, nil
}

// RemoveRuntimeInfo deletes the discovery file if present.
func RemoveRuntimeInfo(stateDir string) error {
	err := os.Remove(RuntimeInfoPath(stateDir))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}
