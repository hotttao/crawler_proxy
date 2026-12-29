package infra

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"slices"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"

	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

// Stateless Streamable HTTP. The signed workspace belongs to the agent's
// owner, not necessarily to the person reading this conversation. Never
// dispatch arbitrary operations to the private panel even if signed.
func MCP(ctx context.Context, c *app.RequestContext) {
	r, ok := ctx.Value(panelKey{}).(*request)
	if !ok || r.claims.Source != "agent" {
		fail(c, 401, "invalid_credential", rand.Text())
		return
	}
	if len(c.GetHeader("Origin")) != 0 {
		fail(c, 403, "forbidden", r.claims.CorrelationID)
		return
	}
	body, ok := jsonBody(c, r.claims.CorrelationID)
	if !ok {
		return
	}
	var version, method string
	var id, params json.RawMessage
	reject := func(code int, msg string) {
		c.JSON(200, map[string]any{"jsonrpc": "2.0", "id": id, "error": map[string]any{"code": code, "message": msg}})
	}
	if !json.Valid(body) || !utf8.Valid(body) {
		reject(-32700, "Parse error")
		return
	}
	if !object(body, map[string]any{"jsonrpc": &version, "method": &method, "id": &id, "params": &params}) ||
		version != "2.0" || method == "" || (id != nil && !validRPCID(id)) {
		id = nil
		reject(-32600, "Invalid Request")
		return
	}
	if id == nil {
		if method == "notifications/initialized" || method == "notifications/cancelled" {
			c.Status(202)
		} else {
			reject(-32600, "Invalid Request")
		}
		return
	}
	if len(params) == 0 {
		params = json.RawMessage("{}")
	}
	respond := func(result any) { c.JSON(200, map[string]any{"jsonrpc": "2.0", "id": id, "result": result}) }
	badParams := func() { reject(-32602, "Invalid params") }
	allowed := slices.Contains(r.claims.Operations, capabilities)
	var meta map[string]any
	switch method {
	case "initialize":
		var proto string
		var client, caps map[string]any
		if !object(params, map[string]any{"protocolVersion": &proto, "capabilities": &caps, "clientInfo": &client, "_meta": &meta}) || proto == "" {
			badParams()
			return
		}
		switch proto {
		case "2025-03-26", "2025-06-18", "2025-11-25":
		default:
			proto = "2025-11-25"
		}
		respond(map[string]any{"protocolVersion": proto, "capabilities": map[string]any{"tools": map[string]bool{"listChanged": false}},
			"serverInfo": map[string]string{"name": "media-crawler", "version": "1.0.0"}})
	case "ping":
		respond(struct{}{})
	case "tools/list":
		var cursor string
		if !object(params, map[string]any{"cursor": &cursor, "_meta": &meta}) || cursor != "" {
			badParams()
			return
		}
		tools := []any{}
		if allowed {
			tools = append(tools, map[string]any{"name": capabilities, "description": "查询已开通的采集能力及执行器就绪状态，不返回个人数据。",
				"inputSchema": map[string]any{"type": "object", "properties": struct{}{}, "additionalProperties": false},
				"annotations": map[string]bool{"readOnlyHint": true, "openWorldHint": false}})
		}
		respond(map[string]any{"tools": tools})
	case "tools/call":
		var name string
		var args json.RawMessage
		if !object(params, map[string]any{"name": &name, "arguments": &args, "_meta": &meta}) || name != capabilities || !allowed ||
			(len(args) > 0 && !object(args, nil)) {
			badParams()
			return
		}
		r.operation = capabilities
		data, err := r.read(ctx, capabilities, &pb.CatalogArguments{})
		if err != nil {
			respond(map[string]any{"isError": true, "content": []any{map[string]string{"type": "text", "text": "capabilities_unavailable"}}})
			return
		}
		raw, _ := json.Marshal(data)
		respond(map[string]any{"content": []any{map[string]string{"type": "text", "text": string(raw)}}, "structuredContent": data})
	default:
		reject(-32601, "Method not found")
	}
}

func validRPCID(raw json.RawMessage) bool {
	if len(raw) == 0 || len(raw) > 256 {
		return false
	}
	if raw[0] == '"' {
		return true
	}
	var n int64
	return json.Unmarshal(raw, &n) == nil
}
