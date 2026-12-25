package api

import (
	"context"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"
)

func TestBudgetsInsightsAnnotationsSavedViewsAndSessions(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")

	// Enroll collector and ingest events across current & previous windows.
	resp := owner.do(httpServer.URL, http.MethodPost, "/api/v1/hosts", map[string]any{"name": "Dev Box"}, true)
	var host struct{ ID string }
	decodeResponse(t, resp, &host)
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/collectors", map[string]any{"host_id": host.ID, "name": "dev-col"}, true)
	var col struct{ Credential string }
	decodeResponse(t, resp, &col)

	now := time.Now().UTC()
	events := []map[string]any{
		// Not earlier than now: the daily budget below only counts today.
		{"observed_at": now, "source": "claude-code-otel-logs", "source_version": "1", "collection_method": "otlp_log", "external_event_id": "e1", "external_session_id": "s-curr", "harness": "claude-code", "provider": "anthropic", "model": "claude-sonnet", "input_tokens": 2000, "output_tokens": 500, "cache_read_tokens": 3000, "request_count": 1, "tool_category": "bash", "tool_duration_ms": 120, "error_category": "rate_limit", "data_quality": "measured"},
		{"observed_at": now.Add(-40 * 24 * time.Hour), "source": "claude-code-otel-logs", "source_version": "1", "collection_method": "otlp_log", "external_event_id": "e-prev", "external_session_id": "s-prev", "harness": "claude-code", "provider": "anthropic", "model": "claude-sonnet", "input_tokens": 1000, "output_tokens": 250, "cache_read_tokens": 1500, "request_count": 1, "data_quality": "measured"},
	}
	req, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/ingest/events", strings.NewReader(mustJSON(t, map[string]any{"events": events})))
	req.Header.Set("Authorization", "Bearer "+col.Credential)
	req.Header.Set("Content-Type", "application/json")
	ingestResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	ingestResp.Body.Close()
	if ingestResp.StatusCode != http.StatusAccepted {
		t.Fatalf("ingest status = %d", ingestResp.StatusCode)
	}

	// 1. Budgets CRUD + alert evaluation + mark-all-read.
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/budgets", map[string]any{
		"name": "Daily token guardrail", "metric": "daily_tokens", "threshold": 1000,
		"harness": "claude-code", "provider": "", "model": "", "enabled": true,
	}, true)
	var budget struct{ ID string }
	decodeResponse(t, resp, &budget)
	if resp.StatusCode != http.StatusCreated || budget.ID == "" {
		t.Fatalf("create budget failed: %d", resp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/budgets", nil, false)
	var budgetList struct {
		Items []struct {
			ID           string  `json:"id"`
			Status       string  `json:"status"`
			CurrentValue int64   `json:"current_value"`
			PercentUsed  float64 `json:"percent_used"`
		} `json:"items"`
	}
	decodeResponse(t, resp, &budgetList)
	if len(budgetList.Items) != 1 || budgetList.Items[0].Status != "exceeded" || budgetList.Items[0].CurrentValue != 5500 {
		t.Fatalf("unexpected budget evaluation: %+v", budgetList.Items)
	}

	server.runAlerts(context.Background())
	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/notifications", nil, false)
	var notifs struct {
		Items []struct {
			Severity string `json:"severity"`
			Title    string `json:"title"`
		} `json:"items"`
	}
	decodeResponse(t, resp, &notifs)
	if len(notifs.Items) == 0 || notifs.Items[0].Severity != "critical" {
		t.Fatalf("expected critical budget notification, got %+v", notifs.Items)
	}
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/notifications/read-all", map[string]any{}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read-all = %d", resp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodDelete, "/api/v1/budgets/"+budget.ID, nil, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete budget = %d", resp.StatusCode)
	}

	// 2. Insights & JSON export.
	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/analytics/insights", nil, false)
	var insights struct {
		PeriodComparison struct {
			Current struct {
				TotalTokens *int64 `json:"total_tokens"`
				Errors      int64  `json:"errors"`
			} `json:"current"`
			Deltas struct {
				TotalTokensPct *float64 `json:"total_tokens_pct"`
			} `json:"deltas"`
		} `json:"period_comparison"`
		Tools      []map[string]any `json:"tools"`
		Errors     []map[string]any `json:"errors"`
		Highlights []map[string]any `json:"highlights"`
	}
	decodeResponse(t, resp, &insights)
	if insights.PeriodComparison.Current.TotalTokens == nil || *insights.PeriodComparison.Current.TotalTokens != 5500 || insights.PeriodComparison.Current.Errors != 1 {
		t.Fatalf("unexpected insights current metrics: %+v", insights.PeriodComparison.Current)
	}
	if insights.PeriodComparison.Deltas.TotalTokensPct == nil || *insights.PeriodComparison.Deltas.TotalTokensPct < 99 {
		t.Fatalf("expected ~+100%% period delta, got %+v", insights.PeriodComparison.Deltas)
	}
	if len(insights.Tools) != 1 || len(insights.Errors) != 1 || len(insights.Highlights) == 0 {
		t.Fatalf("missing tools/errors/highlights: tools=%d errors=%d highlights=%d", len(insights.Tools), len(insights.Errors), len(insights.Highlights))
	}

	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/export/report.json", nil, false)
	if resp.StatusCode != http.StatusOK || !strings.Contains(resp.Header.Get("Content-Disposition"), "agentbench-report.json") {
		t.Fatalf("json report export failed: %d %s", resp.StatusCode, resp.Header.Get("Content-Disposition"))
	}
	resp.Body.Close()

	// 3. Session annotations (star, tags, note) + filter by starred/tag.
	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions", nil, false)
	var sessList struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	decodeResponse(t, resp, &sessList)
	if len(sessList.Items) == 0 {
		t.Fatal("expected at least one session")
	}
	sessionID := sessList.Items[0].ID

	// Invalid tag rejected.
	resp = owner.do(httpServer.URL, http.MethodPatch, "/api/v1/sessions/"+sessionID+"/annotation", map[string]any{
		"starred": true, "tags": []string{"bad tag!"}, "note": "x",
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid tag = %d, want 400", resp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodPatch, "/api/v1/sessions/"+sessionID+"/annotation", map[string]any{
		"starred": true, "tags": []string{"Perf", "release-v2"}, "note": "Reviewed cache ratio",
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("save annotation = %d, want 200", resp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions?starred=true&tag=perf", nil, false)
	decodeResponse(t, resp, &sessList)
	if len(sessList.Items) != 1 || sessList.Items[0].ID != sessionID {
		t.Fatalf("starred+tag filter failed: %+v", sessList.Items)
	}

	// 4. Saved views CRUD + route allowlist.
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/saved-views", map[string]any{
		"name": "Evil Route", "route": "https://evil.test", "filters": map[string]string{},
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid saved view route = %d, want 400", resp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/saved-views", map[string]any{
		"name": "Claude Focus", "route": "/analytics/tokens", "filters": map[string]string{"harness": "claude-code"},
	}, true)
	var view struct{ ID string }
	decodeResponse(t, resp, &view)
	if resp.StatusCode != http.StatusCreated || view.ID == "" {
		t.Fatalf("create saved view failed: %d", resp.StatusCode)
	}
	resp = owner.do(httpServer.URL, http.MethodDelete, "/api/v1/saved-views/"+view.ID, nil, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNoContent {
		t.Fatalf("delete saved view = %d", resp.StatusCode)
	}

	// 5. Active sessions management (second login + revoke others).
	jar2, _ := cookiejar.New(nil)
	owner2 := &testClient{t: t, client: &http.Client{Jar: jar2}}
	resp = owner2.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "owner@example.test", "password": "synthetic-password-123"}, false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("second session login = %d", resp.StatusCode)
	}

	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/auth/sessions", nil, false)
	var authSessions struct {
		Items []struct {
			ID       string `json:"id"`
			IPPrefix string `json:"ip_prefix"`
			Current  bool   `json:"current"`
		} `json:"items"`
	}
	decodeResponse(t, resp, &authSessions)
	if len(authSessions.Items) != 2 {
		t.Fatalf("expected 2 active sessions, got %d", len(authSessions.Items))
	}

	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("revoke-others = %d", resp.StatusCode)
	}
	// Second session must now be unauthorized.
	resp = owner2.do(httpServer.URL, http.MethodGet, "/api/v1/auth/session", nil, false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked session still active: %d", resp.StatusCode)
	}

	// 6. Owner can create users; admin cannot.
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"email": "newadmin@example.test", "password": "brand-new-admin-password", "role": "admin",
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("owner create user = %d, want 201", resp.StatusCode)
	}
	jarA, _ := cookiejar.New(nil)
	adminClient := &testClient{t: t, client: &http.Client{Jar: jarA}}
	resp = adminClient.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "newadmin@example.test", "password": "brand-new-admin-password"}, false)
	var loginRes struct {
		CSRF string `json:"csrf_token"`
	}
	decodeResponse(t, resp, &loginRes)
	adminClient.csrf = loginRes.CSRF
	resp = adminClient.do(httpServer.URL, http.MethodPost, "/api/v1/admin/users", map[string]any{
		"email": "another@example.test", "password": "another-password-1234", "role": "member",
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("admin create user = %d, want 403", resp.StatusCode)
	}
}
