package middleware

import (
	"context"
	"crypto/rand"
	"errors"
	"net/url"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	identityclient "media_harness/crawler_proxy/biz/shared/client"
)

type ownerKey struct{}

// Owner is installed once by the chosen deployment's identity boundary.
func Owner(ctx context.Context) string { return ctx.Value(ownerKey{}).(string) }

type Authenticator interface {
	Authenticate(context.Context, string, string) (string, error)
}

func ServerAccess(auth Authenticator, publicOrigin string, storageEnabled bool) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		c.Response.Header.Set("X-Request-ID", rand.Text())
		if !strings.HasPrefix(string(c.Path()), "/v1/") {
			c.Next(ctx)
			return
		}
		origin := string(c.GetHeader("Origin"))
		parsed, _ := url.Parse(origin)
		method := string(c.Method())
		extension := parsed != nil && parsed.Scheme == "chrome-extension" && parsed.Host != ""
		upload := strings.HasPrefix(string(c.Path()), "/v1/credentials/")
		allowedMethod := "PUT"
		if string(c.Path()) == "/v1/me" {
			allowedMethod = "GET"
		}
		preflight := method == "OPTIONS" && string(c.GetHeader("Access-Control-Request-Method")) == allowedMethod
		if extension && (upload || string(c.Path()) == "/v1/me") && (method == allowedMethod || preflight) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", allowedMethod)
			c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
			if preflight {
				c.Status(204)
				c.Abort()
				return
			}
		} else if (origin != "" && origin != publicOrigin) || string(c.GetHeader("Sec-Fetch-Site")) == "cross-site" {
			abort(c, 403, "origin_denied")
			return
		}
		user, err := auth.Authenticate(ctx, string(c.GetHeader("Authorization")), string(c.GetHeader("Cookie")))
		if err != nil || user == "" {
			status, code := 503, "identity_unavailable"
			if errors.Is(err, identityclient.ErrIdentityRequired) {
				status, code = 401, "identity_required"
			}
			abort(c, status, code)
			return
		}
		if !storageEnabled {
			abort(c, 503, "storage_unavailable")
			return
		}
		c.Next(context.WithValue(ctx, ownerKey{}, user))
	}
}
