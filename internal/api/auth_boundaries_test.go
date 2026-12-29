package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

// Everything else must refuse a request without credentials. A new public route has to be added here on purpose.
var publicRoutes = map[string]bool{
	"GET /healthz":                             true,
	"GET /readyz":                              true,
	"GET /badge/:file":                         true,
	"HEAD /badge/:file":                        true,
	"GET /api/v1/auth/status":                  true,
	"POST /api/v1/auth/bootstrap":              true,
	"POST /api/v1/auth/login":                  true,
	"POST /api/v1/auth/password-reset/request": true,
	"POST /api/v1/auth/password-reset/confirm": true,
	"GET /api/v1/public/shares/:token":         true,
}

// These need a session from the same origin, but no CSRF token.
var withoutCSRF = map[string]bool{
	"POST /api/v1/auth/logout": true,
	"POST /api/v1/auth/csrf":   true,
}

type route struct{ name, method, path string }

func (r route) collectorOnly() bool {
	return strings.HasPrefix(r.path, "/api/v1/ingest/") || strings.HasPrefix(r.path, "/api/v1/otlp/")
}

func protectedRoutes(t *testing.T, server *Server) []route {
	t.Helper()
	var routes []route
	for _, info := range server.handler.(*gin.Engine).Routes() {
		name := info.Method + " " + info.Path
		if !publicRoutes[name] {
			routes = append(routes, route{name, info.Method, strings.ReplaceAll(info.Path, ":id", "00000000-0000-0000-0000-000000000000")})
		}
	}
	if len(routes) < 50 {
		t.Fatalf("only %d protected routes found", len(routes))
	}
	return routes
}

// send returns the status and the error code of one request.
func send(t *testing.T, client *http.Client, method, url string, headers map[string]string) (int, string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, method, url, strings.NewReader("{}"))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		request.Header.Set(name, value)
	}
	response, err := client.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	var body struct {
		Error struct {
			Code string `json:"code"`
		} `json:"error"`
	}
	_ = json.NewDecoder(response.Body).Decode(&body)
	return response.StatusCode, body.Error.Code
}

