package config

import "testing"

func TestProductionRequiresSecureCookies(t *testing.T) {
	t.Setenv("AGENTBENCH_ENV", "production")
	t.Setenv("AGENTBENCH_DATABASE_URL", "postgres://agentbench@localhost/agentbench")
	t.Setenv("AGENTBENCH_COOKIE_SECURE", "false")
	if _, err := Load(); err == nil {
		t.Fatal("expected insecure production configuration to fail")
	}
}

func TestDefaults(t *testing.T) {
	t.Setenv("AGENTBENCH_DATABASE_URL", "postgres://agentbench@localhost/agentbench")
	t.Setenv("AGENTBENCH_COOKIE_SECURE", "false")
	t.Setenv("AGENTBENCH_ENV", "development")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.MaxDBConnections != 32 || cfg.RetentionResourceDays != 7 {
		t.Fatalf("unexpected defaults: %+v", cfg)
	}
}
