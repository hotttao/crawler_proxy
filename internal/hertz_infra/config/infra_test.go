package config

import (
	"testing"

	configpb "media_harness/internal/hertz_gen/config"
)

const confDir = "../../../crawler_proxy/conf/"

func setInfraEnv(t *testing.T) map[string]string {
	t.Helper()
	required := map[string]string{
		"CRAWLER_INFRA_ISSUER":   "https://infra.example.invalid",
		"CRAWLER_INFRA_JWKS_URL": "https://infra.example.invalid/.well-known/jwks.json",
		"DATABASE_URL":           "postgres://db.example.invalid/infra_test",
		"COOKIE_KEY_FILE":        "/private/infra.key",
		"CRAWLER_DATA":           "/private/infra-jobs",
	}
	for key, value := range required {
		t.Setenv(key, value)
	}
	t.Setenv("SERVER_ADDR", "")
	t.Setenv("CRAWLER_INFRA_MANAGE", "")
	t.Setenv("CRAWLER_INFRA_EXECUTE", "")
	t.Setenv("CRAWLER_INFRA_BRIDGE", "")
	return required
}

func TestInfraDeploymentFiles(t *testing.T) {
	required := setInfraEnv(t)
	t.Setenv("DEPLOYMENT_MODE", "")
	t.Setenv("MEDIA_AGENT_URL", "")
	t.Setenv("MEDIA_AGENT_DIAL_ADDRESS", "")
	t.Setenv("PUBLIC_ORIGIN", "")

	for _, tc := range []struct{ file, mode, address string }{
		{"local.yaml", "local", "127.0.0.1:8020"},
		{"server.yaml", "media_agent", "127.0.0.1:8021"},
		{"infra.yaml", "infra", "127.0.0.1:8023"},
	} {
		cfg, err := Load(confDir + tc.file)
		if err != nil {
			t.Fatalf("%s: %v", tc.file, err)
		}
		if cfg.GetDeployment().GetMode() != tc.mode || cfg.GetServer().GetAddress() != tc.address {
			t.Errorf("%s: unexpected default mode or listener", tc.file)
		}
	}

	const path = confDir + "infra.yaml"
	t.Setenv("DEPLOYMENT_MODE", "infra")
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if id := cfg.GetIdentity(); id.GetIssuer() != required["CRAWLER_INFRA_ISSUER"] || id.GetJwksUrl() != required["CRAWLER_INFRA_JWKS_URL"] {
		t.Error("unexpected Infra identity settings")
	}
	if db := cfg.GetDatabase(); !db.GetEnabled() || db.GetMigrateOnStart() || db.GetDsn() != required["DATABASE_URL"] ||
		cfg.GetCredential().GetKeyFile() != required["COOKIE_KEY_FILE"] || cfg.GetEngine().GetDataDir() != required["CRAWLER_DATA"] {
		t.Error("unexpected Infra storage settings")
	}
	for key := range required {
		t.Run("missing_"+key, func(t *testing.T) {
			t.Setenv(key, "")
			if _, err := Load(path); err == nil {
				t.Fatalf("accepted missing %s", key)
			}
		})
	}
	for _, file := range []string{"local.yaml", "server.yaml"} {
		if _, err := Load(confDir + file); err == nil {
			t.Errorf("%s accepted DEPLOYMENT_MODE=infra", file)
		}
	}
	for _, mode := range []string{"media_agent", "local"} {
		t.Setenv("DEPLOYMENT_MODE", mode)
		if _, err := Load(path); err == nil {
			t.Errorf("infra.yaml accepted DEPLOYMENT_MODE=%s", mode)
		}
	}
}

func TestInfraRejectsUnsafeOverrides(t *testing.T) {
	setInfraEnv(t)
	t.Setenv("DEPLOYMENT_MODE", "infra")
	for name, change := range map[string]func(*configpb.Config){
		"database disabled":        func(c *configpb.Config) { c.Database.Enabled = false },
		"auto-migration":           func(c *configpb.Config) { c.Database.MigrateOnStart = true },
		"media_agent URL":          func(c *configpb.Config) { c.Identity.BaseUrl = "https://legacy.example.invalid" },
		"media_agent dial address": func(c *configpb.Config) { c.Identity.DialAddress = "127.0.0.1:18080" },
	} {
		cfg, err := Load(confDir + "infra.yaml")
		if err != nil {
			t.Fatal(err)
		}
		change(cfg)
		if err := validateInfra(cfg); err == nil {
			t.Errorf("accepted %s", name)
		}
	}
}

func TestValidateInfraIdentity(t *testing.T) {
	const issuer = "https://infra.example.invalid"
	for _, v := range []string{issuer, "http://127.0.0.1:8080", "http://[::1]", "http://localhost:80"} {
		if err := ValidateInfraIdentity(v, v+"/.well-known/jwks.json"); err != nil {
			t.Errorf("rejected %s: %v", v, err)
		}
	}
	for _, v := range []string{
		"", "relative", "https://", "file:///keys", "http://infra.example.invalid", "http://localhost.example.invalid",
		"https://name@infra.example.invalid", issuer + "?", issuer + "#", issuer + "/%41", issuer + "/a\\b",
		issuer + "/a b", issuer + ":", issuer + ":bad", issuer + ":0", issuer + ":65536",
	} {
		if ValidateInfraIdentity(issuer, v) == nil || ValidateInfraIdentity(v, issuer+"/keys") == nil {
			t.Errorf("accepted %q", v)
		}
	}
}

func TestWriteSwitches(t *testing.T) {
	setInfraEnv(t)
	t.Setenv("DEPLOYMENT_MODE", "infra")
	const file = confDir + "infra.yaml"
	if cfg, err := Load(file); err != nil || cfg.Deployment.Manage || cfg.Deployment.Execute {
		t.Fatal("default must be read-only")
	}
	t.Setenv("CRAWLER_INFRA_EXECUTE", "true")
	if _, err := Load(file); err == nil {
		t.Fatal("cannot execute without revoke and cancel")
	}
	t.Setenv("CRAWLER_INFRA_MANAGE", "true")
	if cfg, err := Load(file); err != nil || !cfg.Deployment.Manage || !cfg.Deployment.Execute {
		t.Fatal("switches not loaded")
	}
}

func TestBridgeReadOptIn(t *testing.T) {
	setInfraEnv(t)
	t.Setenv("DEPLOYMENT_MODE", "infra")
	for _, on := range []bool{false, true} {
		if on {
			t.Setenv("CRAWLER_INFRA_BRIDGE", "true")
		}
		cfg, err := Load(confDir + "infra.yaml")
		if err != nil || cfg.Deployment.Bridge != on || cfg.Deployment.Manage || cfg.Deployment.Execute {
			t.Fatal("invalid read switch", err)
		}
	}
}
