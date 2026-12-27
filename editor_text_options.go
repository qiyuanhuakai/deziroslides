package main

import (
	"cmp"
	"errors"
	"maps"
	"math"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Update the authored bounds once per edit. Opening an older deck never
// measures it back into the document. Drag handles can supply exact bounds.
func (h *host) reflowText(id string, patch O) {
	e := h.editor
	if e == nil || e.frame == nil || e.renderer == nil || patch["w"] != nil && patch["h"] != nil {
		return
	}
	if patch["style"] == nil && patch["content"] == nil && patch["w"] == nil && patch["h"] == nil {
		return
	}
	src := e.frame.ByID(id)
	if src == nil || src.Master || src.Type != "text" {
		return
	}
	node := *src
	node.Style = store.With(src.Style, store.Obj(patch["style"]))
	mode := store.Str(node.Style["boxMode"])
	if mode != "wrap" && mode != "grow" {
		return
	}
	if patch["h"] != nil {
		store.Ensure(patch, "style")["boxMode"] = "fixed"
		return
	}
	if v, ok := patch["content"].(string); ok {
		node.Text = v
		node.SourceText = v
	}
	if patch["w"] != nil {
		node.Width = float32(store.Num(patch["w"], float64(node.Width)))
		if mode == "grow" {
			node.Style["boxMode"] = "wrap"
			store.Ensure(patch, "style")["boxMode"] = "wrap"
		}
	}
	w, ht := e.renderer.Growth(&node)
	if w != src.Width {
		patch["w"] = float64(w)
	}
	if ht != src.Height {
		patch["h"] = float64(ht)
	}
}

func (t *contextTarget) editBox(style O) error {
	if !t.valid() || t.blocked {
		return errors.New(t.T("CONFLICT"))
	}
	if len(style) == 0 {
		return nil
	}
	if x := t.x; x != nil {
		x.styleDraft = store.With(x.styleDraft, style)
		x.style = store.With(x.style, style)
		x.base = nil
		x.shownModel = nil
		if t.h.shell.Model.Peek() != nil && x.baseModel != nil {
			t.h.shell.Model.Set(x.baseModel)
		}
		x.refreshFormatting()
		x.element.Focus()
		t.repaint()
		return nil
	}
	return t.patchAll(map[string]O{t.id: {"style": style}})
}

func (t *contextTarget) mode() string {
	if m := store.Str(t.style["boxMode"]); m != "" {
		return m
	}
	if t.item["x-autoFit"] == true {
		return "shrink"
	}
	return "fixed"
}

type optionNumber struct {
	key                string
	initial, low, high float64
	value              *inputValue
}

func (d *editDialog) numberOptions(fields ...*optionNumber) func() (O, error) {
	for i := 0; i < len(fields); i += 2 {
		show := func(idx int) {
			if idx < len(fields) {
				f := fields[idx]
				f.value = d.num(f.key, f.initial)
			}
		}
		d.pair(func() { show(i) }, func() { show(i + 1) })
	}
	return func() (O, error) {
		patch := O{}
		for _, f := range fields {
			v, err := numberField(f.value, f.low, f.high)
			if err != nil {
				return nil, errors.New(d.T(f.key) + " · " + err.Error())
			}
			if v != f.initial {
				patch[f.key] = v
			}
		}
		return patch, nil
	}
}

func (t *contextTarget) textOptions() {
	d := t.newDialog("textOptions", 480)
	d.build = func() {
		st := t.style
		var mode, shadow *inputValue
		choices := func(title, selected string, keys ...string) *inputValue {
			var values []desktop.Choice
			for _, k := range keys {
				values = append(values, desktop.Choice{ID: k, Label: t.T(title + "." + k)})
			}
			return d.pick(title, selected, values)
		}
		sh := store.Str(st["shadow"])
		if sh == "" && st["shadow"] == true {
			sh = "sm"
		}
		sh = cmp.Or(sh, "none")
		d.pair(func() { mode = choices("boxMode", t.mode(), "grow", "wrap", "fixed", "shrink") }, func() { shadow = choices("boxShadow", sh, "none", "sm", "lg") })
		padding := store.Num(st["padding"], 0)
		font := store.Num(st["fontSize"], 26)
		field := func(k string, fb, lo, hi float64) *optionNumber {
			return &optionNumber{k, store.Num(st[k], fb), lo, hi, nil}
		}
		fields := d.numberOptions(field("paddingTop", padding, 0, 1e4), field("paddingBottom", padding, 0, 1e4),
			field("paddingLeft", padding, 0, 1e4), field("paddingRight", padding, 0, 1e4),
			field("lineHeight", 1.2, .1, 20), field("paragraphGap", 0, 0, 1e3), field("letterSpacing", 0, -64, 512), field("tabSize", 4, 1, 32),
			field("borderWidth", 2, 0, 1e3), field("radius", 0, 0, 1e4), field("minFontSize", max(1, math.Round(font*.25*100)/100), .1, 2048))
		var clip, nowrap *ui.Signal[bool]
		d.pair(func() { clip = d.flag("clipBox", st["clip"] == true) }, func() { nowrap = d.flag("noWrap", st["noWrap"] == true) })
		d.apply = func() error {
			delta, err := fields()
			if err != nil {
				return err
			}
			if mode.Peek() != t.mode() {
				delta["boxMode"] = mode.Peek()
			}
			if shadow.Peek() != sh {
				delta["shadow"] = shadow.Peek()
				if shadow.Peek() == "none" {
					delta["shadow"] = false
				}
			}
			if clip.Peek() != (st["clip"] == true) {
				delta["clip"] = clip.Peek()
			}
			if nowrap.Peek() != (st["noWrap"] == true) {
				delta["noWrap"] = nowrap.Peek()
			}
			if mode.Peek() == "wrap" && st["noWrap"] == true && mode.Peek() != t.mode() {
				delta["noWrap"] = false
			}
			return t.editBox(delta)
		}
	}
	d.show()
}

const boxKeys = "fontFamily fontSize fontWeight lineHeight letterSpacing paragraphGap tabSize color italic underline verticalAlign textAlign padding paddingLeft paddingRight paddingBottom paddingTop border borderWidth shadow radius bg fill gradient clip noWrap minFontSize"

func styleOnly(style O, keys string) O {
	clean := O{}
	for _, k := range strings.Fields(keys) {
		if v, ok := style[k]; ok {
			clean[k] = v
		}
	}
	return clean
}
func (t *contextTarget) defaultBox(reset bool) {
	if t.h.doc.Read().Book == nil {
		return
	}
	v := O{}
	if !reset {
		v = styleOnly(t.style, boxKeys)
	}
	t.fail(t.h.act("page.commands", jsonText(O{"revision": t.revision, "scene": t.h.sceneID, "commands": []O{{"type": "set_meta", "patch": O{"x-defaultTextStyle": v}}}})))
}
func (x *inlineEdit) applyDraft(patch O) O {
	if len(x.styleDraft) > 0 {
		if x.doc.Version() == x.initial && x.pending == nil {
			delete(patch, x.property)
		}
		out := maps.Clone(x.styleDraft)
		maps.Copy(out, store.Obj(patch["style"]))
		patch["style"] = out
	}
	return patch
}
