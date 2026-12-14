package api

import (
	"bufio"
	"context"
	"io"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
)

func createTestUser(t *testing.T, server *Server, httpServerURL, email, password, role string) (*testClient, string) {
	t.Helper()
	hash, err := auth.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	var id string
	if err := server.store.Pool.QueryRow(context.Background(), `INSERT INTO users(email,password_hash,role) VALUES($1,$2,$3) RETURNING id`, email, hash, role).Scan(&id); err != nil {
		t.Fatal(err)
	}
	jar, _ := cookiejar.New(nil)
	client := &testClient{t: t, client: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
	resp := client.do(httpServerURL, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": email, "password": password}, false)
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		t.Fatalf("login %s failed %d: %s", email, resp.StatusCode, body)
	}
	var body struct {
		CSRF string `json:"csrf_token"`
	}
	decodeResponse(t, resp, &body)
	client.csrf = body.CSRF
	return client, id
}

func TestStrictStructValidationEnforced(t *testing.T) {
	_, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")

	// DELETE /data without exact confirmation="DELETE" must fail with 400.
	resp := owner.do(httpServer.URL, http.MethodDelete, "/api/v1/data", map[string]any{"scope": "all", "confirmation": "nope"}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("delete without DELETE confirmation = %d, want 400", resp.StatusCode)
	}

	// Negative subscription price must fail with 400.
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/subscriptions", map[string]any{
		"provider": "anthropic", "plan_name": "Pro", "price_minor": -500, "currency": "USD",
		"billing_cycle": "monthly", "starts_on": "2026-01-01", "active": true, "notes": "",
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("negative price_minor = %d, want 400", resp.StatusCode)
	}

	// Invalid retention days must fail with 400.
	resp = owner.do(httpServer.URL, http.MethodPatch, "/api/v1/settings", map[string]any{
		"retention_resource_days": 0, "retention_event_days": 90, "retention_aggregate_days": 400,
		"anonymize_projects": true, "email_enabled": false, "locale": "en", "timezone": "UTC",
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid retention = %d, want 400", resp.StatusCode)
	}

	// Unsafe javascript: and data: URLs in pricing source_url must be rejected.
	for _, badURL := range []string{"javascript:alert(1)", "data:text/html,<script>alert(1)</script>", "ftp://example.com/pricing"} {
		resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/pricing", map[string]any{
			"provider": "anthropic", "model": "claude", "effective_from": "2026-01-01", "currency": "USD",
			"source_url": badURL, "input_micros_per_million": 100,
		}, true)
		resp.Body.Close()
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("unsafe source_url %q = %d, want 400", badURL, resp.StatusCode)
		}
	}

	// Valid HTTPS URL is accepted.
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/pricing", map[string]any{
		"provider": "anthropic", "model": "claude", "effective_from": "2026-01-01", "currency": "USD",
		"source_url": "https://www.anthropic.com/pricing", "input_micros_per_million": 100,
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("valid https source_url = %d, want 201", resp.StatusCode)
	}
}

func TestAdminPrivilegeEscalationBlocked(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	admin, adminID := createTestUser(t, server, httpServer.URL, "admin@example.test", "admin-password-123", "admin")
	_, otherAdminID := createTestUser(t, server, httpServer.URL, "admin2@example.test", "admin2-password-123", "admin")
	_, memberID := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")

	// Admin cannot promote a member to owner.
	resp := admin.do(httpServer.URL, http.MethodPatch, "/api/v1/admin/users/"+memberID, map[string]any{"role": "owner", "active": true}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("admin promoting member to owner = %d, want 403", resp.StatusCode)
	}

	// Admin cannot promote a member to admin.
	resp = admin.do(httpServer.URL, http.MethodPatch, "/api/v1/admin/users/"+memberID, map[string]any{"role": "admin", "active": true}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("admin promoting member to admin = %d, want 403", resp.StatusCode)
	}

	// Admin cannot disable another admin.
	resp = admin.do(httpServer.URL, http.MethodPatch, "/api/v1/admin/users/"+otherAdminID, map[string]any{"role": "admin", "active": false}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("admin disabling another admin = %d, want 403", resp.StatusCode)
	}

	// Admin can disable a member.
	resp = admin.do(httpServer.URL, http.MethodPatch, "/api/v1/admin/users/"+memberID, map[string]any{"role": "member", "active": false}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("admin disabling member = %d, want 200", resp.StatusCode)
	}

	// Owner can manage admins.
	resp = owner.do(httpServer.URL, http.MethodPatch, "/api/v1/admin/users/"+adminID, map[string]any{"role": "member", "active": true}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("owner demoting admin = %d, want 200", resp.StatusCode)
	}
}

