package app

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Only the selected term needs input widgets. One pair editor can therefore
// be used for long derivations, including repeated copies of the same glyph.
type equationRole struct {
	mode, target, extra, key *inputValue
	mark                     *ui.Signal[bool]
	node                     O
}
type termForm struct {
	step    string
	nodes   []string
	roles   map[string]*equationRole
	options []desktop.Choice
}

func (e *nativeEditor) hasTerms(sc O) bool {
	if e.h.readonly {
		return false
	}
	for _, v := range store.List(store.Obj(sc["base"])["elements"]) {
		if store.Obj(v)["type"] == "equation" {
			return true
		}
	}
	return false
}

func (d *editDialog) termForm(step string) *termForm {
	f := &termForm{step: step, roles: map[string]*equationRole{}}
	for _, raw := range store.List(store.Obj(d.local()["base"])["elements"]) {
		node := store.Obj(raw)
		id := recID(node)
		if node["type"] != "equation" {
			continue
		}
		key := store.Str(store.Obj(node["data"])["termKey"])
		f.roles[id] = &equationRole{node: node, mode: ui.NewSignal("skip"), target: ui.NewSignal(""), extra: ui.NewSignal(""), key: ui.NewSignal(key), mark: ui.NewSignal(false)}
		f.nodes = append(f.nodes, id)
		label := store.Str(node["source"]) + "   ·   " + id
		f.options = append(f.options, desktop.Choice{ID: id, Label: label})
	}
	matched := false
	for _, v := range store.List(store.Find(d.local(), "steps", step)["motion"]) {
		a := store.Obj(v)
		if store.Str(a["x-formula"]) == "" {
			continue
		}
		matched = true
		trg := vals(store.List(a["to"]))
		for _, id := range trg {
			if item := f.roles[id]; item != nil {
				item.mode.Set("result")
			}
		}
		for _, id := range vals(store.List(a["targets"])) {
			r := f.roles[id]
			if r == nil {
				continue
			}
			switch a["kind"] {
			case "surround":
				r.mark.Set(true)
			case "fadeOut":
				r.mode.Set("drop")
			case "fade":
				r.mode.Set("result")
			case "match", "merge", "copyTransform", "split":
				if len(trg) == 0 {
					continue
				}
				r.mode.Set("manual")
				r.target.Set(trg[0])
				if a["kind"] == "copyTransform" {
					r.mode.Set("copy")
				}
				if len(trg) > 1 {
					r.mode.Set("split")
					r.extra.Set(trg[1])
				}
			}
		}
	}
	if !matched {
		for i, id := range d.selection {
			if r := f.roles[id]; r != nil {
				mode := "from"
				if i > 0 {
					mode = "result"
				}
				r.mode.Set(mode)
			}
		}
	}
	return f
}

func (e *nativeEditor) openTerms() {
	d := e.newDialog("termEditor", 660)
	d.ok = d.T("termPairApply")
	d.build = func() {
		sc := d.local()
		if f := d.termForm(""); len(f.nodes) < 2 || len(f.nodes) > 128 {
			if len(f.nodes) < 2 {
				d.hint(d.T("termRequire"))
			} else {
				d.hint(d.T("termTooMany"))
			}
			d.apply = func() error { return nil }
			return
		}
		steps := store.List(sc["steps"])
		opts := []desktop.Choice{}
		for i, v := range steps {
			row := store.Obj(v)
			if row["stopBefore"] != nil {
				continue
			}
			label := store.Str(row["title"])
			if label == "" {
				label = recID(row)
			}
			opts = append(opts, desktop.Choice{ID: recID(row), Label: fmt.Sprintf("%d   ·   %s", i+1, label)})
		}
		opts = append(opts, desktop.Choice{ID: "", Label: d.T("termAutoStep")})
		cur := recID(d.currentStep())
		if cur == "" || d.currentStep()["stopBefore"] != nil {
			cur = opts[0].ID
		}
		step := d.pick("termStep", cur, opts)
		d.hint(d.T("termIntro"))
		ui.Dynamic(func() {
			f := d.termForm(step.Get())
			f.draw(d)
			d.transaction(func() ([]any, O, error) { return f.commands(d) })
		})
	}
	d.show()
}

