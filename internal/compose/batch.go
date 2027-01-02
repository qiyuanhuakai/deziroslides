package compose

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/authorinput"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
)

func (x *builder) dataset(id string) (*batch.Table, error) {
	t := x.options.Tables[id]
	if t == nil {
		return nil, contract.Error("missing_dataset", id, "authorize this table in the same revision")
	}
	x.binding.Datasets[id] = t.Revision()
	return t, nil
}

func (x *builder) batch(i luaauthor.Item) error {
	var a struct {
		batch.Mapping
		Data     string     `json:"data"`
		Pipeline []batch.Op `json:"pipeline"`
	}
	if err := decode(i.Fields, &a); err != nil {
		return err
	}
	t, err := x.dataset(a.Data)
	if err != nil {
		return err
	}
	if len(a.Pipeline) > 0 {
		t, err = x.chain(t, a.ID, a.Pipeline)
		if err != nil {
			return err
		}
	}
	l, err := x.mapped(t, a.Mapping)
	if err != nil {
		return err
	}
	return x.layer(l, i.Step, 0, 0, x.width, x.height)
}

// A batch is one familiar editable chart. The row key is used for picking,
// deltas and reconstruction. No independent object per point is created.
func (x *builder) layer(l batch.Layer, when string, left, top, w, h float64) error {
	if err := l.Validate(); err != nil {
		return err
	}
	x.layers[l.ID] = l
	c := O{"id": l.ID, "type": "chart", "x": left, "y": top, "w": w, "h": h, "data": O{"chartType": "marks", "viewWidth": w, "viewHeight": h}}
	if l.Role != "" {
		c["role"] = l.Role
	}
	return x.put(c, when)
}

func (x *builder) freezeLayers() error {
	for _, id := range contract.Sorted(x.layers) {
		if err := x.ctx.Err(); err != nil {
			return err
		}
		r, err := record(x.layers[id])
		if err != nil {
			return err
		}
		store.Obj(x.byID[id]["data"])["marks"] = r
	}
	return nil
}

func (x *builder) rebindMarkEdits(next, old O) error {
	data := store.Obj(next["data"])
	oldData := store.Obj(old["data"])
	if data["chartType"] != "marks" || oldData["chartType"] != "marks" || len(store.List(oldData["manual"])) == 0 {
		return nil
	}
	var prev batch.Layer
	if err := decode(oldData["marks"], &prev); err != nil {
		return err
	}
	if err := decode(oldData["manual"], &prev.Edits); err != nil {
		return err
	}
	l := x.layers[store.Str(next["id"])]
	b, missing, err := l.Rebind(prev)
	if err != nil {
		return err
	}
	for _, k := range missing {
		x.conflict(l.ID, k, "missing_row")
	}
	r, err := record(O{"manual": b.Edits[len(l.Edits):]})
	if err != nil {
		return err
	}
	data["manual"] = r["manual"]
	return nil
}

// chart references only the subset used for its axes and series.
func (x *builder) chart(i luaauthor.Item) error {
	var p struct {
		ID     string   `json:"id"`
		Kind   string   `json:"kind"`
		Data   string   `json:"data"`
		Axis   string   `json:"axis"`
		Series []string `json:"series"`
		X      float64  `json:"x"`
		Y      float64  `json:"y"`
		W      float64  `json:"w"`
		H      float64  `json:"h"`
		Color  string   `json:"color"`
	}
	if err := decode(i.Fields, &p); err != nil {
		return err
	}
	if len(p.Series) == 0 || !slices.Contains([]string{"", "bar", "line", "scatter", "pie", "area"}, p.Kind) || !validColor(p.Color) {
		return invalid(p.ID, "unknown chart or empty series")
	}
	t, err := x.dataset(p.Data)
	if err != nil {
		return err
	}
	if t.Len() > 20000 {
		return budget(p.ID)
	}
	key := p.Data
	if store.Find(x.head.Doc, "datasets", key) == nil {
		// A newly created page receives only the explicitly requested columns.
		cols := []any{}
		wanted := append([]string{p.Axis}, p.Series...)
		for _, k := range wanted {
			if t.Type(k) == "" {
				return invalid(k, "missing column")
			}
			cols = append(cols, O{"id": k, "title": k})
		}
		rows := make([]any, t.Len())
		for i := range rows {
			values := O{}
			for _, k := range wanted {
				values[k] = t.At(i, k)
			}
			rows[i] = O{"id": t.RowKey(i), "values": values}
		}
		key = "projection." + fingerprint([]any{cols, rows})[:24]
		if store.Find(x.head.Doc, "datasets", key) == nil {
			x.commands = append(x.commands, O{"type": "upsert_record", "collection": "datasets", "record": O{"id": key, "columns": cols, "rows": rows}, "required": true})
		}
	}
	return x.put(O{"id": p.ID, "type": "chart", "datasetId": key, "x": p.X, "y": p.Y, "w": cmp.Or(p.W, x.width), "h": cmp.Or(p.H, x.height), "style": O{"color": cmp.Or(p.Color, "#e3eefb")}, "data": O{"chartType": cmp.Or(p.Kind, "bar"), "x": p.Axis, "series": sliceOf(p.Series)}}, i.Step)
}

