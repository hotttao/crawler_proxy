package main

import (
	"github.com/cloudwego/hertz/pkg/app/server"

	panel "media_harness/crawler_proxy/biz/handler/infra"
	"media_harness/crawler_proxy/biz/router"
	infrarouter "media_harness/crawler_proxy/biz/router/infra"
	jobsvc "media_harness/crawler_proxy/biz/service/job"
)

// The generated entry point targets all deployment modes. Production selects
// explicit groups below to keep credential upload and job writes off Infra.
func customizedRegister(h *server.Hertz) {}

func registerLegacy(h *server.Hertz) {
	router.LegacyRegister(h)
}

func registerInfra(h *server.Hertz, auth panel.Authenticator, jobs *jobsvc.Service) {
	h.Use(panel.Access(auth, jobs))
	h.GET("/health", panel.Health)
	h.GET("/v1/me", panel.Identity)
	h.POST("/mcp", panel.MCP)
	infrarouter.Register(h)
}
