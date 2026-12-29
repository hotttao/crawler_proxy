// Package serverhertz centralizes the Hertz server construction.
package serverhertz

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	configpb "media_harness/internal/hertz_gen/config"
)

// New consumes configuration already validated at the startup boundary.
func New(cfg *configpb.Config) *server.Hertz {
	addr := server.WithHostPorts(cfg.GetServer().GetAddress())
	if cfg.GetDeployment().GetMode() == "infra" {
		// Limit the panel body in the handler so overflows, including chunked
		// requests, get an error envelope and correlation ID.
		return server.Default(addr, server.WithRedirectTrailingSlash(false),
			server.WithStreamBody(true), server.WithDisablePreParseMultipartForm(true))
	}
	return server.Default(addr, server.WithMaxRequestBodySize(128<<10))
}
