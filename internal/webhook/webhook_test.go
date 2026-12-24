package webhook

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"
	"time"
)

func TestPublicAddressBlocksInternalRanges(t *testing.T) {
	for _, value := range []string{"127.0.0.1", "10.0.0.1", "172.16.5.4", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "224.0.0.1", "255.255.255.255", "198.18.0.1", "::1", "::", "fe80::1", "fc00::1", "fd00:ec2::254", "::ffff:127.0.0.1", "::ffff:10.0.0.1", "64:ff9b::7f00:1", "2002:7f00:1::", "ff02::1"} {
		if publicAddress(netip.MustParseAddr(value)) {
			t.Errorf("%s was treated as public", value)
		}
	}
	for _, value := range []string{"1.1.1.1", "162.159.128.233", "2606:4700:4700::1111"} {
		if !publicAddress(netip.MustParseAddr(value)) {
			t.Errorf("%s was blocked", value)
		}
	}
}

func TestDialGuardBlocksResolvedLoopback(t *testing.T) {
	called := false
	server := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	defer server.Close()
	// Bypass URL validation to exercise the last line of defence on its own.
	client := NewClient()
	_, err := client.http.Get(server.URL)
	if !errors.Is(err, errBlockedAddress) || called {
		t.Fatalf("loopback connection was not blocked: %v", err)
	}
	if err := guardDial("tcp4", "1.1.1.1:22", nil); err == nil {
		t.Fatal("a non-HTTPS port was allowed")
	}
}

func TestValidateURL(t *testing.T) {
	for _, test := range []struct {
		kind Kind
		url  string
		ok   bool
	}{
		{Discord, "https://discord.com/api/webhooks/1/token", true},
		{Discord, "https://discord.com.evil.test/api/webhooks/1/token", false},
		{Discord, "https://discord.com/other", false},
		{Slack, "https://hooks.slack.com/services/T/B/x", true},
		{Slack, "https://example.com/services/T/B/x", false},
		{Generic, "https://alerts.example.com/hook?key=1", true},
		{Generic, "http://alerts.example.com/hook", false},
		{Generic, "https://alerts.example.com:8443/hook", false},
		{Generic, "https://user:pass@alerts.example.com/", false},
		{Generic, "https://127.0.0.1/", false},
		{Generic, "https://[::1]/", false},
		{Generic, "https://localhost/", false},
		{Generic, "https://metadata.google.internal/", false},
		{"other", "https://example.com/", false},
	} {
		if _, err := ValidateURL(test.kind, test.url); (err == nil) != test.ok {
			t.Errorf("%s %s: error %v, want ok=%v", test.kind, test.url, err, test.ok)
		}
	}
}

func TestPayloadsNeutralizeMentionsAndSign(t *testing.T) {
	message := Message{ID: "1", Severity: "critical", Title: "@everyone <!channel>", Text: strings.Repeat("é", 3000), CreatedAt: time.Now()}
	discord, err := payload(Discord, message)
	if err != nil || !json.Valid(discord) || !strings.Contains(string(discord), `"allowed_mentions":{"parse":[]}`) {
		t.Fatalf("unsafe Discord payload: %s %v", discord, err)
	}
	slack, err := payload(Slack, message)
	if err != nil || strings.Contains(string(slack), "<!channel>") || strings.Contains(string(slack), `\u003c!channel`) {
		t.Fatalf("unsafe Slack payload: %s %v", slack, err)
	}
	// Computed independently with Python's hmac module.
	if got := Sign("secret", 1700000000, []byte("{}")); got != "t=1700000000,v1=b8569b78799ff9e3cbff0fc2d63a33a2b57f3282abd07c37ae5e8e7d79a5f163" {
		t.Fatalf("unexpected signature %s", got)
	}
	if Sign("secret", 1, []byte("a")) == Sign("secret", 2, []byte("a")) {
		t.Fatal("the signature does not cover the timestamp")
	}
}

func TestSendErrorsNeverLeakTheURL(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := NewClient().Send(ctx, Generic, "https://does-not-exist.invalid/super-secret-token", "s", Message{})
	if err == nil || strings.Contains(err.Error(), "super-secret-token") {
		t.Fatalf("unexpected error %v", err)
	}
}
