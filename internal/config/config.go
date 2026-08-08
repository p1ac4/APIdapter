package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	DefaultListenAddress = "127.0.0.1:48765"
	DefaultUpstreamURL   = "https://api.deepseek.com/chat/completions"
	DefaultStateTTL      = 30 * time.Minute
	DefaultStateEntries  = 256
	DefaultStateBytes    = 32 << 20
)

type Config struct {
	Listen      string
	UpstreamURL string
	State       StateConfig
}

type StateConfig struct {
	TTL        time.Duration
	MaxEntries int
	MaxBytes   int64
}

type fileConfig struct {
	Listen      *string          `json:"listen"`
	UpstreamURL *string          `json:"upstream_url"`
	State       *fileStateConfig `json:"state"`
}

type fileStateConfig struct {
	TTL        *string `json:"ttl"`
	MaxEntries *int    `json:"max_entries"`
	MaxBytes   *int64  `json:"max_bytes"`
}

func Default() Config {
	return Config{
		Listen:      DefaultListenAddress,
		UpstreamURL: DefaultUpstreamURL,
		State: StateConfig{
			TTL:        DefaultStateTTL,
			MaxEntries: DefaultStateEntries,
			MaxBytes:   DefaultStateBytes,
		},
	}
}

func Load(path string) (Config, error) {
	cfg := Default()
	if strings.TrimSpace(path) == "" {
		return cfg, cfg.Validate()
	}

	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config: %w", err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	var raw fileConfig
	if err := decoder.Decode(&raw); err != nil {
		return Config{}, fmt.Errorf("decode config: %w", err)
	}
	if err := ensureEOF(decoder); err != nil {
		return Config{}, err
	}

	if raw.Listen != nil {
		cfg.Listen = strings.TrimSpace(*raw.Listen)
	}
	if raw.UpstreamURL != nil {
		cfg.UpstreamURL = strings.TrimSpace(*raw.UpstreamURL)
	}
	if raw.State != nil {
		if raw.State.TTL != nil {
			ttl, err := time.ParseDuration(strings.TrimSpace(*raw.State.TTL))
			if err != nil {
				return Config{}, fmt.Errorf("state.ttl: %w", err)
			}
			cfg.State.TTL = ttl
		}
		if raw.State.MaxEntries != nil {
			cfg.State.MaxEntries = *raw.State.MaxEntries
		}
		if raw.State.MaxBytes != nil {
			cfg.State.MaxBytes = *raw.State.MaxBytes
		}
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

func ensureEOF(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); errors.Is(err, io.EOF) {
		return nil
	} else if err != nil {
		return fmt.Errorf("decode config: %w", err)
	}
	return errors.New("decode config: multiple JSON values are not allowed")
}

func (c Config) Validate() error {
	host, _, err := net.SplitHostPort(c.Listen)
	if err != nil {
		return fmt.Errorf("listen: %w", err)
	}
	if !isLoopbackHost(host) {
		return errors.New("listen: v0.1.0 only permits loopback addresses")
	}

	upstream, err := url.Parse(c.UpstreamURL)
	if err != nil {
		return fmt.Errorf("upstream_url: %w", err)
	}
	if upstream.Scheme != "https" || upstream.Hostname() != "api.deepseek.com" || upstream.Port() != "" || upstream.Path != "/chat/completions" || upstream.RawQuery != "" || upstream.Fragment != "" {
		return errors.New("upstream_url: v0.1.0 only supports https://api.deepseek.com/chat/completions")
	}
	if c.State.TTL <= 0 {
		return errors.New("state.ttl must be greater than zero")
	}
	if c.State.MaxEntries <= 0 {
		return errors.New("state.max_entries must be greater than zero")
	}
	if c.State.MaxBytes <= 0 {
		return errors.New("state.max_bytes must be greater than zero")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
