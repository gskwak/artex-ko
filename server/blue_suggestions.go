package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Autumn-27/artex/blue/detection"
	"github.com/Autumn-27/artex/blue/suggestion"
	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/transcript"
)

const blueSuggestionTimeout = 2 * time.Minute

var blueSuggestionSlots = make(chan struct{}, 2)

func (s *Server) registerBlueSuggestionRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/blue/assets/{id}/suggestions", s.blueListAssetSuggestions)
	mux.HandleFunc("POST /api/blue/assets/{id}/suggestions", s.blueCreateAssetSuggestions)
	mux.HandleFunc("GET /api/blue/suggestions/{id}", s.blueGetSuggestion)
	mux.HandleFunc("POST /api/blue/suggestions/{id}/decision", s.blueDecideSuggestion)
}

type blueSuggestionTestResult struct {
	Scanned int             `json:"scanned"`
	Matched int             `json:"matched"`
	Matches []blueRuleMatch `json:"matches"`
}

func blueTestSuggestedRule(ctx context.Context, pg *db.DB, assetID int64, rule db.BlueRule) (blueSuggestionTestResult, error) {
	compiled, err := blueCompileRule(rule)
	if err != nil {
		return blueSuggestionTestResult{}, err
	}
	events, err := pg.ListBlueEventsByAsset(ctx, assetID, 1000)
	if err != nil {
		return blueSuggestionTestResult{}, err
	}
	result := blueSuggestionTestResult{Scanned: len(events), Matches: []blueRuleMatch{}}
	for _, event := range events {
		if !compiled.Match(blueEventFields(event)) {
			continue
		}
		result.Matched++
		if len(result.Matches) < 20 {
			result.Matches = append(result.Matches, blueRuleMatch{
				EventID: event.ID, Source: event.Source, EventType: event.EventType,
				Message: event.Message, OccurredAt: event.OccurredAt,
			})
		}
	}
	return result, nil
}

func blueSuggestionInput(ctx context.Context, pg *db.DB, asset *db.BlueAsset, eventLimit int, validationRunID *int64) (suggestion.Input, error) {
	configs, err := pg.ListBlueCollectionConfigs(ctx, asset.ID)
	if err != nil {
		return suggestion.Input{}, err
	}
	events, err := pg.ListBlueEventsByAsset(ctx, asset.ID, eventLimit+1)
	if err != nil {
		return suggestion.Input{}, err
	}
	rules, err := pg.ListBlueRules(ctx, suggestion.MaxRules, 0)
	if err != nil {
		return suggestion.Input{}, err
	}
	in := suggestion.Input{Asset: suggestion.Asset{
		ID: asset.ID, Kind: asset.Kind, Identifier: asset.Identifier, Label: asset.Label, Notes: asset.Notes,
	}, EventsTruncated: len(events) > eventLimit}
	for _, config := range configs {
		in.Configs = append(in.Configs, suggestion.Config{Kind: config.Kind, Spec: config.Spec})
	}
	for _, event := range events {
		if len(in.Events) >= eventLimit {
			break
		}
		in.Events = append(in.Events, suggestion.Event{
			ID: event.ID, Source: event.Source, EventType: event.EventType, Severity: event.Severity,
			Message: event.Message, OccurredAt: event.OccurredAt, Raw: event.Raw,
		})
	}
	for _, rule := range rules {
		in.ExistingRules = append(in.ExistingRules, suggestion.ExistingRule{
			ID: rule.ID, Name: rule.Name, Definition: rule.Definition, Enabled: rule.Enabled,
		})
	}
	if validationRunID != nil {
		validation, err := pg.GetBlueValidation(ctx, *validationRunID)
		if err != nil {
			return suggestion.Input{}, err
		}
		if validation == nil || validation.Run.AssetID != asset.ID {
			return suggestion.Input{}, db.ErrBlueValidationUnavailable
		}
		for _, step := range validation.Steps {
			if step.Detected || len(in.MissedSteps) >= 100 {
				continue
			}
			in.MissedSteps = append(in.MissedSteps, suggestion.MissedStep{
				ValidationRunID: validation.Run.ID, RedTaskID: validation.Run.RedTaskID,
				RedIntentID: step.RedIntentID, Title: step.Title, StartAt: step.StartAt, EndAt: step.EndAt,
			})
		}
	}
	return in, nil
}

