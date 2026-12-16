package server

import (
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/db"
)

const (
	blueEnrollmentTTL  = 30 * time.Minute
	blueAgentSecretLen = 48
)

func (s *Server) registerBlueAgentRoutes(mux *http.ServeMux) {
	// Administrator routes remain protected by the normal JWT middleware.
	mux.HandleFunc("POST /api/blue/assets/{id}/enrollment-tokens", s.blueCreateEnrollmentToken)
	mux.HandleFunc("GET /api/blue/assets/{id}/agent", s.blueGetAssetAgent)
	mux.HandleFunc("POST /api/blue/assets/{id}/agent/rotate", s.blueRotateAssetAgent)
	mux.HandleFunc("DELETE /api/blue/assets/{id}/agent", s.blueRevokeAssetAgent)
	mux.HandleFunc("GET /api/blue/assets/{id}/collection/{kind}", s.blueGetCollectionConfig)
	mux.HandleFunc("PUT /api/blue/assets/{id}/collection/{kind}", s.bluePutCollectionConfig)
	mux.HandleFunc("POST /api/blue/assets/{id}/pcap-requests", s.blueCreatePcapRequest)
	mux.HandleFunc("GET /api/blue/assets/{id}/pcaps", s.blueListAssetPcaps)
	mux.HandleFunc("GET /api/blue/cases/{id}/pcaps", s.blueListCasePcaps)
	mux.HandleFunc("GET /api/blue/pcaps", s.blueListPcaps)
	mux.HandleFunc("GET /api/blue/pcaps/{id}/download", s.blueDownloadPcap)

	// These routes bypass JWT and are each gated below by a narrow collector
	// credential. They deliberately expose no generic command endpoint.
	mux.HandleFunc("POST /api/blue/agent/enroll", s.blueAgentEnroll)
	mux.HandleFunc("POST /api/blue/agent/heartbeat", s.blueAgentHeartbeat)
	mux.HandleFunc("GET /api/blue/agent/config", s.blueAgentConfig)
	mux.HandleFunc("POST /api/blue/agent/logs", s.blueAgentLogs)
	mux.HandleFunc("POST /api/blue/agent/traffic", s.blueAgentTraffic)
	mux.HandleFunc("POST /api/blue/agent/pcap", s.blueAgentPcap)
}

func blueSecretHash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

func blueBearer(r *http.Request) string {
	h := strings.TrimSpace(r.Header.Get("Authorization"))
	if len(h) > 7 && strings.EqualFold(h[:7], "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func blueAssetIDParam(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id <= 0 {
		writeErr(w, http.StatusBadRequest, "invalid asset id")
		return 0, false
	}
	return id, true
}

func (s *Server) blueCreateEnrollmentToken(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	secret, err := randomToken(blueAgentSecretLen)
	if err != nil {
		blueInternal(w, err)
		return
	}
	expires := time.Now().UTC().Add(blueEnrollmentTTL)
	item, err := pg.CreateBlueEnrollmentToken(r.Context(), assetID, blueSecretHash(secret), expires)
	if blueAssetUnavailable(w, err) {
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"id": item.ID, "asset_id": item.AssetID, "token": secret,
		"expires_at": item.ExpiresAt,
	})
}

func blueAgentResponse(a *db.BlueAssetAgent) map[string]any {
	online := a.Status == "active" && a.LastSeenAt != nil && time.Since(*a.LastSeenAt) <= 2*time.Minute
	return map[string]any{
		"id": a.ID, "asset_id": a.AssetID, "status": a.Status, "online": online,
		"hostname": a.Hostname, "os": a.OS, "version": a.Version,
		"interfaces": a.Interfaces, "last_seen_at": a.LastSeenAt,
		"revoked_at": a.RevokedAt, "created_at": a.CreatedAt, "updated_at": a.UpdatedAt,
	}
}

func (s *Server) blueGetAssetAgent(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	a, err := pg.GetBlueAssetAgent(r.Context(), assetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if a == nil {
		writeErr(w, http.StatusNotFound, "asset agent not found")
		return
	}
	writeJSON(w, http.StatusOK, blueAgentResponse(a))
}

func (s *Server) blueRotateAssetAgent(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	secret, err := randomToken(blueAgentSecretLen)
	if err != nil {
		blueInternal(w, err)
		return
	}
	a, err := pg.RotateBlueAssetAgent(r.Context(), assetID, blueSecretHash(secret))
	if errors.Is(err, sql.ErrNoRows) {
		writeErr(w, http.StatusNotFound, "asset agent not found")
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"agent": blueAgentResponse(a), "credential": secret})
}

