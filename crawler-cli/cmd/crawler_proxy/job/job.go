package job

import (
	"github.com/spf13/cobra"
	"media_harness/crawler_cli/cmd/client"
	model "media_harness/internal/hertz_gen/model/crawler_proxy/job"
)

func New(s *client.Suite) *cobra.Command {
	group := &cobra.Command{Use: "job", Short: "Submit, query and cancel crawl jobs"}
	var platform, operation, credential, keywords string
	var urls []string
	var max int32
	var comments bool
	submit := &cobra.Command{Use: "submit", Short: "Submit a detail or keyword-search job", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		v, r, e := s.Jobs.SubmitJob(c.Context(), &model.SubmitRequest{Platform: platform, Operation: operation, CredentialId: credential, Params: &model.Params{Keywords: keywords, Urls: urls, MaxItems: max, Comments: comments}})
		return client.Write(c.OutOrStdout(), v, r, e)
	}}
	submit.Flags().StringVar(&platform, "platform", "", "Platform code")
	submit.Flags().StringVar(&operation, "operation", "detail", "detail or search")
	submit.Flags().StringVar(&credential, "credential-id", "", "Credential UUID owned by current user")
	submit.Flags().StringVar(&keywords, "keywords", "", "Search keywords")
	submit.Flags().StringArrayVar(&urls, "url", nil, "Content URL, ID or share text; repeat for multiple targets")
	submit.Flags().Int32Var(&max, "max-items", 20, "Maximum content count")
	submit.Flags().BoolVar(&comments, "comments", false, "Also collect comments")
	_ = submit.MarkFlagRequired("platform")
	_ = submit.MarkFlagRequired("credential-id")
	group.AddCommand(submit)
	var limit, offset int32
	list := &cobra.Command{Use: "list", Short: "List current user's jobs", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		v, r, e := s.Jobs.ListJobs(c.Context(), &model.PageRequest{Limit: limit, Offset: offset})
		return client.Write(c.OutOrStdout(), v, r, e)
	}}
	list.Flags().Int32Var(&limit, "limit", 20, "Page size")
	list.Flags().Int32Var(&offset, "offset", 0, "Page offset")
	group.AddCommand(list)
	group.AddCommand(&cobra.Command{Use: "get ID", Short: "Read a job", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
		v, r, e := s.Jobs.GetJob(c.Context(), &model.JobRequest{Id: a[0]})
		return client.Write(c.OutOrStdout(), v, r, e)
	}})
	group.AddCommand(&cobra.Command{Use: "cancel ID", Short: "Cancel a job", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
		v, r, e := s.Jobs.CancelJob(c.Context(), &model.JobRequest{Id: a[0]})
		return client.Write(c.OutOrStdout(), v, r, e)
	}})
	var resultLimit, resultOffset int32
	results := &cobra.Command{Use: "results ID", Short: "Read saved content and product observations", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
		v, r, e := s.Jobs.ListResults(c.Context(), &model.ResultRequest{Id: a[0], Limit: resultLimit, Offset: resultOffset})
		return client.Write(c.OutOrStdout(), v, r, e)
	}}
	results.Flags().Int32Var(&resultLimit, "limit", 100, "Page size")
	results.Flags().Int32Var(&resultOffset, "offset", 0, "Page offset")
	group.AddCommand(results)
	return group
}
