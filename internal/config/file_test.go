package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestParseServerJSONConfig(t *testing.T) {
	t.Setenv("CONFIG", "")
	t.Setenv("ADDRESS", "env:8080")
	t.Setenv("STORE_INTERVAL", "")
	t.Setenv("STORE_FILE", "")
	t.Setenv("FILE_STORAGE_PATH", "")
	t.Setenv("RESTORE", "")
	t.Setenv("DATABASE_DSN", "")
	t.Setenv("CRYPTO_KEY", "")
	t.Setenv("KEY", "")
	t.Setenv("AUDIT_FILE", "")
	t.Setenv("AUDIT_URL", "")
	t.Setenv("TRUSTED_SUBNET", "")

	path := filepath.Join(t.TempDir(), "server.json")
	if err := os.WriteFile(path, []byte(`{
		"address": "file:8080",
		"store_interval": "500ms",
		"store_file": "metrics.json",
		"restore": false,
		"database_dsn": "postgres://file",
		"crypto_key": "private.pem",
		"key": "signature",
		"audit_file": "audit.jsonl",
		"audit_url": "http://localhost/audit",
		"trusted_subnet": "192.0.2.0/24"
	}`), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := ParseConfig[ServerConfig]([]string{"-config", path, "-a", "flag:8080", "-d="})
	want := ServerConfig{
		Address: "env:8080", StoreInterval: 500 * time.Millisecond, FileStoragePath: "metrics.json",
		CryptoKey: "private.pem", Key: "signature", AuditFile: "audit.jsonl", AuditURL: "http://localhost/audit",
		TrustedSubnet: "192.0.2.0/24",
	}
	if err != nil || cfg != want {
		t.Fatalf("config = %+v, error = %v, want %+v", cfg, err, want)
	}

	t.Setenv("STORE_FILE", "env.json")
	cfg, err = ParseConfig[ServerConfig]([]string{"-c", path, "-f", "flag.json", "-i", "0", "-t", "198.51.100.0/24"})
	if err != nil || cfg.FileStoragePath != "env.json" || cfg.StoreInterval != 0 || cfg.TrustedSubnet != "198.51.100.0/24" {
		t.Fatalf("config = %+v, error = %v", cfg, err)
	}

	t.Setenv("TRUSTED_SUBNET", "2001:db8::/32")
	cfg, err = ParseConfig[ServerConfig]([]string{"-c", path, "-t", "198.51.100.0/24"})
	if err != nil || cfg.TrustedSubnet != "2001:db8::/32" {
		t.Fatalf("trusted subnet = %q, error = %v, want 2001:db8::/32", cfg.TrustedSubnet, err)
	}
}

func TestParseAgentJSONConfig(t *testing.T) {
	t.Setenv("ADDRESS", "")
	t.Setenv("REPORT_INTERVAL", "")
	t.Setenv("POLL_INTERVAL", "")
	t.Setenv("CRYPTO_KEY", "")
	t.Setenv("KEY", "")
	t.Setenv("RATE_LIMIT", "")

	path := filepath.Join(t.TempDir(), "agent.json")
	if err := os.WriteFile(path, []byte(`{
		"address":"file:8080", "report_interval":"1s", "poll_interval":2,
		"crypto_key":"public.pem", "key":"signature", "rate_limit":3
	}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CONFIG", path)
	cfg, err := ParseConfig[AgentConfig]([]string{"-c", "missing.json", "-p", "250ms"})
	want := AgentConfig{
		ServerAddress: "file:8080", ReportInterval: time.Second, PollInterval: 250 * time.Millisecond,
		CryptoKey: "public.pem", Key: "signature", RateLimit: 3,
	}
	if err != nil || cfg != want {
		t.Fatalf("config = %+v, error = %v, want %+v", cfg, err, want)
	}

	if err := os.WriteFile(path, []byte(`{"poll_interval":"invalid"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseConfig[AgentConfig](nil); err == nil {
		t.Fatal("invalid duration from JSON accepted")
	}

	t.Setenv("POLL_INTERVAL", "1s")
	t.Setenv("RATE_LIMIT", "08")
	for _, args := range [][]string{nil, {"-p", "invalid"}} {
		cfg, err := ParseConfig[AgentConfig](args)
		if err != nil || cfg.PollInterval != time.Second || cfg.RateLimit != 8 {
			t.Fatalf("args %v: poll_interval = %v, rate_limit = %d, error = %v, want 1s and 8 from environment",
				args, cfg.PollInterval, cfg.RateLimit, err)
		}
	}
}
