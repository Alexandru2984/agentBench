package adapters

import (
	"fmt"
	"testing"
	"time"
)

func TestOTLPPrivacyAndTokenMapping(t *testing.T) {
	now := time.Now().UTC()
	body := fmt.Sprintf(`{"resourceMetrics":[{"resource":{"attributes":[{"key":"host.name","value":{"stringValue":"SYNTHETIC_PRIVATE_HOST"}}]},"scopeMetrics":[{"metrics":[{"name":"claude_code.token.usage","sum":{"aggregationTemporality":1,"dataPoints":[{"timeUnixNano":"%d","asInt":"42","attributes":[{"key":"session.id","value":{"stringValue":"session-synthetic"}},{"key":"model","value":{"stringValue":"claude-synthetic"}},{"key":"type","value":{"stringValue":"input"}},{"key":"prompt","value":{"stringValue":"SYNTHETIC_PRIVATE_PROMPT"}}]}]}}]}]}]}`, now.UnixNano())
	result, err := ParseOTLP([]byte(body), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Deltas) != 1 || result.Deltas[0].Event.InputTokens == nil || *result.Deltas[0].Event.InputTokens != 42 {
		t.Fatalf("unexpected result: %+v", result)
	}
	if result.Deltas[0].Event.Attributes != nil {
		t.Fatal("arbitrary attributes survived")
	}
}

func TestOTLPCumulativeAndInvalidTemporality(t *testing.T) {
	now := time.Now().UTC()
	for _, temporality := range []int{1, 2, 0} {
		body := fmt.Sprintf(`{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"gemini_cli.token.usage","sum":{"aggregationTemporality":%d,"dataPoints":[{"timeUnixNano":"%d","asInt":"10","attributes":[{"key":"type","value":{"stringValue":"output"}}]}]}}]}]}]}`, temporality, now.UnixNano())
		result, err := ParseOTLP([]byte(body), now)
		if err != nil {
			t.Fatal(err)
		}
		if temporality == 0 && len(result.Deltas) != 0 {
			t.Fatal("unknown temporality accepted")
		}
		if temporality == 2 && (len(result.Deltas) != 1 || !result.Deltas[0].Cumulative) {
			t.Fatal("cumulative marker missing")
		}
	}
}

func TestOTLPLogBodyIgnored(t *testing.T) {
	now := time.Now().UTC()
	body := fmt.Sprintf(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"name":"claude_code.api_request","timeUnixNano":"%d","body":{"stringValue":"SYNTHETIC_PRIVATE_RESPONSE"},"attributes":[{"key":"session.id","value":{"stringValue":"s"}},{"key":"input_tokens","value":{"intValue":"10"}},{"key":"output_tokens","value":{"intValue":"5"}},{"key":"duration_ms","value":{"intValue":"200"}}]}]}]}]}`, now.UnixNano())
	result, err := ParseOTLP([]byte(body), now)
	if err != nil || len(result.Deltas) != 1 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
	event := result.Deltas[0].Event
	if event.InputTokens == nil || event.DurationMS == nil || event.RequestCount == nil {
		t.Fatalf("log attributes not normalized: %+v", event)
	}
}
