package infra

import (
	"bytes"
	"encoding/json"
	"io"
	"mime"
	"unicode/utf8"

	"github.com/cloudwego/hertz/pkg/app"

	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

// Only accept the literal wire names and JSON types in the HTTP contract.
// Both permissive proto aliases and repeated keys can make authorization
// and a downstream decoder disagree about the command.
func envelope(body []byte) (string, json.RawMessage, bool) {
	var op string
	var args json.RawMessage
	ok := utf8.Valid(body) && object(body, map[string]any{"operation": &op, "arguments": &args}) && op != "" && len(args) > 0
	return op, args, ok
}

// Each operation has an independent set of allowed fields, including nested
// submission objects. Validate the entire batch before invoking any workflow.
func arguments(op string, raw []byte) (*pb.CatalogArguments, bool) {
	a := new(pb.CatalogArguments)
	var fields map[string]any
	switch op {
	case listSiteStatuses:
		fields = map[string]any{"platforms": &a.Platforms}
	case getSiteReceipt:
		fields = map[string]any{"platform": &a.Platform, "intent_id": &a.IntentId, "credential_id": &a.CredentialId}
	case listJobs, listResults, listAuthorizations:
		fields = map[string]any{"limit": &a.Limit, "offset": &a.Offset}
		if op == listJobs {
			fields["status"] = &a.Status
		}
		if op == listResults {
			fields["job_id"] = &a.JobId
		}
	case getJobs, cancelJobs:
		fields = map[string]any{"job_ids": &a.JobIds}
	case getSubmission:
		fields = map[string]any{"request_key": &a.RequestKey}
	case submitJobs:
		var items []json.RawMessage
		if !object(raw, map[string]any{"items": &items}) || len(items) == 0 || len(items) > 5 {
			return nil, false
		}
		for _, item := range items {
			sub := &pb.Submission{Params: &pb.SubmissionParams{}}
			var params json.RawMessage
			if !object(item, map[string]any{"request_key": &sub.RequestKey, "credential_id": &sub.CredentialId, "platform": &sub.Platform, "operation": &sub.Operation, "params": &params}) ||
				!object(params, map[string]any{"urls": &sub.Params.Urls, "keywords": &sub.Params.Keywords, "max_items": &sub.Params.MaxItems, "comments": &sub.Params.Comments}) {
				return nil, false
			}
			a.Items = append(a.Items, sub)
		}
		return a, true
	case listAccounts:
		fields = map[string]any{"platform": &a.Platform, "operation": &a.Operation, "comments": &a.Comments}
	case revokeAuthorization:
		fields = map[string]any{"credential_id": &a.CredentialId}
	case beginAuthorization:
		fields = map[string]any{"platform": &a.Platform, "browser_id": &a.BrowserId, "purposes": &a.Purposes, "expires_at": &a.ExpiresAt}
	case confirmAuthorization:
		fields = map[string]any{"intent_id": &a.IntentId, "proof_ref": &a.ProofRef}
	case getAuthorization:
		fields = map[string]any{"intent_id": &a.IntentId}
	case capabilities:
	default:
		return nil, false
	}
	return a, object(raw, fields)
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
