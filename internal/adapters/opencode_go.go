package adapters

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"
)

const OpenCodeGoUsageURL = "https://opencode.ai/inference/go/v1/usage"

type OpenCodeGoMeter struct {
	Status   string    `json:"status"`
	Percent  float64   `json:"percent"`
	ResetsAt time.Time `json:"resetsAt"`
}

type OpenCodeGoUsage struct {
	Usage struct {
		Rolling OpenCodeGoMeter `json:"rolling"`
		Weekly  OpenCodeGoMeter `json:"weekly"`
		Monthly OpenCodeGoMeter `json:"monthly"`
	} `json:"usage"`
}

func FetchOpenCodeGoUsage(ctx context.Context, client *http.Client, apiKey string) (OpenCodeGoUsage, error) {
	return fetchOpenCodeGoUsage(ctx, client, OpenCodeGoUsageURL, apiKey)
}

func fetchOpenCodeGoUsage(ctx context.Context, client *http.Client, endpoint, apiKey string) (OpenCodeGoUsage, error) {
	var usage OpenCodeGoUsage
	if apiKey == "" {
		return usage, errors.New("an explicit OpenCode Go API key is required")
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return usage, err
	}
	request.Header.Set("Authorization", "Bearer "+apiKey)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", "AgentBench/0.1")
	response, err := client.Do(request)
	if err != nil {
		return usage, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
		return usage, fmt.Errorf("OpenCode Go usage endpoint returned %d", response.StatusCode)
	}
	decoder := json.NewDecoder(io.LimitReader(response.Body, 128<<10))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&usage); err != nil {
		return usage, fmt.Errorf("invalid OpenCode Go usage response: %w", err)
	}
	for _, meter := range []OpenCodeGoMeter{usage.Usage.Rolling, usage.Usage.Weekly, usage.Usage.Monthly} {
		if meter.Percent < 0 || meter.Percent > 100 || meter.ResetsAt.IsZero() || meter.Status != "ok" && meter.Status != "rate-limited" {
			return usage, errors.New("invalid OpenCode Go usage meter")
		}
	}
	return usage, nil
}
