package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func execute(t *testing.T, host, input string, args ...string) (string, error) {
	t.Helper()
	command := New()
	var output bytes.Buffer
	command.SetOut(&output)
	command.SetIn(strings.NewReader(input))
	command.SetArgs(append([]string{"--host", host, "crawler_proxy"}, args...))
	err := command.Execute()
	return output.String(), err
}

func TestGeneratedClientSubmitAndQueries(t *testing.T) {
	t.Setenv("CRAWLER_API_TOKEN", "synthetic-token")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer synthetic-token" {
			t.Error("owner token missing")
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.Method + " " + r.URL.Path {
		case "POST /v1/jobs":
			// Decode the actual generated client's wire body, not a fake client interface.
			var body map[string]any
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
				t.Error(err)
			}
			params := body["params"].(map[string]any)
			if body["credential_id"] != "credential-one" || body["platform"] != "dy" || body["operation"] != "detail" {
				t.Errorf("unexpected submit: %v", body)
			}
			targets := params["urls"].([]any)
			if len(targets) != 2 || targets[0] != "7.69 文案 https://v.douyin.com/example/" || params["max_items"] != float64(2) {
				t.Errorf("targets changed: %v", params)
			}
			w.WriteHeader(202)
			fmt.Fprint(w, `{"job_id":"job-one","status":"queued"}`)
		case "GET /v1/jobs":
			if r.URL.Query().Get("limit") != "7" || r.URL.Query().Get("offset") != "14" {
				t.Error("paging lost")
			}
			fmt.Fprint(w, `{"items":[],"total":0}`)
		case "GET /v1/jobs/job-one/results":
			if r.URL.Query().Get("limit") != "3" || r.URL.Query().Get("offset") != "6" {
				t.Error("result paging lost")
			}
			fmt.Fprint(w, `{"items":[{"kind":"douyin_products","payload_json":"{\"has_product\":true}"}],"total":1}`)
		case "POST /v1/jobs/job-one/cancel":
			fmt.Fprint(w, `{"id":"job-one","status":"cancelled"}`)
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	output, err := execute(t, server.URL, "", "job", "submit", "--platform", "dy", "--credential-id", "credential-one", "--url", "7.69 文案 https://v.douyin.com/example/", "--url", "7704183921949315514", "--max-items", "2")
	if err != nil || !strings.Contains(output, "job-one") {
		t.Fatalf("submit: %s %v", output, err)
	}
	for _, args := range [][]string{{"job", "list", "--limit", "7", "--offset", "14"}, {"job", "results", "job-one", "--limit", "3", "--offset", "6"}, {"job", "cancel", "job-one"}} {
		output, err = execute(t, server.URL, "", args...)
		if err != nil || !json.Valid([]byte(output)) {
			t.Fatalf("query: %s %v", output, err)
		}
	}
}

func TestCookieInputAndMetadataOnlyOutput(t *testing.T) {
	t.Setenv("CRAWLER_API_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "PUT" || r.URL.Path != "/v1/credentials/xhs" {
			t.Error("wrong upload route")
		}
		if r.Header.Get("Authorization") != "" {
			t.Error("unexpected local auth")
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if body["cookie"] != "a1=private-fixture; session=value=with=equals" {
			t.Error("cookie changed")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"id":"credential-one","platform":"xhs","status":"active"}`)
	}))
	defer server.Close()
	output, err := execute(t, server.URL, "a1=private-fixture; session=value=with=equals\n", "credential", "upload", "--platform", "xhs", "--cookie-file", "-")
	if err != nil || strings.Contains(output, "private-fixture") || !strings.Contains(output, "credential-one") {
		t.Fatalf("upload: %s %v", output, err)
	}
}

func TestHTTPFailureAndHTMLAreNotSuccess(t *testing.T) {
	t.Setenv("CRAWLER_API_TOKEN", "")
	for _, status := range []int{401, 403, 404, 422, 503, 200} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if status == 200 {
					w.Header().Set("Content-Type", "text/html")
					fmt.Fprint(w, "<!DOCTYPE html><title>UI</title>")
					return
				}
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(status)
				fmt.Fprint(w, `{"code":"fixture_error"}`)
			}))
			defer server.Close()
			output, err := execute(t, server.URL, "", "credential", "list")
			if err == nil || output != "" {
				t.Fatalf("failure became success: %q %v", output, err)
			}
			if status == 200 && !strings.Contains(err.Error(), "8022") {
				t.Errorf("missing API address hint: %v", err)
			}
		})
	}
}

func TestTimeoutAndArgumentValidation(t *testing.T) {
	t.Setenv("CRAWLER_API_TOKEN", "")
	var calls atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(80 * time.Millisecond)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{}`)
	}))
	defer server.Close()
	if _, err := execute(t, server.URL, "", "--timeout", "10ms", "health", "get"); err == nil {
		t.Error("expected timeout")
	}
	if _, err := execute(t, server.URL, "", "job", "submit", "--platform", "dy"); err == nil {
		t.Error("missing credential flag accepted")
	}
	if calls.Load() != 1 {
		t.Errorf("unexpected request count %d", calls.Load())
	}
}

func TestReadServicesAndNoContentRevocation(t *testing.T) {
	t.Setenv("CRAWLER_API_TOKEN", "")
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == "DELETE" && r.URL.Path == "/v1/credentials/credential-one" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/health":
			fmt.Fprint(w, `{"status":"ok","deployment_mode":"local"}`)
		case "/v1/me":
			fmt.Fprint(w, `{"id":"local"}`)
		case "/v1/credentials":
			fmt.Fprint(w, `{"items":[{"id":"credential-one","platform":"dy","status":"active"}]}`)
		case "/v1/jobs/job-one":
			fmt.Fprint(w, `{"id":"job-one","status":"succeeded"}`)
		default:
			t.Errorf("unexpected path %s", r.URL.Path)
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	for _, args := range [][]string{{"health", "get"}, {"credential", "identity"}, {"credential", "list"}, {"credential", "revoke", "credential-one"}, {"job", "get", "job-one"}} {
		output, err := execute(t, server.URL, "", args...)
		if err != nil || !json.Valid([]byte(output)) {
			t.Errorf("%v: output %q error %v", args, output, err)
		}
	}
}
