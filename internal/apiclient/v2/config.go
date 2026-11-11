package v2

import (
	"bytes"
	"fmt"
	"net/url"
	"os"
	"time"

	"gopkg.in/yaml.v3"
)

// Config contains only client transport settings, without server credentials.
type Config struct {
	BaseURL string `yaml:"base_url"`
	Timeout string `yaml:"timeout"`
}

func LoadConfig(path string) (Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Config{}, fmt.Errorf("read client config: %w", err)
	}
	var cfg Config
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err = dec.Decode(&cfg); err != nil {
		return Config{}, fmt.Errorf("decode client config: %w", err)
	}
	if override := os.Getenv("MARKETPLACE_API_URL"); override != "" {
		cfg.BaseURL = override
	}
	if cfg.Timeout == "" {
		cfg.Timeout = "15s"
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return Config{}, fmt.Errorf("base_url must be an HTTP(S) URL without credentials, query or fragment")
	}
	if _, err = cfg.TimeoutDuration(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}
func (c Config) TimeoutDuration() (time.Duration, error) {
	d, err := time.ParseDuration(c.Timeout)
	if err != nil || d <= 0 {
		return 0, fmt.Errorf("timeout must be a positive duration")
	}
	return d, nil
}
