package router

import (
	"github.com/cloudwego/hertz/pkg/app/server"

	"media_harness/crawler_proxy/biz/router/credential"
	"media_harness/crawler_proxy/biz/router/health"
	"media_harness/crawler_proxy/biz/router/job"
)

// LegacyRegister deliberately excludes the Infra-only catalog. GeneratedRegister
// includes every IDL in this binary, irrespective of the deployment mode.
func LegacyRegister(h *server.Hertz) {
	health.Register(h)
	credential.Register(h)
	job.Register(h)
}
