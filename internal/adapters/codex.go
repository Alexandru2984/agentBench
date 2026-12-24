package adapters

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/telemetry"
)

type codexEvent struct {
	Type     string `json:"type"`
	ThreadID string `json:"thread_id"`
	Usage    *struct {
		InputTokens           int64 `json:"input_tokens"`
		CachedInputTokens     int64 `json:"cached_input_tokens"`
		OutputTokens          int64 `json:"output_tokens"`
		ReasoningOutputTokens int64 `json:"reasoning_output_tokens"`
	} `json:"usage"`
	Item *struct {
		ID       string `json:"id"`
		Type     string `json:"type"`
		Status   string `json:"status"`
		ExitCode *int   `json:"exit_code"`
	} `json:"item"`
	Error *struct {
		Code string `json:"code"`
	} `json:"error"`
}

// ParseCodexJSONL parses only the documented codex exec --json metadata.
// Message text, reasoning, command strings, file changes and other content are
// never decoded into the canonical representation.
func ParseCodexJSONL(reader io.Reader, observedAt time.Time) ([]telemetry.Event, error) {
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 4096), 128<<10)
	threadID := ""
	turn := 0
	events := []telemetry.Event{}
	for scanner.Scan() {
		var record codexEvent
		if err := json.Unmarshal(scanner.Bytes(), &record); err != nil {
			return nil, fmt.Errorf("invalid Codex JSONL record: %w", err)
		}
		switch record.Type {
		case "thread.started":
			if record.ThreadID == "" || len(record.ThreadID) > 128 {
				return nil, fmt.Errorf("invalid Codex thread ID")
			}
			threadID = record.ThreadID
		case "turn.completed":
			turn++
			if record.Usage == nil || threadID == "" {
				continue
			}
			usage := record.Usage
			if usage.InputTokens < 0 || usage.CachedInputTokens < 0 || usage.CachedInputTokens > usage.InputTokens || usage.OutputTokens < 0 || usage.ReasoningOutputTokens < 0 || usage.ReasoningOutputTokens > usage.OutputTokens {
				return nil, fmt.Errorf("invalid Codex token categories")
			}
			// Codex documents input_tokens as including cached_input_tokens.
			uncached := usage.InputTokens - usage.CachedInputTokens
			one := int64(1)
			event := telemetry.Event{ObservedAt: observedAt, Source: "codex-exec", SourceVersion: "0.174.0", CollectionMethod: "official_jsonl_import", ExternalEventID: fmt.Sprintf("%s-turn-%d", threadID, turn), ExternalSessionID: threadID, Harness: "codex-cli", Provider: "openai", InputTokens: &uncached, OutputTokens: &usage.OutputTokens, CacheReadTokens: &usage.CachedInputTokens, ReasoningTokens: &usage.ReasoningOutputTokens, TurnCount: &one, DataQuality: telemetry.HarnessReported}
			events = append(events, event)
		case "turn.failed":
			turn++
			event := baseCodexEvent(threadID, fmt.Sprintf("%s-turn-error-%d", threadID, turn), observedAt)
			event.ErrorCategory = "turn_failed"
			events = append(events, event)
		case "item.completed":
			if record.Item == nil || threadID == "" {
				continue
			}
			switch record.Item.Type {
			case "command_execution", "mcp_tool_call", "file_change", "web_search":
			default:
				continue
			}
			event := baseCodexEvent(threadID, threadID+"-item-"+record.Item.ID, observedAt)
			event.ToolCategory = record.Item.Type
			if record.Item.ExitCode != nil && *record.Item.ExitCode != 0 {
				event.ErrorCategory = "tool_exit_nonzero"
			}
			events = append(events, event)
		case "error":
			if threadID == "" {
				continue
			}
			event := baseCodexEvent(threadID, fmt.Sprintf("%s-error-%d", threadID, len(events)), observedAt)
			if record.Error != nil {
				event.ErrorCategory = record.Error.Code
			} else {
				event.ErrorCategory = "codex_error"
			}
			events = append(events, event)
		}
		if len(events) > telemetry.MaxBatchSize {
			return nil, fmt.Errorf("Codex import exceeds 100 normalized events")
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if threadID == "" {
		return nil, fmt.Errorf("missing documented thread.started event")
	}
	return events, nil
}

// processCodexRecord maps the events exported by the Codex CLI [otel] logs
// exporter. One model response yields several records, so each fact is read from
// exactly one of them: usage from the completed response, failures and retries
// from the transport records.
func processCodexRecord(result *OTLPResult, name, kind, timestamp string, attrs []otlpAttribute, now time.Time) {
	switch kind {
	case "sse_event", "api_request", "websocket_request", "tool_result", "user_prompt", "turn_cost":
	default:
		return
	}
	observed, err := otlpTime(timestamp, now)
	if err != nil {
		result.Rejected++
		return
	}
	values, numbers, safe := attributes(attrs)
	if !safe {
		result.Rejected++
		return
	}
	session := values["conversation.id"]
	event := telemetry.Event{ObservedAt: observed, Source: "codex-cli-otel-logs", SourceVersion: "otlp-json", CollectionMethod: "otlp_log", ExternalEventID: stableEventID(name + timestamp + values["event.kind"] + session), ExternalSessionID: session, Harness: "codex-cli", Provider: providerName(values, "codex-cli"), Model: modelName(values), DataQuality: telemetry.Measured}
	number := func(key string) *int64 {
		if value, ok := numbers[key]; ok {
			return &value
		}
		return nil
	}
	one := int64(1)
	failed := values[errorPresent] != "" || values["success"] == "false"
	switch kind {
	case "user_prompt":
		event.TurnCount = &one
	case "tool_result":
		event.ToolCategory = toolCategory(values["tool_name"])
		if strings.HasPrefix(values["tool_namespace"], "mcp_") {
			event.ToolCategory = "mcp"
		}
		event.ToolDurationMS = number("duration_ms")
		if failed {
			event.ErrorCategory = "tool_failed"
		}
	case "turn_cost":
		if event.HarnessCostMicros = number("usage.estimated_usd"); event.HarnessCostMicros == nil {
			return
		}
		event.DataQuality = telemetry.Estimated
	case "api_request", "websocket_request":
		status := numbers["http.response.status_code"]
		retried := numbers["attempt"] > 0 // Codex counts attempts from zero.
		if !failed && status < 400 && !retried {
			return
		}
		if retried {
			event.RetryCount = &one
		}
		if failed || status >= 400 {
			event.RequestCount = &one
			event.ErrorCategory = "connection_failed"
			if status >= 100 && status <= 599 {
				event.ErrorCategory = fmt.Sprintf("http_%d", status)
			}
		}
	case "sse_event":
		input, output := number("input_token_count"), number("output_token_count")
		switch {
		case input != nil && output != nil:
			// Counts missing from the record are zero here and unavailable in the event.
			cached, written := numbers["cached_token_count"], numbers["cache_write_token_count"]
			if cached > *input || written > *input-cached || numbers["reasoning_token_count"] > *output {
				result.Rejected++
				return
			}
			// Cached and cache-write tokens are included in the input count.
			uncached := *input - cached - written
			event.RequestCount = &one
			event.InputTokens, event.OutputTokens = &uncached, output
			event.CacheReadTokens, event.CacheWriteTokens, event.ReasoningTokens = number("cached_token_count"), number("cache_write_token_count"), number("reasoning_token_count")
			event.TimeToFirstTokenMS = number("ttft_ms")
		case failed:
			event.RequestCount = &one
			event.ErrorCategory = "stream_failed"
		default:
			return
		}
	}
	result.Deltas = append(result.Deltas, SeriesDelta{Event: event})
}

func baseCodexEvent(threadID, eventID string, observedAt time.Time) telemetry.Event {
	return telemetry.Event{ObservedAt: observedAt, Source: "codex-exec", SourceVersion: "0.174.0", CollectionMethod: "official_jsonl_import", ExternalEventID: eventID, ExternalSessionID: threadID, Harness: "codex-cli", Provider: "openai", DataQuality: telemetry.HarnessReported}
}

func CodexUsageNormalization() string {
	return strings.TrimSpace("input = documented input_tokens - cached_input_tokens; cache_read = cached_input_tokens; output = output_tokens; reasoning is included in output and is not added again")
}
