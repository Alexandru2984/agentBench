package adapters

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

const maxOpenCodeOutput = 8 << 20

type TokenUsage struct {
	Input     int64 `json:"input"`
	Output    int64 `json:"output"`
	Reasoning int64 `json:"reasoning"`
	Cache     struct {
		Read  int64 `json:"read"`
		Write int64 `json:"write"`
	} `json:"cache"`
}

func (usage TokenUsage) Valid() bool {
	values := []int64{usage.Input, usage.Output, usage.Reasoning, usage.Cache.Read, usage.Cache.Write}
	for _, value := range values {
		if value < 0 || value > 1<<62 {
			return false
		}
	}
	return true
}

type ModelRef struct {
	ID         string `json:"id"`
	ProviderID string `json:"providerID"`
	Variant    string `json:"variant,omitempty"`
}

type OpenCodeStats struct {
	Range struct {
		From int64 `json:"from"`
		To   int64 `json:"to"`
	} `json:"range"`
	// UTCOffsetMinutes is added by the AgentBench collector, not by OpenCode.
	UTCOffsetMinutes *int `json:"utc_offset_minutes,omitempty"`

	Sessions int64       `json:"sessions"`
	Prompts  int64       `json:"prompts"`
	Steps    int64       `json:"steps"`
	Tokens   TokenUsage  `json:"tokens"`
	Cost     json.Number `json:"cost"`
	Tools    struct {
		Totals struct {
			Calls      int64 `json:"calls"`
			Succeeded  int64 `json:"succeeded"`
			Failed     int64 `json:"failed"`
			Unfinished int64 `json:"unfinished"`
		} `json:"totals"`
	} `json:"tools"`
	Models []struct {
		Model  ModelRef    `json:"model"`
		Steps  int64       `json:"steps"`
		Tokens TokenUsage  `json:"tokens"`
		Cost   json.Number `json:"cost"`
	} `json:"models"`
}

type OpenCodeSession struct {
	ID        string      `json:"id"`
	ProjectID string      `json:"projectID"`
	Model     *ModelRef   `json:"model"`
	Cost      json.Number `json:"cost"`
	Tokens    TokenUsage  `json:"tokens"`
	Outcome   string      `json:"outcome"`
	Time      struct {
		Created int64 `json:"created"`
		Updated int64 `json:"updated"`
		Busy    int64 `json:"busy"`
		Idle    int64 `json:"idle"`
	} `json:"time"`
}

type OpenCodeSessionPage struct {
	Data   []OpenCodeSession `json:"data"`
	Cursor struct {
		Next string `json:"next"`
	} `json:"cursor"`
}

type CommandRunner interface {
	Run(ctx context.Context, args ...string) ([]byte, error)
}

type ExecRunner struct {
	Binary string
}

func (runner ExecRunner) Run(ctx context.Context, args ...string) ([]byte, error) {
	binary := runner.Binary
	if binary == "" {
		binary = os.Getenv("AGENTBENCH_OPENCODE_BINARY")
	}
	if binary == "" {
		binary = "opencode"
	}
	command := exec.CommandContext(ctx, binary, args...)
	command.Env = childEnvironment(os.Environ())
	command.Stderr = io.Discard // stderr may contain paths or operational details; do not log it.
	var stdout bytes.Buffer
	command.Stdout = &boundedWriter{buffer: &stdout, remaining: maxOpenCodeOutput}
	// These are one-shot commands. A child that they leave behind must neither outlive them nor
	// keep Run waiting for the output pipe it inherited.
	command.WaitDelay = 2 * time.Second
	killGroup := ownProcessGroup(command)
	err := command.Run()
	killGroup()
	if err != nil && !errors.Is(err, exec.ErrWaitDelay) {
		return nil, fmt.Errorf("official OpenCode command failed: %w", err)
	}
	return stdout.Bytes(), nil
}

// childEnvironment withholds AgentBench secrets (database URL, API keys and
// collector tokens) from third-party tools started by the service.
func childEnvironment(environment []string) []string {
	filtered := make([]string, 0, len(environment))
	for _, entry := range environment {
		if !strings.HasPrefix(entry, "AGENTBENCH_") {
			filtered = append(filtered, entry)
		}
	}
	return filtered
}

