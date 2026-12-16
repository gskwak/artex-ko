package collector

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type LogSpec struct {
	Inputs    []LogInput `json:"inputs"`
	BatchSize int        `json:"batch_size"`
}

type LogInput struct {
	Type         string            `json:"type"`
	Path         string            `json:"path"`
	Format       string            `json:"format"`
	Source       string            `json:"source"`
	EventType    string            `json:"event_type"`
	Severity     string            `json:"severity"`
	FieldMapping map[string]string `json:"field_mapping"`
}

const (
	maxCollectorLineBytes  = 1 << 20
	maxCollectorBatchBytes = 3 << 20
)

func ParseLogSpec(raw json.RawMessage) (*LogSpec, error) {
	var spec LogSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, err
	}
	if spec.BatchSize == 0 {
		spec.BatchSize = 100
	}
	if spec.BatchSize < 1 || spec.BatchSize > 500 {
		return nil, errors.New("batch_size must be between 1 and 500")
	}
	if len(spec.Inputs) > 100 {
		return nil, errors.New("log config has more than 100 inputs")
	}
	for i := range spec.Inputs {
		in := &spec.Inputs[i]
		in.Type = strings.TrimSpace(in.Type)
		in.Path = strings.TrimSpace(in.Path)
		in.Format = strings.ToLower(strings.TrimSpace(in.Format))
		if in.Type == "" {
			in.Type = "file"
		}
		if in.Format == "" {
			in.Format = "jsonl"
		}
		if in.Type != "file" || in.Path == "" {
			return nil, fmt.Errorf("inputs[%d] currently requires type=file and a path", i)
		}
		if in.Format != "json" && in.Format != "jsonl" && in.Format != "plain" {
			return nil, fmt.Errorf("inputs[%d] format must be json, jsonl, or plain", i)
		}
	}
	return &spec, nil
}

func expandInputPaths(pattern string) ([]string, error) {
	if !strings.ContainsAny(pattern, "*?[") {
		return []string{filepath.Clean(pattern)}, nil
	}
	paths, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	return paths, nil
}

func stringAt(raw map[string]any, path string) string {
	if path == "" {
		return ""
	}
	var current any = raw
	for _, part := range strings.Split(path, ".") {
		object, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current, ok = object[part]
		if !ok {
			return ""
		}
	}
	switch value := current.(type) {
	case string:
		return value
	case json.Number:
		return value.String()
	case float64:
		return strconv.FormatFloat(value, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(value)
	default:
		return ""
	}
}

func mapped(input LogInput, raw map[string]any, field string) string {
	if path := input.FieldMapping[field]; path != "" {
		return stringAt(raw, path)
	}
	return stringAt(raw, field)
}

func eventFromLine(input LogInput, path string, offset int64, line string) (Event, error) {
	raw := map[string]any{}
	message := strings.TrimSpace(line)
	if input.Format == "json" || input.Format == "jsonl" {
		decoder := json.NewDecoder(strings.NewReader(line))
		decoder.UseNumber()
		if err := decoder.Decode(&raw); err != nil {
			return Event{}, err
		}
		if value := mapped(input, raw, "message"); value != "" {
			message = value
		}
	} else {
		raw["line"] = strings.TrimRight(line, "\r\n")
	}
	if message == "" {
		return Event{}, errors.New("log line has no message")
	}
	source := strings.TrimSpace(input.Source)
	if source == "" {
		source = "file:" + filepath.Base(path)
	}
	eventType := strings.TrimSpace(input.EventType)
	if value := mapped(input, raw, "event_type"); value != "" {
		eventType = value
	}
	if eventType == "" {
		eventType = "log.file"
	}
	severity := strings.TrimSpace(input.Severity)
	if value := mapped(input, raw, "severity"); value != "" {
		severity = strings.ToLower(value)
	}
	if severity == "" {
		severity = "info"
	}
	occurredAt := time.Now().UTC()
	if value := mapped(input, raw, "occurred_at"); value != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
			occurredAt = parsed
		}
	}
	idBytes := sha256.Sum256([]byte(path + "\x00" + strconv.FormatInt(offset, 10) + "\x00" + line))
	return Event{
		Source: source, ExternalID: "collector-" + hex.EncodeToString(idBytes[:16]),
		EventType: eventType, Severity: severity, Message: message,
		OccurredAt: occurredAt, Raw: raw,
	}, nil
}

// CollectFileEvents reads only complete newline-terminated records. Offsets are
// returned separately and must be committed only after the server accepts the
// batch, making retry deduplication stable across failures and restarts.
func CollectFileEvents(spec *LogSpec, offsets map[string]int64) ([]Event, map[string]int64, []error) {
	if offsets == nil {
		offsets = map[string]int64{}
	}
	events := make([]Event, 0, spec.BatchSize)
	next := map[string]int64{}
	errs := []error{}
	totalBytes := 0
	for _, input := range spec.Inputs {
		paths, err := expandInputPaths(input.Path)
		if err != nil {
			errs = append(errs, fmt.Errorf("expand %s: %w", input.Path, err))
			continue
		}
		for _, path := range paths {
			if len(events) >= spec.BatchSize {
				break
			}
			file, err := os.Open(path)
			if err != nil {
				errs = append(errs, fmt.Errorf("open %s: %w", path, err))
				continue
			}
			info, err := file.Stat()
			if err != nil {
				file.Close()
				errs = append(errs, fmt.Errorf("stat %s: %w", path, err))
				continue
			}
			offset := offsets[path]
			if offset < 0 || offset > info.Size() {
				offset = 0
			}
			if _, err := file.Seek(offset, io.SeekStart); err != nil {
				file.Close()
				errs = append(errs, fmt.Errorf("seek %s: %w", path, err))
				continue
			}
			reader := bufio.NewReaderSize(file, 64<<10)
			current := offset
			for len(events) < spec.BatchSize {
				start := current
				line, readErr := reader.ReadString('\n')
				if readErr != nil {
					if !errors.Is(readErr, io.EOF) {
						errs = append(errs, fmt.Errorf("read %s: %w", path, readErr))
					}
					break // leave an incomplete final line for the next pass
				}
				if len(line) > maxCollectorLineBytes {
					current += int64(len(line))
					errs = append(errs, fmt.Errorf("skip %s at %d: line exceeds 1 MiB", path, start))
					continue
				}
				if totalBytes+len(line) > maxCollectorBatchBytes {
					break // retry this complete line in the next bounded batch
				}
				current += int64(len(line))
				if strings.TrimSpace(line) == "" {
					continue
				}
				event, err := eventFromLine(input, path, start, line)
				if err != nil {
					errs = append(errs, fmt.Errorf("parse %s at %d: %w", path, start, err))
					continue
				}
				events = append(events, event)
				totalBytes += len(line)
			}
			next[path] = current
			file.Close()
		}
	}
	return events, next, errs
}
