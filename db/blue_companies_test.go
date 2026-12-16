package db

import (
	"context"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestBlueAssetDSLFieldsLogicAndParameters(t *testing.T) {
	dsl := `(kind==domain AND label=portal) OR company==Acme`
	where, args, err := blueAssetDSLQuery(dsl, "active", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(where, " OR ") || !strings.Contains(where, " AND ") || len(args) != 6 {
		t.Fatalf("unexpected blue DSL query: %s %+v", where, args)
	}
	if err := ValidateBlueAssetDSL(`task_id==7`); err == nil {
		t.Fatal("Red-only task_id was accepted in Blue DSL")
	}
	if err := ValidateBlueAssetDSL(`unknown==value`); err == nil {
		t.Fatal("unknown field was accepted")
	}
	payload := `x' OR TRUE --`
	where, args, err = blueAssetDSLQuery(`label=="`+payload+`"`, "", "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(where, payload) || args[0] != payload {
		t.Fatalf("value interpolated into SQL: %s %+v", where, args)
	}
}

func TestBlueCompanyScopeMatching(t *testing.T) {
	scopes := map[int64][]BlueCompanyScope{
		1: {{Kind: "domain", Value: "example.com"}, {Kind: "cidr", Value: "192.0.2.0/24"}},
	}
	for _, tc := range []struct {
		kind, identifier string
		want             int64
	}{
		{"domain", "app.example.com", 1},
		{"domain", "example.com", 1},
		{"domain", "notexample.com", 0},
		{"ip", "192.0.2.42", 1},
		{"ip", "192.0.3.42", 0},
		{"host", "app.example.com", 0},
		{"service", "https://app.example.com", 0},
	} {
		got := resolveBlueCompanyFromScopes(tc.kind, tc.identifier, scopes)
		if tc.want == 0 && got != nil || tc.want != 0 && (got == nil || *got != tc.want) {
			t.Errorf("%s %s: company=%v, want %d", tc.kind, tc.identifier, got, tc.want)
		}
	}
	scopes[2] = []BlueCompanyScope{{Kind: "domain", Value: "example.com"}}
	if got := resolveBlueCompanyFromScopes("domain", "app.example.com", scopes); got != nil {
		t.Fatalf("ambiguous scope assigned company %d", *got)
	}
}

func TestBlueCompanyScopeRejectsUnmatchableRules(t *testing.T) {
	for _, rule := range []ScopeInput{{Kind: "icp", Value: "12345678"}, {Kind: "keyword", Value: "business"}} {
		if _, err := parseBlueScopes([]ScopeInput{rule}); err != ErrBlueCompanyScopeInvalid {
			t.Fatalf("%s: got %v, want ErrBlueCompanyScopeInvalid", rule.Kind, err)
		}
	}
	if rules, err := parseBlueScopes([]ScopeInput{{Kind: "domain", Value: "example.com"}, {Kind: "ip", Value: "192.0.2.1"}, {Kind: "cidr", Value: "198.51.100.0/24"}}); err != nil || len(rules) != 3 {
		t.Fatalf("valid defensive scope: %+v, %v", rules, err)
	}
}

func TestBlueCompanyMembershipPreservesCaseLinks(t *testing.T) {
	d := openBlueAssetTestDB(t)
	ctx := context.Background()
	domain := "a" + uuid.NewString() + ".test"
	asset, err := d.CreateBlueAsset(ctx, BlueAsset{Kind: "domain", Identifier: "sub." + domain, Label: "Test domain"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM blue_assets WHERE id=$1`, asset.ID) })
	caseItem, err := d.CreateBlueCase(ctx, BlueCase{Title: "company association " + uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.Exec(`DELETE FROM blue_cases WHERE id=$1`, caseItem.ID) })
	if err := d.LinkBlueCaseAsset(ctx, caseItem.ID, asset.ID); err != nil {
		t.Fatal(err)
	}
	first, err := d.CreateBlueCompany(ctx, "Blue one "+uuid.NewString(), []ScopeInput{{Kind: "domain", Value: domain}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteBlueCompany(ctx, first.ID) })
	got, err := d.GetBlueAsset(ctx, asset.ID)
	if err != nil || got.CompanyID == nil || *got.CompanyID != first.ID || got.CompanySource != "scope" {
		t.Fatalf("scope assignment: %+v, %v", got, err)
	}
	second, err := d.CreateBlueCompany(ctx, "Blue two "+uuid.NewString(), []ScopeInput{{Kind: "domain", Value: domain}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = d.DeleteBlueCompany(ctx, second.ID) })
	got, err = d.GetBlueAsset(ctx, asset.ID)
	if err != nil || got.CompanyID != nil {
		t.Fatalf("ambiguous assignment should be empty: %+v, %v", got, err)
	}
	got, err = d.PatchBlueAsset(ctx, asset.ID, BlueAssetPatch{CompanyID: &first.ID})
	if err != nil || got.CompanyID == nil || *got.CompanyID != first.ID || got.CompanySource != "explicit" {
		t.Fatalf("explicit assignment: %+v, %v", got, err)
	}
	dsl := "company_id==" + strconv.FormatInt(first.ID, 10) + " AND kind==domain"
	filtered, err := d.ListBlueAssetsDSL(ctx, dsl, "", "", nil, 50, 0)
	if err != nil || len(filtered) != 1 || filtered[0].ID != asset.ID {
		t.Fatalf("Blue DSL membership query: %+v, %v", filtered, err)
	}
	counts, total, err := d.BlueAssetCountsDSL(ctx, dsl, "", nil)
	if err != nil || total != 1 || counts["domain"] != 1 {
		t.Fatalf("Blue DSL counts: %+v, %d, %v", counts, total, err)
	}
	if err := d.ChangeBlueCompanyScope(ctx, first.ID, nil, true); err != nil {
		t.Fatal(err)
	}
	badCompanyID := int64(1 << 62)
	changedLabel := "must roll back"
	if _, err := d.PatchBlueAsset(ctx, asset.ID, BlueAssetPatch{Label: &changedLabel, CompanyID: &badCompanyID}); err != ErrBlueCompanyNotFound {
		t.Fatalf("invalid company patch: %v", err)
	}
	got, err = d.GetBlueAsset(ctx, asset.ID)
	if err != nil || got.CompanyID == nil || *got.CompanyID != first.ID || got.Label == changedLabel {
		t.Fatalf("explicit assignment changed with scope: %+v, %v", got, err)
	}
	if deleted, err := d.DeleteBlueCompany(ctx, first.ID); err != nil || !deleted {
		t.Fatalf("delete company: %v, %v", deleted, err)
	}
	got, err = d.GetBlueAsset(ctx, asset.ID)
	if err != nil || got.ID != asset.ID || got.CompanyID != nil {
		t.Fatalf("asset identity after company deletion: %+v, %v", got, err)
	}
	linked, err := d.ListBlueCaseAssets(ctx, caseItem.ID)
	if err != nil || len(linked) != 1 || linked[0].ID != asset.ID {
		t.Fatalf("case link after company deletion: %+v, %v", linked, err)
	}
}