type selection struct {
	batch.Query
	Step      string   `json:"step_id"`
	When      string   `json:"when"`
	At        *float64 `json:"at_ms"`
	Component string   `json:"component"`
	Binding   string   `json:"binding"`
}

func (x *builder) selectMembers(f O) error {
	var r struct {
		Query  selection    `json:"query"`
		Change batch.Change `json:"change"`
	}
	if err := decode(f, &r); err != nil {
		return err
	}
	q, edit := r.Query, r.Change
	if err := edit.Check(); err != nil {
		return err
	}
	if !slices.Contains([]string{"", "introduced", "visible"}, q.When) || q.When != "" && q.Step == "" {
		return invalid("when", "select by introduced or visible at a step")
	}
	if q.Step != "" && x.steps[q.Step] == nil {
		return invalid("step_id", "unknown step")
	}
	if q.Region != nil {
		if err := q.Region.Check(); err != nil {
			return err
		}
		if *q.Region.MS != 0 && q.Step == "" {
			return invalid("region", "a nonzero sample time requires a step_id")
		}
	}
	if q.At != nil && (q.When != "visible" || q.Region != nil && *q.Region.MS != *q.At) {
		return invalid("at_ms", "use when=visible and one consistent sample time")
	}
	var frame sampledSelection
	if q.When == "visible" || q.Region != nil && q.Step != "" {
		var err error
		frame, err = x.selectionAt(q)
		if err != nil {
			return err
		}
	}
	keys := []string{}
	for j, el := range x.elements {
		if j%64 == 0 {
			if err := x.ctx.Err(); err != nil {
				return err
			}
		}
		id := store.Str(el["id"])
		if q.Binding != "" && q.Binding != x.binding.ID || q.Component != "" && el["x-component"] != q.Component || q.Step != "" && q.When != "visible" && x.first[id] != q.Step || frame != nil && frame[id] == nil {
			continue
		}
		if l, ok := x.layers[id]; ok {
			idx, err := l.Index()
			if err != nil {
				return err
			}
			sub := q.Query
			sub.Min = contract.Ptr(0)
			sub.Max = nil
			var predicate func(batch.Mark) bool
			if frame != nil {
				sub.Region = nil // the query is in slide coordinates
				predicate = frame.marks(id, el, q.Region)
			}
			match, err := idx.SelectWhere(sub, predicate)
			if err != nil {
				return err
			}
			if len(match.Keys) == 0 {
				continue
			}
			next, err := idx.Edit(match, edit, "author")
			if err != nil {
				return err
			}
			x.layers[id] = next
			for _, k := range match.Keys {
				keys = append(keys, id+"/"+k)
			}
			continue
		}
		tags := []string{}
		for _, tag := range store.List(el["x-tags"]) {
			tags = append(tags, store.Str(tag))
		}
		if !q.Matches(id, store.Str(el["type"]), store.Str(el["role"]), store.Str(el["datasetId"]), tags) || q.Group != "" && q.Group != el["x-group"] || q.Keys != nil && !slices.Contains(q.Keys, id) {
			continue
		}
		if q.Region != nil && !frame.contains(id, el, *q.Region) {
			continue
		}
		if edit.Radius != nil || edit.Label != nil {
			return invalid(id, "mark-only change")
		}
		if edit.Fill != "" {
			field := "bg"
			if el["type"] == "text" || el["type"] == "equation" {
				field = "color"
			}
			store.Ensure(el, "style")[field] = edit.Fill
		}
		if edit.Opacity != nil {
			el["opacity"] = *edit.Opacity
		}
		el["x"] = store.Num(el["x"], 0) + edit.DX
		el["y"] = store.Num(el["y"], 0) + edit.DY
		keys = append(keys, id)
	}
	if err := q.Check(len(keys)); err != nil {
		return err
	}
	x.report.Matches = append(x.report.Matches, (batch.Selection{Layer: x.scene, Revision: fmt.Sprint(x.head.Revision), Keys: keys}).Summary())
	return nil
}

// FromDocument is opt-in. Only explicitly named and non-private datasets
// from the immutable authoring revision can be referenced.
func FromDocument(ctx context.Context, doc O, ids []string) (map[string]*batch.Table, error) {
	tables := map[string]*batch.Table{}
	for _, id := range ids {
		t, err := authorinput.Table(ctx, doc, id)
		if err != nil {
			return nil, err
		}
		tables[id] = t
	}
	return tables, nil
}
