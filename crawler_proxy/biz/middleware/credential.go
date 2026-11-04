package middleware

import (
	"context"
	"crypto/rand"
	"net/url"
	"strings"

	"github.com/cloudwego/hertz/pkg/app"
	d "media_harness/crawler_proxy/biz/domain/credential"
	svc "media_harness/crawler_proxy/biz/service/credential"
)

// LocalAccess checks browser request origins; local mode has one fixed owner,
// no device authentication. Browser extensions may upload but not administer.
func LocalAccess(credentials *svc.Service, address string) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		c.Response.Header.Set("X-Request-ID", rand.Text())
		path := string(c.Path())
		if !strings.HasPrefix(path, "/v1/") {
			c.Next(ctx)
			return
		}
		origin := string(c.GetHeader("Origin"))
		parsed, _ := url.Parse(origin)
		method := string(c.Method())
		extensionOrigin := parsed != nil && parsed.Scheme == "chrome-extension" && parsed.Host != ""
		uploadPath := strings.HasPrefix(path, "/v1/credentials/")
		preflight := method == "OPTIONS" && string(c.GetHeader("Access-Control-Request-Method")) == "PUT"
		extensionUpload := extensionOrigin && uploadPath && (method == "PUT" || preflight)
		if extensionUpload {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "PUT")
			c.Header("Access-Control-Allow-Headers", "Content-Type")
			c.Header("Access-Control-Expose-Headers", "X-Request-ID")
			if preflight {
				c.Status(204)
				c.Abort()
				return
			}
		}
		if credentials == nil {
			abort(c, 503, "storage_unavailable")
			return
		}
		if !extensionUpload && ((origin != "" && origin != "http://"+address) || string(c.GetHeader("Sec-Fetch-Site")) == "cross-site") {
			abort(c, 403, "local_request_required")
			return
		}
		c.Next(context.WithValue(ctx, ownerKey{}, d.LocalOwner))
	}
}
func abort(c *app.RequestContext, status int, code string) {
	c.JSON(status, map[string]string{"code": code, "message": code, "request_id": string(c.Response.Header.Peek("X-Request-ID"))})
	c.Abort()
}
