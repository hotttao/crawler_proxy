// Package infragrant verifies Infra service credentials for media-crawler.
// Handlers must separately authorize the selected operation and resource.
package infragrant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"regexp"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"media_harness/internal/hertz_infra/config"
)

const (
	audience         = "service:media-crawler"
	ListSiteStatuses = "list_crawl_site_statuses"
	GetSiteReceipt   = "get_crawl_site_receipt"
)

var (
	ErrUnavailable = errors.New("Infra signing keys unavailable")
	ErrForbidden   = errors.New("Infra source not authorized for this route")
	errInvalid     = errors.New("invalid Infra service credential")
	bodyDigest     = regexp.MustCompile(`^[0-9a-f]{64}$`)
	operationName  = regexp.MustCompile(`^[a-z][a-z0-9_.-]{0,127}$`)
)

type Claims struct {
	jwt.RegisteredClaims
	Purpose        string   `json:"purpose"`
	Source         string   `json:"source"`
	Actor          string   `json:"actor"`
	WorkspaceID    string   `json:"workspace_id"`
	BrowserID      string   `json:"browser_id"`
	BindingVersion int64    `json:"binding_version"`
	BodySHA256     string   `json:"body_sha256"`
	ManagedAgent   string   `json:"managed_agent"`
	SessionID      string   `json:"session_id"`
	ClientID       string   `json:"client_id"`
	Method         string   `json:"method"`
	Path           string   `json:"path"`
	Operations     []string `json:"operations"`
	PolicyRevision string   `json:"policy_revision"`
	CorrelationID  string   `json:"correlation_id"`
}

type Verifier struct {
	issuer string
	keys   keySet
}

func New(issuer, jwksURL string) (*Verifier, error) {
	if err := config.ValidateInfraIdentity(issuer, jwksURL); err != nil {
		return nil, err
	}
	return &Verifier{issuer: issuer, keys: keySet{endpoint: jwksURL}}, nil
}

func identifier(s string) bool {
	return len(s) > 0 && len(s) <= 128 && strings.IndexFunc(s, func(r rune) bool { return r < 33 || r > 126 }) == -1
}

func (c *Claims) matches(issuer, method, path string) bool {
	if c.Issuer != issuer || c.Purpose != "service" || len(c.Audience) != 1 || c.Audience[0] != audience ||
		c.Method != method || c.Path != path || !identifier(c.Subject) || !identifier(c.ID) ||
		!identifier(c.CorrelationID) || !identifier(c.PolicyRevision) || c.IssuedAt == nil || c.ExpiresAt == nil ||
		!c.ExpiresAt.After(c.IssuedAt.Time) || c.ExpiresAt.Sub(c.IssuedAt.Time) > time.Minute ||
		len(c.Operations) == 0 || len(c.Operations) > 256 {
		return false
	}
	seen := make(map[string]bool, len(c.Operations))
	for _, name := range c.Operations {
		if !operationName.MatchString(name) || seen[name] {
			return false
		}
		seen[name] = true
	}
	return true
}

func (c *Claims) authorizeSource() error {
	if c.Source != "bridge" && (c.BrowserID != "" || c.BindingVersion != 0 || c.BodySHA256 != "") {
		return errInvalid
	}
	if c.ManagedAgent != "" && (c.Source != "agent" || !identifier(c.ManagedAgent) || c.SessionID == "") {
		return errInvalid
	}
	switch c.Source {
	case "bridge":
		if !c.ValidBridgeScope() {
			return errInvalid
		}
		if c.Method == "POST" && c.Path == "/v1/catalog" && c.BridgeOperation() {
			return nil
		}
	case "agent":
		if c.Actor != "agent_gateway" || !identifier(c.WorkspaceID) || c.ClientID != "" ||
			c.SessionID != "" && !identifier(c.SessionID) {
			return errInvalid
		}
		if c.Method == "POST" && c.Path == "/mcp" {
			return nil
		}
	case "panel":
		if c.Actor != "control_plane" || !identifier(c.WorkspaceID) || c.ClientID != "" || c.SessionID != "" {
			return errInvalid
		}
		if c.Method == "GET" && c.Path == "/v1/me" || c.Method == "POST" && c.Path == "/v1/catalog" {
			return nil
		}
	}
	return ErrForbidden
}

// Verify accepts the full Authorization header and exact upstream route.
func (v *Verifier) Verify(ctx context.Context, authorization, method, path string) (*Claims, error) {
	scheme, raw, ok := strings.Cut(authorization, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || len(raw) > 16<<10 || strings.ContainsAny(raw, " \r\n\t") {
		return nil, errInvalid
	}
	claims := new(Claims)
	token, err := jwt.ParseWithClaims(raw, claims, func(t *jwt.Token) (any, error) {
		kid, _ := t.Header["kid"].(string)
		// Unverified fields may reject a request or select a cached key, never a URL.
		if !identifier(kid) || t.Header["crit"] != nil || !claims.matches(v.issuer, method, path) {
			return nil, errInvalid
		}
		return v.keys.lookup(ctx, kid)
	}, jwt.WithValidMethods([]string{"ES256"}), jwt.WithStrictDecoding(), jwt.WithIssuer(v.issuer),
		jwt.WithAudience(audience), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if errors.Is(err, ErrUnavailable) {
		return nil, ErrUnavailable
	}
	if err != nil || !token.Valid {
		return nil, errInvalid
	}
	if err := claims.authorizeSource(); err != nil {
		return nil, err
	}
	return claims, nil
}

// ValidBridgeScope checks signed scope before any arguments are considered.
func (c *Claims) ValidBridgeScope() bool {
	if c.Actor != "control_plane" || !identifier(c.WorkspaceID) || c.ClientID != "" || c.SessionID != "" || c.ManagedAgent != "" {
		return false
	}
	browser, err := uuid.Parse(c.BrowserID)
	return err == nil && len(c.BrowserID) == 36 && browser != uuid.Nil && c.BindingVersion > 0 && bodyDigest.MatchString(c.BodySHA256)
}

// MatchesBody binds a bridge credential to the exact bytes sent by the
// extension. Decode the application protocol only after this check succeeds.
func (c *Claims) MatchesBody(body []byte) bool {
	sum := sha256.Sum256(body)
	return c.BodySHA256 == hex.EncodeToString(sum[:])
}

func (c *Claims) BridgeOperation() bool {
	return len(c.Operations) == 1 && (c.Operations[0] == ListSiteStatuses || c.Operations[0] == GetSiteReceipt)
}
