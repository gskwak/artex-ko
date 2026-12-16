package db

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/uuid"
)

func TestBlueSuggestionDecisionsActivateOnlyOnApproval(t *testing.T) {
	database := openBlueAssetTestDB(t)
	ctx := context.Background()
	asset, err := database.CreateBlueAsset(ctx, BlueAsset{
		Kind: "application", Identifier: "suggestion-" + uuid.NewString(), Label: "Suggestion test",
	})
	if err != nil {
		t.Fatal(err)
	}
	var ruleIDs []int64
	t.Cleanup(func() {
		_, _ = database.Exec(`DELETE FROM blue_assets WHERE id=$1`, asset.ID)
		for _, id := range ruleIDs {
			_, _ = database.Exec(`DELETE FROM blue_rules WHERE id=$1`, id)
		}
	})

	rule, err := database.CreateBlueRule(ctx, BlueRule{
		Name: "Agent draft", Field: "message", Operator: "contains", Value: "attack",
		Enabled: false, Status: "draft", Origin: "agent",
	})
	if err != nil {
		t.Fatal(err)
	}
	ruleIDs = append(ruleIDs, rule.ID)
	draft, _ := json.Marshal(map[string]any{"name": rule.Name})
	suggestion, err := database.CreateBlueSuggestion(ctx, BlueSuggestion{
		AssetID: asset.ID, Kind: "rule", Draft: draft, TestResult: json.RawMessage(`{"matched":1}`), RuleID: &rule.ID,
	})
	if err != nil {
		t.Fatal(err)
	}
	decided, err := database.DecideBlueSuggestion(ctx, suggestion.ID, "approved", "reviewed")
	if err != nil || decided.Status != "approved" || decided.DecidedAt == nil {
		t.Fatalf("approve suggestion: %+v, %v", decided, err)
	}
	active, err := database.GetBlueRule(ctx, rule.ID)
	if err != nil || !active.Enabled || active.Status != "active" {
		t.Fatalf("approved rule = %+v, %v", active, err)
	}
	if _, err := database.DecideBlueSuggestion(ctx, suggestion.ID, "rejected", "late"); !errors.Is(err, ErrBlueConflict) {
		t.Fatalf("second decision error = %v", err)
	}

	filterDraft := json.RawMessage(`{"kind":"packet","spec":{"interfaces":["eth0"],"mode":"metadata","payload":false}}`)
	filterSuggestion, err := database.CreateBlueSuggestion(ctx, BlueSuggestion{
		AssetID: asset.ID, Kind: "filter", Draft: filterDraft, TestResult: json.RawMessage(`{"validated":true}`),
	})
	if err != nil {
		t.Fatal(err)
	}
	approvedFilter, err := database.DecideBlueSuggestion(ctx, filterSuggestion.ID, "approved", "safe metadata filter")
	if err != nil || approvedFilter.CollectionConfigID == nil {
		t.Fatalf("approve filter: %+v, %v", approvedFilter, err)
	}
	config, err := database.GetBlueCollectionConfig(ctx, asset.ID, "packet")
	if err != nil || config == nil || config.CreatedBy != "agent-draft" || config.ID != *approvedFilter.CollectionConfigID {
		t.Fatalf("approved config = %+v, %v", config, err)
	}
}
