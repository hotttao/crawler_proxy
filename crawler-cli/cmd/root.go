package cmd

import (
	"github.com/spf13/cobra"
	"media_harness/crawler_cli/cmd/client"
	"media_harness/crawler_cli/cmd/crawler_proxy/credential"
	"media_harness/crawler_cli/cmd/crawler_proxy/health"
	"media_harness/crawler_cli/cmd/crawler_proxy/job"
	"os"
	"time"
)

func New() *cobra.Command {
	host := os.Getenv("CRAWLER_HOST")
	if host == "" {
		host = "http://127.0.0.1:8020"
	}
	suite := &client.Suite{Token: os.Getenv("CRAWLER_API_TOKEN")}
	root := &cobra.Command{Use: "crawler-cli", Short: "Media Harness crawler API CLI", SilenceUsage: true, SilenceErrors: true}
	root.PersistentFlags().StringVar(&suite.Host, "host", host, "Crawler API origin (env CRAWLER_HOST)")
	root.PersistentFlags().DurationVar(&suite.Timeout, "timeout", 30*time.Second, "HTTP request timeout")
	root.PersistentPreRunE = func(c *cobra.Command, _ []string) error { return suite.Init() }
	app := &cobra.Command{Use: "crawler_proxy", Short: "Crawler proxy services"}
	app.AddCommand(health.New(suite), credential.New(suite), job.New(suite))
	root.AddCommand(app)
	root.CompletionOptions.DisableDefaultCmd = true
	return root
}
