package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/Alexandru2984/agentbench/internal/webhook"
)

type fakeSender struct {
	err         error
	messages    []webhook.Message
	destination string
}

func (f *fakeSender) Send(_ context.Context, _ webhook.Kind, destination, secret string, message webhook.Message) (int, error) {
	f.destination = destination
	f.messages = append(f.messages, message)
	return 0, f.err
}

func TestWebhookLifecycle(t *testing.T) {
	server, httpServer := setupAPI(t)
	sender := &fakeSender{}
	server.webhooks = sender
	owner := bootstrapClient(t, httpServer, "owner@example.test")
	identity := ownerIdentity(t, server)
	ctx := context.Background()
	create := func(kind, url string) *http.Response {
		return owner.do(httpServer.URL, http.MethodPost, "/api/v1/webhooks", map[string]any{"name": "Alerts", "kind": kind, "url": url, "min_severity": "warning"}, true)
	}
	expectStatus(t, create("generic", "https://169.254.169.254/latest/meta-data"), http.StatusBadRequest)
	expectStatus(t, create("generic", "http://example.com/hook"), http.StatusBadRequest)
	if err := server.notifier.Notify(ctx, identity.User.ID, "old", "critical", "Before", "x", time.Hour); err != nil {
		t.Fatal(err)
	}
	const destination = "https://hooks.example.com/super-secret-path"
	var created struct {
		ID     string `json:"id"`
		Secret string `json:"signing_secret"`
	}
	if err := json.Unmarshal([]byte(expectStatus(t, create("generic", destination), http.StatusCreated)), &created); err != nil || !strings.HasPrefix(created.Secret, "whsec_") {
		t.Fatalf("unexpected response %+v %v", created, err)
	}
	if list := expectStatus(t, owner.do(httpServer.URL, http.MethodGet, "/api/v1/webhooks", nil, false), http.StatusOK); strings.Contains(list, "super-secret") || strings.Contains(list, "whsec_") {
		t.Fatalf("the list reveals credentials: %s", list)
	}
	for key, severity := range map[string]string{"low": "info", "high": "critical"} {
		if err := server.notifier.Notify(ctx, identity.User.ID, key, severity, key, "synthetic", time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	for range 2 {
		if err := server.dispatchWebhooks(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if len(sender.messages) != 1 || sender.messages[0].Title != "high" || sender.destination != destination {
		t.Fatalf("expected exactly the new critical notification, got %+v", sender.messages)
	}

	stranger, _ := createTestUser(t, server, httpServer.URL, "member@example.test", "member-password-123", "member")
	path := "/api/v1/webhooks/" + created.ID
	expectStatus(t, stranger.do(httpServer.URL, http.MethodPost, path+"/test", map[string]any{}, true), http.StatusNotFound)
	expectStatus(t, stranger.do(httpServer.URL, http.MethodDelete, path, nil, true), http.StatusNotFound)
	expectStatus(t, owner.do(httpServer.URL, http.MethodPost, path+"/test", map[string]any{}, true), http.StatusOK)
	sender.err = errors.New("the destination answered with status 500")
	expectStatus(t, owner.do(httpServer.URL, http.MethodPost, path+"/test", map[string]any{}, true), http.StatusBadGateway)

	// Failures back off and finally pause the webhook with a visible notice.
	sender.messages = nil
	for i := range 3 {
		if err := server.notifier.Notify(ctx, identity.User.ID, string(rune('a'+i)), "critical", "retry", "synthetic", time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	for range 8 {
		if err := server.dispatchWebhooks(ctx); err != nil {
			t.Fatal(err)
		}
		if _, err := server.store.Pool.Exec(ctx, `UPDATE webhook_deliveries SET next_attempt_at=now() WHERE status='pending'`); err != nil {
			t.Fatal(err)
		}
	}
	var enabled bool
	var notices, attempts int
	if err := server.store.Pool.QueryRow(ctx, `SELECT (SELECT enabled FROM webhooks),(SELECT count(*) FROM notifications WHERE title='Webhook paused'),(SELECT max(attempts) FROM webhook_deliveries)`).Scan(&enabled, &notices, &attempts); err != nil {
		t.Fatal(err)
	}
	if enabled || notices != 1 || attempts > maxDeliveryAttempts || len(sender.messages) != webhookFailuresToPause {
		t.Fatalf("enabled=%v notices=%d attempts=%d sends=%d", enabled, notices, attempts, len(sender.messages))
	}
	for range maxWebhooksPerUser - 1 {
		expectStatus(t, create("generic", destination), http.StatusCreated)
	}
	expectStatus(t, create("generic", destination), http.StatusConflict)
}