func (s *Server) blueCreateAssetSuggestions(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	var req struct {
		EventLimit      int    `json:"event_limit"`
		ValidationRunID *int64 `json:"validation_run_id"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	if req.EventLimit == 0 {
		req.EventLimit = suggestion.MaxEvents
	}
	if req.EventLimit < 1 || req.EventLimit > suggestion.MaxEvents {
		writeErr(w, http.StatusBadRequest, "event_limit must be between 1 and 60")
		return
	}
	if req.ValidationRunID != nil && *req.ValidationRunID <= 0 {
		writeErr(w, http.StatusBadRequest, "validation_run_id must be positive")
		return
	}
	asset, err := pg.GetBlueAsset(r.Context(), assetID)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if asset == nil {
		writeErr(w, http.StatusNotFound, "asset not found")
		return
	}
	if asset.Status != "active" {
		writeErr(w, http.StatusConflict, "archive asset cannot receive suggestions")
		return
	}
	input, err := blueSuggestionInput(r.Context(), pg, asset, req.EventLimit, req.ValidationRunID)
	if errors.Is(err, db.ErrBlueValidationUnavailable) {
		writeErr(w, http.StatusConflict, "validation run is unavailable for this asset")
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	if len(input.Events) == 0 {
		writeErr(w, http.StatusConflict, "asset has no events to analyze")
		return
	}
	provider, cfg, ok := s.globalProvider()
	if !ok {
		writeErr(w, http.StatusServiceUnavailable, "configure a model before generating suggestions")
		return
	}
	select {
	case blueSuggestionSlots <- struct{}{}:
		defer func() { <-blueSuggestionSlots }()
	default:
		writeErr(w, http.StatusTooManyRequests, "suggestion capacity is busy; retry shortly")
		return
	}
	runCtx, cancel := context.WithTimeout(r.Context(), blueSuggestionTimeout)
	defer cancel()
	runCtx = transcript.WithSessionID(runCtx, "blue-suggestion-"+strconv.FormatInt(assetID, 10)+"-"+strconv.FormatInt(time.Now().UnixNano(), 10))
	output, err := suggestion.Generate(runCtx, provider, input, cfg.MaxTokens)
	if err != nil {
		writeErr(w, http.StatusBadGateway, "suggestion model response failed validation")
		return
	}
	created := make([]db.BlueSuggestion, 0, len(output.Rules)+len(output.Filters))
	warnings := []string{}
	for index, draft := range output.Rules {
		definition, err := detection.ConvertSigmaYAML([]byte(draft.SigmaYAML))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("rule draft %d was discarded: invalid Sigma", index+1))
			continue
		}
		rationale := draft.Rationale
		if len(draft.FalsePositives) != 0 {
			rationale += "\n\nExpected false positives: " + strings.Join(draft.FalsePositives, "; ")
		}
		rule := db.BlueRule{
			Name: draft.Name, Description: draft.Description, Definition: definition,
			Severity: draft.Severity, Enabled: false, Status: "draft", Origin: "agent",
			Rationale: rationale, AttackIDs: draft.AttackIDs,
		}
		testResult, err := blueTestSuggestedRule(r.Context(), pg, assetID, rule)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("rule draft %d was discarded: automatic test failed", index+1))
			continue
		}
		storedRule, err := pg.CreateBlueRule(r.Context(), rule)
		if err != nil {
			blueInternal(w, err)
			return
		}
		draftJSON, _ := json.Marshal(draft)
		testJSON, _ := json.Marshal(testResult)
		stored, err := pg.CreateBlueSuggestion(r.Context(), db.BlueSuggestion{
			AssetID: assetID, ValidationRunID: req.ValidationRunID, Kind: "rule", Draft: draftJSON, TestResult: testJSON, RuleID: &storedRule.ID,
		})
		if err != nil {
			_, _ = pg.ExecContext(r.Context(), `DELETE FROM blue_rules WHERE id=$1 AND status='draft' AND origin='agent'`, storedRule.ID)
			blueInternal(w, err)
			return
		}
		created = append(created, *stored)
	}
	for index, draft := range output.Filters {
		if draft.Kind == "packet" {
			var packet struct {
				Mode    string `json:"mode"`
				Payload bool   `json:"payload"`
			}
			if err := json.Unmarshal(draft.Spec, &packet); err != nil || (packet.Mode != "" && packet.Mode != "metadata") || packet.Payload {
				warnings = append(warnings, fmt.Sprintf("filter draft %d was discarded: packet drafts must be metadata-only", index+1))
				continue
			}
		}
		if err := validateBlueCollectionDocument(draft.Kind, draft.Spec); err != nil {
			warnings = append(warnings, fmt.Sprintf("filter draft %d was discarded: invalid declarative config", index+1))
			continue
		}
		draftJSON, _ := json.Marshal(draft)
		stored, err := pg.CreateBlueSuggestion(r.Context(), db.BlueSuggestion{
			AssetID: assetID, ValidationRunID: req.ValidationRunID, Kind: "filter", Draft: draftJSON, TestResult: json.RawMessage(`{"validated":true}`),
		})
		if err != nil {
			blueInternal(w, err)
			return
		}
		created = append(created, *stored)
	}
	writeJSON(w, http.StatusCreated, map[string]any{"suggestions": created, "warnings": warnings})
}

func (s *Server) blueListAssetSuggestions(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	assetID, ok := blueAssetIDParam(w, r)
	if !ok {
		return
	}
	limit, offset, ok := blueLimitOffset(w, r)
	if !ok {
		return
	}
	items, err := pg.ListBlueSuggestions(r.Context(), assetID, limit, offset)
	if err != nil {
		blueInternal(w, err)
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) blueGetSuggestion(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := blueID(w, r)
	if !ok {
		return
	}
	item, err := pg.GetBlueSuggestion(r.Context(), id)
	if err != nil {
		blueInternal(w, err)
		return
	}
	if item == nil {
		writeErr(w, http.StatusNotFound, "suggestion not found")
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (s *Server) blueDecideSuggestion(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := blueID(w, r)
	if !ok {
		return
	}
	var req struct {
		Decision string `json:"decision"`
		Note     string `json:"note"`
	}
	if !decodeBlueJSON(w, r, &req) {
		return
	}
	if (req.Decision != "approved" && req.Decision != "rejected") || len(req.Note) > 10000 {
		writeErr(w, http.StatusBadRequest, "decision must be approved or rejected")
		return
	}
	if req.Decision == "approved" {
		pending, err := pg.GetBlueSuggestion(r.Context(), id)
		if err != nil {
			blueInternal(w, err)
			return
		}
		if pending == nil {
			writeErr(w, http.StatusNotFound, "suggestion not found")
			return
		}
		if pending.Kind == "filter" {
			var draft struct {
				Kind string          `json:"kind"`
				Spec json.RawMessage `json:"spec"`
			}
			if err := json.Unmarshal(pending.Draft, &draft); err != nil || validateBlueCollectionDocument(draft.Kind, draft.Spec) != nil {
				writeErr(w, http.StatusConflict, "stored filter draft no longer passes validation")
				return
			}
			if draft.Kind == "packet" {
				var packet struct {
					Mode    string `json:"mode"`
					Payload bool   `json:"payload"`
				}
				if json.Unmarshal(draft.Spec, &packet) != nil || (packet.Mode != "" && packet.Mode != "metadata") || packet.Payload {
					writeErr(w, http.StatusConflict, "stored packet filter is not metadata-only")
					return
				}
			}
		}
	}
	item, err := pg.DecideBlueSuggestion(r.Context(), id, req.Decision, req.Note)
	if errors.Is(err, db.ErrBlueConflict) {
		writeErr(w, http.StatusConflict, "suggestion was already decided")
		return
	}
	if blueAssetUnavailable(w, err) {
		return
	}
	if err != nil {
		blueInternal(w, err)
		return
	}
	if item == nil {
		writeErr(w, http.StatusNotFound, "suggestion not found")
		return
	}
	writeJSON(w, http.StatusOK, item)
}
