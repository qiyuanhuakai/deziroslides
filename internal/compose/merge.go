package compose

import (
	"cmp"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
)

// The field tree never stores a second copy of long text, arrays or data
// columns. Its leaves are small scalars or prefixed canonical digests.
func baseline(v any) any {
	switch a := v.(type) {
	case O:
		o := O{}
		for k, z := range a {
			o[k] = baseline(z)
		}
		return o
	case []any:
		return ":" + fingerprint(a)
	case string:
		if len(a) > 48 || strings.HasPrefix(a, ":") {
			return ":" + contract.Digest([]byte(a))
		}
	}
	return v
}
func itemKey(list string) string {
	if strings.HasPrefix(list, "ops/") {
		return "op_id"
	}
	return "id"
}
func memberKey(list, id string) string { return list + "#" + id }

func (x *builder) conflict(id, path, reason string) {
	x.report.Review = true
	if len(x.report.Conflicts) < 128 {
		x.report.Conflicts = append(x.report.Conflicts, Change{id, path, reason})
	}
}
func (x *builder) preserve(id, path string) {
	if len(x.report.Preserved) < 128 {
		x.report.Preserved = append(x.report.Preserved, Change{id, path, "manual"})
	}
}
func (x *builder) changed(id string) {
	if len(x.report.Changes) < 128 {
		x.report.Changes = append(x.report.Changes, id)
	}
}

// Three-way merge for a single stable member. Only fields whose generator
// value is unchanged may inherit an incompatible manual edit automatically.
func (x *builder) merge(id, prefix string, before, current, next O) O {
	out := store.Copy(next)
	keys := map[string]bool{}
	for k := range before {
		keys[k] = true
	}
	for k := range current {
		keys[k] = true
	}
	for _, k := range contract.Sorted(keys) {
		bv, b := before[k]
		cv, c := current[k]
		nv, n := next[k]
		if b == c && reflect.DeepEqual(bv, baseline(cv)) || c == n && reflect.DeepEqual(cv, nv) {
			continue
		}
		path := prefix + k
		if (bv == nil || store.Obj(bv) != nil) && store.Obj(cv) != nil && store.Obj(nv) != nil {
			out[k] = x.merge(id, path+".", store.Obj(bv), store.Obj(cv), store.Obj(nv))
			continue
		}
		if b != n || !reflect.DeepEqual(bv, baseline(nv)) {
			x.conflict(id, path, "both_changed")
			continue
		}
		if !c {
			delete(out, k)
		} else {
			out[k] = cv
		}
		x.preserve(id, path)
	}
	return out
}

func splitStep(o O) O {
	v := O{}
	for k, value := range o {
		if k != "ops" && k != "motion" {
			v[k] = value
		}
	}
	return v
}

// Manual insertions keep their place. New generated records are inserted
// beside the next surviving generated sibling, never matched by position.
func (x *builder) reconcile(list string, previous []any) ([]any, error) {
	idKey := itemKey(list)
	prior := map[string]O{}
	if x.prior != nil {
		prior = x.prior.Baseline
	}
	exists := map[string]bool{}
	for _, raw := range previous {
		el := store.Obj(raw)
		id := store.Str(el[idKey])
		if id == "" {
			continue
		}
		if exists[id] && (el[ownerKey] == x.binding.ID || x.ids[list][id] != nil) {
			return nil, contract.Error("ambiguous_member", id, "duplicate member in "+list)
		}
		exists[id] = true
	}
	out := make([]any, 0, len(previous)+len(x.lists[list]))
	pending := []any{}
	additions := map[string][]any{}
	// Validate the complete generated collection before considering overrides.
	for _, raw := range x.lists[list] {
		node := store.Obj(raw)
		id := store.Str(node[idKey])
		key := memberKey(list, id)
		x.binding.Baseline[key] = baseline(node).(O)
		if exists[id] {
			additions[id] = pending
			pending = nil
			continue
		}
		if prior[key] != nil {
			x.conflict(id, list, "deleted_manually")
		}
		x.report.Added++
		x.changed(id)
		pending = append(pending, node)
	}
	for i, raw := range previous {
		if i%128 == 0 {
			if err := x.ctx.Err(); err != nil {
				return nil, err
			}
		}
		cur := store.Obj(raw)
		id := store.Str(cur[idKey])
		key := memberKey(list, id)
		generated, base := x.ids[list][id], prior[key]
		if base == nil || cur[ownerKey] != x.binding.ID {
			if generated != nil || base != nil {
				return nil, contract.Error("identity_conflict", id, "unowned or inconsistent member in "+list)
			}
			out = append(out, cur)
			continue
		}

		if generated == nil {
			x.conflict(id, list, "member_removed")
			x.report.Removed++
			x.changed(id)
			continue
		}
		out = append(out, additions[id]...)
		if list == "steps" {
			cur = splitStep(cur)
		}
		compatible := true
		for _, field := range []string{"type", "kind", "role", "action", "targetId", "targets", "x-semanticKey"} {
			if !reflect.DeepEqual(base[field], baseline(generated[field])) || !reflect.DeepEqual(base[field], baseline(cur[field])) {
				x.conflict(id, field, "meaning_changed")
				compatible = false
			}
		}
		// An accepted replacement starts from its own style and geometry.
		// Replaying a previous object's overrides here would give them a new meaning.
		next := generated
		if compatible {
			next = x.merge(id, "", base, cur, generated)
		}
		if compatible && list == "elements" {
			x.rebindChartKeys(next)
			if err := x.rebindMarkEdits(next, cur); err != nil {
				return nil, err
			}
		}
		if !reflect.DeepEqual(cur, next) {
			x.report.Updated++
			x.changed(id)
		} else {
			x.report.Reused++
		}
		out = append(out, next)
	}

	return x.timelineOrder(list, previous, append(out, pending...)), nil
}

