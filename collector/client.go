package collector

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const maxResponseBytes = 2 << 20

type Client struct {
	baseURL    string
	credential string
	http       *http.Client
}

type Agent struct {
	ID      int64 `json:"id"`
	AssetID int64 `json:"asset_id"`
}

type Enrollment struct {
	Agent      Agent  `json:"agent"`
	Credential string `json:"credential"`
}

type CollectionConfig struct {
	Kind    string          `json:"kind"`
	Version int64           `json:"version"`
	Spec    json.RawMessage `json:"spec"`
}

type ConfigResponse struct {
	AssetID      int64              `json:"asset_id"`
	Configs      []CollectionConfig `json:"configs"`
	PcapRequests []PcapRequest      `json:"pcap_requests"`
}

type HeartbeatResponse struct {
	ConfigVersions map[string]int64 `json:"config_versions"`
}

type Event struct {
	Source     string         `json:"source"`
	ExternalID string         `json:"external_id,omitempty"`
	EventType  string         `json:"event_type"`
	Severity   string         `json:"severity,omitempty"`
	Asset      string         `json:"asset,omitempty"`
	Message    string         `json:"message"`
	OccurredAt time.Time      `json:"occurred_at,omitempty"`
	Raw        map[string]any `json:"raw"`
}

func NewClient(server, credential string) (*Client, error) {
	u, err := url.Parse(strings.TrimSpace(server))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, errors.New("server must be an http(s) URL without embedded credentials")
	}
	return &Client{
		baseURL: strings.TrimRight(u.String(), "/"), credential: strings.TrimSpace(credential),
		http: &http.Client{
			Timeout: 15 * time.Second,
			CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
				return errors.New("ARTEX collector refuses HTTP redirects")
			},
		},
	}, nil
}

func (c *Client) doJSON(ctx context.Context, method, path string, body, out any, authenticated bool) error {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if authenticated {
		if c.credential == "" {
			return errors.New("collector credential is missing")
		}
		req.Header.Set("Authorization", "Bearer "+c.credential)
	}
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(data) > maxResponseBytes {
		return errors.New("ARTEX response exceeded 2 MiB")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(data, &apiErr)
		if apiErr.Error == "" {
			apiErr.Error = strings.TrimSpace(string(data))
		}
		return fmt.Errorf("ARTEX %s %s returned %d: %s", method, path, res.StatusCode, apiErr.Error)
	}
	if out != nil && len(data) != 0 {
		if err := json.Unmarshal(data, out); err != nil {
			return fmt.Errorf("decode ARTEX response: %w", err)
		}
	}
	return nil
}

func (c *Client) Enroll(ctx context.Context, token, hostname, osName, version string, interfaces []string) (*Enrollment, error) {
	var out Enrollment
	err := c.doJSON(ctx, http.MethodPost, "/api/blue/agent/enroll", map[string]any{
		"token": token, "hostname": hostname, "os": osName, "version": version, "interfaces": interfaces,
	}, &out, false)
	return &out, err
}

func (c *Client) Heartbeat(ctx context.Context, state *State, interfaces []string) (*HeartbeatResponse, error) {
	var out HeartbeatResponse
	err := c.doJSON(ctx, http.MethodPost, "/api/blue/agent/heartbeat", map[string]any{
		"hostname": state.Hostname, "os": state.OS, "version": state.Version, "interfaces": interfaces,
	}, &out, true)
	return &out, err
}

func (c *Client) Config(ctx context.Context) (*ConfigResponse, error) {
	var out ConfigResponse
	err := c.doJSON(ctx, http.MethodGet, "/api/blue/agent/config", nil, &out, true)
	return &out, err
}

func (c *Client) SendLogs(ctx context.Context, events []Event) error {
	if len(events) == 0 {
		return nil
	}
	return c.doJSON(ctx, http.MethodPost, "/api/blue/agent/logs", map[string]any{"events": events}, nil, true)
}

func (c *Client) SendTraffic(ctx context.Context, events []Event) error {
	if len(events) == 0 {
		return nil
	}
	return c.doJSON(ctx, http.MethodPost, "/api/blue/agent/traffic", map[string]any{"events": events}, nil, true)
}

func (c *Client) SendPcap(ctx context.Context, request PcapRequest, data []byte, startAt, endAt time.Time) error {
	if len(data) == 0 || len(data) > maxPcapUploadBytes {
		return errors.New("pcap upload must contain between 1 byte and 8 MiB")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/blue/agent/pcap", bytes.NewReader(data))
	if err != nil {
		return err
	}
	if c.credential == "" {
		return errors.New("collector credential is missing")
	}
	req.Header.Set("Authorization", "Bearer "+c.credential)
	req.Header.Set("Content-Type", "application/vnd.tcpdump.pcap")
	req.Header.Set("X-Artex-Pcap-Request-ID", strconv.FormatInt(request.ID, 10))
	req.Header.Set("X-Artex-Pcap-Start", startAt.UTC().Format(time.RFC3339Nano))
	req.Header.Set("X-Artex-Pcap-End", endAt.UTC().Format(time.RFC3339Nano))
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	response, err := io.ReadAll(io.LimitReader(res.Body, maxResponseBytes+1))
	if err != nil {
		return err
	}
	if len(response) > maxResponseBytes {
		return errors.New("ARTEX response exceeded 2 MiB")
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		var apiErr struct {
			Error string `json:"error"`
		}
		_ = json.Unmarshal(response, &apiErr)
		if apiErr.Error == "" {
			apiErr.Error = strings.TrimSpace(string(response))
		}
		return fmt.Errorf("ARTEX POST /api/blue/agent/pcap returned %d: %s", res.StatusCode, apiErr.Error)
	}
	return nil
}
