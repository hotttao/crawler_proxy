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
