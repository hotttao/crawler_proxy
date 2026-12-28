package credential

import (
	"fmt"
	"github.com/spf13/cobra"
	"io"
	"media_harness/crawler_cli/cmd/client"
	model "media_harness/internal/hertz_gen/model/crawler_proxy/credential"
	"os"
	"strings"
)

func New(s *client.Suite) *cobra.Command {
	group := &cobra.Command{Use: "credential", Short: "Current user's platform credentials"}
	group.AddCommand(&cobra.Command{Use: "identity", Short: "Show authenticated owner", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		v, r, e := s.Credentials.GetIdentity(c.Context(), &model.Empty{})
		return client.Write(c.OutOrStdout(), v, r, e)
	}})
	group.AddCommand(&cobra.Command{Use: "list", Short: "List credential metadata", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		v, r, e := s.Credentials.ListCredentials(c.Context(), &model.Empty{})
		return client.Write(c.OutOrStdout(), v, r, e)
	}})
	group.AddCommand(&cobra.Command{Use: "revoke ID", Short: "Revoke one credential", Args: cobra.ExactArgs(1), RunE: func(c *cobra.Command, a []string) error {
		v, r, e := s.Credentials.RevokeCredential(c.Context(), &model.CredentialRequest{Id: a[0]})
		return client.Write(c.OutOrStdout(), v, r, e)
	}})
	var platform, file, browser string
	upload := &cobra.Command{Use: "upload", Short: "Upload a Cookie header from a file or stdin (-)", Args: cobra.NoArgs, RunE: func(c *cobra.Command, _ []string) error {
		var reader io.Reader = c.InOrStdin()
		if file != "-" {
			f, e := os.Open(file)
			if e != nil {
				return e
			}
			defer f.Close()
			reader = f
		}
		cookie, e := io.ReadAll(reader)
		if e != nil {
			return e
		}
		defer clear(cookie)
		value := strings.TrimSpace(string(cookie))
		if value == "" {
			return fmt.Errorf("cookie input is empty")
		}
		v, r, e := s.Credentials.UploadCredential(c.Context(), &model.UploadRequest{Platform: platform, Cookie: value, BrowserId: browser})
		return client.Write(c.OutOrStdout(), v, r, e)
	}}
	upload.Flags().StringVar(&platform, "platform", "", "Platform code, e.g. dy/xhs")
	upload.Flags().StringVar(&file, "cookie-file", "", "Cookie header file; - reads stdin")
	upload.Flags().StringVar(&browser, "browser-id", "", "Optional browser source UUID")
	_ = upload.MarkFlagRequired("platform")
	_ = upload.MarkFlagRequired("cookie-file")
	group.AddCommand(upload)
	return group
}
