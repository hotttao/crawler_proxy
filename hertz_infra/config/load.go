// Package config owns the startup boundary: YAML -> generated Config -> validation.
package config

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"gopkg.in/yaml.v3"
	configpb "media_harness/hertz_gen/config"
)

func Load(path string) (*configpb.Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	expanded := os.Expand(string(data), func(name string) string {
		key, fallback, _ := strings.Cut(name, ":-")
		if value := os.Getenv(key); value != "" {
			return value
		}
		return fallback
	})
	var values map[string]any
	if err := yaml.Unmarshal([]byte(expanded), &values); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	raw, err := json.Marshal(values)
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	cfg := new(configpb.Config)
	if err := protojson.Unmarshal(raw, cfg); err != nil {
		return nil, fmt.Errorf("decode config schema: %w", err)
	}
	if cfg.GetApp().GetName() == "" {
		return nil, fmt.Errorf("app.name is required")
	}
	if mode := cfg.GetDeployment().GetMode(); mode != "local" {
		return nil, fmt.Errorf("deployment.mode %q unavailable until identity integration is implemented", mode)
	}
	host, port, err := net.SplitHostPort(cfg.GetServer().GetAddress())
	if err != nil || port == "" {
		return nil, fmt.Errorf("server.address must be host:port")
	}
	ip := net.ParseIP(host)
	if host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("local mode requires a loopback listener")
	}
	return cfg, nil
}
