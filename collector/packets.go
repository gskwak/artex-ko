package collector

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
)

var ErrPacketCaptureUnavailable = errors.New("live packet capture is not included in this collector build")

type PacketSpec struct {
	Interfaces     []string `json:"interfaces"`
	BPF            string   `json:"bpf"`
	Mode           string   `json:"mode"`
	Payload        bool     `json:"payload"`
	PayloadConsent bool     `json:"payload_consent"`
	RingMinutes    int      `json:"ring_minutes"`
	RingMB         int      `json:"ring_mb"`
	CaptureSeconds int      `json:"capture_seconds"`
	MaxPackets     int      `json:"max_packets"`
	MaxEvents      int      `json:"max_events"`
	SnapshotLength int32    `json:"snapshot_length"`
	Promiscuous    *bool    `json:"promiscuous"`
}

type capturedFrame struct {
	Data      []byte
	Info      gopacket.CaptureInfo
	LinkType  layers.LinkType
	Interface string
}

func ParsePacketSpec(raw json.RawMessage) (*PacketSpec, error) {
	var spec PacketSpec
	if err := json.Unmarshal(raw, &spec); err != nil {
		return nil, err
	}
	if spec.Mode == "" {
		spec.Mode = "metadata"
	}
	if spec.Mode != "metadata" && spec.Mode != "pcap_ring" {
		return nil, errors.New("packet mode must be metadata or pcap_ring")
	}
	if spec.Payload && !spec.PayloadConsent {
		return nil, errors.New("payload capture requires payload_consent=true")
	}
	if len(spec.Interfaces) == 0 {
		return nil, errors.New("at least one packet interface is required")
	}
	if spec.Mode == "pcap_ring" {
		if !spec.Payload || !spec.PayloadConsent {
			return nil, errors.New("pcap_ring requires payload=true and payload_consent=true")
		}
		if len(spec.Interfaces) != 1 {
			return nil, errors.New("pcap_ring currently requires exactly one interface")
		}
		if spec.RingMinutes == 0 && spec.RingMB == 0 {
			return nil, errors.New("pcap_ring requires ring_minutes or ring_mb")
		}
		if spec.RingMinutes < 0 || spec.RingMinutes > 1440 || spec.RingMB < 0 || spec.RingMB > 10240 {
			return nil, errors.New("packet ring limits are out of range")
		}
	}
	if spec.CaptureSeconds == 0 {
		spec.CaptureSeconds = 5
	}
	if spec.CaptureSeconds < 1 || spec.CaptureSeconds > 30 {
		return nil, errors.New("capture_seconds must be between 1 and 30")
	}
	if spec.MaxPackets == 0 {
		spec.MaxPackets = 2000
	}
	if spec.MaxPackets < 1 || spec.MaxPackets > 10000 {
		return nil, errors.New("max_packets must be between 1 and 10000")
	}
	if spec.MaxEvents == 0 {
		spec.MaxEvents = 500
	}
	if spec.MaxEvents < 1 || spec.MaxEvents > 500 {
		return nil, errors.New("max_events must be between 1 and 500")
	}
	if spec.SnapshotLength == 0 {
		spec.SnapshotLength = 2048
	}
	if spec.SnapshotLength < 256 || spec.SnapshotLength > 65535 {
		return nil, errors.New("snapshot_length must be between 256 and 65535")
	}
	if spec.Promiscuous == nil {
		on := true
		spec.Promiscuous = &on
	}
	return &spec, nil
}

type flowKey struct {
	Interface, Protocol, SourceIP, DestinationIP string
	SourcePort, DestinationPort                  uint16
}

type flowValue struct {
	Start, End time.Time
	Packets    int64
	Bytes      int64
}

func packetEndpoints(packet gopacket.Packet) (sourceIP, destinationIP string, sourcePort, destinationPort uint16, protocol string) {
	if layer := packet.Layer(layers.LayerTypeIPv4); layer != nil {
		ip := layer.(*layers.IPv4)
		sourceIP, destinationIP = ip.SrcIP.String(), ip.DstIP.String()
	} else if layer := packet.Layer(layers.LayerTypeIPv6); layer != nil {
		ip := layer.(*layers.IPv6)
		sourceIP, destinationIP = ip.SrcIP.String(), ip.DstIP.String()
	}
	if layer := packet.Layer(layers.LayerTypeTCP); layer != nil {
		tcp := layer.(*layers.TCP)
		sourcePort, destinationPort, protocol = uint16(tcp.SrcPort), uint16(tcp.DstPort), "tcp"
	} else if layer := packet.Layer(layers.LayerTypeUDP); layer != nil {
		udp := layer.(*layers.UDP)
		sourcePort, destinationPort, protocol = uint16(udp.SrcPort), uint16(udp.DstPort), "udp"
	}
	return
}

func metadataID(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return "packet-" + hex.EncodeToString(sum[:16])
}

