package config

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"

	configpb "media_harness/internal/hertz_gen/config"
)

// ValidateInfraIdentity keeps the startup and verifier trust requirements identical.
func ValidateInfraIdentity(issuer, jwksURL string) error {
	if !trustedURL(issuer) {
		return fmt.Errorf("identity.issuer must be an HTTPS URL or a loopback HTTP URL")
	}
	if !trustedURL(jwksURL) {
		return fmt.Errorf("identity.jwks_url must be an HTTPS URL or a loopback HTTP URL")
	}
	return nil
}

func trustedURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil || u.Hostname() == "" || u.User != nil || strings.ContainsAny(raw, "?#%\\ \r\n\t") ||
		strings.HasSuffix(u.Host, ":") || raw != u.String() {
		return false
	}
	if u.Port() != "" {
		port, err := strconv.ParseUint(u.Port(), 10, 16)
		if err != nil || port == 0 {
			return false
		}
	}
	return u.Scheme == "https" || u.Scheme == "http" && (u.Hostname() == "localhost" || net.ParseIP(u.Hostname()).IsLoopback())
}

func validateInfra(cfg *configpb.Config) error {
	identity := cfg.GetIdentity()
	if identity.GetBaseUrl() != "" || identity.GetDialAddress() != "" {
		return fmt.Errorf("infra mode cannot use media_agent identity settings")
	}
	if err := ValidateInfraIdentity(identity.GetIssuer(), identity.GetJwksUrl()); err != nil {
		return err
	}
	db := cfg.GetDatabase()
	if !db.GetEnabled() || db.GetMigrateOnStart() {
		return fmt.Errorf("infra mode requires database.enabled and forbids database.migrate_on_start")
	}
	if strings.TrimSpace(db.GetDsn()) == "" {
		return fmt.Errorf("infra mode requires database.dsn")
	}
	if strings.TrimSpace(cfg.GetCredential().GetKeyFile()) == "" {
		return fmt.Errorf("infra mode requires credential.key_file")
	}
	if strings.TrimSpace(cfg.GetEngine().GetDataDir()) == "" {
		return fmt.Errorf("infra mode requires engine.data_dir")
	}
	return nil
}
