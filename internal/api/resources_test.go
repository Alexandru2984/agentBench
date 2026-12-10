package api

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestResourceIODeltas(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	response := owner.do(httpServer.URL, http.MethodPost, "/api/v1/hosts", map[string]any{"name": "Synthetic host"}, true)
	var host struct {
		ID string `json:"id"`
	}
	decodeResponse(t, response, &host)
	response = owner.do(httpServer.URL, http.MethodPost, "/api/v1/collectors", map[string]any{"host_id": host.ID, "name": "collector"}, true)
	var collector struct {
		Credential string `json:"credential"`
	}
	decodeResponse(t, response, &collector)
	now := time.Now().UTC()
	samples := []map[string]any{
		{"observed_at": now.Add(-time.Minute), "agent_io_write_bytes": 100, "host_io_write_bytes": 1000, "attribution": "harness"},
		{"observed_at": now, "agent_io_write_bytes": 150, "host_io_write_bytes": 1400, "attribution": "harness"},
	}
	request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/ingest/resources", strings.NewReader(mustJSON(t, map[string]any{"samples": samples})))
	request.Header.Set("Authorization", "Bearer "+collector.Credential)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusAccepted {
		t.Fatalf("resource ingestion = %d", response.StatusCode)
	}
	response.Body.Close()
	response = owner.do(httpServer.URL, http.MethodGet, "/api/v1/resources", nil, false)
	var result struct {
		Items []struct {
			AgentDelta *int64 `json:"agent_io_write_delta_bytes"`
			HostDelta  *int64 `json:"host_io_write_delta_bytes"`
		} `json:"items"`
	}
	decodeResponse(t, response, &result)
	if len(result.Items) != 2 || result.Items[0].AgentDelta == nil || *result.Items[0].AgentDelta != 50 || result.Items[0].HostDelta == nil || *result.Items[0].HostDelta != 400 {
		t.Fatalf("unexpected IO deltas: %+v", result.Items)
	}
	if result.Items[1].AgentDelta != nil || result.Items[1].HostDelta != nil {
		t.Fatal("baseline counter was treated as delta usage")
	}
}

func TestDeletionAndPricingValidation(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	response := owner.do(httpServer.URL, http.MethodDelete, "/api/v1/data", map[string]any{"scope": "integration", "id": "does-not-exist", "confirmation": "DELETE"}, true)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("missing deletion returned %d", response.StatusCode)
	}
	response.Body.Close()
	response = owner.do(httpServer.URL, http.MethodPost, "/api/v1/pricing", map[string]any{"provider": "synthetic", "model": "synthetic", "effective_from": "2020-01-01", "currency": "EUR", "source_url": "", "input_micros_per_million": 1}, true)
	if response.StatusCode != http.StatusBadRequest {
		t.Fatalf("non-USD pricing returned %d", response.StatusCode)
	}
	response.Body.Close()
}

func TestOpenCodeGoQuotaRequiresDedicatedCredential(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	response := owner.do(httpServer.URL, http.MethodPost, "/api/v1/subscriptions", map[string]any{"provider": "opencode-go", "plan_name": "Synthetic", "price_minor": 1000, "currency": "USD", "billing_cycle": "monthly", "starts_on": "2026-01-01", "active": true, "notes": ""}, true)
	if response.StatusCode != http.StatusCreated {
		t.Fatal("unable to create subscription")
	}
	var subscription struct {
		ID string `json:"id"`
	}
	decodeResponse(t, response, &subscription)
	response = owner.do(httpServer.URL, http.MethodPost, "/api/v1/integrations/opencode-go/refresh", map[string]any{"subscription_id": subscription.ID}, true)
	if response.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("missing dedicated key returned %d", response.StatusCode)
	}
	var body map[string]any
	decodeResponse(t, response, &body)
	if !strings.Contains(body["error"].(map[string]any)["message"].(string), "Usage:Read") {
		t.Fatal("configuration requirement is unclear")
	}
}
