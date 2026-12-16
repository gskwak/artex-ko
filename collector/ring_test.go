package collector

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
	"github.com/gopacket/gopacket/pcapgo"
)

func TestPcapRingExtractsOnlyRequestedWindow(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "collector.json")
	base := time.Now().UTC().Add(-time.Minute)
	frames := []capturedFrame{
		{Data: make([]byte, 60), Info: gopacket.CaptureInfo{Timestamp: base, CaptureLength: 60, Length: 60}, LinkType: layers.LinkTypeEthernet},
		{Data: make([]byte, 70), Info: gopacket.CaptureInfo{Timestamp: base.Add(10 * time.Second), CaptureLength: 70, Length: 70}, LinkType: layers.LinkTypeEthernet},
	}
	spec := &PacketSpec{SnapshotLength: 2048, RingMinutes: 5, RingMB: 1}
	if err := saveRingSegment(statePath, spec, frames); err != nil {
		t.Fatal(err)
	}
	data, start, end, err := extractRingWindow(statePath, PcapRequest{
		ID: 1, StartAt: base.Add(5 * time.Second), EndAt: base.Add(15 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	want := frames[1].Info.Timestamp.Truncate(time.Microsecond)
	if !start.Equal(want) || !end.Equal(want) {
		t.Fatalf("unexpected extracted interval: %s..%s", start, end)
	}
	reader, err := pcapgo.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	packet, _, err := reader.ReadPacketData()
	if err != nil || len(packet) != 70 {
		t.Fatalf("unexpected extracted packet: len=%d err=%v", len(packet), err)
	}
}

func TestPcapRingPrunesBySize(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "collector.json")
	dir := ringDirectory(statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	for i := 0; i < 2; i++ {
		at := now.Add(time.Duration(i) * time.Second)
		name := filepath.Join(dir, fmt.Sprintf("%d-%d.pcap", at.UnixNano(), at.UnixNano()))
		if err := os.WriteFile(name, make([]byte, 700<<10), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := pruneRing(statePath, &PacketSpec{RingMB: 1}); err != nil {
		t.Fatal(err)
	}
	items, err := listRingFiles(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("expected oldest segment to be pruned, got %d", len(items))
	}
}
