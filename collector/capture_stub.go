//go:build !pcap || (!linux && !windows)

package collector

import "context"

func captureFrames(_ context.Context, _ *PacketSpec) ([]capturedFrame, error) {
	return nil, ErrPacketCaptureUnavailable
}
