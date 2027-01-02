package compose

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (x *builder) rebindChartKeys(el O) {
	cfg := store.Obj(el["data"])
	if len(store.Obj(cfg["partStyles"]))+len(store.Obj(cfg["labelOverrides"])) == 0 {
		return
	}
	dom := store.EmbeddedParts(cfg)
	if dom == nil {
		return
	}
	for _, k := range []string{"partStyles", "labelOverrides"} {
		m := store.Obj(cfg[k])
		if len(m) == 0 {
			continue
		}
		next := maps.Clone(m)
		for _, name := range contract.Sorted(m) {
			var key []string
			if json.Unmarshal([]byte(name), &key) != nil || len(key) != 3 || key[0] != "point" {
				continue
			}
			if !dom.Contains(key[1], key[2]) {
				x.conflict(store.Str(el["id"]), k+"."+name, "missing_member")
				delete(next, name)
			}
		}
		cfg[k] = next
	}
}

// A time series must follow a changed recording. Preserve user-added pauses
// and operations in their slots, and retain a manual reorder if the source
// order did not change. Concurrent incompatible reorders need one review.
func (x *builder) timelineOrder(list string, previous, out []any) []any {
	if list != "steps" && !strings.HasPrefix(list, "ops/") {
		return out
	}
	key := itemKey(list)
	owned := func(items []any) []string {
		var v []string
		for _, raw := range items {
			if o := store.Obj(raw); o[ownerKey] == x.binding.ID {
				v = append(v, store.Str(o[key]))
			}
		}
		return v
	}
	order := owned(x.lists[list])
	if len(order) > 1 {
		if x.binding.Order == nil {
			x.binding.Order = map[string]string{}
		}
		x.binding.Order[list] = fingerprint(order)
	}
	if x.prior == nil || len(order) < 2 || slices.Equal(order, owned(out)) {
		return out
	}
	before := x.prior.Order[list]
	if before != "" && before == x.binding.Order[list] {
		return out
	}
	if before == "" || before != fingerprint(owned(previous)) {
		x.conflict(x.binding.ID, list, "order_changed")
	}
	positions := make(map[string]O, len(order))
	for _, raw := range out {
		if o := store.Obj(raw); o[ownerKey] == x.binding.ID {
			positions[store.Str(o[key])] = o
		}
	}
	if len(positions) != len(order) {
		return out
	}
	at := 0
	for j, raw := range out {
		if store.Obj(raw)[ownerKey] == x.binding.ID {
			out[j] = positions[order[at]]
			at++
		}
	}
	return out
}
