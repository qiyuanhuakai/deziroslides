package store

import (
	"encoding/json"
	"fmt"
	"strings"

	schema "github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
)

// InteractivePlayback builds the ordinary public plan first. Only scenes
// reached through the public route, views or public events are eligible.
// The main line is independently viewable if all controls are removed.
// No author source, generator, package object or notes enter this plan.
func (p *Plan) InteractivePlayback(allow bool) (*Plan, error) {
	out, err := p.Playback(false)
	if err != nil || p.Book == nil {
		return out, err
	}
	meta := Obj(out.Doc["meta"])
	scenes := Obj(meta["x-scenes"])
	var cat reactive.Catalog
	var disabled O
	reject := func(scene, code string) {
		if disabled == nil {
			disabled = O{}
		}
		disabled[scene] = code
	}
	total, count := 0, 0
	for _, id := range schema.Sorted(scenes) {
		raw := p.Book.Get("scenes", id)[reactive.Field]
		if raw == nil || List(raw) != nil && len(List(raw)) == 0 {
			continue
		}
		if !allow {
			reject(id, "execution_disabled")
			continue
		}
		b, e := json.Marshal(raw)
		if e != nil || len(b)+total > reactive.MaxCatalog-32768 {
			reject(id, "budget_exceeded")
			continue
		}
		programs, e := reactive.Parse(O{id: raw})
		if e != nil {
			reject(id, schema.Code(e))
			continue
		}
		if len(programs[id])+count > reaction.MaxHandlers {
			reject(id, "budget_exceeded")
			continue
		}
		for _, item := range programs[id] {
			if e := p.Book.CheckControl(id, item); e != nil {
				reject(id, schema.Code(e))
				continue
			}
			if cat == nil {
				cat = reactive.Catalog{}
			}
			cat[id] = append(cat[id], item)
			count++
		}
		total += len(b)
	}
	if len(cat) > 0 {
		result, e := cat.Public()
		if e != nil {
			return nil, e
		}
		meta[reactive.Manifest] = result
	}
	if len(disabled) > 0 {
		meta[reactive.Disabled] = disabled
	}
	return out, nil
}

// CheckControl resolves relative output names against the actual saved
// scene. Check the initial values too: hand-edited or removed targets must
// never result in misleading numbers when the reader declines to run Lua.
func (b *Book) CheckControl(scene string, p reactive.Program) error {
	if err := p.Verify(); err != nil {
		return err
	}
	plan := b.Scenes[scene]
	if plan == nil || IsPrivate(b.Get("scenes", scene)) {
		return schema.Error("not_portable", scene, "public scene required")
	}
	h := p.Handler
	var first error
	err := h.Visit(h.Initial, func(m, k string, x any) {
		if first != nil {
			return
		}
		id := reactive.Target(h, m)
		el := plan.Base.Elements[id]
		if el == nil || IsPrivate(el) || el["x-kind"] != nil {
			first = schema.Error("invalid_binding", id, "ordinary saved scene member required")
			return
		}
		st := Obj(el["style"])
		var got any
		switch k {
		case "count", "label":
			if el["type"] != "text" {
				first = schema.Error("invalid_binding", id, "text target required")
				return
			}
			got = Str(el["content"])
			if got == "" {
				got = Str(el["text"])
			}
			x = fmt.Sprint(x)
		case "opacity":
			got = Num(el[k], 1)
		case "width":
			got = el["w"]
		case "height":
			got = el["h"]
		case "rotation":
			got = Num(el["rotateZ"], 0)
		case "visible":
			got = el["visible"] != false
		case "radius":
			got = Num(st[k], 0)
		case "fill", "stroke":
			got = st["bg"]
			if el["type"] == "text" {
				got = st["color"]
			}
			if k == "stroke" {
				got = st["border"]
			}
			if strings.EqualFold(Str(got), Str(x)) {
				return
			}
		default:
			got = el[k]
		}
		if v, ok := schema.Number(x); ok {
			if q, valid := schema.Number(got); valid && q == v {
				return
			}
		} else if got == x {
			return
		}
		first = schema.Error("source_changed", id, "saved value no longer matches initial "+k)
	})
	if err != nil {
		return err
	}
	return first
}
