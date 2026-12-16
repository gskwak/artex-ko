//go:build !pcap || (!linux && !windows)

package collector

import (
	"context"
	"errors"
	"testing"
)

func TestCaptureTrafficUnavailableWithoutPcapBuildTag(t *testing.T) {
	spec, err := ParsePacketSpec([]byte(`{"interfaces":["eth0"]}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := CaptureTraffic(context.Background(), spec); !errors.Is(err, ErrPacketCaptureUnavailable) {
		t.Fatal("non-pcap test build unexpectedly enabled live capture")
	}
}
