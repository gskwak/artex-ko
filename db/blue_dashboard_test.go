package db

import (
	"context"
	"testing"

	"github.com/google/uuid"
)

func TestBlueDashboardTokensKeepTeamsSeparate(t *testing.T) {
	d, err := Open(testDSN(t))
	if err != nil {
		t.Skipf("postgres unavailable (%v)", err)
	}
	defer d.Close()
	if err := d.EnsureLLMUsageTable(); err != nil {
		t.Fatal(err)
	}
	if err := d.EnsureLLMRecordsTable(); err != nil {
		t.Fatal(err)
	}
	profile := "blue-dashboard-test-" + uuid.NewString()
	t.Cleanup(func() {
		_, _ = d.Exec(`DELETE FROM llm_usage WHERE profile_name=$1`, profile)
		_, _ = d.Exec(`DELETE FROM llm_records WHERE profile_name=$1`, profile)
	})
	for _, session := range []string{"exp123-worker", "blue-case-123-analysis-1"} {
		if err := d.InsertLLMUsage(&LLMUsage{
			SessionID: session, ProfileName: profile, InputTokens: 10, OutputTokens: 5,
		}); err != nil {
			t.Fatal(err)
		}
		if err := d.InsertLLMRecord(&LLMRecord{
			SessionID: session, ProfileName: profile, Model: "test", Status: "ok",
			InputTokens: 10, OutputTokens: 5,
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, source := range []string{"usage", "records"} {
		result, err := d.BlueDashboardTokens(context.Background(), source)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, bucket := range result.ByProfile {
			if bucket.ProfileName != profile {
				continue
			}
			found = true
			if bucket.Calls != 1 || bucket.Input != 10 || bucket.Output != 5 {
				t.Fatalf("%s included red usage: %+v", source, bucket)
			}
		}
		if !found {
			t.Fatalf("%s omitted blue usage", source)
		}
	}
	if _, err := d.BlueDashboardStats(context.Background()); err != nil {
		t.Fatalf("dashboard stats: %v", err)
	}
}
