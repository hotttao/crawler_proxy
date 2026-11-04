package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestStartupConfigurationBoundary(t *testing.T) {
	t.Setenv("DEPLOYMENT_MODE", "")
	t.Setenv("SERVER_ADDR", "")
	path := filepath.Join(t.TempDir(), "local.yaml")
	source := "app:\n  name: crawler-proxy\nserver:\n  address: ${SERVER_ADDR:-127.0.0.1:8020}\ndeployment:\n  mode: ${DEPLOYMENT_MODE:-local}\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.GetServer().GetAddress() != "127.0.0.1:8020" || cfg.GetDeployment().GetMode() != "local" {
		t.Fatalf("defaults: %v %v", cfg, err)
	}
	t.Setenv("SERVER_ADDR", "127.0.0.1:9020")
	cfg, err = Load(path)
	if err != nil || cfg.GetServer().GetAddress() != "127.0.0.1:9020" {
		t.Fatalf("override: %v %v", cfg, err)
	}
	t.Setenv("DEPLOYMENT_MODE", "media_agent")
	if _, err := Load(path); err == nil {
		t.Fatal("integrated mode accepted without identity support")
	}
	t.Setenv("DEPLOYMENT_MODE", "local")
	t.Setenv("SERVER_ADDR", "0.0.0.0:8020")
	if _, err := Load(path); err == nil {
		t.Fatal("public local listener accepted")
	}
	t.Setenv("SERVER_ADDR", "")
	if err := os.WriteFile(path, []byte(strings.Replace(source, "address:", "addres:", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("unknown configuration field silently accepted")
	}
}

func TestEnabledDatabaseRequiresConnectionAndKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "local.yaml")
	source := "app:\n  name: proxy\nserver:\n  address: 127.0.0.1:8020\ndeployment:\n  mode: local\ndatabase:\n  enabled: true\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("enabled database without DSN accepted")
	}
	source += "  dsn: postgres://example.invalid/db\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("database without key path accepted")
	}
}

func TestServerModeRequiresIdentityAndPublicOrigin(t *testing.T) {
	path := filepath.Join(t.TempDir(), "server.yaml")
	source := "app:\n  name: proxy-server\nserver:\n  address: 0.0.0.0:8021\n  public_origin: http://127.0.0.1:8021\ndeployment:\n  mode: media_agent\ndatabase:\n  enabled: true\n  dsn: postgres://example.invalid/db\ncredential:\n  key_file: key\nidentity:\n  base_url: http://mini-001.local:18080\n"
	if err := os.WriteFile(path, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("server config rejected: %v", err)
	}
	if err := os.WriteFile(path, []byte(strings.Replace(source, "http://mini-001.local:18080", "", 1)), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("server mode accepted without identity source")
	}
}