type boundedWriter struct {
	buffer    *bytes.Buffer
	remaining int
}

func (w *boundedWriter) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, fmt.Errorf("OpenCode output exceeds safety limit")
	}
	w.remaining -= len(p)
	return w.buffer.Write(p)
}

func ParseOpenCodeStats(reader io.Reader) (OpenCodeStats, error) {
	var stats OpenCodeStats
	decoder := json.NewDecoder(io.LimitReader(reader, maxOpenCodeOutput))
	decoder.UseNumber()
	if err := decoder.Decode(&stats); err != nil {
		return stats, fmt.Errorf("decode OpenCode stats: %w", err)
	}
	if stats.Range.From <= 0 || stats.Range.To < stats.Range.From || stats.Sessions < 0 || stats.Prompts < 0 || stats.Steps < 0 {
		return stats, fmt.Errorf("invalid OpenCode stats ranges or counters")
	}
	if len(stats.Models) > 1000 || !stats.Tokens.Valid() {
		return stats, fmt.Errorf("too many model rows or invalid token counters")
	}
	for _, model := range stats.Models {
		if model.Steps < 0 || !model.Tokens.Valid() {
			return stats, fmt.Errorf("invalid model counters")
		}
	}
	return stats, nil
}

func ParseOpenCodeSessions(reader io.Reader) (OpenCodeSessionPage, error) {
	var page OpenCodeSessionPage
	decoder := json.NewDecoder(io.LimitReader(reader, maxOpenCodeOutput))
	decoder.UseNumber()
	if err := decoder.Decode(&page); err != nil {
		return page, fmt.Errorf("decode OpenCode sessions: %w", err)
	}
	if len(page.Data) > 100 {
		return page, fmt.Errorf("OpenCode session page exceeds expected bound")
	}
	for _, session := range page.Data {
		if !session.Tokens.Valid() {
			return page, fmt.Errorf("invalid session token counters")
		}
	}
	return page, nil
}

func CollectOpenCodeStats(ctx context.Context, runner CommandRunner, days int) (OpenCodeStats, error) {
	if days < 0 || days > 366 {
		return OpenCodeStats{}, fmt.Errorf("stats days must be between 0 and 366")
	}
	output, err := runner.Run(ctx, "stats", "--days", strconv.Itoa(days), "--json")
	if err != nil {
		return OpenCodeStats{}, err
	}
	return ParseOpenCodeStats(bytes.NewReader(output))
}

func CollectOpenCodeSessions(ctx context.Context, runner CommandRunner, maxPages int) ([]OpenCodeSession, error) {
	if maxPages <= 0 || maxPages > 100 {
		maxPages = 100
	}
	var sessions []OpenCodeSession
	cursor := ""
	for pageNumber := 0; pageNumber < maxPages; pageNumber++ {
		query := url.Values{"limit": {"100"}, "order": {"desc"}}
		if cursor != "" {
			query.Set("cursor", cursor)
		}
		output, err := runner.Run(ctx, "api", "get", "/api/session?"+query.Encode())
		if err != nil {
			return nil, err
		}
		page, err := ParseOpenCodeSessions(bytes.NewReader(output))
		if err != nil {
			return nil, err
		}
		sessions = append(sessions, page.Data...)
		if page.Cursor.Next == "" || len(page.Data) == 0 {
			break
		}
		cursor = page.Cursor.Next
	}
	return sessions, nil
}

func Milliseconds(value int64) time.Time { return time.UnixMilli(value).UTC() }

// USDToMicros converts a documented decimal USD value exactly to integer micro-USD.
func USDToMicros(value json.Number) (*int64, error) {
	if value.String() == "" {
		return nil, nil
	}
	rational, ok := new(big.Rat).SetString(value.String())
	if !ok || rational.Sign() < 0 {
		return nil, fmt.Errorf("invalid USD value")
	}
	rational.Mul(rational, big.NewRat(1_000_000, 1))
	quotient := new(big.Int).Quo(rational.Num(), rational.Denom())
	if !quotient.IsInt64() {
		return nil, fmt.Errorf("USD value exceeds supported range")
	}
	result := quotient.Int64()
	return &result, nil
}
