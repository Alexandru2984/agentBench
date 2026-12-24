package api

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Alexandru2984/agentbench/internal/auth"
)

func expectStatus(t *testing.T, response *http.Response, want int) string {
	t.Helper()
	defer response.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if response.StatusCode != want {
		t.Fatalf("status %d, want %d: %s", response.StatusCode, want, body)
	}
	return string(body)
}

func ownerIdentity(t *testing.T, server *Server) auth.Identity {
	t.Helper()
	var identity auth.Identity
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT id,email,role,locale,timezone FROM users WHERE role='owner'`).Scan(&identity.User.ID, &identity.User.Email, &identity.User.Role, &identity.User.Locale, &identity.User.Timezone); err != nil {
		t.Fatal(err)
	}
	return identity
}

func TestHostLevelOperationsRequireAdmin(t *testing.T) {
	server, httpServer := setupAPI(t)
	bootstrapClient(t, httpServer, "owner@example.test")
	member, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	for _, path := range []string{"/api/v1/integrations/opencode/collect", "/api/v1/integrations/opencode-go/refresh", "/api/v1/projects/00000000-0000-0000-0000-000000000000/git-snapshot"} {
		expectStatus(t, member.do(httpServer.URL, http.MethodPost, path, map[string]any{}, true), http.StatusForbidden)
	}
}

func TestBootstrapIsAtomicAndClosedInProduction(t *testing.T) {
	server, httpServer := setupAPI(t)
	var wait sync.WaitGroup
	for i := range 6 {
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, _, _ = server.auth.Bootstrap(context.Background(), fmt.Sprintf("owner%d@example.test", i), "synthetic-password-123")
		}()
	}
	wait.Wait()
	var owners int
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT count(*) FROM users`).Scan(&owners); err != nil || owners != 1 {
		t.Fatalf("concurrent bootstrap created %d owners (%v)", owners, err)
	}
	if _, err := server.store.Pool.Exec(context.Background(), `TRUNCATE users CASCADE`); err != nil {
		t.Fatal(err)
	}
	server.cfg.Environment = "production"
	client := &testClient{t: t, client: http.DefaultClient}
	expectStatus(t, client.do(httpServer.URL, http.MethodPost, "/api/v1/auth/bootstrap", map[string]any{"email": "attacker@example.test", "password": "synthetic-password-123"}, false), http.StatusForbidden)
}

func TestRevokedSessionsLoseTheirStream(t *testing.T) {
	server, httpServer := setupAPI(t)
	first := bootstrapClient(t, httpServer, "owner@example.test")
	jar, _ := cookiejar.New(nil)
	second := &testClient{t: t, client: &http.Client{Jar: jar}}
	expectStatus(t, second.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", map[string]any{"email": "owner@example.test", "password": "synthetic-password-123"}, false), http.StatusOK)
	open := func(client *testClient) *bufio.Reader {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		t.Cleanup(cancel)
		request, _ := http.NewRequestWithContext(ctx, http.MethodGet, httpServer.URL+"/api/v1/live", nil)
		response, err := client.client.Do(request)
		if err != nil || response.StatusCode != http.StatusOK {
			t.Fatalf("stream failed: %v", err)
		}
		t.Cleanup(func() { response.Body.Close() })
		reader := bufio.NewReader(response.Body)
		if line, _ := reader.ReadString('\n'); !strings.Contains(line, "connected") {
			t.Fatalf("unexpected stream start %q", line)
		}
		_, _ = reader.ReadString('\n')
		return reader
	}
	kept, revoked := open(first), open(second)
	expectStatus(t, first.do(httpServer.URL, http.MethodPost, "/api/v1/auth/sessions/revoke-others", map[string]any{}, true), http.StatusOK)
	if _, err := revoked.ReadString('\n'); err != io.EOF {
		t.Fatalf("revoked session stream stayed open: %v", err)
	}
	server.publishChange(context.Background(), ownerIdentity(t, server).User.ID)
	if line, err := kept.ReadString('\n'); err != nil || !strings.Contains(line, "event: update") {
		t.Fatalf("current session stream was closed: %q %v", line, err)
	}
}

func TestRateLimiterKeepsLongWindowsAndBoundsMemory(t *testing.T) {
	limiter := newRateLimiter()
	for range 3 {
		limiter.allow("reset", 3, time.Hour)
	}
	for i := range maxRateEntries / 2 {
		limiter.allow(fmt.Sprintf("flood-%d", i), 1, time.Nanosecond)
	}
	limiter.nextSweep = time.Time{}
	if limiter.allow("reset", 3, time.Hour) {
		t.Fatal("sweeping short windows reset a longer throttle")
	}
	for i := range maxRateEntries + 100 {
		limiter.allow(fmt.Sprintf("long-%d", i), 1, time.Hour)
	}
	if len(limiter.entries) > maxRateEntries {
		t.Fatalf("limiter grew to %d entries", len(limiter.entries))
	}
	if clientNetwork("2001:db8:1:2:3::1") != clientNetwork("2001:db8:1:2:ffff::9") || clientNetwork("192.0.2.1") == clientNetwork("192.0.2.2") {
		t.Fatal("client network grouping is wrong")
	}
}
