package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Alexandru2984/agentbench/internal/secretbox"
)

type Config struct {
	Environment            string
	Listen                 string
	DatabaseURL            string
	PublicURL              string
	CookieSecure           bool
	TrustedProxies         []string
	BootstrapEmail         string
	BootstrapPassword      string
	RetentionResourceDays  int
	RetentionEventDays     int
	RetentionAggregateDays int
	ResendAPIKey           string
	EmailFrom              string
	OpenCodeGoAPIKey       string
	EncryptionKey          string
	AllowedRepoRoots       []string
	LocalTelemetrySocket   string
	MaxDBConnections       int32
	RequestTimeout         time.Duration
}

func Load() (Config, error) {
	cfg := Config{
		Environment:            env("AGENTBENCH_ENV", "development"),
		Listen:                 env("AGENTBENCH_LISTEN", "127.0.0.1:18120"),
		DatabaseURL:            os.Getenv("AGENTBENCH_DATABASE_URL"),
		PublicURL:              env("AGENTBENCH_PUBLIC_URL", "http://127.0.0.1:18120"),
		CookieSecure:           os.Getenv("AGENTBENCH_COOKIE_SECURE") == "true",
		TrustedProxies:         split(env("AGENTBENCH_TRUSTED_PROXIES", "127.0.0.1")),
		BootstrapEmail:         strings.ToLower(strings.TrimSpace(os.Getenv("AGENTBENCH_BOOTSTRAP_EMAIL"))),
		BootstrapPassword:      os.Getenv("AGENTBENCH_BOOTSTRAP_PASSWORD"),
		RetentionResourceDays:  intEnv("AGENTBENCH_RETENTION_RESOURCE_DAYS", 7),
		RetentionEventDays:     intEnv("AGENTBENCH_RETENTION_EVENT_DAYS", 90),
		RetentionAggregateDays: intEnv("AGENTBENCH_RETENTION_AGGREGATE_DAYS", 400),
		ResendAPIKey:           os.Getenv("AGENTBENCH_RESEND_API_KEY"),
		EmailFrom:              os.Getenv("AGENTBENCH_EMAIL_FROM"),
		OpenCodeGoAPIKey:       os.Getenv("AGENTBENCH_OPENCODE_GO_API_KEY"),
		EncryptionKey:          strings.TrimSpace(os.Getenv("AGENTBENCH_ENCRYPTION_KEY")),
		AllowedRepoRoots:       split(os.Getenv("AGENTBENCH_ALLOWED_REPO_ROOTS")),
		LocalTelemetrySocket:   os.Getenv("AGENTBENCH_LOCAL_TELEMETRY_SOCKET"),
		MaxDBConnections:       32,
		RequestTimeout:         10 * time.Second,
	}
	if cfg.DatabaseURL == "" {
		return cfg, fmt.Errorf("AGENTBENCH_DATABASE_URL is required")
	}
	u, err := url.Parse(cfg.DatabaseURL)
	if err != nil || u.Scheme != "postgres" && u.Scheme != "postgresql" || u.Host == "" {
		return cfg, fmt.Errorf("AGENTBENCH_DATABASE_URL must be a valid PostgreSQL URL")
	}
	if _, _, err := net.SplitHostPort(cfg.Listen); err != nil {
		return cfg, fmt.Errorf("invalid AGENTBENCH_LISTEN: %w", err)
	}
	if cfg.Environment == "production" && !cfg.CookieSecure {
		return cfg, fmt.Errorf("AGENTBENCH_COOKIE_SECURE=true is required in production")
	}
	if cfg.BootstrapPassword != "" && len(cfg.BootstrapPassword) < 12 {
		return cfg, fmt.Errorf("bootstrap password must contain at least 12 characters")
	}
	if cfg.BootstrapPassword != "" && cfg.BootstrapEmail == "" {
		return cfg, fmt.Errorf("AGENTBENCH_BOOTSTRAP_EMAIL is required with a bootstrap password")
	}
	for name, days := range map[string]int{"resource": cfg.RetentionResourceDays, "event": cfg.RetentionEventDays, "aggregate": cfg.RetentionAggregateDays} {
		if days < 1 || days > 3650 {
			return cfg, fmt.Errorf("invalid %s retention: %d days", name, days)
		}
	}
	if _, err := secretbox.New(cfg.EncryptionKey); err != nil {
		return cfg, fmt.Errorf("invalid AGENTBENCH_ENCRYPTION_KEY: %w", err)
	}
	return cfg, nil
}

func env(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func split(value string) []string {
	var out []string
	for _, item := range strings.Split(value, ",") {
		if item = strings.TrimSpace(item); item != "" {
			out = append(out, item)
		}
	}
	return out
}

func intEnv(key string, fallback int) int {
	value, err := strconv.Atoi(os.Getenv(key))
	if err != nil {
		return fallback
	}
	return value
}
