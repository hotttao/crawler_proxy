package job

import (
	"strings"
	"testing"

	d "media_harness/crawler_proxy/biz/domain/job"
)

func TestInfraResultRetention(t *testing.T) {
	row, err := ForStorage("dy", d.Result{Kind: "douyin_products", Payload: `{"has_product":true,"cookie":"private","products":[{"price_raw":0,"image_urls":["private"]},{"title":"private"}]}`})
	if err != nil || strings.Contains(row.Payload, "private") || !strings.Contains(row.Payload, `"price_raw":0`) || !strings.Contains(row.Payload, `"price_raw":null`) || project("dy", row).Fields["has_product"] != "true" {
		t.Fatal(row, err)
	}
	for _, input := range []string{"null", "[]", "{"} {
		if _, err := ForStorage("dy", d.Result{Kind: "video", Payload: input}); err == nil {
			t.Fatal("accepted malformed row")
		}
	}
	if _, err := ForStorage("dy", d.Result{Kind: "unreviewed", Payload: "{}"}); err == nil {
		t.Fatal("accepted unknown row")
	}
}
