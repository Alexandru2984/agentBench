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

func TestOTLPDocumentedEventShapes(t *testing.T) {
	now := time.Now().UTC()
	record := func(service, attributes string) SeriesDelta {
		t.Helper()
		body := fmt.Sprintf(`{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"%s"}}]},"scopeLogs":[{"logRecords":[{"timeUnixNano":"%d","body":{"stringValue":"SYNTHETIC_PRIVATE_BODY"},"attributes":[%s]}]}]}]}`, service, now.UnixNano(), attributes)
		result, err := ParseOTLP([]byte(body), now)
		if err != nil || len(result.Deltas) != 1 {
			t.Fatalf("unexpected result %+v, %v", result, err)
		}
		if err := result.Deltas[0].Event.Normalize(now); err != nil {
			t.Fatalf("event does not normalize: %v", err)
		}
		return result.Deltas[0]
	}
	tool := record("claude-code", `{"key":"event.name","value":{"stringValue":"tool_result"}},{"key":"tool_name","value":{"stringValue":"mcp__private_server__lookup"}},{"key":"success","value":{"stringValue":"false"}},{"key":"error_type","value":{"stringValue":"Error:ENOENT"}},{"key":"duration_ms","value":{"intValue":"12"}}`).Event
	if tool.ToolCategory != "mcp" || tool.ErrorCategory != "Error:ENOENT" || tool.ToolDurationMS == nil || tool.RequestCount != nil {
		t.Fatalf("tool event mapped wrongly: %+v", tool)
	}
	failed := record("claude-code", `{"key":"event.name","value":{"stringValue":"api_error"}},{"key":"status_code","value":{"intValue":"529"}},{"key":"error","value":{"stringValue":"SYNTHETIC PRIVATE ERROR"}},{"key":"attempt","value":{"intValue":"3"}}`).Event
	if failed.ErrorCategory != "http_529" || failed.RetryCount == nil || *failed.RetryCount != 2 {
		t.Fatalf("error event mapped wrongly: %+v", failed)
	}
	gemini := record("gemini-cli", `{"key":"event.name","value":{"stringValue":"gemini_cli.api_response"}},{"key":"model","value":{"stringValue":"gemini-synthetic"}},{"key":"input_token_count","value":{"intValue":"100"}},{"key":"cached_content_token_count","value":{"intValue":"60"}},{"key":"output_token_count","value":{"intValue":"10"}},{"key":"thoughts_token_count","value":{"intValue":"5"}},{"key":"tool_token_count","value":{"intValue":"2"}}`).Event
	if *gemini.InputTokens != 42 || *gemini.CacheReadTokens != 60 || *gemini.OutputTokens != 15 || *gemini.TotalTokens() != 117 {
		t.Fatalf("gemini accounting is wrong: %+v", gemini)
	}
	if prompt := record("claude-code", `{"key":"event.name","value":{"stringValue":"user_prompt"}},{"key":"prompt","value":{"stringValue":"SYNTHETIC_PRIVATE_PROMPT"}}`).Event; prompt.TurnCount == nil || prompt.RequestCount != nil {
		t.Fatalf("prompt event mapped wrongly: %+v", prompt)
	}
}

func TestOTLPSuccessiveCumulativePointsAreDistinctEvents(t *testing.T) {
	now := time.Now().UTC()
	seen := map[string]bool{}
	for i := range 3 {
		body := fmt.Sprintf(`{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"claude_code.token.usage","sum":{"aggregationTemporality":2,"dataPoints":[{"startTimeUnixNano":"%d","timeUnixNano":"%d","asDouble":%d,"attributes":[{"key":"type","value":{"stringValue":"cacheRead"}}]}]}}]}]}]}`, now.UnixNano(), now.Add(time.Duration(i)*time.Second).UnixNano(), 10+i)
		result, err := ParseOTLP([]byte(body), now)
		if err != nil || len(result.Deltas) != 1 || result.Deltas[0].Event.CacheReadTokens == nil {
			t.Fatalf("unexpected result %+v, %v", result, err)
		}
		seen[result.Deltas[0].Event.ExternalEventID] = true
	}
	if len(seen) != 3 {
		t.Fatalf("successive points share an identifier: %v", seen)
	}
}
