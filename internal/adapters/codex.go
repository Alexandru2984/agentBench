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

func baseCodexEvent(threadID, eventID string, observedAt time.Time) telemetry.Event {
	return telemetry.Event{ObservedAt: observedAt, Source: "codex-exec", SourceVersion: "0.174.0", CollectionMethod: "official_jsonl_import", ExternalEventID: eventID, ExternalSessionID: threadID, Harness: "codex-cli", Provider: "openai", DataQuality: telemetry.HarnessReported}
}

func CodexUsageNormalization() string {
	return strings.TrimSpace("input = documented input_tokens - cached_input_tokens; cache_read = cached_input_tokens; output = output_tokens; reasoning is included in output and is not added again")
}
