package api

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestSubscriptionMathDimensionsSessionsAndQualityCRUD(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")

	resp := owner.do(httpServer.URL, http.MethodPost, "/api/v1/hosts", map[string]any{"name": "Workstation Alpha"}, true)
	var host struct {
		ID string `json:"id"`
	}
	decodeResponse(t, resp, &host)

	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/projects", map[string]any{"alias": "Billing Service", "external_id": "proj-billing", "host_id": host.ID}, true)
	var project struct {
		ID string `json:"id"`
	}
	decodeResponse(t, resp, &project)

	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/collectors", map[string]any{"host_id": host.ID, "name": "workstation-collector"}, true)
	var collector struct {
		Credential string `json:"credential"`
	}
	decodeResponse(t, resp, &collector)

	now := time.Now().UTC()
	events := []map[string]any{
		{"observed_at": now.Add(-2 * time.Hour), "source": "synthetic", "source_version": "1", "collection_method": "test", "external_event_id": "ev-1", "external_session_id": "ses-1", "project_external_id": "proj-billing", "harness": "opencode", "provider": "anthropic", "model": "claude-sonnet", "input_tokens": 500000, "output_tokens": 500000, "data_quality": "measured"},
		{"observed_at": now.Add(-1 * time.Hour), "source": "synthetic", "source_version": "1", "collection_method": "test", "external_event_id": "ev-2", "external_session_id": "ses-2", "project_external_id": "proj-billing", "harness": "opencode", "provider": "anthropic", "model": "claude-sonnet", "input_tokens": 500000, "output_tokens": 500000, "data_quality": "measured"},
	}
	req, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/ingest/events", strings.NewReader(mustJSON(t, map[string]any{"events": events})))
	req.Header.Set("Authorization", "Bearer "+collector.Credential)
	req.Header.Set("Content-Type", "application/json")
	ingestResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	ingestResp.Body.Close()

	// Subscription: $20.00/mo (2000 minor units) across 2 observed sessions and 2,000,000 tokens
	// => cost_per_observed_session_minor = 1000 ($10.00), cost_per_million_observed_tokens_minor = 1000 ($10.00).
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"provider": "anthropic", "plan_name": "Pro", "price_minor": 2000, "currency": "USD",
		"billing_cycle": "monthly", "starts_on": "2026-01-01", "active": true, "notes": "",
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("create subscription = %d", resp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/analytics/subscriptions", nil, false)
	var subAnalytics struct {
		Items []struct {
			CostPerSession *int64 `json:"cost_per_observed_session_minor"`
			CostPerMillion *int64 `json:"cost_per_million_observed_tokens_minor"`
		} `json:"items"`
	}
	decodeResponse(t, resp, &subAnalytics)
	if len(subAnalytics.Items) != 1 || subAnalytics.Items[0].CostPerSession == nil || *subAnalytics.Items[0].CostPerSession != 1000 {
		t.Fatalf("unexpected cost per session: %+v", subAnalytics.Items)
	}
	if subAnalytics.Items[0].CostPerMillion == nil || *subAnalytics.Items[0].CostPerMillion != 1000 {
		t.Fatalf("unexpected cost per million tokens: %+v", subAnalytics.Items)
	}

	// Dimension analytics returns human-readable project alias & host name, not raw UUIDs.
	for dim, want := range map[string]string{"project": "Billing Service", "host": "Workstation Alpha"} {
		resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/analytics/dimensions?dimension="+dim, nil, false)
		var dimResp struct {
			Items []struct {
				Label string `json:"label"`
			} `json:"items"`
		}
		decodeResponse(t, resp, &dimResp)
		if len(dimResp.Items) != 1 || dimResp.Items[0].Label != want {
			t.Fatalf("dimension %s label = %+v, want %q", dim, dimResp.Items, want)
		}
	}

	// Sessions list respects from/to filters and escapes LIKE wildcards.
	futureFrom := now.Add(48 * time.Hour).Format("2006-01-02")
	futureTo := now.Add(72 * time.Hour).Format("2006-01-02")
	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions?from="+futureFrom+"&to="+futureTo, nil, false)
	var sessionsResp struct {
		Total int64 `json:"total"`
	}
	decodeResponse(t, resp, &sessionsResp)
	if sessionsResp.Total != 0 {
		t.Fatalf("future date range returned %d sessions, want 0", sessionsResp.Total)
	}

	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions?q=%25", nil, false)
	decodeResponse(t, resp, &sessionsResp)
	if sessionsResp.Total != 0 {
		t.Fatalf("literal %% wildcard search matched %d sessions, want 0", sessionsResp.Total)
	}

	// Quality report CRLF LCOV import, GET list and DELETE.
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("report_type", "lcov")
	_ = writer.WriteField("project_id", project.ID)
	filePart, _ := writer.CreateFormFile("file", "coverage.info")
	_, _ = filePart.Write([]byte("TN:\r\nSF:main.go\r\nLF:100\r\nLH:85\r\nend_of_record\r\n"))
	_ = writer.Close()
	qReq, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/quality-reports", &body)
	qReq.Header.Set("Content-Type", writer.FormDataContentType())
	qReq.Header.Set("X-CSRF-Token", owner.csrf)
	qResp, err := owner.client.Do(qReq)
	if err != nil {
		t.Fatal(err)
	}
	qResp.Body.Close()
	if qResp.StatusCode != http.StatusCreated {
		t.Fatalf("CRLF LCOV import = %d, want 201", qResp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/quality-reports", nil, false)
	var qList struct {
		Items []struct {
			ID       string `json:"id"`
			Coverage *int   `json:"coverage_basis_points"`
			Project  string `json:"project"`
		} `json:"items"`
	}
	decodeResponse(t, resp, &qList)
	if len(qList.Items) != 1 || qList.Items[0].Coverage == nil || *qList.Items[0].Coverage != 8500 || qList.Items[0].Project != "Billing Service" {
		t.Fatalf("unexpected quality reports list: %+v", qList.Items)
	}

	resp = owner.do(httpServer.URL, http.MethodDelete, "/api/v1/quality-reports/"+qList.Items[0].ID, nil, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete quality report = %d, want 204", resp.StatusCode)
	}
}

func TestCSVInvalidRowAndStrictJSONImports(t *testing.T) {
	csvData := "observed_at,source,external_event_id,harness,input_tokens\n" +
		time.Now().UTC().Format(time.RFC3339) + ",csv-test,ev-bad,opencode,not-a-number\n" +
		time.Now().UTC().Format(time.RFC3339) + ",csv-test,ev-ok,opencode,42\n"
	events, rejected, err := parseUsageCSV(strings.NewReader(csvData))
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || rejected != 1 || events[0].ExternalEventID != "ev-ok" {
		t.Fatalf("parseUsageCSV got %d events, %d rejected; want 1 event and 1 rejected", len(events), rejected)
	}

	// Verify events-json import rejects unknown/sensitive keys.
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("source", "events-json")
	_ = writer.WriteField("preview", "true")
	part, _ := writer.CreateFormFile("file", "events.json")
	payload, _ := json.Marshal(map[string]any{"events": []any{map[string]any{
		"observed_at": time.Now().UTC(), "source": "s", "collection_method": "m",
		"external_event_id": "id1", "harness": "opencode", "prompt": "secret prompt",
	}}})
	_, _ = part.Write(payload)
	_ = writer.Close()
	req, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/imports", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("X-CSRF-Token", owner.csrf)
	resp, err := owner.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("unknown sensitive field in events-json import = %d, want 400", resp.StatusCode)
	}
}
