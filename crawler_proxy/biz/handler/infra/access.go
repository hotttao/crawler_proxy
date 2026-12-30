// Package infra exposes the platform-authenticated panel and MCP APIs.
package infra

import (
	"context"
	"crypto/rand"
	"errors"
	"log"
	"slices"

	"github.com/cloudwego/hertz/pkg/app"

	"media_harness/crawler_proxy/biz/shared/infragrant"
	credential "media_harness/internal/hertz_gen/model/crawler_proxy/credential"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

type Authenticator interface {
	Verify(ctx context.Context, authorization, method, path string) (*infragrant.Claims, error)
}

type panelKey struct{}
type request struct {
	claims *infragrant.Claims
	Services
	operation string
}

func fail(c *app.RequestContext, status int, code, correlation string) {
	c.Abort()
	c.JSON(status, &pb.CatalogResponse{
		Error:         &pb.CatalogError{Code: code, Retryable: status == 503},
		CorrelationId: correlation,
	})
}

func Health(_ context.Context, c *app.RequestContext) {
	c.JSON(200, map[string]string{"status": "ok"})
}

// Access binds the verified route grant and application services to this request.
// All other routes are absent in Infra mode. Don't use a normalized alias or
// a caller-supplied workspace header to establish authorization.
func Access(auth Authenticator, services Services) app.HandlerFunc {
	return func(ctx context.Context, c *app.RequestContext) {
		path := string(c.Path())
		if path != "/v1/me" && path != "/v1/catalog" && path != "/mcp" {
			c.Next(ctx)
			return
		}
		c.Header("Cache-Control", "no-store")
		rid := rand.Text()
		if string(c.Request.Header.RequestURI()) != path || len(c.Request.Header.PeekAll("Authorization")) != 1 {
			fail(c, 401, "invalid_credential", rid)
			return
		}
		claims, err := auth.Verify(ctx, string(c.GetHeader("Authorization")), string(c.Method()), path)
		switch {
		case errors.Is(err, infragrant.ErrUnavailable):
			fail(c, 503, "identity_unavailable", rid)
		case errors.Is(err, infragrant.ErrForbidden):
			fail(c, 403, "forbidden", rid)
		case err != nil || claims == nil || claims.Subject == "":
			fail(c, 401, "invalid_credential", rid)
		case claims.WorkspaceID == "" || !services.permits(claims, string(c.Method()), path):
			fail(c, 403, "forbidden", claims.CorrelationID)
		default:
			r := &request{claims: claims, Services: services}
			c.Next(context.WithValue(ctx, panelKey{}, r))
			log.Printf("correlation_id=%q policy_revision=%q operation=%q status=%d", claims.CorrelationID, claims.PolicyRevision, r.operation, c.Response.StatusCode())
		}
	}
}

func Identity(ctx context.Context, c *app.RequestContext) {
	r, ok := ctx.Value(panelKey{}).(*request)
	if !ok {
		fail(c, 401, "invalid_credential", rand.Text())
		return
	}
	if !slices.Contains(r.claims.Operations, "session.read") {
		fail(c, 403, "forbidden", r.claims.CorrelationID)
		return
	}
	r.operation = "session.read"
	ops := []string{"session.read"}
	for _, op := range r.claims.Operations {
		if r.supports(op) && (op != submitJobs || r.Tasks.Ready()) {
			ops = append(ops, op)
		}
	}
	c.JSON(200, &credential.IdentityView{Id: r.claims.Subject, WorkspaceId: r.claims.WorkspaceID, Operations: ops})
}

func (s Services) permits(c *infragrant.Claims, method, path string) bool {
	switch c.Source {
	case "agent":
		return path == "/mcp"
	case "panel":
		return path == "/v1/me" || path == "/v1/catalog"
	case "bridge":
		return s.Bridge && method == "POST" && path == "/v1/catalog" && c.ValidBridgeScope() && c.BridgeOperation()
	}
	return false
}
