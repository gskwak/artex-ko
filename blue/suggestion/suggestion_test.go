package suggestion

import (
	"context"
	"encoding/json"
	"iter"
	"strings"
	"testing"
	"time"

	"github.com/Autumn-27/norma/llm"
)

func sampleInput() Input {
	return Input{Asset: Asset{ID: 7, Kind: "application", Label: "shop"}, Events: []Event{{
		ID: 11, Source: "nginx", EventType: "network.http", Severity: "high",
		Message: "GET /items?id=' OR 1=1", OccurredAt: time.Now(), Raw: json.RawMessage(`{"path":"/items?id=' OR 1=1"}`),
	}}}
}

const validOutput = `{"rules":[{"name":"Possible SQL injection","description":"SQL metacharacters in a request","sigma_yaml":"title: Possible SQL injection\ndetection:\n  selection:\n    message|contains: OR 1=1\n  condition: selection","severity":"high","rationale":"Event 11 contains a tautology pattern.","false_positives":["Testing"],"attack_ids":["t1190","T1190"],"evidence_event_ids":[11]}],"filters":[{"kind":"packet","spec":{"interfaces":["eth0"],"bpf":"tcp port 80","mode":"metadata","payload":false},"rationale":"Event 11 used HTTP.","evidence_event_ids":[11]}]}`

func TestParseValidatesEvidenceAndNormalizesAttackIDs(t *testing.T) {
	out, err := Parse(validOutput, sampleInput())
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Rules) != 1 || len(out.Rules[0].AttackIDs) != 1 || out.Rules[0].AttackIDs[0] != "T1190" {
		t.Fatalf("output = %+v", out)
	}
	if _, err := Parse(strings.Replace(validOutput, `"evidence_event_ids":[11]`, `"evidence_event_ids":[999]`, 1), sampleInput()); err == nil {
		t.Fatal("accepted an unavailable evidence event")
	}
}

func TestParseDefersConfigPolicyAndRejectsUnknownOutputFields(t *testing.T) {
	bad := strings.Replace(validOutput, `"payload":false`, `"payload":false,"command":"curl example"`, 1)
	// The pure parser accepts only a JSON object here; the server's declarative
	// collection validator rejects command-like keys before persistence.
	if _, err := Parse(bad, sampleInput()); err != nil {
		t.Fatalf("shape validation should leave declarative policy to server: %v", err)
	}
	if _, err := Parse(strings.TrimSuffix(validOutput, "}")+`,"extra":true}`, sampleInput()); err == nil {
		t.Fatal("accepted an unknown top-level field")
	}
}

type captureProvider struct {
	request llm.CompletionRequest
}

func (p *captureProvider) Stream(context.Context, llm.CompletionRequest) iter.Seq2[llm.StreamEvent, error] {
	return func(func(llm.StreamEvent, error) bool) {}
}

func (p *captureProvider) Complete(_ context.Context, request llm.CompletionRequest) (llm.Message, string, llm.Usage, error) {
	p.request = request
	accumulator := llm.NewAccumulator()
	accumulator.Add(llm.StreamEvent{Type: llm.SETextDelta, Text: validOutput})
	return accumulator.Message(), "end_turn", llm.Usage{}, nil
}

func TestGenerateIsToolFreeAndBoundsTelemetry(t *testing.T) {
	in := sampleInput()
	in.Events[0].Raw = json.RawMessage(`{"payload":"` + strings.Repeat("untrusted", 1000) + `"}`)
	for i := 0; i < 120; i++ {
		in.MissedSteps = append(in.MissedSteps, MissedStep{ValidationRunID: 3, RedTaskID: 4, RedIntentID: int64(i + 1), Title: strings.Repeat("gap", 500)})
	}
	provider := &captureProvider{}
	if _, err := Generate(t.Context(), provider, in, 9000); err != nil {
		t.Fatal(err)
	}
	if len(provider.request.Tools) != 0 || provider.request.MaxTokens != 4096 || len(provider.request.System) != 1 {
		t.Fatalf("unsafe or unbounded request: %+v", provider.request)
	}
	if user := provider.request.Messages[0].Content[0].Text; strings.Contains(user, strings.Repeat("untrusted", 300)) || !strings.Contains(user, "[truncated]") || strings.Count(user, `"red_intent_id"`) > 100 {
		t.Fatal("untrusted telemetry was not bounded")
	}
}
