package collector

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"time"
)

type Runner struct {
	StatePath string
	State     *State
	Client    *Client
	Logger    *log.Logger
}

func NetworkInterfaces() []string {
	items, err := net.Interfaces()
	if err != nil {
		return []string{}
	}
	out := make([]string, 0, len(items))
	for _, item := range items {
		out = append(out, item.Name)
	}
	return out
}

func (r *Runner) logf(format string, args ...any) {
	if r.Logger != nil {
		r.Logger.Printf(format, args...)
	}
}

func (r *Runner) RunOnce(ctx context.Context) error {
	interfaces := NetworkInterfaces()
	heartbeat, err := r.Client.Heartbeat(ctx, r.State, interfaces)
	if err != nil {
		return fmt.Errorf("heartbeat: %w", err)
	}
	config, err := r.Client.Config(ctx)
	if err != nil {
		return fmt.Errorf("fetch config: %w", err)
	}
	if config.AssetID != r.State.AssetID {
		return fmt.Errorf("server returned config for asset %d, expected %d", config.AssetID, r.State.AssetID)
	}
	if len(r.State.PendingTraffic) != 0 {
		if err := r.Client.SendTraffic(ctx, r.State.PendingTraffic); err != nil {
			return fmt.Errorf("retry %d traffic events: %w", len(r.State.PendingTraffic), err)
		}
		r.State.PendingTraffic = nil
		if err := SaveState(r.StatePath, r.State); err != nil {
			return fmt.Errorf("save cleared traffic buffer: %w", err)
		}
	}
	for _, item := range config.Configs {
		r.State.ConfigVersions[item.Kind] = item.Version
		if item.Kind == "packet" {
			spec, err := ParsePacketSpec(item.Spec)
			if err != nil {
				r.logf("packet config version %d is not usable: %v", item.Version, err)
				continue
			}
			if spec.Mode == "pcap_ring" {
				frames, captureErr := CaptureFrames(ctx, spec)
				if errors.Is(captureErr, ErrPacketCaptureUnavailable) {
					r.logf("packet ring unavailable: %v", captureErr)
					continue
				}
				if captureErr != nil {
					r.logf("packet ring capture failed; trying retained segments: %v", captureErr)
				} else if err := saveRingSegment(r.StatePath, spec, frames); err != nil {
					r.logf("packet ring write failed; continuing logs: %v", err)
					continue
				}
				for _, request := range config.PcapRequests {
					data, startAt, endAt, err := extractRingWindow(r.StatePath, request)
					if err != nil {
						r.logf("pcap request %d is not yet satisfiable: %v", request.ID, err)
						continue
					}
					if err := r.Client.SendPcap(ctx, request, data, startAt, endAt); err != nil {
						return fmt.Errorf("send pcap request %d: %w", request.ID, err)
					}
				}
				continue
			}
			events, err := CaptureTraffic(ctx, spec)
			if errors.Is(err, ErrPacketCaptureUnavailable) {
				r.logf("packet collection unavailable: %v", err)
				continue
			}
			if err != nil {
				r.logf("packet collection failed; continuing other inputs: %v", err)
				continue
			}
			if len(events) != 0 {
				r.State.PendingTraffic = events
				if err := SaveState(r.StatePath, r.State); err != nil {
					return fmt.Errorf("buffer %d traffic events: %w", len(events), err)
				}
				if err := r.Client.SendTraffic(ctx, events); err != nil {
					return fmt.Errorf("send %d traffic events: %w", len(events), err)
				}
				r.State.PendingTraffic = nil
				if err := SaveState(r.StatePath, r.State); err != nil {
					return fmt.Errorf("save cleared traffic buffer: %w", err)
				}
			}
			continue
		}
		if item.Kind != "log" {
			continue
		}
		spec, err := ParseLogSpec(item.Spec)
		if err != nil {
			return fmt.Errorf("invalid log config version %d: %w", item.Version, err)
		}
		events, nextOffsets, warnings := CollectFileEvents(spec, r.State.Offsets)
		for _, warning := range warnings {
			r.logf("log collection warning: %v", warning)
		}
		if len(events) != 0 {
			if err := r.Client.SendLogs(ctx, events); err != nil {
				return fmt.Errorf("send %d logs: %w", len(events), err)
			}
		}
		for path, offset := range nextOffsets {
			r.State.Offsets[path] = offset
		}
	}
	for kind, version := range heartbeat.ConfigVersions {
		if r.State.ConfigVersions[kind] < version {
			r.logf("configuration %s version %d is available", kind, version)
		}
	}
	return SaveState(r.StatePath, r.State)
}

func (r *Runner) Run(ctx context.Context, interval time.Duration) error {
	if interval < time.Second {
		return fmt.Errorf("interval must be at least one second")
	}
	for {
		if err := r.RunOnce(ctx); err != nil {
			r.logf("collector cycle failed: %v", err)
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}
