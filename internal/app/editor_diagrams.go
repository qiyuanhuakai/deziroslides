package app

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type diagramPart struct{ graph, item O }

func (e *nativeEditor) openDiagram(target string) {
	d := e.newDialog("diagramEditor", 620)
	d.build = func() {
		entries := map[string]diagramPart{}
		var options []desktop.Choice
		current := ""
		add := func(id, title string, g, item O) {
			k := fmt.Sprint(len(options))
			if id == target {
				current = k
			}
			entries[k] = diagramPart{g, item}
			options = append(options, desktop.Choice{ID: k, Label: title})
		}
		for _, raw := range store.List(d.local()["diagrams"]) {
			g := store.Obj(raw)
			if frame := store.Str(g["frameId"]); frame != "" {
				add(frame, d.T("diagramCoordinates"), g, nil)
			}
			for _, raw := range store.List(g["items"]) {
				it := store.Obj(raw)
				id := store.Str(it["targetId"])
				add(id, objectName(store.Definition(d.local(), id))+" · "+recID(it), g, it)
			}
		}
		obj := store.Definition(d.local(), target)
		if current == "" && (obj["type"] == "text" || obj["type"] == "equation" || obj["type"] == "shape") {
			add(target, d.T("diagramNew"), nil, nil)
		}
		if len(options) == 0 {
			d.hint(d.T("diagramUnbound"))
			return
		}
		choice := d.pick("diagramElement", cmp.Or(current, options[0].ID), options)
		vars := []string{}
		for _, v := range d.expressions().vars {
			arg := store.Obj(v)
			if arg["type"] == "number" {
				vars = append(vars, recID(arg))
			}
		}
		if len(vars) > 0 {
			d.hint(d.T("diagramVars") + " · " + strings.Join(vars, ", "))
		}
		d.hint(d.T("diagramHelp"))
		ui.Dynamic(func() {
			selected := entries[choice.Get()]
			if selected.graph == nil {
				d.newReadout(obj, vars)
				return
			}
			d.diagramFields(selected)
		})
	}
	d.show()
}

func (d *editDialog) newReadout(obj O, vars []string) {
	raw := cmp.Or(store.Str(obj["source"]), store.Str(obj["content"]), store.Str(obj["text"]))
	id := store.Unique("variable")
	initial := "{{value}}"
	if raw != "" {
		initial = raw + " = {{value}}"
	}
	template := d.area("diagramSource", initial, 77, true)
	d.hint(d.T("diagramSlot"))
	src := "value"
	if len(vars) > 0 {
		src = vars[0]
	}
	name := d.field("diagramVariable", src)
	precision := d.num("diagramDigits", 2)
	makeParam := d.flag("diagramParam", len(vars) == 0)
	var value, lo, hi *inputValue
	var live *ui.Signal[bool]
	ui.Dynamic(func() {
		if !makeParam.Get() {
			return
		}
		value = d.num("diagramParamValue", 1.)
		d.pair(func() { lo = d.num("paramMin", 0) }, func() { hi = d.num("paramMax", 10) })
		live = d.flag("diagramPresent", false)
	})
	d.transaction(func() ([]any, O, error) {
		if !strings.Contains(template.Peek(), "{{value}}") {
			return nil, nil, errors.New(d.T("diagramSlot"))
		}
		digits, err := numberField(precision, 0, 10)
		if err != nil || math.Trunc(digits) != digits {
			return nil, nil, errors.New(d.T("diagramDigits"))
		}
		var expr any
		var cs []any
		if makeParam.Peek() {
			left, e1 := numberField(lo, -1e9, 1e9)
			right, e2 := numberField(hi, -1e9, 1e9)
			start, e3 := numberField(value, left, right)
			if e1 != nil || e2 != nil || e3 != nil || left >= right {
				return nil, nil, errors.New(d.T("diagramBad"))
			}
			key := cmp.Or(strings.TrimSpace(name.Peek()), id)
			if store.Find(d.local(), "variables", key) != nil || store.Find(d.deck(), "variables", key) != nil {
				return nil, nil, errors.New(d.T("DUPLICATE_ID") + " · " + key)
			}
			cs = append(cs, sceneRecord(d.scene, "variables", O{"id": key, "type": "number", "initial": start}))
			if live.Peek() {
				cs = append(cs, sceneRecord(d.scene, "controls", O{"id": id, "kind": "slider", "variableId": key, "label": key, "min": left, "max": right, "step": (right - left) / 100}))
			}
			expr = O{"var": key}
		} else {
			expr, err = parseMathField(name.Peek())
			if err != nil {
				return nil, nil, err
			}
		}
		row := O{"id": "reading", "kind": "readout", "targetId": recID(obj), "template": template.Peek(), "slots": []any{O{"name": "value", "digits": digits, "expr": expr}}}
		return append(cs, sceneRecord(d.scene, "diagrams", O{"id": store.Unique("readout"), "items": []any{row}})), nil, nil
	})
}

