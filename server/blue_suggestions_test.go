package server

import (
	"context"
	"encoding/json"
	"fmt"
	"iter"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/artex/db"
	"github.com/Autumn-27/norma/llm"
)

type suggestionTestProvider struct {
	output  string
	request llm.CompletionRequest
}

func (*suggestionTestProvider) Stream(context.Context, llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(func(llm.StreamEvent, error) bool) {}
}

func (provider *suggestionTestProvider) Complete(_ context.Context, request llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	provider.request = request
	return llm.Message{Role: llm.RoleAssistant, Content: []llm.ContentBlock{llm.TextBlock(provider.output)}},
		"end_turn", llm.Usage{}, nil
}

func TestBlueSuggestionGenerationAndApprovalPG(t *testing.T) {
	dsn := strings.TrimSpace(os.Getenv("ARTEX_BLUE_TEST_PG_DSN"))
	if dsn == "" {
		t.Skip("set ARTEX_BLUE_TEST_PG_DSN to a disposable PostgreSQL test database")
	}
	pg, err := db.Open(dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pg.Close() })
	asset, err := pg.CreateBlueAsset(t.Context(), db.BlueAsset{
		Kind: "application", Identifier: fmt.Sprintf("suggestion-api-%d", time.Now().UnixNano()), Label: "Suggestion API",
	})
	if err != nil {
		t.Fatal(err)
	}
	var eventID, ruleID int64
	t.Cleanup(func() {
		_, _ = pg.Exec(`DELETE FROM blue_assets WHERE id=$1`, asset.ID)
		if ruleID > 0 {
			_, _ = pg.Exec(`DELETE FROM blue_rules WHERE id=$1`, ruleID)
		}
	})
	if err := pg.QueryRow(`INSERT INTO blue_events
		(asset_id,source,event_type,severity,message,occurred_at,raw)
		VALUES ($1,'nginx','network.http','high',$2,now(),$3::jsonb) RETURNING id`,
		asset.ID, "GET /items?id=' OR 1=1", `{"path":"/items?id=' OR 1=1"}`).Scan(&eventID); err != nil {
		t.Fatal(err)
	}
	provider := &suggestionTestProvider{output: fmt.Sprintf(`{"rules":[{"name":"Possible SQL injection","description":"Tautology in HTTP request","sigma_yaml":"title: Possible SQL injection\ndetection:\n  selection:\n    message|contains: OR 1=1\n  condition: selection","severity":"high","rationale":"The request contains a tautology.","false_positives":["Security testing"],"attack_ids":["T1190"],"evidence_event_ids":[%d]}],"filters":[]}`, eventID)}
	server := &Server{m: &Manager{pg: pg}, ctx: context.Background(), jwtKey: []byte(strings.Repeat("j", 32)),
		llmOn: true, llmProv: provider}
	handler := server.Handler()
	token, err := signJWT(server.signingKey(server.readPassHash()))
	if err != nil {
		t.Fatal(err)
	}
	var generated struct {
		Suggestions []db.BlueSuggestion `json:"suggestions"`
		Warnings    []string            `json:"warnings"`
	}
	path := fmt.Sprintf("/api/blue/assets/%d/suggestions", asset.ID)
	blueAPIRequest(t, handler, token, http.MethodPost, path, map[string]any{}, http.StatusCreated, &generated)
	if len(generated.Suggestions) != 1 || len(generated.Warnings) != 0 || generated.Suggestions[0].RuleID == nil {
		t.Fatalf("generated = %+v", generated)
	}
	ruleID = *generated.Suggestions[0].RuleID
	if len(provider.request.Tools) != 0 || len(provider.request.Messages) != 1 {
		t.Fatalf("suggestion model request was not tool-free: %+v", provider.request)
	}
	rule, err := pg.GetBlueRule(t.Context(), ruleID)
	if err != nil || rule.Enabled || rule.Status != "draft" || rule.Origin != "agent" {
		t.Fatalf("stored draft rule = %+v, %v", rule, err)
	}
	var testResult blueSuggestionTestResult
	if err := json.Unmarshal(generated.Suggestions[0].TestResult, &testResult); err != nil || testResult.Matched != 1 {
		t.Fatalf("automatic test result = %+v, %v", testResult, err)
	}
	blueAPIRequest(t, handler, token, http.MethodPatch, fmt.Sprintf("/api/blue/rules/%d", ruleID),
		map[string]any{"enabled": true}, http.StatusConflict, nil)
	var decided db.BlueSuggestion
	blueAPIRequest(t, handler, token, http.MethodPost,
		fmt.Sprintf("/api/blue/suggestions/%d/decision", generated.Suggestions[0].ID),
		map[string]any{"decision": "approved", "note": "reviewed"}, http.StatusOK, &decided)
	rule, err = pg.GetBlueRule(t.Context(), ruleID)
	if err != nil || !rule.Enabled || rule.Status != "active" || decided.Status != "approved" {
		t.Fatalf("approved rule/suggestion = %+v / %+v, %v", rule, decided, err)
	}
}
