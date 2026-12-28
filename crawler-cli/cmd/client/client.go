// Package client composes generated clients over one Hertz connection pool.
package client

import (
	"encoding/json"
	"fmt"
	hclient "github.com/cloudwego/hertz/pkg/app/client"
	"github.com/cloudwego/hertz/pkg/protocol"
	"io"
	credentials "media_harness/internal/hertz_gen/crawler_proxy/credential_service"
	health "media_harness/internal/hertz_gen/crawler_proxy/health_service"
	jobs "media_harness/internal/hertz_gen/crawler_proxy/job_service"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type Suite struct {
	Host        string
	Token       string
	Timeout     time.Duration
	Jobs        jobs.Client
	Credentials credentials.Client
	Health      health.Client
}

func (s *Suite) Init() error {
	u, err := url.Parse(s.Host)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") {
		return fmt.Errorf("--host must be a crawler API origin, e.g. http://127.0.0.1:8020")
	}
	if s.Timeout <= 0 {
		return fmt.Errorf("--timeout must be positive")
	}
	host := strings.TrimRight(s.Host, "/")
	header := http.Header{"Accept": {"application/json"}}
	if s.Token != "" {
		header.Set("Authorization", "Bearer "+s.Token)
	}
	shared, err := hclient.NewClient(hclient.WithDialTimeout(s.Timeout), hclient.WithClientReadTimeout(s.Timeout), hclient.WithWriteTimeout(s.Timeout))
	if err != nil {
		return err
	}
	// Decode typed success bodies and let Write handle HTTP errors uniformly.
	decider := func(int, *protocol.Response) bool { return false }
	s.Jobs, err = jobs.NewJobServiceClient(host, jobs.WithHertzClient(shared), jobs.WithHeader(header), jobs.WithResponseResultDecider(decider))
	if err != nil {
		return err
	}
	s.Credentials, err = credentials.NewCredentialServiceClient(host, credentials.WithHertzClient(shared), credentials.WithHeader(header), credentials.WithResponseResultDecider(decider))
	if err != nil {
		return err
	}
	s.Health, err = health.NewHealthServiceClient(host, health.WithHertzClient(shared), health.WithHeader(header), health.WithResponseResultDecider(decider))
	return err
}

// Write keeps stdout machine-readable and checks HTTP status before using the DTO.
func Write(w io.Writer, value any, response *protocol.Response, err error) error {
	if err != nil {
		return err
	}
	if response.StatusCode() < 200 || response.StatusCode() >= 300 {
		var body struct {
			Code string `json:"code"`
		}
		_ = json.Unmarshal(response.Body(), &body)
		return fmt.Errorf("crawler API returned HTTP %d (%s)", response.StatusCode(), body.Code)
	}
	if response.StatusCode() != http.StatusNoContent && !strings.Contains(strings.ToLower(string(response.Header.ContentType())), "json") {
		return fmt.Errorf("crawler API did not return JSON; check --host (8022 is the UI, 8020/8021 are APIs)")
	}
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}
