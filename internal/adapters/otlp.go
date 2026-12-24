package adapters

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/telemetry"
)

type OTLPRequest struct {
	ResourceMetrics []struct {
		Resource     otlpResource `json:"resource"`
		ScopeMetrics []struct {
			Metrics []struct {
				Name string `json:"name"`
				Sum  *struct {
					DataPoints             []otlpNumberPoint `json:"dataPoints"`
					AggregationTemporality int               `json:"aggregationTemporality"`
				} `json:"sum"`
				Histogram *struct {
					DataPoints []struct {
						Attributes        []otlpAttribute `json:"attributes"`
						StartTimeUnixNano string          `json:"startTimeUnixNano"`
						TimeUnixNano      string          `json:"timeUnixNano"`
						Count             json.Number     `json:"count"`
						Sum               json.Number     `json:"sum"`
					} `json:"dataPoints"`
					AggregationTemporality int `json:"aggregationTemporality"`
				} `json:"histogram"`
			} `json:"metrics"`
		} `json:"scopeMetrics"`
	} `json:"resourceMetrics"`
	ResourceLogs []struct {
		Resource  otlpResource `json:"resource"`
		ScopeLogs []struct {
			LogRecords []struct {
				TimeUnixNano         string          `json:"timeUnixNano"`
				ObservedTimeUnixNano string          `json:"observedTimeUnixNano"`
				Name                 string          `json:"name"`
				EventName            string          `json:"eventName"`
				Body                 json.RawMessage `json:"body"`
				Attributes           []otlpAttribute `json:"attributes"`
			} `json:"logRecords"`
		} `json:"scopeLogs"`
	} `json:"resourceLogs"`
}

type otlpResource struct {
	Attributes []otlpAttribute `json:"attributes"`
}

type otlpAttribute struct {
	Key   string `json:"key"`
	Value struct {
		StringValue *string     `json:"stringValue"`
		IntValue    json.Number `json:"intValue"`
		DoubleValue *float64    `json:"doubleValue"`
		BoolValue   *bool       `json:"boolValue"`
	} `json:"value"`
}

type otlpNumberPoint struct {
	Attributes        []otlpAttribute `json:"attributes"`
	StartTimeUnixNano string          `json:"startTimeUnixNano"`
	TimeUnixNano      string          `json:"timeUnixNano"`
	AsInt             json.Number     `json:"asInt"`
	AsDouble          *float64        `json:"asDouble"`
}

type SeriesDelta struct {
	Event      telemetry.Event
	StartedAt  time.Time
	SeriesKey  [32]byte
	Current    int64
	Cumulative bool
	Skip       bool
}

type OTLPResult struct {
	Deltas   []SeriesDelta
	Rejected int
	Warnings []string
}

var allowedStrings = map[string]bool{
	"session.id": true, "session_id": true, "conversation.id": true, "model": true, "model_name": true, "gen_ai.request.model": true, "gen_ai.response.model": true,
	"provider": true, "gen_ai.system": true, "type": true, "token_type": true,
	"error_class": true, "error_type": true, "status_code": true, "success": true,
	"request_id": true, "event.name": true, "event.kind": true, "service.name": true,
	// Tool names are only used to pick a category; see toolCategory.
	"tool_name": true, "tool_name_safe": true, "function_name": true, "bash_command_class": true, "tool_namespace": true,
}

var allowedNumbers = map[string]bool{
	"input_tokens": true, "output_tokens": true, "cache_read_tokens": true, "cache_creation_tokens": true,
	"cache_write_tokens": true, "reasoning_tokens": true, "input_token_count": true, "output_token_count": true,
	"cached_content_token_count": true, "thoughts_token_count": true, "tool_token_count": true, "duration_ms": true, "duration": true, "ttft_ms": true,
	"attempt": true, "retry_count": true, "cost_micros": true, "cost_usd_micros": true, "status_code": true,
	// Codex CLI. Its tool_token_count holds the total, so only Gemini reads that key.
	"cached_token_count": true, "cache_write_token_count": true, "reasoning_token_count": true, "http.response.status_code": true,
}

// USD amounts are converted to integer micro-USD while they are read.
var allowedUSD = map[string]bool{"cost": true, "cost_usd": true, "usage.estimated_usd": true}

// errorPresent records that an exporter attached an error message. The message
// itself can quote private content and is never read.
const errorPresent = "error.present"

const maxOTLPNumber = float64(1 << 60)

