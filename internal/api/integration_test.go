package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
	"github.com/Alexandru2984/agentbench/internal/config"
	"github.com/Alexandru2984/agentbench/internal/store"
)

type testClient struct {
	t      *testing.T
	client *http.Client
	csrf   string
}

func setupAPI(t *testing.T) (*Server, *httptest.Server) {
	t.Helper()
	databaseURL := os.Getenv("AGENTBENCH_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("AGENTBENCH_TEST_DATABASE_URL is not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	database, err := store.Open(ctx, databaseURL, 8)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := database.Pool.Exec(ctx, `TRUNCATE users CASCADE`); err != nil {
		t.Fatal(err)
	}
	logOutput := io.Writer(io.Discard)
	if os.Getenv("AGENTBENCH_TEST_LOGS") == "true" {
		logOutput = os.Stdout
	}
	logger := slog.New(slog.NewJSONHandler(logOutput, nil))
	server := New(config.Config{Listen: "127.0.0.1:0", PublicURL: "http://example.test", CookieSecure: false, TrustedProxies: []string{"127.0.0.1"}, EncryptionKey: "MDEyMzQ1Njc4OWFiY2RlZjAxMjM0NTY3ODlhYmNkZWY="}, database, logger, nil)
	httpServer := httptest.NewServer(server)
	t.Cleanup(func() { httpServer.Close(); server.Close(context.Background()); database.Close() })
	return server, httpServer
}

func bootstrapClient(t *testing.T, httpServer *httptest.Server, email string) *testClient {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &testClient{t: t, client: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
	response := client.do(httpServer.URL, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{"email": email, "password": "synthetic-password-123"}, false)
	if response.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("bootstrap status %d: %s", response.StatusCode, body)
	}
	var body struct {
		CSRF string `json:"csrf_token"`
	}
	decodeResponse(t, response, &body)
	client.csrf = body.CSRF
	return client
}

func (c *testClient) do(base, method, path string, body any, withCSRF bool) *http.Response {
	c.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, _ := json.Marshal(body)
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequest(method, base+path, reader)
	if err != nil {
		c.t.Fatal(err)
	}
	if body != nil {
		request.Header.Set("Content-Type", "application/json")
	}
	if withCSRF {
		request.Header.Set("X-CSRF-Token", c.csrf)
	}
	response, err := c.client.Do(request)
	if err != nil {
		c.t.Fatal(err)
	}
	return response
}

func decodeResponse(t *testing.T, response *http.Response, target any) {
	t.Helper()
	defer response.Body.Close()
	if err := json.NewDecoder(io.LimitReader(response.Body, 4<<20)).Decode(target); err != nil {
		t.Fatal(err)
	}
}

func TestEndToEndIngestionPrivacyAndOwnership(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	response := owner.do(httpServer.URL, http.MethodPost, "/api/v1/hosts", map[string]any{"name": "Synthetic host"}, true)
	var host struct {
		ID string `json:"id"`
	}
	decodeResponse(t, response, &host)
	response = owner.do(httpServer.URL, http.MethodPost, "/api/v1/collectors", map[string]any{"host_id": host.ID, "name": "synthetic-collector"}, true)
	var collector struct {
		ID         string `json:"id"`
		Credential string `json:"credential"`
	}
	decodeResponse(t, response, &collector)
	if collector.Credential == "" {
		t.Fatal("one-time collector credential missing")
	}

	now := time.Now().UTC()
	event := map[string]any{"observed_at": now, "source": "synthetic", "source_version": "1", "collection_method": "test", "external_event_id": "event-1", "external_session_id": "session-1", "project_external_id": "project-1", "harness": "synthetic-harness", "provider": "synthetic-provider", "model": "synthetic-model", "input_tokens": 100, "output_tokens": 10, "cache_read_tokens": 1, "data_quality": "measured"}
	ingest := func(body map[string]any) map[string]any {
		request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/ingest/events", strings.NewReader(mustJSON(t, body)))
		request.Header.Set("Authorization", "Bearer "+collector.Credential)
		request.Header.Set("Content-Type", "application/json")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		decodeResponse(t, response, &result)
		return result
	}
	result := ingest(map[string]any{"events": []any{event}})
	if result["accepted"] != float64(1) {
		t.Fatalf("first ingestion = %+v", result)
	}
	result = ingest(map[string]any{"events": []any{event}})
	if result["duplicates"] != float64(1) {
		t.Fatalf("duplicate ingestion = %+v", result)
	}
	sensitive := map[string]any{}
	for key, value := range event {
		sensitive[key] = value
	}
	sensitive["external_event_id"] = "sensitive-event"
	sensitive["attributes"] = map[string]string{"prompt": "SYNTHETIC_PRIVATE_PROMPT"}
	result = ingest(map[string]any{"events": []any{sensitive}})
	if result["rejected"] != float64(1) {
		t.Fatalf("sensitive attribute was not rejected: %+v", result)
	}

	response = owner.do(httpServer.URL, http.MethodGet, "/api/v1/overview", nil, false)
	var overview map[string]any
	decodeResponse(t, response, &overview)
	tokens := overview["tokens"].(map[string]any)
	if tokens["total_processed"] != float64(111) {
		t.Fatalf("overview tokens = %+v", tokens)
	}
	response = owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions", nil, false)
	var sessions struct {
		Items []struct {
			ID string `json:"id"`
		} `json:"items"`
	}
	decodeResponse(t, response, &sessions)
	if len(sessions.Items) != 1 {
		t.Fatalf("sessions = %+v", sessions)
	}

	// A second account cannot read the owner's session or telemetry.
	hash, _ := auth.HashPassword("another-synthetic-password")
	var secondID string
	if err := server.store.Pool.QueryRow(context.Background(), `INSERT INTO users(email,password_hash,role) VALUES('second@example.test',$1,'member') RETURNING id`, hash).Scan(&secondID); err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	second := &testClient{t: t, client: &http.Client{Jar: jar}}
	response = second.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "second@example.test", "password": "another-synthetic-password"}, false)
	var login struct {
		CSRF string `json:"csrf_token"`
	}
	decodeResponse(t, response, &login)
	second.csrf = login.CSRF
	response = second.do(httpServer.URL, http.MethodGet, "/api/v1/sessions/"+sessions.Items[0].ID, nil, false)
	if response.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-user session status = %d", response.StatusCode)
	}
	response.Body.Close()
	response = owner.do(httpServer.URL, http.MethodPost, "/api/v1/projects", map[string]any{"alias": "No CSRF", "external_id": "csrf-test"}, false)
	if response.StatusCode != http.StatusForbidden {
		t.Fatalf("missing CSRF status = %d", response.StatusCode)
	}
	response.Body.Close()
	response = owner.do(httpServer.URL, http.MethodPost, "/api/v1/pricing", map[string]any{"provider": "synthetic-provider", "model": "synthetic-model", "effective_from": "2020-01-01", "currency": "USD", "source_url": "", "input_micros_per_million": 1000000, "output_micros_per_million": 2000000, "cache_read_micros_per_million": 100000, "cache_write_micros_per_million": 1250000, "reasoning_micros_per_million": nil}, true)
	if response.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("pricing status %d: %s", response.StatusCode, body)
	}
	response.Body.Close()
	var multipartBody bytes.Buffer
	writer := multipart.NewWriter(&multipartBody)
	_ = writer.WriteField("report_type", "junit")
	fileWriter, _ := writer.CreateFormFile("file", "synthetic.xml")
	_, _ = fileWriter.Write([]byte(`<testsuite tests="2" failures="0" errors="0" skipped="0"><testcase name="one"/><testcase name="two"/></testsuite>`))
	_ = writer.WriteField("project_id", "")
	_ = writer.WriteField("benchmark_run_id", "")
	_ = writer.WriteField("session_id", "")
	_ = writer.WriteField("observed_at", "")
	_ = writer.Close()
	qualityRequest, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/quality-reports", &multipartBody)
	qualityRequest.Header.Set("Content-Type", writer.FormDataContentType())
	qualityRequest.Header.Set("X-CSRF-Token", owner.csrf)
	qualityResponse, err := owner.client.Do(qualityRequest)
	response = qualityResponse
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusCreated {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("quality status %d: %s", response.StatusCode, body)
	}
	response.Body.Close()
	var leaked bool
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM usage_events WHERE usage_events::text LIKE '%SYNTHETIC_PRIVATE%')`).Scan(&leaked); err != nil || leaked {
		t.Fatalf("sensitive fixture persisted: %v %v", leaked, err)
	}
	_, resetToken, err := server.auth.CreatePasswordReset(context.Background(), "owner@example.test")
	if err != nil || resetToken == "" {
		t.Fatalf("create password reset: %v", err)
	}
	if err := server.auth.ResetPassword(context.Background(), resetToken, "new-synthetic-password-123"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := server.auth.Login(context.Background(), "owner@example.test", "synthetic-password-123"); err == nil {
		t.Fatal("old password still works after reset")
	}
	if _, _, err := server.auth.Login(context.Background(), "owner@example.test", "new-synthetic-password-123"); err != nil {
		t.Fatalf("new password rejected: %v", err)
	}
	if err := server.auth.ResetPassword(context.Background(), resetToken, "another-password-123"); err == nil {
		t.Fatal("password reset token was reusable")
	}
}

func TestOpenCodeSourcePrecedenceAndOTLP(t *testing.T) {
	server, httpServer := setupAPI(t)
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

	// Noon keeps the session and the stats on one calendar day, whatever the hour and zone of the run.
	day := time.Now().UTC().Truncate(24 * time.Hour).Add(-12 * time.Hour)
	stats := fmt.Sprintf(`{"range":{"from":%d,"to":%d},"sessions":1,"subagents":0,"prompts":1,"steps":2,"tokens":{"input":100,"output":50,"reasoning":20,"cache":{"read":500,"write":25}},"cost":0,"tools":{"mode":"all","totals":{"calls":2,"succeeded":2,"failed":0,"unfinished":0},"usage":[]},"activeDays":1,"streak":1,"activity":[],"models":[{"model":{"id":"synthetic-model","providerID":"synthetic-provider"},"steps":2,"tokens":{"input":100,"output":50,"reasoning":20,"cache":{"read":500,"write":25}},"cost":0}]}`, day.UnixMilli(), day.Add(time.Hour).UnixMilli())
	request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/ingest/opencode/stats", strings.NewReader(stats))
	request.Header.Set("Authorization", "Bearer "+collector.Credential)
	request.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != http.StatusAccepted {
		body, _ := io.ReadAll(response.Body)
		t.Fatalf("stats status %d: %s", response.StatusCode, body)
	}
	response.Body.Close()

	session := fmt.Sprintf(`{"sessions":[{"id":"ses_synthetic","projectID":"synthetic-project","model":{"id":"synthetic-model","providerID":"synthetic-provider"},"cost":0,"tokens":{"input":100,"output":50,"reasoning":20,"cache":{"read":500,"write":25}},"time":{"created":%d,"updated":%d}}]}`, day.Add(-time.Hour).UnixMilli(), day.UnixMilli())
	request, _ = http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/ingest/opencode/sessions", strings.NewReader(session))
	request.Header.Set("Authorization", "Bearer "+collector.Credential)
	request.Header.Set("Content-Type", "application/json")
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	response = owner.do(httpServer.URL, http.MethodGet, "/api/v1/overview", nil, false)
	var overview map[string]any
	decodeResponse(t, response, &overview)
	tokens := overview["tokens"].(map[string]any)
	if tokens["total_processed"] != float64(675) {
		t.Fatalf("OpenCode double counted: %+v", tokens)
	}
	var leaked bool
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM agent_sessions WHERE external_id LIKE '%prompt%' OR agent_sessions::text LIKE '%PRIVATE%')`).Scan(&leaked); err != nil || leaked {
		t.Fatal("session content persisted")
	}
}

func TestSecurityHeaders(t *testing.T) {
	_, httpServer := setupAPI(t)
	response, err := http.Get(httpServer.URL + "/api/v1/auth/status")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.Header.Get("Cache-Control") != "no-store" || !strings.Contains(response.Header.Get("Content-Security-Policy"), "frame-ancestors 'none'") {
		t.Fatalf("security headers missing: %+v", response.Header)
	}
}

func mustJSON(t *testing.T, value any) string {
	t.Helper()
	body, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return string(body)
}