func login(t *testing.T, httpServer *httptest.Server, email, password string) (*testClient, int, string) {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	client := &testClient{t: t, client: &http.Client{Jar: jar, Timeout: 20 * time.Second}}
	response := client.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": email, "password": password}, false)
	var body struct {
		CSRF  string `json:"csrf_token"`
		Error struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	decodeResponse(t, response, &body)
	client.csrf = body.CSRF
	return client, response.StatusCode, body.Error.Code + ": " + body.Error.Message
}

func enrollCollector(t *testing.T, httpServer *httptest.Server, owner *testClient) (string, string) {
	t.Helper()
	var host struct {
		ID string `json:"id"`
	}
	decodeResponse(t, owner.do(httpServer.URL, http.MethodPost, "/api/v1/hosts", map[string]any{"name": "Synthetic host"}, true), &host)
	var collector struct {
		ID         string `json:"id"`
		Credential string `json:"credential"`
	}
	decodeResponse(t, owner.do(httpServer.URL, http.MethodPost, "/api/v1/collectors", map[string]any{"host_id": host.ID, "name": "synthetic"}, true), &collector)
	if collector.Credential == "" {
		t.Fatal("no collector credential")
	}
	return collector.ID, collector.Credential
}

func TestEveryRouteEnforcesItsCredential(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	member, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	_, credential := enrollCollector(t, httpServer, owner)
	anonymous := &http.Client{Timeout: 20 * time.Second}

	for _, route := range protectedRoutes(t, server) {
		url := httpServer.URL + route.path
		for name, headers := range map[string]map[string]string{
			"no credentials":  nil,
			"a forged cookie": {"Cookie": "agentbench_session=" + strings.Repeat("A", 43)},
			"a forged bearer": {"Authorization": "Bearer " + strings.Repeat("A", 43)},
		} {
			if status, _ := send(t, anonymous, route.method, url, headers); status != http.StatusUnauthorized {
				t.Errorf("%s with %s: status %d, want 401", route.name, name, status)
			}
		}
		if route.collectorOnly() {
			if status, _ := send(t, owner.client, route.method, url, map[string]string{"X-CSRF-Token": owner.csrf}); status != http.StatusUnauthorized {
				t.Errorf("%s accepts a browser session: status %d", route.name, status)
			}
			continue
		}
		if status, _ := send(t, anonymous, route.method, url, map[string]string{"Authorization": "Bearer " + credential}); status != http.StatusUnauthorized {
			t.Errorf("%s accepts a collector credential: status %d", route.name, status)
		}
		if route.method != http.MethodGet && !withoutCSRF[route.name] {
			for _, token := range []string{"", member.csrf} {
				if status, code := send(t, owner.client, route.method, url, map[string]string{"X-CSRF-Token": token}); status != http.StatusForbidden || code != "csrf_rejected" {
					t.Errorf("%s without its own CSRF token: %d %s", route.name, status, code)
				}
			}
		}
		if route.method != http.MethodGet {
			if status, code := send(t, owner.client, route.method, url, map[string]string{"X-CSRF-Token": owner.csrf, "Origin": "https://attacker.example"}); status != http.StatusForbidden || code != "origin_rejected" {
				t.Errorf("%s from another origin: %d %s", route.name, status, code)
			}
		}
		if strings.HasPrefix(route.path, "/api/v1/admin/") {
			if status, code := send(t, member.client, route.method, url, map[string]string{"X-CSRF-Token": member.csrf}); status != http.StatusForbidden || code != "forbidden" {
				t.Errorf("%s as a member: %d %s", route.name, status, code)
			}
		}
	}
}

func TestSessionsEndOnTheServer(t *testing.T) {
	server, httpServer := setupAPI(t)
	bootstrapClient(t, httpServer, "owner@example.test")
	const email, password = "member@example.test", "member-password-123"
	member, id := createTestUser(t, server, httpServer.URL, email, password, "member")
	session := httpServer.URL + "/api/v1/auth/session"
	expect := func(what string, client *testClient, want int) {
		t.Helper()
		if status, _ := send(t, client.client, http.MethodGet, session, nil); status != want {
			t.Fatalf("%s: status %d, want %d", what, status, want)
		}
	}
	exec := func(sql string) {
		t.Helper()
		if _, err := server.store.Pool.Exec(context.Background(), sql, id); err != nil {
			t.Fatal(err)
		}
	}
	// The browser would drop the cookie itself, so keep a copy as an attacker would.
	copied := func(client *testClient) *testClient {
		t.Helper()
		jar, _ := cookiejar.New(nil)
		request, _ := http.NewRequest(http.MethodGet, session, nil)
		jar.SetCookies(request.URL, client.client.Jar.Cookies(request.URL))
		return &testClient{t: t, client: &http.Client{Jar: jar}}
	}

	expect("active session", member, http.StatusOK)
	exec(`UPDATE auth_sessions SET expires_at=now()-interval '1 second' WHERE user_id=$1`)
	expect("expired session", member, http.StatusUnauthorized)

	member, _, _ = login(t, httpServer, email, password)
	stolen := copied(member)
	expect("copied session", stolen, http.StatusOK)
	expectStatus(t, member.do(httpServer.URL, http.MethodPost, "/api/v1/auth/logout", nil, false), http.StatusNoContent)
	expect("copied session after logout", stolen, http.StatusUnauthorized)

	member, _, _ = login(t, httpServer, email, password)
	other, _, _ := login(t, httpServer, email, password)
	if response := member.do(httpServer.URL, http.MethodPost, "/api/v1/auth/password", map[string]any{"current_password": password, "new_password": "changed-password-123"}, true); response.StatusCode >= 300 {
		t.Fatalf("password change failed: %s", expectStatus(t, response, http.StatusNoContent))
	}
	expect("another session after a password change", other, http.StatusUnauthorized)

	member, _, _ = login(t, httpServer, email, "changed-password-123")
	expect("session with the new password", member, http.StatusOK)
	exec(`UPDATE users SET active=false WHERE id=$1`)
	expect("session of a disabled account", member, http.StatusUnauthorized)
}

func TestFailedLoginsDoNotRevealTheAccount(t *testing.T) {
	server, httpServer := setupAPI(t)
	bootstrapClient(t, httpServer, "owner@example.test")
	_, id := createTestUser(t, server, httpServer.URL, "disabled@example.test", "member-password-123", "member")
	if _, err := server.store.Pool.Exec(context.Background(), `UPDATE users SET active=false WHERE id=$1`, id); err != nil {
		t.Fatal(err)
	}
	_, status, want := login(t, httpServer, "owner@example.test", "wrong-password-123")
	if status != http.StatusUnauthorized {
		t.Fatalf("wrong password: status %d", status)
	}
	for _, attempt := range [][2]string{{"nobody@example.test", "wrong-password-123"}, {"disabled@example.test", "member-password-123"}} {
		client, status, got := login(t, httpServer, attempt[0], attempt[1])
		if status != http.StatusUnauthorized || got != want || client.csrf != "" {
			t.Errorf("%s: %d %q, want 401 %q", attempt[0], status, got, want)
		}
	}
}

func TestCollectorCredentialsStopWorking(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	heartbeat := func(credential string) int {
		status, _ := send(t, http.DefaultClient, http.MethodPost, httpServer.URL+"/api/v1/ingest/heartbeat", map[string]string{"Authorization": "Bearer " + credential})
		return status
	}
	revokedID, revoked := enrollCollector(t, httpServer, owner)
	_, active := enrollCollector(t, httpServer, owner)
	if first, second := heartbeat(revoked), heartbeat(active); first >= 300 || second >= 300 {
		t.Fatalf("new collectors were refused: %d %d", first, second)
	}
	if status, _ := send(t, owner.client, http.MethodDelete, httpServer.URL+"/api/v1/collectors/"+revokedID, map[string]string{"X-CSRF-Token": owner.csrf}); status >= 300 {
		t.Fatalf("revocation failed: %d", status)
	}
	if status := heartbeat(revoked); status != http.StatusUnauthorized {
		t.Errorf("revoked collector: status %d", status)
	}
	if status := heartbeat(active); status >= 300 {
		t.Errorf("the other collector stopped too: status %d", status)
	}
	if _, err := server.store.Pool.Exec(context.Background(), `UPDATE users SET active=false`); err != nil {
		t.Fatal(err)
	}
	if status := heartbeat(active); status != http.StatusUnauthorized {
		t.Errorf("collector of a disabled account: status %d", status)
	}
}