func (s *Server) blueRevokeAssetAgent(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	changed, err := pg.RevokeBlueAssetAgent(r.Context(), assetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if !changed {
		writeErr(w, http.StatusNotFound, "active asset agent not found")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func blueCollectionKind(w http.ResponseWriter, r *http.Request) (string, bool) {
	kind := strings.TrimSpace(r.PathValue("kind"))
	if kind != "log" && kind != "packet" {
		writeErr(w, http.StatusBadRequest, "collection kind must be log or packet")
		return "", false
	}
	return kind, true
}

func (s *Server) blueGetCollectionConfig(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	kind, ok := blueCollectionKind(w, r)
	if !ok {
		return
	}
	c, err := pg.GetBlueCollectionConfig(r.Context(), assetID, kind)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if c == nil {
		writeErr(w, http.StatusNotFound, "collection config not found")
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func hasForbiddenCollectorKey(v any) bool {
	switch x := v.(type) {
	case map[string]any:
		for key, value := range x {
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "command", "commands", "exec", "execute", "shell", "script":
				return true
			}
			if hasForbiddenCollectorKey(value) {
				return true
			}
		}
	case []any:
		for _, value := range x {
			if hasForbiddenCollectorKey(value) {
				return true
			}
		}
	}
	return false
}

func validateBlueCollectionDocument(kind string, raw json.RawMessage) error {
	var decoded any
	if len(raw) == 0 || len(raw) > 256<<10 || json.Unmarshal(raw, &decoded) != nil {
		return errors.New("spec must be a JSON object no larger than 256 KiB")
	}
	if _, object := decoded.(map[string]any); !object || hasForbiddenCollectorKey(decoded) {
		return errors.New("spec must be declarative and cannot contain command execution fields")
	}
	return validateBlueCollectionSpec(kind, raw)
}

func validateBlueCollectionSpec(kind string, raw json.RawMessage) error {
	switch kind {
	case "log":
		var spec struct {
			Inputs    []json.RawMessage `json:"inputs"`
			BatchSize int               `json:"batch_size"`
		}
		if err := json.Unmarshal(raw, &spec); err != nil {
			return err
		}
		if len(spec.Inputs) > 100 {
			return errors.New("log collection accepts at most 100 inputs")
		}
		if spec.BatchSize < 0 || spec.BatchSize > maxBlueImportItems {
			return errors.New("log batch_size must be between 1 and 500 when set")
		}
	case "packet":
		var spec struct {
			Interfaces     []string `json:"interfaces"`
			BPF            string   `json:"bpf"`
			Mode           string   `json:"mode"`
			Payload        bool     `json:"payload"`
			PayloadConsent bool     `json:"payload_consent"`
			RingMinutes    int      `json:"ring_minutes"`
			RingMB         int      `json:"ring_mb"`
			CaptureSeconds int      `json:"capture_seconds"`
			MaxPackets     int      `json:"max_packets"`
			MaxEvents      int      `json:"max_events"`
			SnapshotLength int      `json:"snapshot_length"`
		}
		if err := json.Unmarshal(raw, &spec); err != nil {
			return err
		}
		if spec.Mode == "" {
			spec.Mode = "metadata"
		}
		if spec.Mode != "metadata" && spec.Mode != "pcap_ring" {
			return errors.New("packet mode must be metadata or pcap_ring")
		}
		if len(spec.Interfaces) > 64 || len(spec.BPF) > 2000 {
			return errors.New("packet interfaces or BPF filter is too large")
		}
		for _, name := range spec.Interfaces {
			if strings.TrimSpace(name) == "" || len(name) > 255 {
				return errors.New("packet interface names must be 1..255 characters")
			}
		}
		if spec.Payload && !spec.PayloadConsent {
			return errors.New("payload capture requires payload_consent=true")
		}
		if spec.Mode == "pcap_ring" && (!spec.Payload || !spec.PayloadConsent) {
			return errors.New("pcap_ring requires payload=true and payload_consent=true")
		}
		if spec.Mode == "pcap_ring" && spec.RingMinutes == 0 && spec.RingMB == 0 {
			return errors.New("pcap_ring requires ring_minutes or ring_mb")
		}
		if spec.Mode == "pcap_ring" && len(spec.Interfaces) != 1 {
			return errors.New("pcap_ring currently requires exactly one interface")
		}
		if spec.RingMinutes < 0 || spec.RingMinutes > 1440 || spec.RingMB < 0 || spec.RingMB > 10240 {
			return errors.New("packet ring limits are out of range")
		}
		if (spec.CaptureSeconds != 0 && spec.CaptureSeconds < 1) || spec.CaptureSeconds > 30 ||
			(spec.MaxPackets != 0 && spec.MaxPackets < 1) || spec.MaxPackets > 10000 ||
			(spec.MaxEvents != 0 && spec.MaxEvents < 1) || spec.MaxEvents > maxBlueImportItems ||
			(spec.SnapshotLength != 0 && spec.SnapshotLength < 256) || spec.SnapshotLength > 65535 {
			return errors.New("packet capture limits are out of range")
		}
	}
	return nil
}

func (s *Server) bluePutCollectionConfig(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	kind, ok := blueCollectionKind(w, r)
	if !ok {
		return
	}
	var req struct {
		Spec json.RawMessage `json:"spec"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	if err := validateBlueCollectionDocument(kind, req.Spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid collection spec: "+err.Error())
		return
	}
	c, err := pg.PutBlueCollectionConfig(r.Context(), assetID, kind, req.Spec)
	if blueAssetUnavailable(w, err) {
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func blueInterfaces(raw json.RawMessage) (json.RawMessage, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return json.RawMessage(`[]`), true
	}
	if len(raw) > 64<<10 || !json.Valid(raw) {
		return nil, false
	}
	var value any
	if json.Unmarshal(raw, &value) != nil {
		return nil, false
	}
	if _, ok := value.([]any); !ok {
		return nil, false
	}
	return raw, true
}

func validBlueAgentMetadata(hostname, osName, version string) bool {
	return len(hostname) <= 255 && len(osName) <= 100 && len(version) <= 100
}

func (s *Server) blueAgentEnroll(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Token      string          `json:"token"`
		Hostname   string          `json:"hostname"`
		OS         string          `json:"os"`
		Version    string          `json:"version"`
		Interfaces json.RawMessage `json:"interfaces"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	req.Token = strings.TrimSpace(req.Token)
	req.Hostname = strings.TrimSpace(req.Hostname)
	req.OS = strings.TrimSpace(req.OS)
	req.Version = strings.TrimSpace(req.Version)
	interfaces, ok := blueInterfaces(req.Interfaces)
	if req.Token == "" || !ok || !validBlueAgentMetadata(req.Hostname, req.OS, req.Version) {
		writeErr(w, http.StatusBadRequest, "invalid enrollment request")
		return
	}
	pg := s.pg(w)
	if pg == nil {
		return
	}
	credential, err := randomToken(blueAgentSecretLen)
	if err != nil {
		blueInternal(w, err)
		return
	}
	a, err := pg.EnrollBlueAssetAgent(r.Context(), blueSecretHash(req.Token), blueSecretHash(credential),
		req.Hostname, req.OS, req.Version, interfaces)
	if errors.Is(err, db.ErrBlueEnrollmentInvalid) {
		writeErr(w, http.StatusUnauthorized, "enrollment token is invalid, expired, or already used")
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"agent": blueAgentResponse(a), "credential": credential})
}

func (s *Server) authenticateBlueAgent(w http.ResponseWriter, r *http.Request) (*db.DB, *db.BlueAssetAgent, bool) {
	secret := blueBearer(r)
	if secret == "" {
		writeErr(w, http.StatusUnauthorized, "asset agent credential is required")
		return nil, nil, false
	}
	pg := s.pg(w)
	if pg == nil {
		return nil, nil, false
	}
	a, err := pg.AuthenticateBlueAssetAgent(r.Context(), blueSecretHash(secret))
	if errors.Is(err, db.ErrBlueAgentUnauthorized) {
		writeErr(w, http.StatusUnauthorized, "asset agent credential is invalid or revoked")
		return nil, nil, false
	}
	if err != nil {
		blueInternal(w, err)
		return nil, nil, false
	}
	return pg, a, true
}

func (s *Server) blueAgentHeartbeat(w http.ResponseWriter, r *http.Request) {
	pg, a, ok := s.authenticateBlueAgent(w, r)
	if !ok {
		return
	}
	var req struct {
		Hostname   string          `json:"hostname"`
		OS         string          `json:"os"`
		Version    string          `json:"version"`
		Interfaces json.RawMessage `json:"interfaces"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	req.Hostname = strings.TrimSpace(req.Hostname)
	req.OS = strings.TrimSpace(req.OS)
	req.Version = strings.TrimSpace(req.Version)
	interfaces, valid := blueInterfaces(req.Interfaces)
	if !valid || !validBlueAgentMetadata(req.Hostname, req.OS, req.Version) {
		writeErr(w, http.StatusBadRequest, "invalid heartbeat")
		return
	}
	a, err := pg.HeartbeatBlueAssetAgent(r.Context(), a.ID, req.Hostname, req.OS, req.Version, interfaces)
	if err != nil {
		blueInternal(w, err)
		return
	}
	configs, err := pg.ListBlueCollectionConfigs(r.Context(), a.AssetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	versions := map[string]int64{}
	for _, c := range configs {
		versions[c.Kind] = c.Version
	}
	writeJSON(w, http.StatusOK, map[string]any{"agent": blueAgentResponse(a), "config_versions": versions})
}

func (s *Server) blueAgentConfig(w http.ResponseWriter, r *http.Request) {
	pg, a, ok := s.authenticateBlueAgent(w, r)
	if !ok {
		return
	}
	configs, err := pg.ListBlueCollectionConfigs(r.Context(), a.AssetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	requests, err := pg.ListPendingBluePcapRequests(r.Context(), a.AssetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"asset_id": a.AssetID, "configs": configs, "pcap_requests": requests})
}

func (s *Server) blueAgentLogs(w http.ResponseWriter, r *http.Request) {
	s.blueAgentImport(w, r, false)
}

func (s *Server) blueAgentTraffic(w http.ResponseWriter, r *http.Request) {
	s.blueAgentImport(w, r, true)
}

func validBlueAgentTrafficType(eventType string) bool {
	switch eventType {
	case "network.flow", "network.dns", "network.http", "network.tls":
		return true
	}
	return false
}

func (s *Server) blueAgentImport(w http.ResponseWriter, r *http.Request, traffic bool) {
	pg, agent, ok := s.authenticateBlueAgent(w, r)
	if !ok {
		return
	}
	var req struct {
		Events []db.BlueEvent `json:"events"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	if len(req.Events) == 0 || len(req.Events) > maxBlueImportItems {
		writeErr(w, http.StatusBadRequest, "events must contain between 1 and 500 records")
		return
	}
	asset, err := pg.GetBlueAsset(r.Context(), agent.AssetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if asset == nil || asset.Status != "active" {
		writeErr(w, http.StatusUnauthorized, "asset agent is unavailable")
		return
	}
	for i := range req.Events {
		ev := &req.Events[i]
		ev.CaseID = nil
		ev.AssetID = &agent.AssetID
		ev.Source = strings.TrimSpace(ev.Source)
		if ev.Source == "" {
			if traffic {
				ev.Source = fmt.Sprintf("agent:%d:traffic", agent.AssetID)
			} else {
				ev.Source = fmt.Sprintf("agent:%d", agent.AssetID)
			}
		}
		ev.ExternalID = strings.TrimSpace(ev.ExternalID)
		ev.EventType = strings.TrimSpace(ev.EventType)
		ev.Message = strings.TrimSpace(ev.Message)
		ev.Asset = strings.TrimSpace(ev.Asset)
		if ev.Asset == "" {
			ev.Asset = asset.Identifier
		}
		if ev.Source == "" || ev.EventType == "" || ev.Message == "" {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("events[%d] requires event_type and message", i))
			return
		}
		if traffic && !validBlueAgentTrafficType(ev.EventType) {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("events[%d] event_type must be network.flow, network.dns, network.http, or network.tls", i))
			return
		}
		if len(ev.Source) > 200 || len(ev.ExternalID) > 500 || len(ev.EventType) > 200 || len(ev.Asset) > 500 || len(ev.Message) > 10000 {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("events[%d] contains an oversized field", i))
			return
		}
		if ev.Severity == "" {
			ev.Severity = "info"
		}
		if !validBlueSeverity(ev.Severity) {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("events[%d] has invalid severity", i))
			return
		}
		if ev.OccurredAt.IsZero() {
			ev.OccurredAt = time.Now().UTC()
		}
		if len(ev.Raw) == 0 || bytes.Equal(bytes.TrimSpace(ev.Raw), []byte("null")) {
			ev.Raw = json.RawMessage(`{}`)
		}
		if !json.Valid(ev.Raw) {
			writeErr(w, http.StatusBadRequest, fmt.Sprintf("events[%d] has invalid raw JSON", i))
			return
		}
	}
	items, err := pg.ImportBlueEvents(r.Context(), req.Events)
	if blueAssetUnavailable(w, err) {
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	matched, created, detectionErrors, warnings := s.blueApplyEnabledRules(r, pg, items)
	writeJSON(w, http.StatusCreated, map[string]any{
		"imported": len(items), "events": items, "alerts_matched": matched, "alerts_created": created,
		"detection_errors": detectionErrors, "warnings": warnings,
	})
}
