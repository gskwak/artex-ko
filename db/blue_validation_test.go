package db

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBlueValidationSnapshotsCoverageAndBaselineComparison(t *testing.T) {
	d := openBlueAssetTestDB(t)
	ctx := context.Background()
	key := uuid.NewString()
	asset, err := d.CreateBlueAsset(ctx, BlueAsset{Kind: "application", Identifier: "validation-" + key, Label: "validation fixture"})
	if err != nil {
		t.Fatal(err)
	}
	var explorationID, taskID int64
	if err := d.QueryRow(`INSERT INTO explorations(description,goal) VALUES ($1,$2) RETURNING id`, key, "validate detections").Scan(&explorationID); err != nil {
		t.Fatal(err)
	}
	if err := d.QueryRow(`INSERT INTO tasks(name,description,goal,exploration_id,status) VALUES ($1,$2,$3,$4,'done') RETURNING id`, key, key, key, explorationID).Scan(&taskID); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = d.Exec(`DELETE FROM blue_validation_runs WHERE asset_id=$1`, asset.ID)
		_, _ = d.Exec(`DELETE FROM blue_alerts WHERE event_id IN (SELECT id FROM blue_events WHERE asset_id=$1)`, asset.ID)
		_, _ = d.Exec(`DELETE FROM blue_events WHERE asset_id=$1`, asset.ID)
		_, _ = d.Exec(`DELETE FROM blue_rules WHERE name=$1`, key)
		_, _ = d.Exec(`DELETE FROM blue_assets WHERE id=$1`, asset.ID)
		_, _ = d.Exec(`DELETE FROM tasks WHERE id=$1`, taskID)
		_, _ = d.Exec(`DELETE FROM explorations WHERE id=$1`, explorationID)
	}()
	start := time.Now().UTC().Add(-10 * time.Minute).Truncate(time.Microsecond)
	end := start.Add(8 * time.Minute)
	intentIDs := make([]int64, 2)
	for i, title := range []string{"SQL injection", "credential access"} {
		at := start.Add(time.Duration(i*2+1) * time.Minute)
		if err := d.QueryRow(`INSERT INTO exploration_nodes(exploration_id,kind,payload,state,created_at,updated_at,completed_at)
			VALUES ($1,'intent',jsonb_build_object('summary',$2::text),'done',$3,$3,$4) RETURNING id`, explorationID, title, at, at.Add(30*time.Second)).Scan(&intentIDs[i]); err != nil {
			t.Fatal(err)
		}
		if _, err := d.Exec(`INSERT INTO activity(exploration_id,node_id,worker,kind,summary,created_at)
			VALUES ($1,$2,'worker','tool_result',$3,$4)`, explorationID, intentIDs[i], title, at.Add(10*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	var eventIDs []int64
	for i := 0; i < 2; i++ {
		at := start.Add(time.Duration(i*2+1)*time.Minute + 10*time.Second)
		var eventID int64
		if err := d.QueryRow(`INSERT INTO blue_events(asset_id,source,event_type,severity,asset,message,occurred_at,raw)
			VALUES ($1,$2,'application.attack','high',$3,$4,$5,'{}') RETURNING id`, asset.ID, key, asset.Identifier, "attack", at).Scan(&eventID); err != nil {
			t.Fatal(err)
		}
		eventIDs = append(eventIDs, eventID)
	}
	var ruleID int64
	if err := d.QueryRow(`INSERT INTO blue_rules(name,severity,enabled,status) VALUES ($1,'high',true,'active') RETURNING id`, key).Scan(&ruleID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(`INSERT INTO blue_alerts(rule_id,event_id,title,severity) VALUES ($1,$2,$3,'high')`, ruleID, eventIDs[0], key); err != nil {
		t.Fatal(err)
	}
	baseline, err := d.CreateBlueValidation(ctx, asset.ID, taskID, nil, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.Run.TotalSteps != 2 || baseline.Run.DetectedSteps != 1 || !baseline.Steps[0].Detected || baseline.Steps[1].Detected {
		t.Fatalf("unexpected baseline coverage: %+v", baseline)
	}
	if _, err := d.Exec(`INSERT INTO blue_alerts(rule_id,event_id,title,severity) VALUES ($1,$2,$3,'high')`, ruleID, eventIDs[1], key+" follow-up"); err != nil {
		t.Fatal(err)
	}
	followup, err := d.CreateBlueValidation(ctx, asset.ID, taskID, &baseline.Run.ID, start, end)
	if err != nil {
		t.Fatal(err)
	}
	if followup.Run.DetectedSteps != 2 || followup.Run.BaselineDetected == nil || *followup.Run.BaselineDetected != 1 {
		t.Fatalf("follow-up did not preserve baseline comparison: %+v", followup.Run)
	}
}
