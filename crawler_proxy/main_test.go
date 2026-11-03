package main

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"testing"
)

func TestGeneratedHealthRoute(t *testing.T) {
	h := server.New()
	register(h)
	result := ut.PerformRequest(h.Engine, "GET", "/health", nil).Result()
	if result.StatusCode() != 200 || string(result.Body()) != "{\"status\":\"ok\"}" {
		t.Fatalf("unexpected health: %d %s", result.StatusCode(), result.Body())
	}
	if status := ut.PerformRequest(h.Engine, "GET", "/ping", nil).Result().StatusCode(); status != 404 {
		t.Fatalf("unexpected demo route: %d", status)
	}
}
