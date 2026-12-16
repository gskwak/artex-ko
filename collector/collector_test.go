package collector

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
)

func TestStateRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "collector.json")
	state := NewState("https://artex.example", "secret", 17, "test")
	state.Offsets["/tmp/events.jsonl"] = 42
	if err := SaveState(path, state); err != nil {
		t.Fatal(err)
	}
	loaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.AssetID != 17 || loaded.Credential != "secret" || loaded.Offsets["/tmp/events.jsonl"] != 42 {
		t.Fatalf("loaded state = %+v", loaded)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("state mode = %o", info.Mode().Perm())
		}
	}
}

func TestCollectFileEventsUsesStableOffsetsAndMappings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "access.jsonl")
	first := `{"timestamp":"2026-12-16T10:00:00Z","level":"high","request":{"message":"blocked request"}}` + "\n"
	partial := `{"message":"not complete"}`
	if err := os.WriteFile(path, []byte(first+partial), 0o600); err != nil {
		t.Fatal(err)
	}
	spec := &LogSpec{BatchSize: 10, Inputs: []LogInput{{
		Type: "file", Path: path, Format: "jsonl", Source: "fixture",
		EventType: "http.request", FieldMapping: map[string]string{
			"message": "request.message", "severity": "level", "occurred_at": "timestamp",
		},
	}}}
	events, offsets, warnings := CollectFileEvents(spec, map[string]int64{})
	if len(warnings) != 0 || len(events) != 1 {
		t.Fatalf("events=%+v warnings=%+v", events, warnings)
	}
	if events[0].Message != "blocked request" || events[0].Severity != "high" || offsets[path] != int64(len(first)) {
		t.Fatalf("event=%+v offsets=%+v", events[0], offsets)
	}
	// Without committing the returned offset, the same record keeps the same
	// idempotency key. Committing it leaves the partial line unread.
	retry, _, _ := CollectFileEvents(spec, map[string]int64{})
	if len(retry) != 1 || retry[0].ExternalID != events[0].ExternalID {
		t.Fatalf("retry event = %+v", retry)
	}
	after, afterOffsets, _ := CollectFileEvents(spec, offsets)
	if len(after) != 0 || afterOffsets[path] != offsets[path] {
		t.Fatalf("partial line advanced: events=%+v offsets=%+v", after, afterOffsets)
	}
}

func TestRunnerDoesNotAdvanceOffsetUntilUploadSucceeds(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "events.log")
	line := "first event\n"
	if err := os.WriteFile(logPath, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	spec, _ := json.Marshal(map[string]any{
		"batch_size": 10,
		"inputs":     []any{map[string]any{"type": "file", "path": logPath, "format": "plain", "source": "test"}},
	})
	var logCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer credential" {
			http.Error(w, `{"error":"bad auth"}`, http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/blue/agent/heartbeat":
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"config_versions":{"log":1}}`))
		case "/api/blue/agent/config":
			w.Header().Set("Content-Type", "application/json")
			_ = json.NewEncoder(w).Encode(map[string]any{
				"asset_id": 9,
				"configs":  []any{map[string]any{"kind": "log", "version": 1, "spec": json.RawMessage(spec)}},
			})
		case "/api/blue/agent/logs":
			if logCalls.Add(1) == 1 {
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte(`{"error":"retry"}`))
				return
			}
			var request struct {
				Events []Event `json:"events"`
			}
			if err := json.NewDecoder(r.Body).Decode(&request); err != nil || len(request.Events) != 1 || request.Events[0].Message != "first event" {
				t.Errorf("log request = %+v, err=%v", request, err)
			}
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	state := NewState(server.URL, "credential", 9, "test")
	statePath := filepath.Join(t.TempDir(), "state.json")
	client, err := NewClient(server.URL, state.Credential)
	if err != nil {
		t.Fatal(err)
	}
	runner := &Runner{StatePath: statePath, State: state, Client: client}
	if err := runner.RunOnce(context.Background()); err == nil || !strings.Contains(err.Error(), "send 1 logs") {
		t.Fatalf("first cycle error = %v", err)
	}
	if state.Offsets[logPath] != 0 {
		t.Fatalf("failed upload advanced offset to %d", state.Offsets[logPath])
	}
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if state.Offsets[logPath] != int64(len(line)) {
		t.Fatalf("successful upload offset = %d", state.Offsets[logPath])
	}
	if _, err := LoadState(statePath); err != nil {
		t.Fatalf("state was not persisted: %v", err)
	}
}

func TestRunnerContinuesLogsWhenPacketConfigIsUnsupported(t *testing.T) {
	logPath := filepath.Join(t.TempDir(), "events.log")
	if err := os.WriteFile(logPath, []byte("kept running\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	logSpec, _ := json.Marshal(map[string]any{
		"inputs": []any{map[string]any{"type": "file", "path": logPath, "format": "plain", "source": "test"}},
	})
	var logCalls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/blue/agent/heartbeat":
			_, _ = w.Write([]byte(`{"config_versions":{"log":1,"packet":1}}`))
		case "/api/blue/agent/config":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"asset_id": 9,
				"configs": []any{
					map[string]any{"kind": "packet", "version": 1, "spec": map[string]any{"interfaces": []string{"eth0"}, "mode": "pcap_ring"}},
					map[string]any{"kind": "log", "version": 1, "spec": json.RawMessage(logSpec)},
				},
			})
		case "/api/blue/agent/logs":
			logCalls.Add(1)
			w.WriteHeader(http.StatusCreated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	state := NewState(server.URL, "credential", 9, "test")
	client, err := NewClient(server.URL, state.Credential)
	if err != nil {
		t.Fatal(err)
	}
	runner := &Runner{StatePath: filepath.Join(t.TempDir(), "state.json"), State: state, Client: client}
	if err := runner.RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	if logCalls.Load() != 1 {
		t.Fatalf("log uploads = %d", logCalls.Load())
	}
}

func TestNewClientRejectsEmbeddedCredentials(t *testing.T) {
	if _, err := NewClient("https://user:pass@example.com", "secret"); err == nil {
		t.Fatal("embedded URL credentials were accepted")
	}
}

func TestClientRefusesRedirects(t *testing.T) {
	var destinationCalled atomic.Bool
	destination := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		destinationCalled.Store(true)
	}))
	defer destination.Close()
	redirect := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, destination.URL, http.StatusTemporaryRedirect)
	}))
	defer redirect.Close()
	client, err := NewClient(redirect.URL, "secret")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Config(context.Background()); err == nil || !strings.Contains(err.Error(), "refuses HTTP redirects") {
		t.Fatalf("redirect error = %v", err)
	}
	if destinationCalled.Load() {
		t.Fatal("redirect destination received a collector request")
	}
}
