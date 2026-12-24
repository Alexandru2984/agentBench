package adapters

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

const syntheticStats = `{"range":{"from":1796680800000,"to":1796767200000},"sessions":2,"subagents":0,"prompts":4,"steps":9,"tokens":{"input":100,"output":50,"reasoning":20,"cache":{"read":500,"write":25}},"cost":1.25,"tools":{"mode":"all","totals":{"calls":8,"succeeded":7,"failed":1,"unfinished":0},"usage":[]},"activeDays":1,"streak":1,"activity":[],"models":[{"model":{"id":"synthetic-model","providerID":"synthetic-provider"},"steps":9,"tokens":{"input":100,"output":50,"reasoning":20,"cache":{"read":500,"write":25}},"cost":1.25}]}`

func TestParseOpenCodeStats(t *testing.T) {
	stats, err := ParseOpenCodeStats(strings.NewReader(syntheticStats))
	if err != nil {
		t.Fatal(err)
	}
	if stats.Tokens.Cache.Read != 500 || stats.Models[0].Model.ProviderID != "synthetic-provider" {
		t.Fatalf("unexpected stats: %+v", stats)
	}
	cost, err := USDToMicros(stats.Cost)
	if err != nil || *cost != 1_250_000 {
		t.Fatalf("cost = %v, %v", cost, err)
	}
}

func TestSessionsIgnoreSensitiveTranscriptFields(t *testing.T) {
	input := `{"data":[{"id":"ses_synthetic","projectID":"project","title":"SYNTHETIC_PRIVATE_TITLE","model":{"id":"model","providerID":"provider"},"cost":0,"tokens":{"input":1,"output":2,"reasoning":0,"cache":{"read":3,"write":4}},"time":{"created":1796680800000,"updated":1796680801000}}],"cursor":{"next":""}}`
	page, err := ParseOpenCodeSessions(strings.NewReader(input))
	if err != nil {
		t.Fatal(err)
	}
	if len(page.Data) != 1 || page.Data[0].Tokens.Cache.Write != 4 {
		t.Fatalf("unexpected sessions: %+v", page)
	}
	encoded, _ := json.Marshal(page)
	if strings.Contains(string(encoded), "PRIVATE_TITLE") {
		t.Fatal("sensitive title survived normalization")
	}
}

type fakeRunner struct{ output string }

func (f fakeRunner) Run(context.Context, ...string) ([]byte, error) { return []byte(f.output), nil }

func TestCollectOpenCodeStats(t *testing.T) {
	if _, err := CollectOpenCodeStats(context.Background(), fakeRunner{syntheticStats}, 0); err != nil {
		t.Fatal(err)
	}
}

func TestChildEnvironmentWithholdsSecrets(t *testing.T) {
	filtered := childEnvironment([]string{"PATH=/usr/bin", "AGENTBENCH_DATABASE_URL=postgres://secret", "HOME=/home/x"})
	if len(filtered) != 2 {
		t.Fatalf("unexpected environment %v", filtered)
	}
}