// numeric reads a value that exporters may encode as an integer, a double or a
// decimal string. JavaScript SDKs emit doubles for whole counters by default.
func (a otlpAttribute) numeric() (float64, bool) {
	switch {
	case a.Value.IntValue.String() != "":
		value, err := a.Value.IntValue.Float64()
		return value, err == nil
	case a.Value.DoubleValue != nil:
		return *a.Value.DoubleValue, true
	case a.Value.StringValue != nil && len(*a.Value.StringValue) <= 32:
		value, err := strconv.ParseFloat(*a.Value.StringValue, 64)
		return value, err == nil
	}
	return 0, false
}

func boundedInteger(value float64) (int64, bool) {
	if math.IsNaN(value) || value < 0 || value > maxOTLPNumber {
		return 0, false
	}
	return int64(math.Round(value)), true
}

func attributes(attributes []otlpAttribute) (map[string]string, map[string]int64, bool) {
	stringsOut := make(map[string]string)
	numbers := make(map[string]int64)
	safe := true
	for _, attribute := range attributes {
		if attribute.Key == "error.message" {
			stringsOut[errorPresent] = "true"
			continue
		}
		if allowedStrings[attribute.Key] {
			if attribute.Value.StringValue != nil {
				value := *attribute.Value.StringValue
				if len(value) > 256 || strings.ContainsAny(value, "\r\n\x00") {
					safe = false
					continue
				}
				stringsOut[attribute.Key] = value
			} else if attribute.Value.BoolValue != nil {
				stringsOut[attribute.Key] = strconv.FormatBool(*attribute.Value.BoolValue)
			}
		}
		if allowedNumbers[attribute.Key] || allowedUSD[attribute.Key] {
			value, ok := attribute.numeric()
			if !ok {
				continue
			}
			if allowedUSD[attribute.Key] {
				value *= 1_000_000
			}
			number, ok := boundedInteger(value)
			if !ok {
				safe = false
				continue
			}
			numbers[attribute.Key] = number
		}
		// Every unlisted attribute is discarded, including prompts, paths, user IDs,
		// host names, raw errors, tool details and arbitrary resource attributes.
	}
	return stringsOut, numbers, safe
}

var toolCategories = map[string]string{
	"bash": "shell", "bashoutput": "shell", "killshell": "shell", "run_shell_command": "shell",
	"read": "read", "read_file": "read", "read_many_files": "read", "notebookread": "read", "list_directory": "read", "ls": "read",
	"edit": "edit", "multiedit": "edit", "write": "edit", "notebookedit": "edit", "replace": "edit", "write_file": "edit",
	"grep": "search", "glob": "search", "search_file_content": "search", "grep_search": "search",
	"webfetch": "web", "websearch": "web", "web_fetch": "web", "google_web_search": "web",
	"task": "subagent", "agent": "subagent", "todowrite": "planning", "write_todos": "planning", "exitplanmode": "planning",
	"skill": "skill", "slashcommand": "skill",
	"exec_command": "shell", "write_stdin": "shell", "shell": "shell", "shell_command": "shell", "local_shell": "shell",
	"apply_patch": "edit", "view_image": "read", "web_search": "web", "update_plan": "planning", "spawn_agent": "subagent",
}

// toolCategory maps a tool name to a fixed vocabulary. Custom and MCP tool names
// can reveal private integrations, so they are never stored verbatim.
func toolCategory(name string) string {
	normalized := strings.ToLower(strings.TrimSpace(name))
	if normalized == "" {
		return ""
	}
	if category, ok := toolCategories[normalized]; ok {
		return category
	}
	if strings.HasPrefix(normalized, "mcp_") || normalized == "mcp" {
		return "mcp"
	}
	return "other"
}

var modelSuffix = regexp.MustCompile(`\[[0-9A-Za-z]{1,8}\]$`)

// modelName drops context-window markers such as "[1m]" so that one model is not
// split into several rows.
func modelName(values map[string]string) string {
	return modelSuffix.ReplaceAllString(first(values, "model", "model_name", "gen_ai.request.model", "gen_ai.response.model"), "")
}

func providerName(values map[string]string, harness string) string {
	if provider := first(values, "provider", "gen_ai.system"); provider != "" {
		return provider
	}
	switch harness {
	case "claude-code":
		return "anthropic"
	case "codex-cli":
		return "openai"
	}
	return "google"
}