func (d *editDialog) diagramFields(part diagramPart) {
	graph, row := part.graph, part.item
	copy := store.Copy(graph)
	change := store.Find(copy, "items", recID(row))
	var updates []func() error
	var remove *ui.Signal[bool]
	input := func(o O, key, title string) {
		origin := o[key]
		raw := mathExpression(origin)
		field := d.field(title, raw)
		updates = append(updates, func() error {
			if field.Peek() == raw {
				return nil
			}
			v, err := parseMathField(field.Peek())
			if err != nil {
				return fmt.Errorf("%s · %w", d.T("diagramBad"), err)
			}
			o[key] = v
			return nil
		})
	}
	bounds := func(k string, start []any, title, end string) {
		var a, b *inputValue
		d.pair(func() { a = d.num(title, store.Num(start[0], 0)) }, func() { b = d.num(end, store.Num(start[1], 1)) })
		updates = append(updates, func() error {
			l, err := numberField(a, -1e12, 1e12)
			if err != nil {
				return err
			}
			h, err := numberField(b, -1e12, 1e12)
			if err != nil || l >= h {
				return errors.New(d.T("diagramBad"))
			}
			if change != nil {
				change[k] = []any{l, h}
			} else {
				copy[k] = []any{l, h}
			}
			return nil
		})
	}
	numeric := func(o O, k, label string, initial, min, max float64) {
		f := d.num(label, store.Num(o[k], initial))
		updates = append(updates, func() error {
			v, err := numberField(f, min, max)
			if err == nil {
				o[k] = v
			}
			return err
		})
	}
	if row == nil {
		bounds("xRange", store.List(graph["xRange"]), "x min", "x max")
		bounds("yRange", store.List(graph["yRange"]), "y min", "y max")
		for i, v := range store.List(graph["matrix"]) {
			original := mathExpression(v)
			f := d.field(fmt.Sprintf("A%d%d", 1+i/2, 1+i%2), original)
			updates = append(updates, func() error {
				if f.Peek() == original {
					return nil
				}
				next, err := parseMathField(f.Peek())
				if err == nil {
					store.List(copy["matrix"])[i] = next
				}
				return err
			})
		}
	} else {
		if n := d.frame.ByID(store.Str(row["targetId"])); n != nil && n.Text != "" {
			d.hint(d.T("diagramBound") + " · " + n.Text)
		}
		switch row["kind"] {
		case "axes", "grid":
			d.pair(func() { numeric(change, "xStep", "Δx", 1, 1e-9, 1e9) }, func() { numeric(change, "yStep", "Δy", 1, 1e-9, 1e9) })
		case "curve", "parametric", "area":
			if row["kind"] == "curve" {
				input(change, "expr", "y(x)")
			} else if row["kind"] == "parametric" {
				input(change, "x", "x(t)")
				input(change, "y", "y(t)")
			}
			domain := store.List(row["domain"])
			if len(domain) != 2 {
				domain = store.List(graph["xRange"])
			}
			bounds("domain", domain, "diagramStart", "diagramEnd")
			if row["kind"] != "area" {
				var parts []string
				for _, v := range store.List(row["breaks"]) {
					parts = append(parts, numStr(store.Num(v, 0)))
				}
				breaks := d.field("diagramBreaks", strings.Join(parts, ", "))
				updates = append(updates, func() error {
					points := []any{}
					for _, s := range strings.FieldsFunc(breaks.Peek(), func(r rune) bool { return strings.ContainsRune(",， ;；", r) }) {
						n, err := strconv.ParseFloat(s, 64)
						if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
							return errors.New(d.T("diagramBad"))
						}
						points = append(points, n)
					}
					change["breaks"] = points
					return nil
				})
			}
			d.pair(func() { numeric(change, "errorPx", "diagramPrecision", .65, .05, 8) }, func() { numeric(change, "samples", "diagramBudget", 2048, 8, 4096) })
		case "readout":
			src := d.area("diagramSource", store.Str(row["template"]), 77, true)
			updates = append(updates, func() error { change["template"] = src.Peek(); return nil })
			for _, v := range store.List(change["slots"]) {
				item := store.Obj(v)
				input(item, "expr", "{{"+store.Str(item["name"])+"}}")
				numeric(item, "digits", "diagramDigits", 2, 0, 10)
			}
			if store.Has(row, "anchorId") {
				d.pair(func() { numeric(change, "offsetX", "Δx", 10, -1e6, 1e6) }, func() { numeric(change, "offsetY", "Δy", -36, -1e6, 1e6) })
			}
			remove = d.flag("diagramDetach", false)
		case "intersection":
			bounds("interval", store.List(row["interval"]), "diagramStart", "diagramEnd")
		default:
			for _, k := range []string{"startX", "startY", "x", "y", "t", "delta"} {
				if store.Has(row, k) {
					input(change, k, k)
				}
			}
		}
	}
	d.single(func() (O, error) {
		if remove != nil && remove.Peek() {
			if len(store.List(graph["items"])) == 1 {
				return removeRecord(d.scene, "diagrams", recID(graph)), nil
			}
			clean := store.Copy(graph)
			clean["items"] = slices.DeleteFunc(store.List(clean["items"]), func(v any) bool { return recID(store.Obj(v)) == recID(row) })
			return sceneRecord(d.scene, "diagrams", clean), nil
		}
		for _, fn := range updates {
			if err := fn(); err != nil {
				return nil, err
			}
		}
		return sceneRecord(d.scene, "diagrams", copy), nil
	})
}
