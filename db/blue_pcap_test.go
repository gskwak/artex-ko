package db

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestBluePcapRequestIsAssetScopedAndSingleUse(t *testing.T) {
	d := openBlueAssetTestDB(t)
	ctx := context.Background()
	asset, err := d.CreateBlueAsset(ctx, BlueAsset{Kind: "host", Identifier: "pcap-" + uuid.NewString(), Label: "pcap fixture"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = d.Exec(`DELETE FROM blue_pcap_files WHERE asset_id=$1`, asset.ID)
		_, _ = d.Exec(`DELETE FROM blue_pcap_requests WHERE asset_id=$1`, asset.ID)
		_, _ = d.Exec(`DELETE FROM blue_assets WHERE id=$1`, asset.ID)
	}()
	caseItem, err := d.CreateBlueCase(ctx, BlueCase{Title: "pcap " + uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	defer d.Exec(`DELETE FROM blue_cases WHERE id=$1`, caseItem.ID)
	start := time.Now().UTC().Add(-time.Minute)
	request, err := d.CreateBluePcapRequest(ctx, asset.ID, &caseItem.ID, start, start.Add(30*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	file, err := d.FulfillBluePcapRequest(ctx, request.ID, asset.ID, start, start.Add(20*time.Second), 24,
		"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa", "fixture/"+asset.Identifier+".pcap")
	if err != nil {
		t.Fatal(err)
	}
	if file.AssetID != asset.ID || file.CaseID == nil || *file.CaseID != caseItem.ID {
		t.Fatalf("pcap links were not preserved: %+v", file)
	}
	if _, err := d.FulfillBluePcapRequest(ctx, request.ID, asset.ID, start, start.Add(20*time.Second), 24,
		"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb", "fixture/replay.pcap"); !errors.Is(err, ErrBluePcapRequestUnavailable) {
		t.Fatalf("fulfilled request accepted a replay: %v", err)
	}
}
