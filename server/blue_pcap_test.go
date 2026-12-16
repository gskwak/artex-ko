package server

import (
	"encoding/json"
	"testing"
)

func TestValidatePcapRingRequiresExplicitPayloadConsentAndBounds(t *testing.T) {
	valid := json.RawMessage(`{"interfaces":["eth0"],"mode":"pcap_ring","payload":true,"payload_consent":true,"ring_minutes":15,"ring_mb":64}`)
	if err := validateBlueCollectionDocument("packet", valid); err != nil {
		t.Fatalf("valid pcap ring rejected: %v", err)
	}
	invalid := []json.RawMessage{
		json.RawMessage(`{"interfaces":["eth0"],"mode":"pcap_ring","ring_minutes":15}`),
		json.RawMessage(`{"interfaces":["eth0"],"mode":"pcap_ring","payload":true,"payload_consent":true}`),
		json.RawMessage(`{"interfaces":["eth0","eth1"],"mode":"pcap_ring","payload":true,"payload_consent":true,"ring_mb":64}`),
	}
	for _, raw := range invalid {
		if err := validateBlueCollectionDocument("packet", raw); err == nil {
			t.Fatalf("invalid pcap ring accepted: %s", raw)
		}
	}
}

func TestValidPcapHeader(t *testing.T) {
	for _, magic := range [][]byte{{0xd4, 0xc3, 0xb2, 0xa1}, {0xa1, 0xb2, 0xc3, 0xd4}, {0x4d, 0x3c, 0xb2, 0xa1}, {0xa1, 0xb2, 0x3c, 0x4d}} {
		data := append(append([]byte{}, magic...), make([]byte, 20)...)
		if !validPcapHeader(data) {
			t.Fatalf("valid magic rejected: %x", magic)
		}
	}
	if validPcapHeader(make([]byte, 24)) || validPcapHeader(make([]byte, 4)) {
		t.Fatal("invalid pcap header accepted")
	}
}