func TestSSEIsolationAndConnectionCap(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	member, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")

	// Open SSE streams for both users.
	ctxA, cancelA := context.WithCancel(context.Background())
	defer cancelA()
	reqA, _ := http.NewRequestWithContext(ctxA, http.MethodGet, httpServer.URL+"/api/v1/live", nil)
	respA, err := owner.client.Do(reqA)
	if err != nil {
		t.Fatal(err)
	}
	defer respA.Body.Close()

	ctxB, cancelB := context.WithCancel(context.Background())
	defer cancelB()
	reqB, _ := http.NewRequestWithContext(ctxB, http.MethodGet, httpServer.URL+"/api/v1/live", nil)
	respB, err := member.client.Do(reqB)
	if err != nil {
		t.Fatal(err)
	}
	defer respB.Body.Close()

	readerA := bufio.NewReader(respA.Body)
	readerB := bufio.NewReader(respB.Body)
	_, _ = readerA.ReadString('\n') // : connected
	_, _ = readerA.ReadString('\n')
	_, _ = readerB.ReadString('\n')
	_, _ = readerB.ReadString('\n')

	// Publish change exclusively for owner.
	var ownerID string
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT id FROM users WHERE email='owner@example.test'`).Scan(&ownerID); err != nil {
		t.Fatal(err)
	}
	server.publishChange(context.Background(), ownerID)

	gotA := make(chan string, 1)
	go func() {
		line1, _ := readerA.ReadString('\n')
		line2, _ := readerA.ReadString('\n')
		gotA <- line1 + line2
	}()
	gotB := make(chan string, 1)
	go func() {
		line, err := readerB.ReadString('\n')
		if err == nil {
			gotB <- line
		}
	}()

	select {
	case msg := <-gotA:
		if !strings.Contains(msg, "telemetry_changed") || strings.Contains(msg, ownerID) {
			t.Fatalf("unexpected owner SSE frame: %q", msg)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("owner did not receive SSE update")
	}

	select {
	case leaked := <-gotB:
		t.Fatalf("cross-tenant SSE leak to member: %q", leaked)
	case <-time.After(250 * time.Millisecond):
	}

	// Enforce per-user SSE connection cap (already 1 open for owner; max 8 -> 9th must fail with 429).
	var extraCancels []context.CancelFunc
	var extraBodies []io.ReadCloser
	defer func() {
		for _, c := range extraCancels {
			c()
		}
		for _, b := range extraBodies {
			b.Close()
		}
	}()
	for i := 1; i < maxSSEClientsPerUser; i++ {
		ctx, cancel := context.WithCancel(context.Background())
		extraCancels = append(extraCancels, cancel)
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, httpServer.URL+"/api/v1/live", nil)
		resp, err := owner.client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("stream %d status = %d, want 200", i+1, resp.StatusCode)
		}
		extraBodies = append(extraBodies, resp.Body)
	}
	overReq, _ := http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/live", nil)
	overResp, err := owner.client.Do(overReq)
	if err != nil {
		t.Fatal(err)
	}
	overResp.Body.Close()
	if overResp.StatusCode != http.StatusTooManyRequests {
		t.Fatalf("over-cap SSE status = %d, want 429", overResp.StatusCode)
	}
}

func TestRepositoryPathRoleAndRootRestrictions(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	member, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")

	allowedDir := t.TempDir()
	allowedRepo := filepath.Join(allowedDir, "ok-repo")
	outsideRepo := filepath.Join(t.TempDir(), "outside-repo")
	for _, repo := range []string{allowedRepo, outsideRepo} {
		if err := os.MkdirAll(repo, 0o700); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("git", "init", "-q", repo).CombinedOutput(); err != nil {
			t.Fatalf("git init: %v %s", err, out)
		}
	}
	server.cfg.AllowedRepoRoots = []string{allowedDir}

	// Member cannot register any local server repository path.
	resp := member.do(httpServer.URL, http.MethodPost, "/api/v1/projects", map[string]any{
		"alias": "Member Repo", "external_id": "m-repo", "repository_path": allowedRepo,
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("member repository_path status = %d, want 403", resp.StatusCode)
	}

	// Owner cannot register outside AllowedRepoRoots.
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/projects", map[string]any{
		"alias": "Outside", "external_id": "out-repo", "repository_path": outsideRepo,
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("outside root status = %d, want 400", resp.StatusCode)
	}

	// Owner can register within AllowedRepoRoots.
	resp = owner.do(httpServer.URL, http.MethodPost, "/api/v1/projects", map[string]any{
		"alias": "Allowed", "external_id": "ok-repo", "repository_path": allowedRepo,
	}, true)
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("allowed root status = %d, want 201", resp.StatusCode)
	}
}

func TestSameOriginHeadersRequestIDAndUUIDValidation(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")

	// Cross-origin Origin header must be blocked.
	req, _ := http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/hosts", strings.NewReader(`{"name":"evil"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", owner.csrf)
	req.Header.Set("Origin", "https://attacker.example")
	resp, err := owner.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-origin mutation status = %d, want 403", resp.StatusCode)
	}

	// Sec-Fetch-Site: cross-site must be blocked.
	req, _ = http.NewRequest(http.MethodPost, httpServer.URL+"/api/v1/hosts", strings.NewReader(`{"name":"evil"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-CSRF-Token", owner.csrf)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	resp, err = owner.client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site fetch metadata status = %d, want 403", resp.StatusCode)
	}

	// Security headers & cryptographic request ID.
	server.cfg.CookieSecure = true
	req, _ = http.NewRequest(http.MethodGet, httpServer.URL+"/api/v1/auth/status", nil)
	req.Header.Set("X-Request-ID", "bad id with spaces")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	reqID := resp.Header.Get("X-Request-ID")
	if len(reqID) != 32 || strings.Contains(reqID, "000000") && reqID == "000000" {
		t.Fatalf("expected 32-char random hex request ID, got %q", reqID)
	}
	if resp.Header.Get("Cross-Origin-Opener-Policy") != "same-origin" || resp.Header.Get("Cross-Origin-Resource-Policy") != "same-origin" {
		t.Fatalf("missing COOP/CORP headers: %+v", resp.Header)
	}
	if !strings.Contains(resp.Header.Get("Strict-Transport-Security"), "max-age=31536000") {
		t.Fatalf("missing HSTS when CookieSecure=true: %q", resp.Header.Get("Strict-Transport-Security"))
	}
	server.cfg.CookieSecure = false

	// Invalid UUID returns 400/404 instead of 500.
	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/sessions/not-a-uuid", nil, false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("invalid session UUID = %d, want 404", resp.StatusCode)
	}
	resp = owner.do(httpServer.URL, http.MethodGet, "/api/v1/resources?host=not-a-uuid", nil, false)
	resp.Body.Close()
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid host UUID filter = %d, want 400", resp.StatusCode)
	}

	// Failed login writes security event.
	badResp := owner.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "owner@example.test", "password": "wrong-password-123"}, false)
	badResp.Body.Close()
	if badResp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", badResp.StatusCode)
	}
	var failedCount int
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM security_events WHERE event_type='login_failed'`).Scan(&failedCount); err != nil || failedCount != 1 {
		t.Fatalf("expected 1 login_failed security event, got %d (err=%v)", failedCount, err)
	}
}
