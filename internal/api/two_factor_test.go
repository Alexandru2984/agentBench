package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base32"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

// authenticatorCode is an independent RFC 6238 client used to drive the API.
func authenticatorCode(t *testing.T, secret string, at time.Time) string {
	t.Helper()
	key, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(secret)
	if err != nil {
		t.Fatal(err)
	}
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(at.Unix()/30))
	mac := hmac.New(sha1.New, key)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[19] & 15
	return fmt.Sprintf("%06d", (binary.BigEndian.Uint32(sum[offset:offset+4])&0x7fffffff)%1000000)
}

func TestTwoFactorLifecycle(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	const password = "synthetic-password-123"
	post := func(path string, body map[string]any, want int) string {
		t.Helper()
		return expectStatus(t, owner.do(httpServer.URL, http.MethodPost, path, body, true), want)
	}
	post("/api/v1/auth/2fa/setup", map[string]any{"password": "wrong-password-123"}, http.StatusForbidden)
	var setup struct {
		Secret string `json:"secret"`
		URI    string `json:"otpauth_uri"`
		QR     struct {
			Size int    `json:"size"`
			Path string `json:"path"`
		} `json:"qr"`
	}
	if err := json.Unmarshal([]byte(post("/api/v1/auth/2fa/setup", map[string]any{"password": password}, http.StatusOK)), &setup); err != nil || setup.QR.Size < 21 || !strings.HasPrefix(setup.QR.Path, "M") {
		t.Fatalf("unusable setup response: %+v %v", setup, err)
	}
	login := func(code string) (int, string) {
		t.Helper()
		body := map[string]any{"email": "owner@example.test", "password": password, "code": code}
		response := (&testClient{t: t, client: &http.Client{}}).do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", body, false)
		return response.StatusCode, expectStatus(t, response, response.StatusCode)
	}
	if status, _ := login(""); status != http.StatusOK {
		t.Fatalf("an unconfirmed setup locked the account: %d", status)
	}
	var stored []byte
	if err := server.store.Pool.QueryRow(context.Background(), `SELECT secret_ciphertext FROM user_totp`).Scan(&stored); err != nil || strings.Contains(string(stored), setup.Secret) {
		t.Fatalf("seed is stored in the clear (%v)", err)
	}
	now := time.Now()
	var enabled struct {
		Codes []string `json:"recovery_codes"`
	}
	// The previous step leaves the current one free for the sign-in below.
	if err := json.Unmarshal([]byte(post("/api/v1/auth/2fa/enable", map[string]any{"code": authenticatorCode(t, setup.Secret, now.Add(-30*time.Second))}, http.StatusOK)), &enabled); err != nil || len(enabled.Codes) != 10 {
		t.Fatalf("unexpected recovery codes: %+v %v", enabled, err)
	}
	if status, body := login(""); status != http.StatusUnauthorized || !strings.Contains(body, "two_factor_required") {
		t.Fatalf("password alone signed in: %d %s", status, body)
	}
	code := authenticatorCode(t, setup.Secret, now)
	if status, body := login(code); status != http.StatusOK {
		t.Fatalf("valid code refused: %d %s", status, body)
	}
	if status, _ := login(code); status != http.StatusUnauthorized {
		t.Fatal("a code was accepted twice")
	}
	if status, _ := login(strings.ToLower(enabled.Codes[0])); status != http.StatusOK {
		t.Fatal("recovery code refused")
	}
	if status, _ := login(enabled.Codes[0]); status != http.StatusUnauthorized {
		t.Fatal("a recovery code was accepted twice")
	}
	if status := expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/auth/2fa", nil, false), http.StatusOK); !strings.Contains(status, `"recovery_codes_remaining":9`) || strings.Contains(status, setup.Secret) {
		t.Fatalf("unexpected status %s", status)
	}
	post("/api/v1/auth/2fa/disable", map[string]any{"password": password}, http.StatusForbidden)
	post("/api/v1/auth/2fa/disable", map[string]any{"password": password, "code": enabled.Codes[1]}, http.StatusOK)
	if status, _ := login(""); status != http.StatusOK {
		t.Fatal("sign-in still needs a code after disabling")
	}
}

func TestTwoFactorFailsClosedWithoutKeyAndOwnerCanReset(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	member, memberID := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	if _, err := server.store.Pool.Exec(context.Background(), `INSERT INTO user_totp(user_id,secret_ciphertext,enabled_at) VALUES($1,'\x00',now())`, memberID); err != nil {
		t.Fatal(err)
	}
	attempt := map[string]any{"email": "member@example.test", "password": "member-password-123", "code": "123456"}
	anonymous := &testClient{t: t, client: &http.Client{}}
	expectStatus(t, anonymous.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", attempt, false), http.StatusServiceUnavailable)
	path := "/api/v1/admin/users/" + memberID + "/reset-2fa"
	expectStatus(t, member.do(httpServer.URL, http.MethodPost, path, map[string]any{}, true), http.StatusForbidden)
	expectStatus(t, owner.do(httpServer.URL, http.MethodPost, path, map[string]any{}, true), http.StatusNoContent)
	attempt["code"] = ""
	expectStatus(t, anonymous.do(httpServer.URL, http.MethodPost, "/api/v1/auth/login", attempt, false), http.StatusOK)
}

func TestCollectorRotationReplacesCredential(t *testing.T) {
	server, httpServer := setupAPI(t)
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	hostID, err := server.ensureLocalHost(context.Background(), identity.User.ID)
	if err != nil {
		t.Fatal(err)
	}
	id, oldToken, err := server.auth.EnrollCollector(context.Background(), identity.User.ID, hostID, "rotating")
	if err != nil {
		t.Fatal(err)
	}
	stranger, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	expectStatus(t, stranger.do(httpServer.URL, http.MethodPost, "/api/v1/collectors/"+id+"/rotate", map[string]any{}, true), http.StatusNotFound)
	var rotated struct {
		Credential string `json:"credential"`
	}
	if err := json.Unmarshal([]byte(expectStatus(t, owner.do(httpServer.URL, http.MethodPost, "/api/v1/collectors/"+id+"/rotate", map[string]any{}, true), http.StatusOK)), &rotated); err != nil {
		t.Fatal(err)
	}
	if _, err := server.auth.AuthenticateCollector(context.Background(), oldToken); err == nil {
		t.Fatal("the previous credential still works")
	}
	if current, err := server.auth.AuthenticateCollector(context.Background(), rotated.Credential); err != nil || current.CollectorID != id {
		t.Fatalf("the new credential does not work: %v", err)
	}
	expectStatus(t, owner.do(httpServer.URL, http.MethodDelete, "/api/v1/collectors/"+id, nil, true), http.StatusNoContent)
	expectStatus(t, owner.do(httpServer.URL, http.MethodPost, "/api/v1/collectors/"+id+"/rotate", map[string]any{}, true), http.StatusNotFound)
}
