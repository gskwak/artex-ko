//go:build pcap && (linux || windows)

package collector

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gopacket/gopacket/pcap"
)

func captureFrames(ctx context.Context, spec *PacketSpec) ([]capturedFrame, error) {
	captureCtx, cancel := context.WithTimeout(ctx, time.Duration(spec.CaptureSeconds)*time.Second)
	defer cancel()
	type openedHandle struct {
		name   string
		handle *pcap.Handle
	}
	handles := make([]openedHandle, 0, len(spec.Interfaces))
	for _, name := range spec.Interfaces {
		handle, err := pcap.OpenLive(name, spec.SnapshotLength, *spec.Promiscuous, 250*time.Millisecond)
		if err != nil {
			for _, opened := range handles {
				opened.handle.Close()
			}
			return nil, fmt.Errorf("open packet interface %q: %w", name, err)
		}
		if spec.BPF != "" {
			if err := handle.SetBPFFilter(spec.BPF); err != nil {
				handle.Close()
				for _, opened := range handles {
					opened.handle.Close()
				}
				return nil, fmt.Errorf("apply BPF on %q: %w", name, err)
			}
		}
		handles = append(handles, openedHandle{name: name, handle: handle})
	}
	frames := make(chan capturedFrame, len(handles)*8)
	errorsCh := make(chan error, len(handles))
	var wg sync.WaitGroup
	for _, opened := range handles {
		wg.Add(1)
		go func(name string, handle *pcap.Handle) {
			defer wg.Done()
			for {
				data, info, err := handle.ReadPacketData()
				if err != nil {
					if err == pcap.NextErrorTimeoutExpired {
						select {
						case <-captureCtx.Done():
							return
						default:
							continue
						}
					}
					if !errors.Is(err, pcap.NextErrorNoMorePackets) {
						select {
						case errorsCh <- fmt.Errorf("capture %q: %w", name, err):
						default:
						}
					}
					return
				}
				copyData := append([]byte(nil), data...)
				select {
				case frames <- capturedFrame{Data: copyData, Info: info, LinkType: handle.LinkType(), Interface: name}:
				case <-captureCtx.Done():
					return
				}
			}
		}(opened.name, opened.handle)
	}
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	out := make([]capturedFrame, 0, spec.MaxPackets)
	var captureErr error
collect:
	for len(out) < spec.MaxPackets {
		select {
		case frame := <-frames:
			out = append(out, frame)
		case err := <-errorsCh:
			captureErr = err
			break collect
		case <-captureCtx.Done():
			break collect
		case <-done:
			break collect
		}
	}
	cancel()
	for _, opened := range handles {
		opened.handle.Close()
	}
	<-done
	return out, captureErr
}