func ParseOTLP(body []byte, now time.Time) (OTLPResult, error) {
	var request OTLPRequest
	decoder := json.NewDecoder(strings.NewReader(string(body)))
	decoder.UseNumber()
	if err := decoder.Decode(&request); err != nil {
		return OTLPResult{}, fmt.Errorf("invalid OTLP JSON: %w", err)
	}
	var result OTLPResult
	for _, resource := range request.ResourceMetrics {
		for _, scope := range resource.ScopeMetrics {
			for _, metric := range scope.Metrics {
				harness := harnessForMetric(metric.Name)
				if harness == "" {
					result.Rejected++
					continue
				}
				if metric.Sum != nil {
					for _, point := range metric.Sum.DataPoints {
						processSumPoint(&result, metric.Name, harness, point, metric.Sum.AggregationTemporality, now)
					}
				}
				if metric.Histogram != nil {
					if metric.Histogram.AggregationTemporality != 1 {
						result.Rejected += len(metric.Histogram.DataPoints)
						result.Warnings = append(result.Warnings, "cumulative histograms are rejected; use delta temporality")
						continue
					}
					for _, point := range metric.Histogram.DataPoints {
						processHistogramPoint(&result, metric.Name, harness, point.Attributes, point.TimeUnixNano, point.Count, point.Sum, now)
					}
				}
			}
		}
	}
	for _, resource := range request.ResourceLogs {
		for _, scope := range resource.ScopeLogs {
			for _, record := range scope.LogRecords {
				timestamp := record.TimeUnixNano
				if timestamp == "" || timestamp == "0" {
					timestamp = record.ObservedTimeUnixNano
				}
				name := eventName(serviceName(resource.Resource), record.Name, record.EventName, record.Body, record.Attributes)
				processLogRecord(&result, name, timestamp, record.Attributes, now)
			}
		}
	}
	return result, nil
}

var eventNamePattern = regexp.MustCompile(`^(claude_code|gemini_cli|codex)\.[a-z_]{1,64}$`)

func serviceName(resource otlpResource) string {
	for _, attribute := range resource.Attributes {
		if attribute.Key == "service.name" && attribute.Value.StringValue != nil {
			return *attribute.Value.StringValue
		}
	}
	return ""
}

// eventName finds the event identifier. Exporters put it in the record name, the
// log body or the event.name attribute. A body is only ever used when it is
// exactly a known event identifier; any other body text is ignored.
func eventName(service, name, event string, body json.RawMessage, attributes []otlpAttribute) string {
	candidates := []string{event, name}
	var text struct {
		StringValue string `json:"stringValue"`
	}
	if len(body) > 0 && len(body) <= 256 && json.Unmarshal(body, &text) == nil {
		candidates = append(candidates, text.StringValue)
	}
	for _, attribute := range attributes {
		if attribute.Key == "event.name" && attribute.Value.StringValue != nil {
			short := *attribute.Value.StringValue
			candidates = append(candidates, short)
			switch service {
			case "claude-code":
				candidates = append(candidates, "claude_code."+short)
			case "gemini-cli":
				candidates = append(candidates, "gemini_cli."+short)
			}
		}
	}
	for _, candidate := range candidates {
		if eventNamePattern.MatchString(candidate) {
			return candidate
		}
	}
	return ""
}

func harnessForMetric(name string) string {
	if strings.HasPrefix(name, "claude_code.") {
		return "claude-code"
	}
	if strings.HasPrefix(name, "gemini_cli.") {
		return "gemini-cli"
	}
	return ""
}

