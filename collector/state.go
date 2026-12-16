// Package collector implements the least-privilege ARTEX asset collector.
// It accepts only declarative collection configuration and has no command or
// remote-shell execution path.
package collector

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

type State struct {
	Server         string           `json:"server"`
	Credential     string           `json:"credential"`
	AssetID        int64            `json:"asset_id"`
	Hostname       string           `json:"hostname"`
	OS             string           `json:"os"`
	Version        string           `json:"version"`
	ConfigVersions map[string]int64 `json:"config_versions,omitempty"`
	Offsets        map[string]int64 `json:"offsets,omitempty"`
	PendingTraffic []Event          `json:"pending_traffic,omitempty"`
}

func DefaultStatePath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		return ".artex-collector.json"
	}
	return filepath.Join(dir, "artex", "collector.json")
}

func NewState(server, credential string, assetID int64, version string) *State {
	hostname, _ := os.Hostname()
	return &State{
		Server: server, Credential: credential, AssetID: assetID,
		Hostname: hostname, OS: runtime.GOOS, Version: version,
		ConfigVersions: map[string]int64{}, Offsets: map[string]int64{},
	}
}

func LoadState(path string) (*State, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var state State
	if err := json.Unmarshal(b, &state); err != nil {
		return nil, fmt.Errorf("decode collector state: %w", err)
	}
	if state.Server == "" || state.Credential == "" || state.AssetID <= 0 {
		return nil, errors.New("collector state is missing server, credential, or asset_id")
	}
	if state.ConfigVersions == nil {
		state.ConfigVersions = map[string]int64{}
	}
	if state.Offsets == nil {
		state.Offsets = map[string]int64{}
	}
	if len(state.PendingTraffic) > 500 {
		return nil, errors.New("collector state contains more than 500 pending traffic events")
	}
	return &state, nil
}

func SaveState(path string, state *State) error {
	if state == nil || state.Server == "" || state.Credential == "" || state.AssetID <= 0 {
		return errors.New("refusing to save incomplete collector state")
	}
	b, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".collector-state-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if runtime.GOOS == "windows" {
		// os.Rename cannot replace an existing file on Windows. The target is a
		// single, caller-selected collector state file, never a directory.
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return os.Rename(tmpName, path)
}
