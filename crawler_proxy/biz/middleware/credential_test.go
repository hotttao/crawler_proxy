package middleware

import (
	"context"
	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	svc "media_harness/crawler_proxy/biz/service/credential"
	"testing"
)

func TestExtensionUploadCORS(t *testing.T) {
	h := server.New()
	h.Use(LocalAccess(new(svc.Service), "127.0.0.1:8020"))
	h.PUT("/v1/credentials/:platform", func(_ context.Context, c *app.RequestContext) { c.Status(200) })
	origin := "chrome-extension://synthetic"
	result := ut.PerformRequest(h.Engine, "OPTIONS", "/v1/credentials/dy", nil, ut.Header{Key: "Origin", Value: origin}, ut.Header{Key: "Access-Control-Request-Method", Value: "PUT"}, ut.Header{Key: "Access-Control-Request-Headers", Value: "content-type"}).Result()
	if result.StatusCode() != 204 || string(result.Header.Peek("Access-Control-Allow-Origin")) != origin {
		t.Fatalf("preflight rejected: %d", result.StatusCode())
	}
	result = ut.PerformRequest(h.Engine, "PUT", "/v1/credentials/dy", nil, ut.Header{Key: "Origin", Value: origin}).Result()
	if result.StatusCode() != 200 || string(result.Header.Peek("Access-Control-Allow-Origin")) != origin {
		t.Fatal("actual upload missing CORS response")
	}
	result = ut.PerformRequest(h.Engine, "OPTIONS", "/v1/credentials/dy", nil, ut.Header{Key: "Origin", Value: "https://attacker.invalid"}, ut.Header{Key: "Access-Control-Request-Method", Value: "PUT"}).Result()
	if result.StatusCode() != 403 {
		t.Fatal("web origin granted upload access")
	}
	result = ut.PerformRequest(h.Engine, "GET", "/v1/credentials", nil, ut.Header{Key: "Origin", Value: origin}).Result()
	if result.StatusCode() != 403 {
		t.Fatal("extension granted management access")
	}
}
