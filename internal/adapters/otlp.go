package adapters

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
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
				TimeUnixNano string          `json:"timeUnixNano"`
				Name         string          `json:"name"`
				Body         json.RawMessage `json:"body"`
				Attributes   []otlpAttribute `json:"attributes"`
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
	"session.id": true, "session_id": true, "model": true, "gen_ai.request.model": true, "gen_ai.response.model": true,
	"provider": true, "gen_ai.system": true, "type": true, "token_type": true, "tool_name_safe": true,
	"bash_command_class": true, "error_class": true, "error_type": true, "status_code": true,
	"request_id": true, "event.name": true, "service.name": true,
}

var allowedNumbers = map[string]bool{
	"input_tokens": true, "output_tokens": true, "cache_read_tokens": true, "cache_creation_tokens": true,
	"cache_write_tokens": true, "reasoning_tokens": true, "input_token_count": true, "output_token_count": true,
	"cached_content_token_count": true, "thoughts_token_count": true, "duration_ms": true, "ttft_ms": true,
	"attempt": true, "retry_count": true, "result_tokens": true, "cost": true, "cost_micros": true,
}

func attributes(attributes []otlpAttribute) (map[string]string, map[string]int64, bool) {
	stringsOut := make(map[string]string)
	numbers := make(map[string]int64)
	safe := true
	for _, attribute := range attributes {
		if allowedStrings[attribute.Key] && attribute.Value.StringValue != nil {
			value := *attribute.Value.StringValue
			if len(value) > 256 || strings.ContainsAny(value, "\r\n\x00") {
				safe = false
				continue
			}
			stringsOut[attribute.Key] = value
		} else if allowedNumbers[attribute.Key] {
			if attribute.Value.IntValue.String() != "" {
				value, err := strconv.ParseInt(attribute.Value.IntValue.String(), 10, 64)
				if err != nil || value < 0 {
					safe = false
					continue
				}
				numbers[attribute.Key] = value
			} else if attribute.Value.DoubleValue != nil && attribute.Key == "cost" {
				numbers[attribute.Key] = int64(*attribute.Value.DoubleValue * 1_000_000)
			}
		}
		// Every unlisted attribute is discarded, including prompts, paths, user IDs,
		// host names, raw errors, tool details and arbitrary resource attributes.
	}
	return stringsOut, numbers, safe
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
				processLogRecord(&result, record.Name, record.TimeUnixNano, record.Attributes, now)
			}
		}
	}
	return result, nil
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
	if !strings.Contains(name, "token") && !strings.Contains(name, "cost") && !strings.Contains(name, "session.count") {
		return
	}
	observed, err := otlpTime(point.TimeUnixNano, now)
	if err != nil {
		result.Rejected++
		return
	}
	value, err := strconv.ParseInt(point.AsInt.String(), 10, 64)
	if point.AsDouble != nil && strings.Contains(name, "cost") {
		value = int64(*point.AsDouble * 1_000_000)
	} else if err != nil || value < 0 {
		result.Rejected++
		return
	}
	stringAttrs, _, safe := attributes(point.Attributes)
	if !safe {
		result.Rejected++
		return
	}
	session := first(stringAttrs, "session.id", "session_id")
	model := first(stringAttrs, "model", "gen_ai.request.model", "gen_ai.response.model")
	provider := first(stringAttrs, "provider", "gen_ai.system")
	event := telemetry.Event{ObservedAt: observed, Source: harness + "-otel-metrics", SourceVersion: "otlp-json", CollectionMethod: "otlp_metric", ExternalSessionID: session, Harness: harness, Provider: provider, Model: model, DataQuality: telemetry.Measured}
	category := first(stringAttrs, "type", "token_type")
	switch {
	case strings.Contains(name, "token"):
		switch category {
		case "input":
			event.InputTokens = &value
		case "output":
			event.OutputTokens = &value
		case "cache_read", "cacheRead":
			event.CacheReadTokens = &value
		case "cache_creation", "cache_write", "cacheCreation":
			event.CacheWriteTokens = &value
		case "reasoning", "thoughts":
			event.ReasoningTokens = &value
		default:
			result.Rejected++
			return
		}
	case strings.Contains(name, "cost"):
		event.HarnessCostMicros = &value
	case strings.Contains(name, "session.count"):
		event.RequestCount = nil // Session counters do not masquerade as requests.
	}
	seriesMaterial := strings.Join([]string{name, session, model, provider, category, point.StartTimeUnixNano}, "\x1f")
	seriesKey := sha256.Sum256([]byte(seriesMaterial))
	idMaterial := fmt.Sprintf("%s:%s:%d:%d", name, seriesMaterial, observed.UnixNano(), value)
	event.ExternalEventID = hex.EncodeToString(seriesKey[:8]) + "-" + hex.EncodeToString([]byte(idMaterial))[:16]
	if len(event.ExternalEventID) > 256 {
		event.ExternalEventID = event.ExternalEventID[:256]
	}
	cumulative := temporality == 2
	if temporality != 1 && !cumulative {
		result.Rejected++
		return
	}
	result.Deltas = append(result.Deltas, SeriesDelta{Event: event, SeriesKey: seriesKey, Current: value, Cumulative: cumulative})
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
	sum, err2 := strconv.ParseInt(sumNumber.String(), 10, 64)
	if err1 != nil || err2 != nil || count <= 0 || sum < 0 {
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
	model := first(stringsOut, "model", "gen_ai.request.model")
	event := telemetry.Event{ObservedAt: observed, Source: harness + "-otel-metrics", SourceVersion: "otlp-json", CollectionMethod: "otlp_histogram", ExternalEventID: stableEventID(name + timestamp + session + model + countNumber.String() + sumNumber.String()), ExternalSessionID: session, Harness: harness, Model: model, DurationMS: &average, RequestCount: &count, DataQuality: telemetry.Calculated}
	result.Deltas = append(result.Deltas, SeriesDelta{Event: event})
}

