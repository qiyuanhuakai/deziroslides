package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"maps"
	"reflect"
	"slices"
	"strings"
)

// Stable paths use JSON Pointer escaping. @id addresses a record, never a
// numeric array offset. Reordering a sibling cannot retarget a proposal.
type Difference struct {
	Path           string `json:"path"`
	Before         any    `json:"before,omitempty"`
	After          any    `json:"after,omitempty"`
	Added          bool   `json:"added,omitempty"`
	Removed        bool   `json:"removed,omitempty"`
	Origin         string `json:"origin,omitempty"`
	PreviousOrigin string `json:"previous_origin,omitempty"`
	Protection     string `json:"protection,omitempty"`
	Reason         string `json:"reason,omitempty"`
}

func (d Difference) segments() []string {
	a := strings.Split(strings.TrimPrefix(d.Path, "/"), "/")
	for i, s := range a {
		a[i] = strings.ReplaceAll(strings.ReplaceAll(s, "~1", "/"), "~0", "~")
	}
	return a
}
func Digest(v any) string {
	h := sha256.New()
	if err := json.NewEncoder(h).Encode(v); err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))
}
func valueEqual(a, b any) bool {
	if reflect.DeepEqual(a, b) {
		return true
	}
	// JSON round trips turn internal ints into floats.
	switch a.(type) {
	case float64, int:
		return Num(a, 0) == Num(b, Num(a, 0)+1)
	}
	return false
}
func recordID(o O) string {
	if s := Str(o["id"]); s != "" {
		return s
	}
	return Str(o["op_id"])
}
func keysOf(a []any) (O, []any) {
	m := O{}
	order := []any{}
	for _, v := range a {
		k := recordID(Obj(v))
		if k == "" || Has(m, k) {
			return nil, nil
		}
		order = append(order, k)
		m[k] = v
	}
	return m, order
}
func originAt(origins O, path string) string {
	for path != "" {
		if val := Str(origins[path]); val != "" {
			return val
		}
		i := strings.LastIndexByte(path, '/')
		if i < 0 {
			break
		}
		path = path[:i]
	}
	if v := Str(origins["/"]); v != "" {
		return v
	}
	return "unknown"
}

// Empty property bags are implicit in older files. Their first two edits
// are independent leaves, just like later edits. Only these containers may
// be materialized. A parent object, step or group can never be resurrected.
func propertyBag(key string) bool {
	switch key {
	case "style", "data", "values", "params", "defaults", "overrides", "appearance":
		return true
	}
	return false
}
func keyedCollection(key string) bool {
	switch key {
	case "overrides", "occurrences", "relations", "instances", "routes", "entities", "components", "beats", "controls":
		return true
	}
	return false
}
func Differences(before, after O) []Difference {
	result := []Difference{}
	var walk func(string, any, any, bool, bool)
	walk = func(path string, a, b any, had, has bool) {
		if had == has && valueEqual(a, b) {
			return
		}
		if !had && has {
			key := path[strings.LastIndexByte(path, '/')+1:]
			if len(Obj(b)) > 0 && propertyBag(key) {
				a, had = O{}, true
			}
			if len(List(b)) > 0 && keyedCollection(key) {
				a, had = []any{}, true
			}
		}
		if had && has {
			if x, y := Obj(a), Obj(b); x != nil && y != nil {
				keys := slices.Collect(maps.Keys(x))
				for k := range y {
					if !Has(x, k) {
						keys = append(keys, k)
					}
				}
				slices.Sort(keys)
				for _, k := range keys {
					if k == "origins" && originRecord(path) {
						continue
					}
					walk(path+"/"+pointer(k), x[k], y[k], Has(x, k), Has(y, k))
				}
				return
			}
			if x, y := List(a), List(b); x != nil && y != nil {
				l, lo := keysOf(x)
				r, ro := keysOf(y)
				if l != nil && r != nil {
					for _, id := range lo {
						k := Str(id)
						walk(path+"/@"+pointer(k), l[k], r[k], true, Has(r, k))
					}
					for _, id := range ro {
						k := Str(id)
						if !Has(l, k) {
							walk(path+"/@"+pointer(k), nil, r[k], false, true)
						}
					}
					// Applying the deltas in order already accounts for removed and
					// appended items. Only an actual reorder needs a separate diff.
					natural := make([]any, 0, len(ro))
					for _, id := range lo {
						if Has(r, Str(id)) {
							natural = append(natural, id)
						}
					}
					for _, id := range ro {
						if !Has(l, Str(id)) {
							natural = append(natural, id)
						}
					}
					if !slices.Equal(natural, ro) {
						result = append(result, Difference{Path: path + "/#order", Before: lo, After: ro})
					}
					return
				}
			}
		}
		result = append(result, Difference{Path: path, Before: a, After: b, Added: !had, Removed: !has})
	}
	walk("", before, after, true, true)
	for i := range result {
		item := &result[i]
		item.PreviousOrigin = SourceOf(before, item.Path)
		item.Origin = SourceOf(after, item.Path)
	}
	return result
}

