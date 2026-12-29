package infra

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	pb "media_harness/internal/hertz_gen/model/crawler_proxy/infra"
)

func TestPageSizeAndResume(t *testing.T) {
	item := &pb.CatalogItem{Fields: map[string]string{"title": strings.Repeat("x", maxBytes/2)}}
	for _, tc := range []struct{ count, status int }{{2, 200}, {1, 413}} {
		c := app.NewContext(0)
		page := &pb.CatalogData{Total: new(int32(5)), Items: []*pb.CatalogItem{item, item}}
		if tc.count == 1 {
			page.Items = page.Items[:1]
			item.Fields["title"] = strings.Repeat("x", maxBytes)
		}
		writePage(c, "fixture", page, 3, true, 200)
		var reply pb.CatalogResponse
		if c.Response.StatusCode() != tc.status || len(c.Response.Body()) > maxBytes || json.Unmarshal(c.Response.Body(), &reply) != nil {
			t.Fatalf("bad response: status=%d length=%d", c.Response.StatusCode(), len(c.Response.Body()))
		}
		if tc.status == 413 {
			if reply.Error.GetCode() != "result_too_large" || reply.Data != nil {
				t.Fatal("unexpected oversized item")
			}
			continue
		}
		if reply.Data.GetNextOffset() != 4 || len(reply.Data.Items) != 1 || len(reply.Data.Items[0].Fields["title"]) != maxBytes/2 {
			t.Fatal("resume offset or content changed")
		}
	}
}
