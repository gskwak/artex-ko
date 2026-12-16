package server

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
)

func TestBlueAgentCredentialBoundary(t *testing.T) {
	s := &Server{m: &Manager{}, jwtKey: []byte(strings.Repeat("c", 32))}
	h := s.Handler()
	blueAPIRequest(t, h, "", http.MethodPost, "/api/blue/agent/heartbeat", map[string]any{}, http.StatusUnauthorized, nil)
	blueAPIRequest(t, h, "", http.MethodGet, "/api/blue/agent/config", nil, http.StatusUnauthorized, nil)
	blueAPIRequest(t, h, "", http.MethodPost, "/api/blue/agent/logs", map[string]any{}, http.StatusUnauthorized, nil)
	blueAPIRequest(t, h, "", http.MethodPost, "/api/blue/agent/enroll", map[string]any{}, http.StatusBadRequest, nil)
	blueAPIRequest(t, h, "", http.MethodGet, "/api/blue/agent/future-route", nil, http.StatusUnauthorized, nil)
	// A collector-shaped secret must not bypass JWT on administrator routes.
	blueAPIRequest(t, h, "collector-secret", http.MethodGet, "/api/blue/assets", nil, http.StatusUnauthorized, nil)
}

func TestBlueAgentEnrollmentAndLogIngestPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ARTEX_BLUE_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("set ARTEX_BLUE_TEST_PG_DSN to a disposable PostgreSQL test database")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	s := &Server{m: &Manager{pg: pg}, jwtKey: []byte(strings.Repeat("d", 32))}
	h := s.Handler()
	admin, err := signJWT(s.signingKey(s.readPassHash()))
	if err != nil {
		t.Fatal(err)
	}

	fixture := "blue-agent-" + strconv.FormatInt(time.Now().UnixNano(), 36)
	var assetID, eventID int64
	t.Cleanup(func() {
		ctx := context.Background()
		if eventID != 0 {
			_, _ = pg.ExecContext(ctx, `DELETE FROM blue_events WHERE id=$1`, eventID)
		}
		if assetID != 0 {
			_, _ = pg.ExecContext(ctx, `DELETE FROM blue_assets WHERE id=$1`, assetID)
		}
	})
	var asset db.BlueAsset
	blueAPIRequest(t, h, admin, http.MethodPost, "/api/blue/assets", map[string]any{
		"kind": "host", "identifier": fixture, "label": "Collector fixture",
	}, http.StatusCreated, &asset)
	assetID = asset.ID

	var enrollment struct {
		Token string `json:"token"`
	}
	blueAPIRequest(t, h, admin, http.MethodPost, fmt.Sprintf("/api/blue/assets/%d/enrollment-tokens", assetID), nil, http.StatusCreated, &enrollment)
	if enrollment.Token == "" {
		t.Fatal("enrollment token was not returned")
	}
	var enrolled struct {
		Credential string            `json:"credential"`
		Agent      db.BlueAssetAgent `json:"agent"`
	}
	enrollBody := map[string]any{"token": enrollment.Token, "hostname": "fixture-host", "os": "linux", "version": "test", "interfaces": []any{"lo"}}
	blueAPIRequest(t, h, "", http.MethodPost, "/api/blue/agent/enroll", enrollBody, http.StatusCreated, &enrolled)
	if enrolled.Credential == "" || enrolled.Agent.AssetID != assetID {
		t.Fatalf("enrolled = %+v", enrolled)
	}
	blueAPIRequest(t, h, "", http.MethodPost, "/api/blue/agent/enroll", enrollBody, http.StatusUnauthorized, nil)

	var config db.BlueCollectionConfig
	blueAPIRequest(t, h, admin, http.MethodPut, fmt.Sprintf("/api/blue/assets/%d/collection/log", assetID), map[string]any{
		"spec": map[string]any{"inputs": []any{map[string]any{"type": "file", "path": "/var/log/app.jsonl"}}, "batch_size": 100},
	}, http.StatusCreated, &config)
	if config.Version != 1 {
		t.Fatalf("config version = %d", config.Version)
	}
	blueAPIRequest(t, h, admin, http.MethodPut, fmt.Sprintf("/api/blue/assets/%d/collection/log", assetID), map[string]any{
		"spec": map[string]any{"command": "cat /etc/passwd"},
	}, http.StatusBadRequest, nil)
	var heartbeat struct {
		ConfigVersions map[string]int64 `json:"config_versions"`
	}
	blueAPIRequest(t, h, enrolled.Credential, http.MethodPost, "/api/blue/agent/heartbeat", map[string]any{
		"hostname": "fixture-host", "os": "linux", "version": "test-2", "interfaces": []any{"lo", "eth0"},
	}, http.StatusOK, &heartbeat)
	if heartbeat.ConfigVersions["log"] != 1 {
		t.Fatalf("config versions = %+v", heartbeat.ConfigVersions)
	}

	var imported struct {
		Events []db.BlueEvent `json:"events"`
	}
	blueAPIRequest(t, h, enrolled.Credential, http.MethodPost, "/api/blue/agent/logs", map[string]any{"events": []any{map[string]any{
		"source": fixture + ".app", "external_id": "one", "event_type": "application.request", "severity": "low",
		"asset_id": assetID + 999, "case_id": assetID + 999, "message": "GET /health", "raw": map[string]any{"path": "/health"},
	}}}, http.StatusCreated, &imported)
	if len(imported.Events) != 1 || imported.Events[0].AssetID == nil || *imported.Events[0].AssetID != assetID || imported.Events[0].CaseID != nil {
		t.Fatalf("agent attribution was not enforced: %+v", imported.Events)
	}
	eventID = imported.Events[0].ID

	var rotated struct {
		Credential string `json:"credential"`
	}
	blueAPIRequest(t, h, admin, http.MethodPost, fmt.Sprintf("/api/blue/assets/%d/agent/rotate", assetID), nil, http.StatusOK, &rotated)
	blueAPIRequest(t, h, enrolled.Credential, http.MethodGet, "/api/blue/agent/config", nil, http.StatusUnauthorized, nil)
	blueAPIRequest(t, h, rotated.Credential, http.MethodGet, "/api/blue/agent/config", nil, http.StatusOK, nil)
	blueAPIRequest(t, h, admin, http.MethodDelete, fmt.Sprintf("/api/blue/assets/%d/agent", assetID), nil, http.StatusNoContent, nil)
	blueAPIRequest(t, h, rotated.Credential, http.MethodGet, "/api/blue/agent/config", nil, http.StatusUnauthorized, nil)
}
