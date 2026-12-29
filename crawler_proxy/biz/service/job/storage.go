package job

import (
	"encoding/json"
	"errors"

	d "media_harness/crawler_proxy/biz/domain/job"
)

// ForStorage runs only on the Infra worker. The Python exporter is shared
// with legacy mode and may contain additional, private columns. Persist a
// new payload from approved fields, never the original object.
func ForStorage(platform string, row d.Result) (d.Result, error) {
	var data map[string]json.RawMessage
	if json.Unmarshal([]byte(row.Payload), &data) != nil || data == nil {
		return d.Result{}, errors.New("invalid worker row")
	}
	item := project(platform, row)
	if item.Kind == "unknown" {
		return d.Result{}, errors.New("unapproved result kind")
	}
	out := make(map[string]any)
	for _, key := range []string{"aweme_id", "title", "observed_at"} {
		if v, ok := item.Fields[key]; ok {
			out[key] = v
		}
	}
	if flag, ok := item.Fields["has_product"]; ok {
		var products []map[string]json.RawMessage
		if err := json.Unmarshal(data["products"], &products); err != nil {
			return d.Result{}, err
		}
		clean := make([]map[string]any, 0, len(products))
		for _, product := range products {
			// Only numeric evidence is retained. Absence never becomes zero.
			price := map[string]any{"price_raw": nil}
			raw := product["price_raw"]
			if len(raw) > 0 && (raw[0] == '-' || raw[0] >= '0' && raw[0] <= '9') {
				price["price_raw"] = raw
			}
			clean = append(clean, price)
		}
		out["has_product"] = flag == "true"
		out["products"] = clean
	}
	payload, err := json.Marshal(out)
	return d.Result{ItemIndex: row.ItemIndex, Kind: item.Kind, Payload: string(payload)}, err
}
