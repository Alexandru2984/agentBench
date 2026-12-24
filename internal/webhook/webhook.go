// Package webhook delivers notifications to user-supplied HTTPS endpoints
// without letting those endpoints reach the server's private network.
package webhook

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type Kind string

const (
	Discord Kind = "discord"
	Slack   Kind = "slack"
	Generic Kind = "generic"
)

type Message struct {
	ID        string    `json:"id"`
	Type      string    `json:"type"`
	Severity  string    `json:"severity"`
	Title     string    `json:"title"`
	Text      string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

var errBlockedAddress = errors.New("destination address is not public")

// Special-purpose ranges that Go's netip predicates do not cover.
var blockedPrefixes = func() []netip.Prefix {
	prefixes := []netip.Prefix{}
	for _, value := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "64:ff9b::/96", "64:ff9b:1::/48", "100::/64", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20", "fec0::/10"} {
		prefixes = append(prefixes, netip.MustParsePrefix(value))
	}
	return prefixes
}()

func publicAddress(address netip.Addr) bool {
	address = address.Unmap()
	if !address.IsValid() || !address.IsGlobalUnicast() || address.IsPrivate() || address.Zone() != "" {
		return false
	}
	for _, prefix := range blockedPrefixes {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

// guardDial runs after name resolution, on the exact address being connected to.
// Checking the host name earlier would leave a DNS rebinding window.
func guardDial(network, address string, _ syscall.RawConn) error {
	target, err := netip.ParseAddrPort(address)
	if err != nil || !strings.HasPrefix(network, "tcp") || target.Port() != 443 || !publicAddress(target.Addr()) {
		return errBlockedAddress
	}
	return nil
}

type Client struct{ http *http.Client }

func NewClient() *Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second, Control: guardDial}
	return &Client{http: &http.Client{
		Timeout: 10 * time.Second,
		// Proxy stays nil: an environment proxy would bypass the address check.
		Transport:     &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second, ResponseHeaderTimeout: 8 * time.Second, MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ValidateURL accepts only destinations that match the declared kind.
func ValidateURL(kind Kind, raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil || len(raw) > 1024 || parsed.Scheme != "https" || parsed.Hostname() == "" || parsed.User != nil || parsed.Port() != "" && parsed.Port() != "443" {
		return nil, errors.New("the address must be an https:// URL on the default port, without credentials")
	}
	host := strings.ToLower(parsed.Hostname())
	switch kind {
	case Discord:
		if host != "discord.com" && host != "discordapp.com" || !strings.HasPrefix(parsed.Path, "/api/webhooks/") {
			return nil, errors.New("a Discord address looks like https://discord.com/api/webhooks/…")
		}
	case Slack:
		if host != "hooks.slack.com" || !strings.HasPrefix(parsed.Path, "/") || len(parsed.Path) < 2 {
			return nil, errors.New("a Slack address looks like https://hooks.slack.com/services/…")
		}
	case Generic:
		if address, err := netip.ParseAddr(host); err == nil && !publicAddress(address) {
			return nil, errBlockedAddress
		}
		if !strings.Contains(host, ".") && !strings.Contains(host, ":") || strings.HasSuffix(host, ".localhost") || strings.HasSuffix(host, ".internal") || strings.HasSuffix(host, ".local") {
			return nil, errBlockedAddress
		}
	default:
		return nil, errors.New("unknown webhook kind")
	}
	return parsed, nil
}

// Hint identifies a destination without revealing the secret part of its URL.
func Hint(parsed *url.URL) string { return parsed.Hostname() + "/…" }

func payload(kind Kind, message Message) ([]byte, error) {
	switch kind {
	case Discord:
		// allowed_mentions stops names such as "@everyone" from pinging a server.
		return json.Marshal(map[string]any{"username": "AgentBench", "allowed_mentions": map[string]any{"parse": []string{}}, "embeds": []any{map[string]any{"title": truncate(message.Title, 250), "description": truncate(message.Text, 2000), "color": map[string]int{"critical": 0xE5484D, "warning": 0xF5A524}[message.Severity], "timestamp": message.CreatedAt.UTC().Format(time.RFC3339)}}})
	case Slack:
		escape := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace
		return json.Marshal(map[string]any{"text": "*" + escape(truncate(message.Title, 250)) + "*\n" + escape(truncate(message.Text, 2000))})
	default:
		return json.Marshal(message)
	}
}

func truncate(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit-1]) + "…"
}

// Sign lets a generic receiver verify origin and freshness:
// v1 = HMAC-SHA256(secret, timestamp + "." + body).
func Sign(secret string, timestamp int64, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(strconv.FormatInt(timestamp, 10) + "."))
	mac.Write(body)
	return "t=" + strconv.FormatInt(timestamp, 10) + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// Send performs one attempt. Returned errors never contain the destination URL,
// because webhook URLs are credentials.
func (c *Client) Send(ctx context.Context, kind Kind, destination, secret string, message Message) (status int, err error) {
	parsed, err := ValidateURL(kind, destination)
	if err != nil {
		return 0, err
	}
	body, err := payload(kind, message)
	if err != nil {
		return 0, err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, parsed.String(), bytes.NewReader(body))
	if err != nil {
		return 0, errors.New("invalid destination")
	}
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("User-Agent", "AgentBench-Webhook/1")
	if kind == Generic {
		request.Header.Set("X-AgentBench-Delivery", message.ID)
		request.Header.Set("X-AgentBench-Signature", Sign(secret, time.Now().Unix(), body))
	}
	response, err := c.http.Do(request)
	if err != nil {
		if errors.Is(err, errBlockedAddress) {
			return 0, errBlockedAddress
		}
		var timeout net.Error
		if errors.As(err, &timeout) && timeout.Timeout() {
			return 0, errors.New("the destination timed out")
		}
		return 0, errors.New("the destination could not be reached")
	}
	defer response.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return response.StatusCode, fmt.Errorf("the destination answered with status %d", response.StatusCode)
	}
	return response.StatusCode, nil
}
