package telemetry

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"
)

const (
	MaxBatchSize = 100
	MaxIDLength  = 256
)

var (
	identifierPattern = regexp.MustCompile(`^[\p{L}\p{N}][\p{L}\p{N}_.:@/+= -]{0,255}$`)
	sensitivePattern  = regexp.MustCompile(`(?i)(prompt|response|reasoning_text|content|command|argument|environment|cookie|credential|authorization|api[_-]?key|token[_-]?secret|private[_-]?key|password|source[_-]?code|transcript|file[_-]?path)`)
)

type Quality string

const (
	Measured         Quality = "measured"
	ProviderReported Quality = "provider_reported"
	HarnessReported  Quality = "harness_reported"
	Calculated       Quality = "calculated"
	Estimated        Quality = "estimated"
	Manual           Quality = "manual"
)

type Event struct {
	ObservedAt         time.Time       `json:"observed_at"`
	Source             string          `json:"source"`
	SourceVersion      string          `json:"source_version"`
	CollectionMethod   string          `json:"collection_method"`
	ExternalEventID    string          `json:"external_event_id"`
	ExternalSessionID  string          `json:"external_session_id,omitempty"`
	ProjectExternalID  string          `json:"project_external_id,omitempty"`
	Harness            string          `json:"harness"`
	Provider           string          `json:"provider,omitempty"`
	Model              string          `json:"model,omitempty"`
	InputTokens        *int64          `json:"input_tokens,omitempty"`
	OutputTokens       *int64          `json:"output_tokens,omitempty"`
	CacheReadTokens    *int64          `json:"cache_read_tokens,omitempty"`
	CacheWriteTokens   *int64          `json:"cache_write_tokens,omitempty"`
	ReasoningTokens    *int64          `json:"reasoning_tokens,omitempty"`
	RequestCount       *int64          `json:"request_count,omitempty"`
	TurnCount          *int64          `json:"turn_count,omitempty"`
	DurationMS         *int64          `json:"duration_ms,omitempty"`
	TimeToFirstTokenMS *int64          `json:"time_to_first_token_ms,omitempty"`
	ToolCategory       string          `json:"tool_category,omitempty"`
	ToolDurationMS     *int64          `json:"tool_duration_ms,omitempty"`
	ErrorCategory      string          `json:"error_category,omitempty"`
	RetryCount         *int64          `json:"retry_count,omitempty"`
	HarnessCostMicros  *int64          `json:"harness_cost_micros,omitempty"`
	DataQuality        Quality         `json:"data_quality"`
	Attributes         json.RawMessage `json:"attributes,omitempty"`
}

func (e *Event) Normalize(now time.Time) error {
	e.Source = strings.TrimSpace(e.Source)
	e.Harness = strings.TrimSpace(e.Harness)
	e.Provider = strings.TrimSpace(e.Provider)
	e.Model = strings.TrimSpace(e.Model)
	e.ExternalEventID = strings.TrimSpace(e.ExternalEventID)
	e.ExternalSessionID = strings.TrimSpace(e.ExternalSessionID)
	if e.Source == "" || e.Harness == "" || e.ExternalEventID == "" || e.CollectionMethod == "" {
		return errors.New("source, harness, external_event_id and collection_method are required")
	}
	for _, value := range []string{e.Source, e.Harness, e.Provider, e.Model, e.ExternalEventID, e.ExternalSessionID, e.ProjectExternalID, e.ToolCategory, e.ErrorCategory} {
		if len(value) > MaxIDLength || value != "" && !identifierPattern.MatchString(value) {
			return fmt.Errorf("invalid or unsafe identifier")
		}
	}
	if sensitivePattern.MatchString(e.Source + e.Harness + e.Provider + e.Model + e.ExternalEventID + e.ExternalSessionID + e.ProjectExternalID + e.ToolCategory + e.ErrorCategory) {
		return errors.New("identifier matches a prohibited sensitive field")
	}
	if e.ObservedAt.IsZero() || e.ObservedAt.After(now.Add(24*time.Hour)) || e.ObservedAt.Before(now.AddDate(-20, 0, 0)) {
		return errors.New("observed_at is outside the supported range")
	}
	if e.DataQuality == "" {
		e.DataQuality = HarnessReported
	}
	switch e.DataQuality {
	case Measured, ProviderReported, HarnessReported, Calculated, Estimated, Manual:
	default:
		return errors.New("invalid data_quality")
	}
	if len(e.Attributes) > 0 {
		if len(e.Attributes) > 4096 || !json.Valid(e.Attributes) || string(e.Attributes) != "{}" {
			return errors.New("arbitrary event attributes are not accepted")
		}
	}
	for _, value := range []*int64{e.InputTokens, e.OutputTokens, e.CacheReadTokens, e.CacheWriteTokens, e.ReasoningTokens, e.RequestCount, e.TurnCount, e.DurationMS, e.TimeToFirstTokenMS, e.ToolDurationMS, e.RetryCount} {
		if value != nil && (*value < 0 || *value > math.MaxInt64/4) {
			return errors.New("numeric metric is outside the supported range")
		}
	}
	if e.HarnessCostMicros != nil && *e.HarnessCostMicros < 0 {
		return errors.New("cost cannot be negative")
	}
	return nil
}

func (e Event) TotalTokens() *int64 {
	if e.InputTokens == nil && e.OutputTokens == nil && e.CacheReadTokens == nil && e.CacheWriteTokens == nil {
		return nil
	}
	var total int64
	for _, value := range []*int64{e.InputTokens, e.OutputTokens, e.CacheReadTokens, e.CacheWriteTokens} {
		if value != nil {
			total += *value
		}
	}
	return &total
}

func (e Event) Fingerprint(userID string) [32]byte {
	canonical := strings.Join([]string{userID, e.Source, e.ExternalEventID, e.ExternalSessionID, e.Harness, e.Provider, e.Model, e.ObservedAt.UTC().Format(time.RFC3339Nano), number(e.InputTokens), number(e.OutputTokens), number(e.CacheReadTokens), number(e.CacheWriteTokens), number(e.ReasoningTokens), number(e.RequestCount), number(e.DurationMS)}, "\x1f")
	return sha256.Sum256([]byte(canonical))
}

func FingerprintHex(value [32]byte) string { return hex.EncodeToString(value[:]) }

func number(value *int64) string {
	if value == nil {
		return "unknown"
	}
	return fmt.Sprintf("%d", *value)
}
