package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadDefaults(t *testing.T) {
	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != DefaultListenAddress || cfg.UpstreamURL != DefaultUpstreamURL {
		t.Fatalf("unexpected defaults: %#v", cfg)
	}
	if cfg.State.TTL != DefaultStateTTL || cfg.State.MaxEntries != DefaultStateEntries || cfg.State.MaxBytes != DefaultStateBytes {
		t.Fatalf("unexpected state defaults: %#v", cfg.State)
	}
}

func TestLoadOverridesAndRejectsUnknownFields(t *testing.T) {
	path := writeConfig(t, `{
  "listen": "[::1]:49000",
  "state": {"ttl": "45m", "max_entries": 12, "max_bytes": 4096}
}`)
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Listen != "[::1]:49000" || cfg.State.TTL != 45*time.Minute || cfg.State.MaxEntries != 12 || cfg.State.MaxBytes != 4096 {
		t.Fatalf("unexpected config: %#v", cfg)
	}

	_, err = Load(writeConfig(t, `{"unknown": true}`))
	if err == nil || !strings.Contains(err.Error(), "unknown field") {
		t.Fatalf("expected unknown field error, got %v", err)
	}
}

func TestValidateRestrictsNetworkBoundary(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Config)
	}{
		{name: "non-loopback listen", mutate: func(c *Config) { c.Listen = "0.0.0.0:48765" }},
		{name: "non-https upstream", mutate: func(c *Config) { c.UpstreamURL = "http://api.deepseek.com/chat/completions" }},
		{name: "other upstream", mutate: func(c *Config) { c.UpstreamURL = "https://example.com/chat/completions" }},
		{name: "other path", mutate: func(c *Config) { c.UpstreamURL = "https://api.deepseek.com/v1/chat/completions" }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := Default()
			test.mutate(&cfg)
			if err := cfg.Validate(); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}