func baseRaw(frame capturedFrame, sourceIP, destinationIP string, sourcePort, destinationPort uint16, protocol string) map[string]any {
	return map[string]any{
		"interface": frame.Interface, "src_ip": sourceIP, "dst_ip": destinationIP,
		"src_port": sourcePort, "dst_port": destinationPort, "proto": protocol,
	}
}

func dnsEvent(frame capturedFrame, packet gopacket.Packet, sourceIP, destinationIP string, sourcePort, destinationPort uint16, protocol string) *Event {
	layer := packet.Layer(layers.LayerTypeDNS)
	if layer == nil {
		return nil
	}
	dns := layer.(*layers.DNS)
	raw := baseRaw(frame, sourceIP, destinationIP, sourcePort, destinationPort, protocol)
	raw["dns_id"] = dns.ID
	raw["response"] = dns.QR
	raw["response_code"] = dns.ResponseCode.String()
	questions := make([]map[string]any, 0, len(dns.Questions))
	for _, question := range dns.Questions {
		questions = append(questions, map[string]any{"name": string(question.Name), "type": question.Type.String()})
	}
	raw["questions"] = questions
	answers := make([]map[string]any, 0, len(dns.Answers))
	for _, answer := range dns.Answers {
		item := map[string]any{"name": string(answer.Name), "type": answer.Type.String()}
		if answer.IP != nil {
			item["ip"] = answer.IP.String()
		}
		if len(answer.CNAME) != 0 {
			item["cname"] = string(answer.CNAME)
		}
		answers = append(answers, item)
	}
	raw["answers"] = answers
	query := ""
	if len(dns.Questions) != 0 {
		query = string(dns.Questions[0].Name)
		raw["query"] = query
	}
	direction := "query"
	if dns.QR {
		direction = "response"
	}
	return &Event{
		Source: "collector:packet", ExternalID: metadataID(frame.Interface, frame.Info.Timestamp.UTC().Format(time.RFC3339Nano), "dns", strconv.Itoa(int(dns.ID)), query, direction),
		EventType: "network.dns", Severity: "info", Message: strings.TrimSpace("DNS " + direction + " " + query),
		OccurredAt: frame.Info.Timestamp.UTC(), Raw: raw,
	}
}

func httpEvent(frame capturedFrame, packet gopacket.Packet, sourceIP, destinationIP string, sourcePort, destinationPort uint16, protocol string) *Event {
	layer := packet.Layer(layers.LayerTypeTCP)
	if layer == nil {
		return nil
	}
	payload := layer.(*layers.TCP).Payload
	if len(payload) < 8 {
		return nil
	}
	raw := baseRaw(frame, sourceIP, destinationIP, sourcePort, destinationPort, protocol)
	reader := bufio.NewReader(bytes.NewReader(payload))
	if request, err := http.ReadRequest(reader); err == nil {
		raw["method"], raw["host"], raw["path"] = request.Method, request.Host, request.URL.RequestURI()
		if userAgent := request.UserAgent(); userAgent != "" {
			raw["user_agent"] = userAgent
		}
		return &Event{
			Source: "collector:packet", ExternalID: metadataID(frame.Interface, frame.Info.Timestamp.UTC().Format(time.RFC3339Nano), "http", request.Method, request.Host, request.URL.RequestURI()),
			EventType: "network.http", Severity: "info", Message: fmt.Sprintf("%s %s%s", request.Method, request.Host, request.URL.RequestURI()),
			OccurredAt: frame.Info.Timestamp.UTC(), Raw: raw,
		}
	}
	reader = bufio.NewReader(bytes.NewReader(payload))
	if response, err := http.ReadResponse(reader, nil); err == nil {
		raw["status_code"] = response.StatusCode
		return &Event{
			Source: "collector:packet", ExternalID: metadataID(frame.Interface, frame.Info.Timestamp.UTC().Format(time.RFC3339Nano), "http-response", strconv.Itoa(response.StatusCode), sourceIP, destinationIP),
			EventType: "network.http", Severity: "info", Message: fmt.Sprintf("HTTP response %d", response.StatusCode),
			OccurredAt: frame.Info.Timestamp.UTC(), Raw: raw,
		}
	}
	return nil
}

func tlsClientHelloSNI(payload []byte) (string, string) {
	if len(payload) < 9 || payload[0] != 0x16 || payload[5] != 0x01 {
		return "", ""
	}
	version := fmt.Sprintf("0x%02x%02x", payload[1], payload[2])
	pos := 9 + 2 + 32
	if pos >= len(payload) {
		return "", ""
	}
	sessionLen := int(payload[pos])
	pos += 1 + sessionLen
	if pos+2 > len(payload) {
		return "", ""
	}
	cipherLen := int(payload[pos])<<8 | int(payload[pos+1])
	pos += 2 + cipherLen
	if pos >= len(payload) {
		return "", ""
	}
	compressionLen := int(payload[pos])
	pos += 1 + compressionLen
	if pos+2 > len(payload) {
		return "", ""
	}
	extensionsLen := int(payload[pos])<<8 | int(payload[pos+1])
	pos += 2
	end := pos + extensionsLen
	if end > len(payload) {
		end = len(payload)
	}
	for pos+4 <= end {
		extensionType := int(payload[pos])<<8 | int(payload[pos+1])
		extensionLen := int(payload[pos+2])<<8 | int(payload[pos+3])
		pos += 4
		if pos+extensionLen > end {
			break
		}
		if extensionType == 0 && extensionLen >= 5 {
			data := payload[pos : pos+extensionLen]
			nameLen := int(data[3])<<8 | int(data[4])
			if data[2] == 0 && 5+nameLen <= len(data) {
				return string(data[5 : 5+nameLen]), version
			}
		}
		pos += extensionLen
	}
	return "", version
}