var collectionNames = []string{"elements", "steps", "controls", "variables", "bindings", "events", "relations", "layers"}

func (x *builder) patch() (O, error) {
	patch := O{}
	for _, list := range collectionNames {
		prev := store.List(x.old[list])
		if list == "elements" {
			prev = store.List(store.Obj(x.old["base"])["elements"])
		}
		if len(x.lists[list]) == 0 && !slices.ContainsFunc(prev, func(raw any) bool { return store.Obj(raw)[ownerKey] == x.binding.ID }) {
			continue
		}
		records, err := x.reconcile(list, prev)
		if err != nil {
			return nil, err
		}
		if list == "steps" {
			old := map[string]O{}
			for _, raw := range prev {
				v := store.Obj(raw)
				old[store.Str(v["id"])] = v
			}
			for i, raw := range records {
				step := store.Obj(raw)
				id := store.Str(step["id"])
				if x.steps[id] == nil {
					continue
				}
				copy := splitStep(step)
				for _, seq := range []string{"ops", "motion"} {
					items, err := x.reconcile(seq+"/"+id, store.List(old[id][seq]))
					if err != nil {
						return nil, err
					}
					if seq == "ops" || len(items) > 0 {
						copy[seq] = items
					}
				}
				records[i] = copy
			}
			// An entry action must precede click stops. Never reorder manual
			// stops relative to one another.
			if first := x.binding.ID + ".enter"; x.steps[first] != nil {
				i := slices.IndexFunc(records, func(v any) bool { return store.Obj(v)["id"] == first })
				if i > 0 {
					v := records[i]
					copy(records[1:i+1], records[:i])
					records[0] = v
				}
			}
		}
		if list == "elements" {
			patch["base"] = O{"elements": records}
		} else {
			patch[list] = records
		}
	}
	if x.prior != nil {
		for _, key := range contract.Sorted(x.prior.Baseline) {
			if x.binding.Baseline[key] == nil {
				_, id, _ := strings.Cut(key, "#")
				if !slices.ContainsFunc(x.report.Conflicts, func(c Change) bool { return c.ID == id }) {
					x.conflict(id, key, "member_removed")
				}
			}
		}
	}
	return patch, nil
}

func (x *builder) finish(c *Candidate, s luaauthor.Scene, fresh bool, index int) error {
	if !validColor(s.Background) {
		return invalid(s.ID, "invalid background")
	}
	if len(x.byID) == 0 && len(x.steps) == 0 {
		return invalid(s.ID, "no objects or steps were produced")
	}
	if err := x.freezeLayers(); err != nil {
		return err
	}
	patch, err := x.patch()
	if err != nil {
		return err
	}
	x.binding.InputDigest = fingerprint(O{
		"api": x.binding.API, "runtime": x.binding.Runtime, "seed": x.binding.Seed, "values": x.binding.Values, "datasets": x.binding.Datasets,
		"packages": x.binding.Packages, "viewport": []any{x.width, x.height},
	})
	entry, err := record(x.binding)
	if err != nil {
		return err
	}
	bindings := slices.Clone(store.List(x.old[Bindings]))
	if x.prior == nil {
		bindings = append(bindings, entry)
	} else {
		i := slices.IndexFunc(bindings, func(r any) bool { return store.Obj(r)["id"] == x.binding.ID })
		if i < 0 {
			return contract.Error("source_changed", s.ID, "binding not found")
		}
		bindings[i] = entry
	}
	patch[Bindings] = bindings
	if x.binding.Kind == "package" {
		if err := x.patchPlayback(patch); err != nil {
			return err
		}
	}
	c.Commands = append(c.Commands, x.commands...)
	title := cmp.Or(s.Title, s.ID)
	if fresh {
		patch["background"] = cmp.Or(s.Background, "#0b1525")
		patch["title"] = title
	}
	if fresh && index > 0 {
		patch["id"] = s.ID
		if !store.Has(patch, "base") {
			patch["base"] = O{"elements": []any{}}
		}
		if !store.Has(patch, "steps") {
			patch["steps"] = []any{}
		}
		slide := O{"id": fmt.Sprintf("p%d", index+1), "sceneId": s.ID, "background": patch["background"], "title": title, "hideMaster": true}
		c.Commands = append(c.Commands, O{"type": "insert_slide", "scene": patch, "slide": slide, "required": true})
	} else {
		c.Commands = append(c.Commands, O{"type": "set_scene", "scene_id": s.ID, "patch": patch, "required": true})
		if fresh {
			c.Commands = append(c.Commands, O{"type": "update_slide", "slide_id": "p1", "patch": O{"background": patch["background"], "title": title, "hideMaster": true}, "required": true})
		}
	}
	x.report.Description = x.binding.description(s.ID)
	x.report.Nodes = append(x.report.Nodes, contract.Sorted(x.binding.Nodes)...)
	c.Reports = append(c.Reports, x.report)
	c.Review = c.Review || x.report.Review
	return nil
}
