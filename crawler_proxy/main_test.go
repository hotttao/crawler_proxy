package main

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"media_harness/crawler_proxy/biz/middleware"
	"testing"
)

func TestGeneratedHealthRoute(t *testing.T) {
	h := server.New()
	registerLegacy(h)
	result := ut.PerformRequest(h.Engine, "GET", "/health", nil).Result()
	if result.StatusCode() != 200 || string(result.Body()) != "{\"status\":\"ok\"}" {
		t.Fatalf("unexpected health: %d %s", result.StatusCode(), result.Body())
	}
	if status := ut.PerformRequest(h.Engine, "GET", "/ping", nil).Result().StatusCode(); status != 404 {
		t.Fatalf("unexpected demo route: %d", status)
	}
}

func TestDisabledStorageIsExplicitlyUnavailable(t *testing.T) {
	h := server.New()
	h.Use(middleware.LocalAccess(nil, "127.0.0.1:8020"))
	registerLegacy(h)
	result := ut.PerformRequest(h.Engine, "GET", "/v1/credentials", nil).Result()
	if result.StatusCode() != 503 {
		t.Fatalf("credentials without storage: %d", result.StatusCode())
	}
	if status := ut.PerformRequest(h.Engine, "GET", "/health", nil).Result().StatusCode(); status != 200 {
		t.Fatalf("health without storage: %d", status)
	}
}
