package api

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOTLPClaudeCodeExportEndToEnd(t *testing.T) {
	server, httpServer := setupAPI(t)
	bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	ctx := context.Background()
	hostID, err := server.ensureLocalHost(ctx, identity.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	_, token, err := server.auth.EnrollCollector(ctx, identity.User.ID, hostID, "otlp")
	if err != nil {
		t.Fatal(err)
	}
	post := func(path, body string) string {
		request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/otlp"+path, strings.NewReader(body))
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		return expectStatus(t, response, http.StatusOK)
	}
	start := time.Now().Add(-time.Minute).UnixNano()
	metric := func(offset int64, value float64) string {
		return fmt.Sprintf(`{"resourceMetrics":[{"scopeMetrics":[{"metrics":[{"name":"claude_code.token.usage","sum":{"aggregationTemporality":2,"dataPoints":[{"startTimeUnixNano":"%d","timeUnixNano":"%d","asDouble":%g,"attributes":[{"key":"session.id","value":{"stringValue":"only-metrics"}},{"key":"model","value":{"stringValue":"claude-synthetic"}},{"key":"type","value":{"stringValue":"input"}}]}]}}]}]}]}`, start, start+offset, value)
	}
	post("/v1/metrics", metric(1e9, 100))
	post("/v1/metrics", metric(2e9, 160))
	post("/v1/metrics", metric(2e9, 160)) // retried export
	post("/v1/metrics", metric(3e9, 175))
	var input int64
	if err := server.store.Pool.QueryRow(ctx, `SELECT coalesce(sum(input_tokens),0) FROM usage_events WHERE user_id=$1`, identity.User.ID).Scan(&input); err != nil || input != 175 {
		t.Fatalf("cumulative series stored %d tokens, want 175 (%v)", input, err)
	}
	logBody := fmt.Sprintf(`{"resourceLogs":[{"resource":{"attributes":[{"key":"service.name","value":{"stringValue":"claude-code"}}]},"scopeLogs":[{"logRecords":[{"timeUnixNano":"%d","body":{"stringValue":"claude_code.api_request"},"attributes":[{"key":"event.name","value":{"stringValue":"api_request"}},{"key":"session.id","value":{"stringValue":"only-metrics"}},{"key":"model","value":{"stringValue":"claude-synthetic[1m]"}},{"key":"input_tokens","value":{"stringValue":"175"}},{"key":"cost_usd","value":{"doubleValue":0.0125}},{"key":"duration_ms","value":{"stringValue":"900"}}]}]}]}]}`, start+4e9)
	post("/v1/logs", logBody)
	var sessions int
	var combined, cost int64
	query := combinedUsageSQL("UTC") + `SELECT coalesce(sum(input_tokens),0),coalesce(sum(harness_cost_micros),0),(SELECT count(*) FROM agent_sessions WHERE user_id=$1) FROM combined`
	if err := server.store.Pool.QueryRow(ctx, query, identity.User.ID, time.Now().Add(-time.Hour), time.Now().Add(time.Hour)).Scan(&combined, &cost, &sessions); err != nil {
		t.Fatal(err)
	}
	if combined != 175 || cost != 12500 || sessions != 1 {
		t.Fatalf("tokens=%d cost=%d sessions=%d; logs must replace the metrics that repeat them", combined, cost, sessions)
	}
}