func (f *termForm) draw(d *editDialog) {
	selected := f.nodes[0]
	for _, id := range f.nodes {
		if f.roles[id].mode.Peek() != "skip" {
			selected = id
			break
		}
	}
	for _, id := range d.selection {
		if f.roles[id] != nil {
			selected = id
			break
		}
	}
	term := d.pick("termSelect", selected, f.options)
	choices := []desktop.Choice{}
	for _, id := range strings.Fields("from manual copy split drop result skip") {
		choices = append(choices, desktop.Choice{ID: id, Label: d.T("term." + id)})
	}
	picker := func(key string, signal *inputValue, options []desktop.Choice) {
		d.header(key)
		d.Select(d.T(key), signal.Peek(), options, signal.Set).Style(s.Width(s.Fill))
	}
	ui.Dynamic(func() {
		id := term.Get()
		role := f.roles[id]
		if role == nil {
			return
		}
		d.pair(func() { picker("termRole", role.mode, choices) }, func() {
			d.header("termKey")
			d.Field(d.T("termKey"), role.key).Style(s.Width(s.Fill))
		})
		ui.Dynamic(func() {
			kind := role.mode.Get()
			if kind == "manual" || kind == "copy" || kind == "split" {
				opts := slices.DeleteFunc(slices.Clone(f.options), func(o desktop.Choice) bool { return o.ID == id })
				if kind == "split" {
					d.pair(func() { picker("termTarget", role.target, opts) }, func() { picker("termExtra", role.extra, opts) })
				} else {
					picker("termTarget", role.target, opts)
				}
			}
			if kind != "skip" {
				d.Toggle(d.T("termEmphasize"), role.mark.Peek(), role.mark.Set)
			}
		})
	})
	d.hint(d.T("termHint"))
	ui.Dynamic(func() {
		var rows []string
		for _, id := range f.nodes {
			r := f.roles[id]
			mode := r.mode.Get()
			switch mode {
			case "manual", "copy", "split":
				line := id + " → " + r.target.Get()
				if mode == "split" {
					line += " + " + r.extra.Get()
				}
				rows = append(rows, line)
			case "drop", "from":
				rows = append(rows, id+" · "+d.T("term."+mode))
			}
		}
		d.hint(strings.Join(rows, "    /    "))
	})
}

func (f *termForm) commands(d *editDialog) ([]any, O, error) {
	scene := d.scene
	sid := f.step
	var commands []any
	bad := func() ([]any, O, error) { return nil, nil, errors.New(d.T("termEmpty")) }
	if sid == "" {
		sid = store.Unique("derive")
		var after any
		if last := store.List(d.local()["steps"]); len(last) > 0 {
			after = recID(store.Obj(last[len(last)-1]))
		}
		commands = append(commands, O{"type": "insert_step", "scene_id": scene, "after_step_id": after, "step": O{"id": sid, "ops": []any{}, "title": d.T("termEditor")}})
	}
	from, to, emphasis, pairs := []any{}, []any{}, []any{}, []any{}
	manual := map[string][]any{}
	for _, id := range f.nodes {
		role := f.roles[id]
		mode := role.mode.Peek()
		key := strings.TrimSpace(role.key.Peek())
		old := store.Obj(role.node["data"])
		if key != store.Str(old["termKey"]) {
			data := O{"termKey": key}
			commands = append(commands, O{"type": "update_content", "scene_id": scene, "element_id": id, "patch": O{"data": data}})
		}
		if mode == "skip" {
			continue
		}
		if role.mark.Peek() {
			emphasis = append(emphasis, id)
		}
		if mode == "result" {
			if !slices.Contains(to, any(id)) {
				to = append(to, id)
			}
			continue
		}
		from = append(from, id)
		target := role.target.Peek()
		dest := []any{}
		switch mode {
		case "manual", "copy", "split":
			dest = append(dest, target)
			if mode == "split" {
				dest = append(dest, role.extra.Peek())
			}
			for _, v := range dest {
				if v == "" || v == id {
					return bad()
				}
				if !slices.Contains(to, v) {
					to = append(to, v)
				}
			}
		}
		switch mode {
		case "manual":
			manual[target] = append(manual[target], id)
		case "copy", "split", "drop":
			kind := map[string]string{"copy": "copyTransform", "split": "split", "drop": "fadeOut"}[mode]
			pairs = append(pairs, O{"from": []any{id}, "to": dest, "kind": kind})
		}
	}
	for _, id := range f.nodes {
		if group := manual[id]; len(group) > 0 {
			k := "match"
			if len(group) > 1 {
				k = "merge"
			}
			pairs = append(pairs, O{"from": group, "to": []any{id}, "kind": k})
		}
	}
	for _, id := range from {
		if slices.Contains(to, id) {
			return bad()
		}
	}
	if len(from) == 0 && len(to) == 0 {
		return bad()
	}
	commands = append(commands, O{"type": "pair_terms", "scene_id": scene, "step_id": sid, "from": from, "to": to, "pairs": pairs, "emphasis": emphasis})
	return commands, O{"step": sid}, nil
}