func processLogRecord(result *OTLPResult, name, timestamp string, attrs []otlpAttribute, now time.Time) {
	if !strings.HasPrefix(name, "claude_code.") && !strings.HasPrefix(name, "gemini_cli.") {
		return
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
	harness := "claude-code"
	if strings.HasPrefix(name, "gemini_cli.") {
		harness = "gemini-cli"
	}
	session := first(stringsOut, "session.id", "session_id")
	model := first(stringsOut, "model", "gen_ai.request.model", "gen_ai.response.model")
	provider := first(stringsOut, "provider", "gen_ai.system")
	requestID := first(stringsOut, "request_id")
	event := telemetry.Event{ObservedAt: observed, Source: harness + "-otel-logs", SourceVersion: "otlp-json", CollectionMethod: "otlp_log", ExternalEventID: stableEventID(name + timestamp + requestID + session), ExternalSessionID: session, Harness: harness, Provider: provider, Model: model, DataQuality: telemetry.Measured}
	setNumber := func(target **int64, keys ...string) {
		for _, key := range keys {
			if value, ok := numbers[key]; ok {
				copy := value
				*target = &copy
				return
			}
		}
	}
	setNumber(&event.InputTokens, "input_tokens", "input_token_count")
	setNumber(&event.OutputTokens, "output_tokens", "output_token_count")
	setNumber(&event.CacheReadTokens, "cache_read_tokens", "cached_content_token_count")
	setNumber(&event.CacheWriteTokens, "cache_write_tokens", "cache_creation_tokens")
	setNumber(&event.ReasoningTokens, "reasoning_tokens", "thoughts_token_count")
	setNumber(&event.DurationMS, "duration_ms")
	setNumber(&event.TimeToFirstTokenMS, "ttft_ms")
	setNumber(&event.ToolDurationMS, "duration_ms")
	setNumber(&event.RetryCount, "retry_count", "attempt")
	setNumber(&event.HarnessCostMicros, "cost", "cost_micros")
	event.ToolCategory = first(stringsOut, "tool_name_safe", "bash_command_class")
	event.ErrorCategory = first(stringsOut, "error_class", "error_type", "status_code")
	if event.ToolDurationMS != nil && event.ToolCategory == "" {
		event.ToolDurationMS = nil
	}
	if event.InputTokens != nil || event.OutputTokens != nil || event.DurationMS != nil {
		one := int64(1)
		event.RequestCount = &one
	}
	result.Deltas = append(result.Deltas, SeriesDelta{Event: event})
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
