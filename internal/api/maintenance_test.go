package api

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestOwnerPurgeKeepsAccountAndRequiresPassword(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	expectStatus(t, owner.do(httpServer.URL, http.MethodPost, "/api/v1/hosts", map[string]any{"name": "Host"}, true), http.StatusCreated)
	purge := func(password string) *http.Response {
		return owner.do(httpServer.URL, http.MethodDelete, "/api/v1/data", map[string]any{"scope": "all", "confirmation": "DELETE", "password": password}, true)
	}
	expectStatus(t, purge(""), http.StatusForbidden)
	expectStatus(t, purge("wrong-password-123"), http.StatusForbidden)
	expectStatus(t, purge("synthetic-password-123"), http.StatusOK)
	var users, hosts int
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM users),(SELECT count(*) FROM hosts)`).Scan(&users, &hosts); err != nil || users != 1 || hosts != 0 {
		t.Fatalf("users=%d hosts=%d err=%v", users, hosts, err)
	}
	if status := expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/auth/status", nil, false), http.StatusOK); !strings.Contains(status, `"bootstrap_required":false`) {
		t.Fatalf("bootstrap reopened after purge: %s", status)
	}
	member, memberID := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	expectStatus(t, member.do(httpServer.URL, http.MethodDelete, "/api/v1/data", map[string]any{"scope": "all", "confirmation": "DELETE", "password": "member-password-123"}, true), http.StatusOK)
	var exists bool
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT EXISTS(SELECT 1 FROM users WHERE id=$1)`, memberID).Scan(&exists); err != nil || exists {
		t.Fatal("member account was not deleted")
	}
}

func TestRetentionPreservesTotalsAcrossRuns(t *testing.T) {
	server, httpServer := setupAPI(t)
	bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	ctx := context.Background()
	hostID, err := server.ensureLocalHost(ctx, identity.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.store.Pool.Exec(ctx, `UPDATE users SET timezone='America/New_York' WHERE id=$1`, identity.User.ID); err != nil {
		t.Fatal(err)
	}
	insert := func(id, source, session string, at time.Time, tokens int64) {
		t.Helper()
		var sessionID string
		if err := server.store.Pool.QueryRow(ctx, `INSERT INTO agent_sessions(user_id,external_id,harness,source) VALUES($1,$2,'claude-code','claude-code-otel') ON CONFLICT(user_id,source,external_id) DO UPDATE SET updated_at=now() RETURNING id`, identity.User.ID, session).Scan(&sessionID); err != nil {
			t.Fatal(err)
		}
		if _, err := server.store.Pool.Exec(ctx, `INSERT INTO usage_events(user_id,session_id,host_id,observed_at,source,collection_method,external_event_id,fingerprint,harness,model,input_tokens,total_tokens,data_quality) VALUES($1,$2,$3,$4,$5,'test',$6,$7,'claude-code','m',$8,$8,'measured')`, identity.User.ID, sessionID, hostID, at, source, id, []byte(id), tokens); err != nil {
			t.Fatal(err)
		}
	}
	zone, _ := time.LoadLocation("America/New_York")
	day := time.Now().In(zone).AddDate(0, 0, -200)
	at := func(hour int) time.Time { return time.Date(day.Year(), day.Month(), day.Day(), hour, 0, 0, 0, zone) }
	total := func() (sum int64) {
		t.Helper()
		query := combinedUsageSQL("America/New_York") + `SELECT coalesce(sum(input_tokens),0) FROM combined`
		if err := server.store.Pool.QueryRow(ctx, query, identity.User.ID, at(0), at(23)).Scan(&sum); err != nil {
			t.Fatal(err)
		}
		return sum
	}
	insert("log-1", "claude-code-otel-logs", "s1", at(1), 100)
	insert("metric-1", "claude-code-otel-metrics", "s1", at(1), 100)
	insert("log-2", "claude-code-otel-logs", "s2", at(22), 50)
	if got := total(); got != 150 {
		t.Fatalf("metrics repeating logs were counted twice: %d", got)
	}
	if _, err := server.applyRetention(ctx, identity.User.ID); err != nil {
		t.Fatal(err)
	}
	if got := total(); got != 150 {
		t.Fatalf("retention changed the total to %d", got)
	}
	// A late event for an already expired day must add to the aggregate.
	insert("log-3", "claude-code-otel-logs", "s3", at(12), 7)
	server.runMaintenance(ctx)
	if got := total(); got != 157 {
		t.Fatalf("second retention run replaced the aggregate: %d", got)
	}
	var remaining int
	if err := server.store.Pool.QueryRow(ctx, `SELECT count(*) FROM usage_events WHERE user_id=$1`, identity.User.ID).Scan(&remaining); err != nil || remaining != 0 {
		t.Fatalf("%d expired events remain (%v)", remaining, err)
	}
}

func TestMalformedInputIsRejectedNotFatal(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions?q=%00", nil, false), http.StatusBadRequest)
	expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions?q=%ff", nil, false), http.StatusBadRequest)
	expectStatus(t, owner.do(httpServer.URL, http.MethodPost, "/api/v1/hosts", map[string]any{"name": "a\x00b"}, true), http.StatusBadRequest)
	request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/auth/login", strings.NewReader(`{"email":"owner@example.test","password":"synthetic-password-123"}`))
	request.Header.Set("User-Agent", strings.Repeat("a", 199)+"é"+strings.Repeat("b", 50))
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	expectStatus(t, response, http.StatusOK)
	settings := map[string]any{"retention_resource_days": 7, "retention_event_days": 90, "retention_aggregate_days": 400, "locale": "en", "timezone": "Asia/Tokyo"}
	expectStatus(t, owner.do(httpServer.URL, http.MethodPatch, "/api/v1/settings", settings, true), http.StatusOK)
	expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/analytics/insights", nil, false), http.StatusOK)
	for _, zone := range []string{"UTC'; DROP TABLE users;--", "Mars/Olympus", "Local"} {
		settings["timezone"] = zone
		expectStatus(t, owner.do(httpServer.URL, http.MethodPatch, "/api/v1/settings", settings, true), http.StatusBadRequest)
	}
}

func TestLargeCSVImportKeepsEveryRow(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	var csvBody strings.Builder
	csvBody.WriteString("observed_at,source,external_event_id,harness,provider,external_session_id,input_tokens\n")
	observed := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	for i := range 250 {
		fmt.Fprintf(&csvBody, "%s,csv,row-%d,custom,provider-%d,session-%d,10\n", observed, i, i%2, i%2)
	}
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	_ = writer.WriteField("source", "usage-csv")
	part, _ := writer.CreateFormFile("file", "usage.csv")
	_, _ = part.Write([]byte(csvBody.String()))
	_ = writer.Close()
	request, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/imports", &body)
	request.Header.Set("Content-Type", writer.FormDataContentType())
	request.Header.Set("X-CSRF-Token", owner.csrf)
	response, err := owner.client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	if result := expectStatus(t, response, http.StatusOK); !strings.Contains(result, `"accepted":250`) || !strings.Contains(result, `"rejected":0`) {
		t.Fatalf("unexpected import result %s", result)
	}
	all := expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/overview", nil, false), http.StatusOK)
	filtered := expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/overview?provider=provider-1", nil, false), http.StatusOK)
	if !strings.Contains(all, `"sessions":2`) || !strings.Contains(filtered, `"sessions":1`) || !strings.Contains(filtered, `"input":1250`) {
		t.Fatalf("session counts ignore filters: %s / %s", all, filtered)
	}
}
