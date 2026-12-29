package job

import (
	"encoding/json"
	"regexp"
	"strings"
	"time"

	d "media_harness/crawler_proxy/biz/domain/job"
)

type Item struct {
	ItemIndex int
	Kind      string
	Fields    map[string]string
}

var contentID = regexp.MustCompile("^[a-zA-Z0-9_-]+$")

// Only the Douyin exporter has approved fields in this phase. Unreviewed
// kinds retain their index without disclosing arbitrary worker strings.
func project(platform string, row d.Result) Item {
	fields := make(map[string]string)
	item := Item{ItemIndex: row.ItemIndex, Kind: "unknown", Fields: fields}
	if platform != "dy" {
		return item
	}
	switch row.Kind {
	case "douyin_aweme", "video", "douyin_products":
		item.Kind = row.Kind
	default:
		return item
	}

	fields["platform"] = platform
	var payload map[string]json.RawMessage
	if json.Unmarshal([]byte(row.Payload), &payload) != nil {
		return item
	}
	var id, observed string
	if json.Unmarshal(payload["aweme_id"], &id) == nil && contentID.MatchString(id) {
		fields["aweme_id"] = id
	}
	if json.Unmarshal(payload["observed_at"], &observed) == nil {
		if t, err := time.Parse(time.RFC3339Nano, observed); err == nil {
			fields["observed_at"] = t.UTC().Format(time.RFC3339Nano)
		}
	}

	if row.Kind == "douyin_products" {
		if value := productFlag(payload); value != "" {
			fields["has_product"] = value
		}
	} else {
		var title string
		if json.Unmarshal(payload["title"], &title) == nil && safeTitle(title) {
			fields["title"] = title
		}
	}
	return item
}

func safeTitle(title string) bool {
	text := strings.TrimSpace(title)
	return text != "" && !strings.Contains(text, "://") && !strings.HasPrefix(text, "/")
}

// Missing or inconsistent evidence must not imply an empty product set.
// Product details, including media URLs, are outside the panel contract.
func productFlag(payload map[string]json.RawMessage) string {
	var products []*struct{}
	if json.Unmarshal(payload["products"], &products) != nil || products == nil {
		return ""
	}
	for _, product := range products {
		if product == nil {
			return ""
		}
	}
	flag := string(payload["has_product"])
	if (flag == "false" && len(products) == 0) || (flag == "true" && len(products) > 0) {
		return flag
	}
	return ""
}