func processSumPoint(result *OTLPResult, name, harness string, point otlpNumberPoint, temporality int, now time.Time) {
	if !strings.Contains(name, "token") && !strings.Contains(name, "cost") {
		return
	}
	observed, err := otlpTime(point.TimeUnixNano, now)
	if err != nil {
		result.Rejected++
		return
	}
	isCost := strings.Contains(name, "cost")
	var raw float64
	switch {
	case point.AsDouble != nil:
		raw = *point.AsDouble
	case point.AsInt.String() != "":
		if raw, err = point.AsInt.Float64(); err != nil {
			result.Rejected++
			return
		}
	default:
		result.Rejected++
		return
	}
	if isCost {
		raw *= 1_000_000
	}
	value, valid := boundedInteger(raw)
	if !valid {
		result.Rejected++
		return
	}
	stringAttrs, _, safe := attributes(point.Attributes)
	if !safe {
		result.Rejected++
		return
	}
	session := first(stringAttrs, "session.id", "session_id")
	model := modelName(stringAttrs)
	provider := providerName(stringAttrs, harness)
	event := telemetry.Event{ObservedAt: observed, Source: harness + "-otel-metrics", SourceVersion: "otlp-json", CollectionMethod: "otlp_metric", ExternalSessionID: session, Harness: harness, Provider: provider, Model: model, DataQuality: telemetry.Measured}
	category := first(stringAttrs, "type", "token_type")
	switch {
	case strings.Contains(name, "token"):
		switch category {
		case "input":
			event.InputTokens = &value
		case "output":
			event.OutputTokens = &value
		case "cache":
			// Gemini counts cached tokens inside input; storing both would count twice.
			return
		case "tool":
			event.InputTokens = &value
		case "cache_read", "cacheRead":
			event.CacheReadTokens = &value
		case "cache_creation", "cache_write", "cacheCreation":
			event.CacheWriteTokens = &value
		case "thought", "thoughts":
			// Gemini reports thinking next to output; reasoning is a subset of output here.
			event.OutputTokens, event.ReasoningTokens = &value, &value
		case "reasoning":
			event.ReasoningTokens = &value
		default:
			result.Rejected++
			return
		}
	case isCost:
		event.HarnessCostMicros = &value
	}
	seriesMaterial := strings.Join([]string{name, session, model, provider, category, point.StartTimeUnixNano}, "\x1f")
	seriesKey := sha256.Sum256([]byte(seriesMaterial))
	// The identifier covers the observation time and value: successive points of
	// one series are distinct events, while a retried export stays a duplicate.
	event.ExternalEventID = stableEventID(fmt.Sprintf("%s\x1f%d\x1f%d", seriesMaterial, observed.UnixNano(), value))
	cumulative := temporality == 2
	if temporality != 1 && !cumulative {
		result.Rejected++
		return
	}
	result.Deltas = append(result.Deltas, SeriesDelta{Event: event, StartedAt: seriesStart(point.StartTimeUnixNano), SeriesKey: seriesKey, Current: value, Cumulative: cumulative})
}

func processHistogramPoint(result *OTLPResult, name, harness string, attrs []otlpAttribute, timestamp string, countNumber, sumNumber json.Number, now time.Time) {
	if !strings.Contains(name, "duration") && !strings.Contains(name, "latency") {
		return
	}
	observed, err := otlpTime(timestamp, now)
	if err != nil {
		result.Rejected++
		return
	}
	count, err1 := strconv.ParseInt(countNumber.String(), 10, 64)
	rawSum, err2 := sumNumber.Float64()
	sum, valid := boundedInteger(rawSum)
	if err1 != nil || err2 != nil || count <= 0 || !valid {
		result.Rejected++
		return
	}
	stringsOut, _, safe := attributes(attrs)
	if !safe {
		result.Rejected++
		return
	}
	average := sum / count
	session := first(stringsOut, "session.id", "session_id")
	model := modelName(stringsOut)
	event := telemetry.Event{Provider: providerName(stringsOut, harness), ObservedAt: observed, Source: harness + "-otel-metrics", SourceVersion: "otlp-json", CollectionMethod: "otlp_histogram", ExternalEventID: stableEventID(name + timestamp + session + model + countNumber.String() + sumNumber.String()), ExternalSessionID: session, Harness: harness, Model: model, DurationMS: &average, RequestCount: &count, DataQuality: telemetry.Calculated}
	result.Deltas = append(result.Deltas, SeriesDelta{Event: event})
}

