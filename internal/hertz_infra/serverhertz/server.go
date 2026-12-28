// Package serverhertz centralizes the Hertz server construction.
package serverhertz

import (
	"github.com/cloudwego/hertz/pkg/app/server"
	configpb "media_harness/internal/hertz_gen/config"
)

// New consumes configuration already validated at the startup boundary.
func New(cfg *configpb.Config) *server.Hertz {
	return server.Default(server.WithHostPorts(cfg.GetServer().GetAddress()), server.WithMaxRequestBodySize(128<<10))
}