// Keep field origins with the same Git record as the field. A note change
// must not touch the scene manifest, other steps, or the project header.
func originRecord(path string) bool {
	if path == "" {
		return true
	}
	s := strings.Split(path, "/")
	return len(s) == 3 && strings.HasPrefix(s[2], "@") && (s[1] == "scenes" || s[1] == "slides" || s[1] == "datasets") || len(s) == 5 && s[1] == "scenes" && s[3] == "steps" && strings.HasPrefix(s[4], "@")
}
func originOwner(d O, path string) (O, string) {
	seg := (Difference{Path: path}).segments()
	if len(seg) < 2 || !strings.HasPrefix(seg[1], "@") || (seg[0] != "scenes" && seg[0] != "slides" && seg[0] != "datasets") {
		return d, path
	}
	o := Find(d, seg[0], stripAt(seg[1]))
	if o == nil {
		return d, path
	}
	off := 2
	if len(seg) >= 4 && seg[0] == "scenes" && seg[2] == "steps" && strings.HasPrefix(seg[3], "@") {
		if st := Find(o, "steps", stripAt(seg[3])); st != nil {
			o = st
			off = 4
		}
	}
	suffix := "/" + strings.Join(strings.Split(path, "/")[off+1:], "/")
	return o, suffix
}
func SourceOf(d O, path string) string {
	o, k := originOwner(d, path)
	origins := Obj(o["origins"])
	source := originAt(origins, k)
	if source == "unknown" && Has(origins, "/") {
		source = Str(origins["/"])
	}
	if source == "unknown" && k != path {
		return originAt(Obj(d["origins"]), path)
	}
	return source
}

// Imported patches and replacement records must not relabel unrelated
// fields. Journal entries are derived from the actual transaction diff.
func retainOrigins(old, next O) {
	var restore func(O, O, string)
	restore = func(before, after O, kind string) {
		if raw, exists := before["origins"]; exists {
			after["origins"] = clone(raw)
		} else {
			delete(after, "origins")
		}
		if kind == "scenes" || kind == "" {
			keys := []string{"steps"}
			if kind == "" {
				keys = []string{"scenes", "slides", "datasets"}
			}
			for _, collection := range keys {
				byID := map[string]O{}
				for _, v := range List(before[collection]) {
					row := Obj(v)
					byID[Str(row["id"])] = row
				}
				for _, v := range List(after[collection]) {
					row := Obj(v)
					if row != nil {
						restore(byID[Str(row["id"])], row, collection)
					}
				}
			}
		}
	}
	restore(old, next, "")
}
func markOrigins(d O, diff []Difference, source string) {
	if source == "" || d["schemaVersion"] != PresentationVersion || len(diff) == 0 {
		return
	}
	for i := range diff {
		x := &diff[i]
		if strings.HasPrefix(x.Path, "/protections") || strings.HasPrefix(x.Path, "/recordings") {
			continue
		}
		x.Origin = source
		o, key := originOwner(d, x.Path)
		m := Ensure(o, "origins")
		if x.Removed || Obj(x.After) != nil || List(x.After) != nil {
			for path := range m {
				if strings.HasPrefix(path, key+"/") {
					delete(m, path)
				}
			}
		}
		if x.Removed {
			delete(m, key)
		} else {
			m[key] = source
		}
		if len(m) == 0 {
			delete(o, "origins")
		}
	}
}

func atField(root any, keys []string) (any, bool) {
	for _, k := range keys {
		if a := List(root); a != nil {
			if k == "#order" {
				_, order := keysOf(a)
				return order, order != nil
			}
			if !strings.HasPrefix(k, "@") {
				return nil, false
			}
			i := slices.IndexFunc(a, func(v any) bool { return recordID(Obj(v)) == k[1:] })
			if i < 0 {
				return nil, false
			}
			root = a[i]
		} else {
			o := Obj(root)
			if !Has(o, k) {
				return nil, false
			}
			root = o[k]
		}
	}
	return root, true
}

// Change one stable path on a private candidate. Missing parents are never
// recreated. A concurrent deletion can only be resolved by a new proposal.
func replaceField(root any, keys []string, d Difference) (any, error) {
	conflict := issue("EDIT_CONFLICT", d.Path)
	if len(keys) == 0 {
		return clone(d.After), nil
	}
	key, tail := keys[0], keys[1:]
	if a := List(root); a != nil {
		if key == "#order" && len(tail) == 0 {
			by, _ := keysOf(a)
			if by == nil || len(by) != len(List(d.After)) {
				return nil, conflict
			}
			next := []any{}
			for _, id := range List(d.After) {
				if !Has(by, Str(id)) {
					return nil, conflict
				}
				next = append(next, by[Str(id)])
				delete(by, Str(id))
			}
			return next, nil
		}
		if !strings.HasPrefix(key, "@") {
			return nil, conflict
		}
		i := slices.IndexFunc(a, func(el any) bool { return recordID(Obj(el)) == key[1:] })
		if i < 0 && len(tail) == 0 && d.Added {
			return append(a, clone(d.After)), nil
		}
		if i < 0 {
			return nil, conflict
		}
		if d.Removed && len(tail) == 0 {
			return slices.Delete(a, i, i+1), nil
		}
		val, e := replaceField(a[i], tail, d)
		if e != nil {
			return nil, e
		}
		a[i] = val
		return a, nil
	}
	o := Obj(root)
	if o == nil {
		return nil, conflict
	}
	if d.Removed && len(tail) == 0 {
		delete(o, key)
		return o, nil
	}
	if d.Added && !Has(o, key) && len(tail) > 0 {
		if strings.HasPrefix(tail[0], "@") && keyedCollection(key) {
			o[key] = []any{}
		} else if propertyBag(key) {
			o[key] = O{}
		}
	}
	next, e := replaceField(o[key], tail, d)
	if e != nil {
		return nil, e
	}
	o[key] = next
	return o, nil
}
