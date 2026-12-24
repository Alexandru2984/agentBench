package adapters

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Alexandru2984/agentbench/internal/telemetry"
)

func TestParseCodexJSONL(t *testing.T) {
	input := `{"type":"thread.started","thread_id":"0199a213-81c0-7800-8aa1-bbab2a035a53"}
{"type":"turn.started"}
{"type":"item.started","item":{"id":"item_1","type":"command_execution","command":"SYNTHETIC_PRIVATE_COMMAND","status":"in_progress"}}
{"type":"item.completed","item":{"id":"item_1","type":"command_execution","command":"SYNTHETIC_PRIVATE_COMMAND","status":"completed","exit_code":0}}
{"type":"item.completed","item":{"id":"item_3","type":"agent_message","text":"SYNTHETIC_PRIVATE_RESPONSE"}}
{"type":"turn.completed","usage":{"input_tokens":24763,"cached_input_tokens":24448,"output_tokens":122,"reasoning_output_tokens":20}}`
	events, err := ParseCodexJSONL(strings.NewReader(input), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 {
		t.Fatalf("events = %d", len(events))
	}
	usage := events[1]
	if *usage.InputTokens != 315 || *usage.CacheReadTokens != 24448 || *usage.TotalTokens() != 24885 {
		t.Fatalf("token normalization = %+v", usage)
	}
	for _, event := range events {
		if strings.Contains(event.ToolCategory, "PRIVATE") || event.Attributes != nil {
			t.Fatal("sensitive content survived")
		}
	}
}

func TestCodexRejectsInvalidTokenInclusion(t *testing.T) {
	input := `{"type":"thread.started","thread_id":"synthetic"}
{"type":"turn.completed","usage":{"input_tokens":1,"cached_input_tokens":2,"output_tokens":0,"reasoning_output_tokens":0}}`
	if _, err := ParseCodexJSONL(strings.NewReader(input), time.Now()); err == nil {
		t.Fatal("cached tokens greater than input accepted")
	}
}

// testdata/codex-otlp-logs.json was exported by Codex CLI 0.179.0 against a local
// synthetic model server: one failed attempt, one retry with a shell command and
// one final response. Private values were replaced by SYNTHETIC_PRIVATE markers.
func TestCodexLiveTelemetry(t *testing.T) {
	body, err := os.ReadFile("testdata/codex-otlp-logs.json")
	if err != nil {
		t.Fatal(err)
	}
	captured := time.Date(2026, 12, 24, 22, 12, 0, 0, time.UTC)
	result, err := ParseOTLP(body, captured)
	if err != nil || result.Rejected != 0 {
		t.Fatalf("unexpected result: %+v, %v", result, err)
	}
	var input, output, cached, reasoning, requests, turns, retries int64
	errors, tools := map[string]int{}, map[string]int{}
	ids := map[string]bool{}
	add := func(total *int64, value *int64) {
		if value != nil {
			*total += *value
		}
	}
	for _, delta := range result.Deltas {
		event := delta.Event
		if err := event.Normalize(captured); err != nil {
			t.Fatalf("event would be refused: %v: %+v", err, event)
		}
		if event.Harness != "codex-cli" || event.Provider != "openai" || event.Model != "gpt-synthetic" || event.ExternalSessionID == "" {
			t.Fatalf("event is not attributed: %+v", event)
		}
		if ids[event.ExternalEventID] {
			t.Fatal("two events share one identifier")
		}
		ids[event.ExternalEventID] = true
		add(&input, event.InputTokens)
		add(&output, event.OutputTokens)
		add(&cached, event.CacheReadTokens)
		add(&reasoning, event.ReasoningTokens)
		add(&requests, event.RequestCount)
		add(&turns, event.TurnCount)
		add(&retries, event.RetryCount)
		if event.ErrorCategory != "" {
			errors[event.ErrorCategory]++
		}
		if event.ToolCategory != "" {
			tools[event.ToolCategory]++
		}
	}
	// Codex itself printed "tokens used 460" for this run: 400 uncached and 60 output.
	if input != 400 || output != 60 || cached != 2100 || reasoning != 10 {
		t.Fatalf("tokens: input %d, output %d, cached %d, reasoning %d", input, output, cached, reasoning)
	}
	if requests != 3 || turns != 1 || retries != 1 || errors["http_500"] != 1 || len(errors) != 1 || tools["shell"] != 1 {
		t.Fatalf("requests %d, turns %d, retries %d, errors %v, tools %v", requests, turns, retries, errors, tools)
	}
	stored, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(bytes.ToLower(stored), []byte("private")) {
		t.Fatalf("private content survived: %s", stored)
	}
}

func TestCodexTurnCostAndInvalidUsage(t *testing.T) {
	now := time.Now().UTC()
	parse := func(attributes string) OTLPResult {
		t.Helper()
		body := fmt.Sprintf(`{"resourceLogs":[{"scopeLogs":[{"logRecords":[{"observedTimeUnixNano":"%d","attributes":[%s]}]}]}]}`, now.UnixNano(), attributes)
		result, err := ParseOTLP([]byte(body), now)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	cost := parse(`{"key":"event.name","value":{"stringValue":"codex.turn_cost"}},{"key":"usage.estimated_usd","value":{"stringValue":"0.012345"}}`)
	if len(cost.Deltas) != 1 || cost.Deltas[0].Event.HarnessCostMicros == nil || *cost.Deltas[0].Event.HarnessCostMicros != 12345 || cost.Deltas[0].Event.DataQuality != telemetry.Estimated {
		t.Fatalf("unexpected cost: %+v", cost)
	}
	invalid := parse(`{"key":"event.name","value":{"stringValue":"codex.sse_event"}},{"key":"input_token_count","value":{"stringValue":"10"}},{"key":"output_token_count","value":{"stringValue":"1"}},{"key":"cached_token_count","value":{"intValue":"11"}}`)
	if len(invalid.Deltas) != 0 || invalid.Rejected != 1 {
		t.Fatalf("impossible usage accepted: %+v", invalid)
	}
	mcp := parse(`{"key":"event.name","value":{"stringValue":"codex.tool_result"}},{"key":"tool_name","value":{"stringValue":"exec_command"}},{"key":"tool_namespace","value":{"stringValue":"mcp__synthetic"}},{"key":"success","value":{"stringValue":"false"}}`)
	if len(mcp.Deltas) != 1 || mcp.Deltas[0].Event.ToolCategory != "mcp" || mcp.Deltas[0].Event.ErrorCategory != "tool_failed" {
		t.Fatalf("unexpected tool event: %+v", mcp)
	}
}
