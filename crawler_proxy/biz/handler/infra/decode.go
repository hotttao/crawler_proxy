package infra

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"

	"github.com/cloudwego/hertz/pkg/app"
	"unicode/utf8"

	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

// Only accept the literal wire names and JSON types in the HTTP contract.
// Both permissive proto aliases and repeated keys can make authorization
// and a downstream decoder disagree about the command.
func decode(body []byte) (*pb.CatalogRequest, bool) {
	req := &pb.CatalogRequest{Arguments: &pb.CatalogArguments{}}
	var args json.RawMessage
	if !utf8.Valid(body) || !object(body, map[string]any{"operation": &req.Operation, "arguments": &args}) || req.Operation == "" {
		return nil, false
	}
	a := req.Arguments
	return req, object(args, map[string]any{
		"limit": &a.Limit, "offset": &a.Offset, "status": &a.Status,
		"job_ids": &a.JobIds, "job_id": &a.JobId,
	})
}

func object(body []byte, allowed map[string]any) bool {
	dec := json.NewDecoder(bytes.NewReader(body))
	if tok, err := dec.Token(); err != nil || tok != json.Delim('{') {
		return false
	}
	for dec.More() {
		key, err := dec.Token()
		name, ok := key.(string)
		dst := allowed[name]
		var raw json.RawMessage
		if err != nil || !ok || dst == nil || dec.Decode(&raw) != nil || bytes.Equal(raw, []byte("null")) || json.Unmarshal(raw, dst) != nil {
			return false
		}
		delete(allowed, name)
	}
	if tok, err := dec.Token(); err != nil || tok != json.Delim('}') {
		return false
	}
	_, err := dec.Token()
	return err == io.EOF
}

func jsonBody(c *app.RequestContext, id string) ([]byte, bool) {
	media, _, err := mime.ParseMediaType(string(c.ContentType()))
	if err != nil || media != "application/json" {
		fail(c, 415, "unsupported_media_type", id)
		return nil, false
	}
	var body []byte
	if c.Request.IsBodyStream() {
		body, err = io.ReadAll(io.LimitReader(c.Request.BodyStream(), maxBytes+1))
		if err != nil {
			fail(c, 422, "invalid_request", id)
			return nil, false
		}
	} else {
		body = c.Request.Body()
	}
	if len(body) > maxBytes {
		fail(c, 413, "request_too_large", id)
		return nil, false
	}
	return body, true
}
