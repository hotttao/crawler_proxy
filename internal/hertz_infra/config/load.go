// Package config owns the startup boundary: YAML -> generated Config -> validation.
package config

import (
	"encoding/json"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"google.golang.org/protobuf/encoding/protojson"
	"gopkg.in/yaml.v3"
	configpb "media_harness/internal/hertz_gen/config"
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
	mode := cfg.GetDeployment().GetMode()
	if mode != "local" && mode != "media_agent" && mode != "infra" {
		return nil, fmt.Errorf("unknown deployment.mode %q", mode)
	}
	// A legacy deployment file must never supply defaults for Infra, or vice versa.
	if override := os.Getenv("DEPLOYMENT_MODE"); override != "" && override != mode && (override == "infra" || mode == "infra") {
		return nil, fmt.Errorf("DEPLOYMENT_MODE conflicts with deployment.mode")
	}
	host, port, err := net.SplitHostPort(cfg.GetServer().GetAddress())
	if err != nil || port == "" {
		return nil, fmt.Errorf("server.address must be host:port")
	}
	ip := net.ParseIP(host)
	if mode == "local" && host != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return nil, fmt.Errorf("local mode requires a loopback listener")
	}
	if mode != "infra" && (cfg.Deployment.Manage || cfg.Deployment.Execute || cfg.Deployment.Bridge) {
		return nil, fmt.Errorf("management, execution and bridge switches require infra mode")
	}
	if mode == "infra" {
		if cfg.Deployment.Execute && !cfg.Deployment.Manage {
			return nil, fmt.Errorf("infra execution requires management")
		}
		if err := validateInfra(cfg); err != nil {
			return nil, err
		}
		return cfg, nil
	}
	if cfg.GetIdentity().GetIssuer() != "" || cfg.GetIdentity().GetJwksUrl() != "" {
		return nil, fmt.Errorf("identity.issuer and identity.jwks_url require infra mode")
	}
	if cfg.GetDatabase().GetEnabled() {
		if cfg.GetDatabase().GetDsn() == "" {
			return nil, fmt.Errorf("database.dsn is required when enabled")
		}
		if cfg.GetCredential().GetKeyFile() == "" {
			return nil, fmt.Errorf("credential.key_file is required when database is enabled")
		}
	}
	if mode == "media_agent" {
		if address := cfg.GetIdentity().GetDialAddress(); address != "" {
			host, port, err := net.SplitHostPort(address)
			if err != nil || host == "" || port == "" {
				return nil, fmt.Errorf("identity.dial_address must be host:port")
			}
		}
		if !cfg.GetDatabase().GetEnabled() {
			return nil, fmt.Errorf("server mode requires database.enabled")
		}
		for name, value := range map[string]string{"identity.base_url": cfg.GetIdentity().GetBaseUrl(), "server.public_origin": cfg.GetServer().GetPublicOrigin()} {
			parsed, err := url.Parse(value)
			if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") {
				return nil, fmt.Errorf("%s must be an HTTP(S) origin", name)
			}
		}
	}
	return cfg, nil
}
