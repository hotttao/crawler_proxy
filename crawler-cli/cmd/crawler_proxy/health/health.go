package health

import (
	"github.com/spf13/cobra"
	"media_harness/crawler_cli/cmd/client"
	model "media_harness/internal/hertz_gen/model/crawler_proxy/health"
)

func New(s *client.Suite) *cobra.Command {
	group := &cobra.Command{Use: "health", Short: "Service health"}
	group.AddCommand(&cobra.Command{Use: "get", Args: cobra.NoArgs, Short: "Read deployment health", RunE: func(c *cobra.Command, _ []string) error {
		value, raw, err := s.Health.Health(c.Context(), &model.HealthRequest{})
		return client.Write(c.OutOrStdout(), value, raw, err)
	}})
	return group
}
