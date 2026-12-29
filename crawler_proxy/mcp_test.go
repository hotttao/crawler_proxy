package main

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestInfraAgentTools(t *testing.T) {
	f := newPanel(t, nil)
	const cap = "list_crawl_capabilities"
	agent := f.bearer(t, "private-owner", "/mcp", cap, "list_crawl_jobs", "get_crawl_jobs")
	privateOnly := f.bearer(t, "private-owner", "/mcp", "list_crawl_jobs")
	invoke := func(token, body, expected string) {
		t.Helper()
		got := f.call(t, "POST", "/mcp", token, body, 200)
		if !json.Valid([]byte(got)) || !strings.Contains(got, expected) || strings.Contains(got, "private-owner") || strings.Contains(got, "list_crawl_jobs") {
			t.Fatalf("expected %q, got %s", expected, got)
		}
	}
	const list = `{"jsonrpc":"2.0","method":"tools/list","id":1}`
	const call = `{"jsonrpc":"2.0","id":"call-1","method":"tools/call","params":{"name":"list_crawl_capabilities","arguments":{}}}`
	f.call(t, "POST", "/mcp", "", list, 401)
	f.call(t, "POST", "/mcp", f.bearer(t, "alice", "/v1/catalog", cap), list, 401)
	f.call(t, "POST", "/v1/catalog", agent, "{}", 401)
	invoke(agent, `{"jsonrpc":"2.0","id":0,"method":"initialize","params":{"protocolVersion":"2025-11-25","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`, `"protocolVersion":"2025-11-25"`)
	f.call(t, "POST", "/mcp", agent, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, 202)
	invoke(agent, list, cap)
	invoke(agent, call, `"structuredContent":{"items":[],"ready":false}`)
	invoke(privateOnly, list, `"tools":[]`)
	invoke(privateOnly, call, "-32602")
	invoke(agent, strings.Replace(call, cap, "list_crawl_jobs", 1), "-32602")
	invoke(agent, strings.Replace(call, "{}", `{"owner":"someone"}`, 1), "-32602")
	invoke(agent, strings.Replace(call, `"arguments"`, `"name":"other","arguments"`, 1), "-32602")
	invoke(agent, "["+call+"]", "-32600")
	invoke(agent, `{"id":1,"jsonrpc":"2.0","method":"unsupported"}`, "-32601")
	invoke(agent, "{", "-32700")
}