// processLogRecord maps the documented Claude Code and Gemini CLI events:
// api_request/api_response (usage), api_error, tool_result/tool_call and
// user_prompt, of which only the fact that a turn started is kept.
func processLogRecord(result *OTLPResult, name, timestamp string, attrs []otlpAttribute, now time.Time) {
	prefix, kind, found := strings.Cut(name, ".")
	if !found {
		return
	}
	if prefix == "codex" {
		processCodexRecord(result, name, kind, timestamp, attrs, now)
		return
	}
	switch kind {
	case "api_request", "api_response", "api_error", "tool_result", "tool_call", "user_prompt":
	default:
		return
	}
	harness := "claude-code"
	if prefix == "gemini_cli" {
		harness = "gemini-cli"
	}
	observed, err := otlpTime(timestamp, now)
	if err != nil {
		result.Rejected++
		return
	}
	stringsOut, numbers, safe := attributes(attrs)
	if !safe {
		result.Rejected++
		return
	}
	session := first(stringsOut, "session.id", "session_id")
	requestID := first(stringsOut, "request_id")
	event := telemetry.Event{ObservedAt: observed, Source: harness + "-otel-logs", SourceVersion: "otlp-json", CollectionMethod: "otlp_log", ExternalEventID: stableEventID(name + timestamp + requestID + session), ExternalSessionID: session, Harness: harness, Provider: providerName(stringsOut, harness), Model: modelName(stringsOut), DataQuality: telemetry.Measured}
	number := func(keys ...string) *int64 {
		for _, key := range keys {
			if value, ok := numbers[key]; ok {
				return &value
			}
		}
		return nil
	}
	one := int64(1)
	switch kind {
	case "user_prompt":
		event.TurnCount = &one
	case "tool_result", "tool_call":
		event.ToolCategory = toolCategory(first(stringsOut, "tool_name_safe", "tool_name", "function_name", "bash_command_class"))
		event.ToolDurationMS = number("duration_ms")
		if stringsOut["success"] == "false" || stringsOut["error_type"] != "" {
			event.ErrorCategory = errorCategory(stringsOut, numbers, "tool_failed")
		}
	default:
		event.RequestCount = &one
		event.DurationMS = number("duration_ms", "duration")
		event.TimeToFirstTokenMS = number("ttft_ms")
		if attempt := number("attempt"); attempt != nil && *attempt > 0 {
			retries := *attempt - 1
			event.RetryCount = &retries
		} else {
			event.RetryCount = number("retry_count")
		}
		if kind == "api_error" {
			event.ErrorCategory = errorCategory(stringsOut, numbers, "api_error")
			break
		}
		event.InputTokens = number("input_tokens", "input_token_count")
		event.OutputTokens = number("output_tokens", "output_token_count")
		event.CacheReadTokens = number("cache_read_tokens", "cached_content_token_count")
		event.CacheWriteTokens = number("cache_write_tokens", "cache_creation_tokens")
		event.ReasoningTokens = number("reasoning_tokens", "thoughts_token_count")
		event.HarnessCostMicros = number("cost_usd_micros", "cost_micros", "cost_usd", "cost")
		if harness == "gemini-cli" {
			normalizeGeminiTokens(&event, number("tool_token_count"))
		}
	}
	result.Deltas = append(result.Deltas, SeriesDelta{Event: event})
}

// normalizeGeminiTokens converts Gemini accounting to the canonical categories:
// its input count includes cached tokens, while thinking and tool-use tokens are
// reported outside of output and input.
func normalizeGeminiTokens(event *telemetry.Event, tool *int64) {
	if event.InputTokens != nil {
		input := *event.InputTokens
		if event.CacheReadTokens != nil {
			input = max(0, input-*event.CacheReadTokens)
		}
		if tool != nil {
			input += *tool
		}
		event.InputTokens = &input
	}
	if event.OutputTokens != nil && event.ReasoningTokens != nil {
		output := *event.OutputTokens + *event.ReasoningTokens
		event.OutputTokens = &output
	}
}

func errorCategory(values map[string]string, numbers map[string]int64, fallback string) string {
	if status, ok := numbers["status_code"]; ok && status >= 100 && status <= 599 {
		return fmt.Sprintf("http_%d", status)
	}
	if category := first(values, "error_class", "error_type"); category != "" && errorCategoryPattern.MatchString(category) {
		return category
	}
	return fallback
}

var errorCategoryPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.:-]{0,63}$`)

func seriesStart(value string) time.Time {
	nanos, err := strconv.ParseInt(value, 10, 64)
	if err != nil || nanos <= 0 {
		return time.Time{}
	}
	return time.Unix(0, nanos).UTC()
}

func first(values map[string]string, keys ...string) string {
	for _, key := range keys {
		if value := values[key]; value != "" {
			return value
		}
	}
	return ""
}

func stableEventID(value string) string {
	hash := sha256.Sum256([]byte(value))
	return hex.EncodeToString(hash[:])
}

func otlpTime(value string, now time.Time) (time.Time, error) {
	nanos, err := strconv.ParseInt(value, 10, 64)
	if err != nil || nanos <= 0 {
		return time.Time{}, fmt.Errorf("invalid OTLP timestamp")
	}
	observed := time.Unix(0, nanos).UTC()
	if observed.After(now.Add(24*time.Hour)) || observed.Before(now.AddDate(-20, 0, 0)) {
		return time.Time{}, fmt.Errorf("OTLP timestamp outside range")
	}
	return observed, nil
}
