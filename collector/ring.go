package collector

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/gopacket/gopacket/pcapgo"
)

const maxPcapUploadBytes = 8 << 20

type PcapRequest struct {
	ID      int64     `json:"id"`
	AssetID int64     `json:"asset_id"`
	CaseID  *int64    `json:"case_id,omitempty"`
	StartAt time.Time `json:"start_at"`
	EndAt   time.Time `json:"end_at"`
}

func ringDirectory(statePath string) string { return statePath + ".pcap-ring" }

func saveRingSegment(statePath string, spec *PacketSpec, frames []capturedFrame) error {
	if len(frames) == 0 {
		return pruneRing(statePath, spec)
	}
	dir := ringDirectory(statePath)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	start, end := frames[0].Info.Timestamp.UTC(), frames[0].Info.Timestamp.UTC()
	for _, frame := range frames[1:] {
		at := frame.Info.Timestamp.UTC()
		if at.Before(start) {
			start = at
		}
		if at.After(end) {
			end = at
		}
	}
	file, err := os.CreateTemp(dir, ".segment-*.pcap")
	if err != nil {
		return err
	}
	tmp := file.Name()
	defer os.Remove(tmp)
	if err := file.Chmod(0o600); err != nil {
		file.Close()
		return err
	}
	writer := pcapgo.NewWriter(file)
	if err := writer.WriteFileHeader(uint32(spec.SnapshotLength), frames[0].LinkType); err != nil {
		file.Close()
		return err
	}
	for _, frame := range frames {
		if frame.LinkType != frames[0].LinkType {
			continue
		}
		if err := writer.WritePacket(frame.Info, frame.Data); err != nil {
			file.Close()
			return err
		}
	}
	if err := file.Sync(); err != nil {
		file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	name := fmt.Sprintf("%d-%d.pcap", start.UnixNano(), end.UnixNano())
	if err := os.Rename(tmp, filepath.Join(dir, name)); err != nil {
		return err
	}
	return pruneRing(statePath, spec)
}

type ringFile struct {
	path       string
	start, end time.Time
	size       int64
}

func listRingFiles(statePath string) ([]ringFile, error) {
	dir := ringDirectory(statePath)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return []ringFile{}, nil
	}
	if err != nil {
		return nil, err
	}
	items := make([]ringFile, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".pcap") || strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		parts := strings.Split(strings.TrimSuffix(entry.Name(), ".pcap"), "-")
		if len(parts) != 2 {
			continue
		}
		startNS, firstErr := strconv.ParseInt(parts[0], 10, 64)
		endNS, secondErr := strconv.ParseInt(parts[1], 10, 64)
		info, statErr := entry.Info()
		if firstErr != nil || secondErr != nil || statErr != nil {
			continue
		}
		items = append(items, ringFile{path: filepath.Join(dir, entry.Name()), start: time.Unix(0, startNS).UTC(), end: time.Unix(0, endNS).UTC(), size: info.Size()})
	}
	sort.Slice(items, func(i, j int) bool { return items[i].end.Before(items[j].end) })
	return items, nil
}

func pruneRing(statePath string, spec *PacketSpec) error {
	items, err := listRingFiles(statePath)
	if err != nil {
		return err
	}
	var total int64
	for _, item := range items {
		total += item.size
	}
	cutoff := time.Time{}
	if spec.RingMinutes > 0 {
		cutoff = time.Now().UTC().Add(-time.Duration(spec.RingMinutes) * time.Minute)
	}
	limit := int64(spec.RingMB) << 20
	for _, item := range items {
		tooOld := !cutoff.IsZero() && item.end.Before(cutoff)
		tooLarge := limit > 0 && total > limit
		if !tooOld && !tooLarge {
			continue
		}
		if err := os.Remove(item.path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		total -= item.size
	}
	return nil
}

func extractRingWindow(statePath string, request PcapRequest) ([]byte, time.Time, time.Time, error) {
	items, err := listRingFiles(statePath)
	if err != nil {
		return nil, time.Time{}, time.Time{}, err
	}
	var out bytes.Buffer
	var writer *pcapgo.Writer
	var first, last time.Time
	for _, item := range items {
		if item.end.Before(request.StartAt) || item.start.After(request.EndAt) {
			continue
		}
		file, err := os.Open(item.path)
		if err != nil {
			return nil, time.Time{}, time.Time{}, err
		}
		reader, err := pcapgo.NewReader(file)
		if err != nil {
			file.Close()
			return nil, time.Time{}, time.Time{}, err
		}
		if writer == nil {
			writer = pcapgo.NewWriter(&out)
			if err := writer.WriteFileHeader(reader.Snaplen(), reader.LinkType()); err != nil {
				file.Close()
				return nil, time.Time{}, time.Time{}, err
			}
		}
		for {
			data, info, err := reader.ReadPacketData()
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				file.Close()
				return nil, time.Time{}, time.Time{}, err
			}
			at := info.Timestamp.UTC()
			if at.Before(request.StartAt) || at.After(request.EndAt) {
				continue
			}
			if out.Len()+16+len(data) > maxPcapUploadBytes {
				file.Close()
				return nil, time.Time{}, time.Time{}, errors.New("requested pcap window exceeds 8 MiB; request a smaller interval")
			}
			if err := writer.WritePacket(info, data); err != nil {
				file.Close()
				return nil, time.Time{}, time.Time{}, err
			}
			if first.IsZero() {
				first = at
			}
			last = at
		}
		file.Close()
	}
	if writer == nil {
		return nil, time.Time{}, time.Time{}, errors.New("requested interval is no longer available in the local pcap ring")
	}
	if first.IsZero() {
		first, last = request.StartAt.UTC(), request.EndAt.UTC()
	}
	return out.Bytes(), first, last, nil
}