func tlsEvent(frame capturedFrame, packet gopacket.Packet, sourceIP, destinationIP string, sourcePort, destinationPort uint16, protocol string) *Event {
	layer := packet.Layer(layers.LayerTypeTCP)
	if layer == nil {
		return nil
	}
	sni, version := tlsClientHelloSNI(layer.(*layers.TCP).Payload)
	if sni == "" {
		return nil
	}
	raw := baseRaw(frame, sourceIP, destinationIP, sourcePort, destinationPort, protocol)
	raw["sni"], raw["tls_version"] = sni, version
	return &Event{
		Source: "collector:packet", ExternalID: metadataID(frame.Interface, frame.Info.Timestamp.UTC().Format(time.RFC3339Nano), "tls", sni, sourceIP, destinationIP),
		EventType: "network.tls", Severity: "info", Message: "TLS ClientHello " + sni,
		OccurredAt: frame.Info.Timestamp.UTC(), Raw: raw,
	}
}

func framesToTrafficEvents(frames []capturedFrame, maxEvents int) []Event {
	flows := map[flowKey]*flowValue{}
	application := make([]Event, 0)
	for _, frame := range frames {
		packet := gopacket.NewPacket(frame.Data, frame.LinkType, gopacket.DecodeOptions{Lazy: true, NoCopy: true})
		sourceIP, destinationIP, sourcePort, destinationPort, protocol := packetEndpoints(packet)
		if sourceIP == "" || destinationIP == "" || protocol == "" {
			continue
		}
		key := flowKey{Interface: frame.Interface, Protocol: protocol, SourceIP: sourceIP, DestinationIP: destinationIP, SourcePort: sourcePort, DestinationPort: destinationPort}
		flow := flows[key]
		if flow == nil {
			flow = &flowValue{Start: frame.Info.Timestamp.UTC(), End: frame.Info.Timestamp.UTC()}
			flows[key] = flow
		}
		flow.End = frame.Info.Timestamp.UTC()
		flow.Packets++
		flow.Bytes += int64(frame.Info.Length)
		if len(application) < maxEvents {
			for _, candidate := range []*Event{
				dnsEvent(frame, packet, sourceIP, destinationIP, sourcePort, destinationPort, protocol),
				httpEvent(frame, packet, sourceIP, destinationIP, sourcePort, destinationPort, protocol),
				tlsEvent(frame, packet, sourceIP, destinationIP, sourcePort, destinationPort, protocol),
			} {
				if candidate != nil && len(application) < maxEvents {
					application = append(application, *candidate)
				}
			}
		}
	}
	out := application
	for key, value := range flows {
		if len(out) >= maxEvents {
			break
		}
		raw := map[string]any{
			"interface": key.Interface, "src_ip": key.SourceIP, "dst_ip": key.DestinationIP,
			"src_port": key.SourcePort, "dst_port": key.DestinationPort, "proto": key.Protocol,
			"packets": value.Packets, "bytes": value.Bytes,
			"start_at": value.Start.Format(time.RFC3339Nano), "end_at": value.End.Format(time.RFC3339Nano),
		}
		out = append(out, Event{
			Source: "collector:packet", ExternalID: metadataID(key.Interface, key.Protocol, key.SourceIP, strconv.Itoa(int(key.SourcePort)), key.DestinationIP, strconv.Itoa(int(key.DestinationPort)), value.Start.Format(time.RFC3339Nano), value.End.Format(time.RFC3339Nano)),
			EventType: "network.flow", Severity: "info",
			Message:    fmt.Sprintf("%s %s:%d -> %s:%d", strings.ToUpper(key.Protocol), key.SourceIP, key.SourcePort, key.DestinationIP, key.DestinationPort),
			OccurredAt: value.Start, Raw: raw,
		})
	}
	return out
}

func CaptureTraffic(ctx context.Context, spec *PacketSpec) ([]Event, error) {
	frames, err := captureFrames(ctx, spec)
	if err != nil {
		return nil, err
	}
	return framesToTrafficEvents(frames, spec.MaxEvents), nil
}

func CaptureFrames(ctx context.Context, spec *PacketSpec) ([]capturedFrame, error) {
	return captureFrames(ctx, spec)
}
