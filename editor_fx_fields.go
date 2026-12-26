package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

var motionSchema = store.MotionCatalog()
var effectCatalog = store.Obj(motionSchema["x-catalog"])

func motionProp(section, key string) O {
	return store.Obj(store.Obj(store.Obj(store.Obj(motionSchema["$defs"])[section])["properties"])[key])
}

type effectInputs []func(O) error

func (read effectInputs) apply(o O) error {
	for _, fn := range read {
		if err := fn(o); err != nil {
			return err
		}
	}
	return nil
}
func (read *effectInputs) input(fn func(O) error) { *read = append(*read, fn) }
func (read *effectInputs) fields(d *editDialog, def string, o O, keys string) {
	names := strings.Fields(keys)
	for pair := range slices.Chunk(names, 2) {
		d.pair(func() { read.field(d, def, pair[0], o[pair[0]]) }, func() {
			if len(pair) > 1 {
				read.field(d, def, pair[1], o[pair[1]])
			}
		})
	}
}
func (read *effectInputs) field(d *editDialog, def, k string, raw any) {
	prop := motionProp(def, k)
	key := "fx." + k
	if choices := store.List(prop["enum"]); len(choices) > 0 {
		opts := []desktop.Choice{{ID: "", Label: d.T("fx.inherit")}}
		for _, value := range choices {
			name := store.Str(value)
			label := d.T("fx." + name)
			if k == "kind" {
				label = d.effectName(name)
			}
			opts = append(opts, desktop.Choice{ID: name, Label: label})
		}
		sig := d.pick(key, store.Str(raw), opts)
		read.input(func(o O) error { optString(o, k, sig.Peek()); return nil })
		return
	}
	switch prop["type"] {
	case "boolean":
		on := d.flag(key, raw == true || raw == nil && k == "arrow")
		read.input(func(o O) error {
			if raw != nil || on.Peek() != (k == "arrow") {
				o[k] = on.Peek()
			} else {
				delete(o, k)
			}
			return nil
		})
	case "number", "integer":
		initial := ""
		if raw != nil {
			initial = valText(raw)
		}
		sig := d.field(key, initial)
		lower, upper := store.Num(prop["minimum"], -1e15), store.Num(prop["maximum"], 1e15)
		read.input(func(o O) error {
			if strings.TrimSpace(sig.Peek()) == "" {
				delete(o, k)
				return nil
			}
			n, e := numberField(sig, lower, upper)
			if e != nil {
				return fmt.Errorf("%s · %w", d.T(key), e)
			}
			if prop["type"] == "integer" && math.Trunc(n) != n {
				return fmt.Errorf("%s · %s", d.T(key), d.T("invalid"))
			}
			o[k] = n
			return nil
		})
	case "array":
		vals := []string{}
		for _, x := range store.List(raw) {
			vals = append(vals, valText(x))
		}
		sig := d.field(key, strings.Join(vals, ", "))
		read.input(func(o O) error {
			items := stringsOf(sig.Peek())
			if len(items) == 0 {
				delete(o, k)
				return nil
			}
			v := []any{}
			for _, part := range items {
				if k == "bezier" {
					n, e := strconv.ParseFloat(part, 64)
					if e != nil || n < -8 || n > 8 || math.IsNaN(n) {
						return errors.New(d.T("invalid"))
					}
					v = append(v, n)
				} else {
					v = append(v, part)
				}
			}
			if k == "bezier" && len(v) != 4 {
				return fmt.Errorf("%s · %s", d.T(key), d.T("invalid"))
			}
			o[k] = v
			return nil
		})
	default:
		sig := d.field(key, store.Str(raw))
		read.input(func(o O) error {
			value := sig.Peek()
			if k == "at" {
				if n, err := strconv.Atoi(value); err == nil {
					o[k] = n
					return nil
				}
			}
			optString(o, k, value)
			return nil
		})
	}
}
func (d *editDialog) effectName(k string) string {
	spec := store.Obj(effectCatalog[k])
	return cmp.Or(store.Str(spec[d.Language]), store.Str(spec["en"]), k)
}
func (read *effectInputs) point(d *editDialog, o O, k, keys string) {
	raw := store.Obj(o[k])
	local := effectInputs{}
	label := "fx." + k
	if k == "focus" {
		label = "fx.rect"
	}
	on := d.flag(label, raw != nil)
	showWhen(on.Get, func() { local.fields(d, "point", raw, keys) })
	read.input(func(out O) error {
		if !on.Peek() {
			delete(out, k)
			return nil
		}
		v := store.Copy(raw)
		if e := local.apply(v); e != nil {
			return e
		}
		out[k] = v
		return nil
	})
}
func (read *effectInputs) path(d *editDialog, o O, k string) {
	path := d.rowsForm("fx."+k, store.List(o[k]), "", func() O {
		if k == "pairs" {
			return O{"from": "0", "to": "0"}
		}
		return O{"x": 0., "y": 0.}
	}, func(_ *rowEditor, row O) rowReader {
		if k == "pairs" {
			var a, b *inputValue
			d.pair(func() { a = d.field("fx.start", store.Str(row["from"])) }, func() { b = d.field("fx.end", store.Str(row["to"])) })
			return func() (O, error) { return store.With(row, O{"from": a.Peek(), "to": b.Peek()}), nil }
		}
		local := effectInputs{}
		local.fields(d, "point", row, "x y z t zoom roll tiltX tiltY u v w h perspective")
		return func() (O, error) { v := store.Copy(row); return v, local.apply(v) }
	})
	path.labelRow = func(item O) string {
		if k == "pairs" {
			return store.Str(item["from"]) + " → " + store.Str(item["to"])
		}
		return fmt.Sprintf("X  %g   Y  %g", store.Num(item["x"], 0), store.Num(item["y"], 0))
	}
	path.mount()
	read.input(func(out O) error {
		rows, e := path.collect()
		if e != nil {
			return e
		}
		if len(rows) > 0 {
			out[k] = rows
		} else {
			delete(out, k)
		}
		return nil
	})
}
func (d *editDialog) motionStyle() {
	scope := "doc"
	ids := normalizeData[[]string](d.extra()["slides"])
	if len(ids) > 0 {
		scope = "pages"
	} else if len(d.selection) > 0 {
		scope = "objects"
	}
	if len(ids) == 0 {
		ids = []string{d.page}
	}
	var detail editDraft
	d.build = func() {
		mode := d.enum("fx.scope", scope, "doc pages scene objects", "fx.")
		d.hint(d.T("fx.scopeHint"))
		ui.Dynamic(func() {
			k := mode.Get()
			var sel func() []string
			var base O
			switch k {
			case "doc":
				base = store.Obj(d.deck()["meta"])
			case "scene":
				base = d.local()
			case "pages":
				if len(ids) == 1 {
					base = store.Find(d.deck(), "slides", ids[0])
				}
				ui.Column().Style(s.MaxHeight(122), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
					sel = d.setOf(store.List(d.deck()["slides"]), ids, componentName)
				})
			case "objects":
				if len(d.selection) == 1 {
					base = lookup(d.objectChoices(), d.selection[0])
				}
				ui.Column().Style(s.MaxHeight(122), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
					sel = d.setOf(d.objectChoices(), d.selection, d.elementTitle)
				})
			}
			protected := d.flag("fx.editProtected", false)
			reset := d.flag("fx.reset", false)
			previous := store.Obj(base["motionStyle"])
			if previous == nil {
				previous = O{"style": cmp.Or(store.Str(store.Obj(store.Obj(d.deck()["meta"])["motionStyle"])["style"]), "Academic")}
			}
			input := effectInputs{}
			showWhen(func() bool { return !reset.Get() }, func() {
				ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
					for _, raw := range store.List(motionProp("style", "style")["enum"]) {
						id := store.Str(raw)
						def := store.MotionDefaults(id)
						d.hint(fmt.Sprintf("%s  %s ms", d.T("fx."+id), valText(def["durationMs"])))
					}
				})
				input.fields(d, "style", previous, "style durationMs direction ease speed staggerMs locked")
				input.fields(d, "style", previous, "bezier stiffness damping inertia lagMs anticipation settle")
			})
			detail = func() ([]any, O, error) {
				params := O{}
				if !reset.Peek() {
					if e := input.apply(params); e != nil {
						return nil, nil, e
					}
				}
				var cmds []any
				targetIDs := []string{""}
				if sel != nil {
					targetIDs = sel()
				}
				for _, key := range targetIDs {
					var data, cmd O
					switch k {
					case "doc":
						data = base
						cmd = O{"type": "set_meta"}
					case "scene":
						data = base
						cmd = O{"type": "set_scene", "scene_id": d.scene}
					case "pages":
						data = store.Find(d.deck(), "slides", key)
						cmd = O{"type": "update_slide", "slide_id": key}
					case "objects":
						data = store.Definition(d.local(), key)
						cmd = O{"type": "update_content", "scene_id": d.scene, "element_id": key}
					}
					old := store.Obj(data["motionStyle"])
					if len(targetIDs) > 1 && old["locked"] == true && !protected.Peek() {
						continue
					}
					cmds = append(cmds, store.With(cmd, O{"unset": []string{"motionStyle"}}))
					if !reset.Peek() {
						next := store.Copy(params)
						for n, v := range old {
							if strings.HasPrefix(n, "x-") {
								next[n] = v
							}
						}
						if next["locked"] == true {
							resolved := store.MotionDefaults(cmp.Or(store.Str(next["style"]), "Academic"))
							next = store.With(resolved, next)
						}
						cmds = append(cmds, store.With(cmd, O{"patch": O{"motionStyle": next}}))
					}
				}
				if len(cmds) == 0 {
					return nil, nil, errors.New(d.T("fx.noChange"))
				}
				return cmds, nil, nil
			}
		})
	}
	d.transaction(func() ([]any, O, error) { return detail() })
}
