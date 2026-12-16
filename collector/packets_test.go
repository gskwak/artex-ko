package collector

import (
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/gopacket/gopacket"
	"github.com/gopacket/gopacket/layers"
)

func serializePacket(t *testing.T, network gopacket.NetworkLayer, transport gopacket.TransportLayer, application ...gopacket.SerializableLayer) []byte {
	t.Helper()
	if setter, ok := transport.(interface {
		SetNetworkLayerForChecksum(gopacket.NetworkLayer) error
	}); ok {
		if err := setter.SetNetworkLayerForChecksum(network); err != nil {
			t.Fatal(err)
		}
	}
	ethernet := &layers.Ethernet{
		SrcMAC: net.HardwareAddr{0, 1, 2, 3, 4, 5}, DstMAC: net.HardwareAddr{6, 7, 8, 9, 10, 11},
		EthernetType: layers.EthernetTypeIPv4,
	}
	layersToSerialize := []gopacket.SerializableLayer{ethernet, network.(gopacket.SerializableLayer), transport.(gopacket.SerializableLayer)}
	layersToSerialize = append(layersToSerialize, application...)
	buffer := gopacket.NewSerializeBuffer()
	if err := gopacket.SerializeLayers(buffer, gopacket.SerializeOptions{FixLengths: true, ComputeChecksums: true}, layersToSerialize...); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

func TestFramesToTrafficEventsDNSAndFlow(t *testing.T) {
	ip := &layers.IPv4{Version: 4, TTL: 64, Protocol: layers.IPProtocolUDP, SrcIP: net.ParseIP("192.0.2.10"), DstIP: net.ParseIP("198.51.100.53")}
	udp := &layers.UDP{SrcPort: 53000, DstPort: 53}
	dns := &layers.DNS{ID: 99, OpCode: layers.DNSOpCodeQuery, Questions: []layers.DNSQuestion{{Name: []byte("example.test"), Type: layers.DNSTypeA, Class: layers.DNSClassIN}}}
	data := serializePacket(t, ip, udp, dns)
	now := time.Date(2026, 12, 16, 1, 2, 3, 0, time.UTC)
	events := framesToTrafficEvents([]capturedFrame{{
		Data: data, Info: gopacket.CaptureInfo{Timestamp: now, CaptureLength: len(data), Length: len(data)},
		LinkType: layers.LinkTypeEthernet, Interface: "eth0",
	}}, 10)
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	var dnsEvent, flowEvent *Event
	for i := range events {
		switch events[i].EventType {
		case "network.dns":
			dnsEvent = &events[i]
		case "network.flow":
			flowEvent = &events[i]
		}
	}
	if dnsEvent == nil || dnsEvent.Raw["query"] != "example.test" {
		t.Fatalf("dns event = %+v", dnsEvent)
	}
	if flowEvent == nil || flowEvent.Raw["src_ip"] != "192.0.2.10" || flowEvent.Raw["packets"] != int64(1) {
		t.Fatalf("flow event = %+v", flowEvent)
	}
	if _, containsPayload := dnsEvent.Raw["payload"]; containsPayload {
		t.Fatal("metadata event retained packet payload")
	}
}

func TestFramesToTrafficEventsHTTP(t *testing.T) {
	ip := &layers.IPv4{Version: 4, TTL: 64, Protocol: layers.IPProtocolTCP, SrcIP: net.ParseIP("192.0.2.20"), DstIP: net.ParseIP("198.51.100.80")}
	tcp := &layers.TCP{SrcPort: 51000, DstPort: 80, Seq: 1, ACK: true, PSH: true, Window: 65535}
	payload := gopacket.Payload([]byte("GET /health HTTP/1.1\r\nHost: example.test\r\nUser-Agent: collector-test\r\n\r\n"))
	data := serializePacket(t, ip, tcp, payload)
	events := framesToTrafficEvents([]capturedFrame{{
		Data: data, Info: gopacket.CaptureInfo{Timestamp: time.Now(), CaptureLength: len(data), Length: len(data)},
		LinkType: layers.LinkTypeEthernet, Interface: "eth0",
	}}, 10)
	for _, event := range events {
		if event.EventType == "network.http" {
			if event.Raw["method"] != "GET" || event.Raw["host"] != "example.test" || event.Raw["path"] != "/health" {
				t.Fatalf("http metadata = %+v", event.Raw)
			}
			if _, containsPayload := event.Raw["payload"]; containsPayload {
				t.Fatal("HTTP metadata retained payload")
			}
			return
		}
	}
	t.Fatalf("HTTP event missing: %+v", events)
}

func TestPacketSpecBounds(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"interfaces": []string{"eth0"}, "mode": "metadata"})
	spec, err := ParsePacketSpec(raw)
	if err != nil {
		t.Fatal(err)
	}
	if spec.CaptureSeconds != 5 || spec.MaxPackets != 2000 || spec.MaxEvents != 500 || spec.SnapshotLength != 2048 {
		t.Fatalf("defaults = %+v", spec)
	}
	bad, _ := json.Marshal(map[string]any{"interfaces": []string{"eth0"}, "mode": "metadata", "payload": true})
	if _, err := ParsePacketSpec(bad); err == nil {
		t.Fatal("payload capture without consent was accepted")
	}
}
