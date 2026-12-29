package app

import (
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func ruleTable(rows []any) string {
	var b strings.Builder
	w := csv.NewWriter(&b)
	for _, raw := range rows {
		row := store.Obj(raw)
		values := []string{recID(row), numStr(store.Num(row["value"], 0)), store.Str(row["group"]), store.Str(row["parent"]), store.Str(row["label"])}
		for len(values) > 2 && values[len(values)-1] == "" {
			values = values[:len(values)-1]
		}
		_ = w.Write(values)
	}
	w.Flush()
	return strings.TrimSuffix(b.String(), "\n")
}
func parseRuleTable(text string) ([]any, error) {
	if len(text) > 512*1024 {
		return nil, errors.New("GENERATOR_LIMIT")
	}
	r := csv.NewReader(strings.NewReader(text))
	r.FieldsPerRecord = -1
	r.TrimLeadingSpace = true
	rows, err := r.ReadAll()
	if err != nil || len(rows) == 0 || len(rows) > 2048 {
		return nil, errors.New("INVALID_ARGUMENT")
	}
	var out []any
	for i, cells := range rows {
		if len(cells) < 2 || len(cells) > 5 {
			return nil, fmt.Errorf("INVALID_ARGUMENT /input/%d", i+1)
		}
		v, err := strconv.ParseFloat(strings.TrimSpace(cells[1]), 64)
		if err != nil {
			return nil, fmt.Errorf("INVALID_NUMBER /input/%d", i+1)
		}
		row := O{"id": strings.TrimSpace(cells[0]), "value": v}
		for j, v := range cells[2:] {
			optString(row, []string{"group", "parent", "label"}[j], v)
		}
		out = append(out, row)
	}
	return out, nil
}
func ruleArgs(o O) string {
	pairs := []string{}
	for k, v := range o {
		pairs = append(pairs, k+"="+numStr(store.Num(v, 0)))
	}
	slices.Sort(pairs)
	return strings.Join(pairs, ", ")
}
func parseRuleArgs(text string) (O, error) {
	params := O{}
	for _, pair := range algorithmTokens(text) {
		k, num, ok := strings.Cut(pair, "=")
		v, err := strconv.ParseFloat(num, 64)
		if !ok || err != nil || store.Has(params, k) {
			return nil, errors.New("INVALID_ARGUMENT")
		}
		params[k] = v
	}
	return params, nil
}
func (d *editDialog) generatorForm() {
	sc := d.local()
	models := store.List(sc["generators"])
	defaultID := recID(recAt(models, 0))
	inspected := store.GeneratorSummaries(O{"scenes": []any{sc}})
	summaries := map[string]O{}
	selected := d.targetID()
	for _, v := range inspected {
		row := store.Obj(v)
		key := store.Str(row["generator_id"])
		summaries[key] = row
		for _, raw := range store.List(row["ports"]) {
			if store.Obj(raw)["targetId"] == selected {
				defaultID = key
			}
		}
	}
	current := d.listSelect("ruleWhich", defaultID, models, "ruleNew")
	var makeCommand func() (O, error)
	ui.Dynamic(func() {
		id := current.Get()
		model := store.Find(sc, "generators", id)
		rule := store.Obj(model["rule"])
		if model == nil {
			id = store.NextGeneratorID(sc)
			rule = O{"kind": "grid", "series": O{"count": 12., "start": 1., "step": 1.}, "columns": 4., "template": O{"text": "{{value}}", "radius": 12.}}
		}
		if model != nil {
			summary := summaries[id]
			ports := store.List(summary["ports"])
			d.hint(fmt.Sprintf(d.T("ruleSummary"), len(ports), len(store.List(summary["events"]))))
			if len(ports) > 0 {
				options := []desktop.Choice{}
				initial := store.Str(store.Obj(ports[0])["targetId"])
				for _, raw := range ports {
					row := store.Obj(raw)
					key := store.Str(row["targetId"])
					if key == selected {
						initial = key
					}
					options = append(options, desktop.Choice{ID: key, Label: store.Str(row["key"]) + "   ·   " + numStr(store.Num(row["value"], 0))})
				}
				member := d.pick("rulePort", initial, options)
				ui.Dynamic(func() {
					v := member.Get()
					for _, raw := range ports {
						p := store.Obj(raw)
						if p["targetId"] != v {
							continue
						}
						d.hint(fmt.Sprintf(d.T("ruleValue"), store.Num(p["input"], 0), store.Num(p["value"], 0), store.Num(p["x"], 0), store.Num(p["y"], 0)))
						d.hint(v)
						if f, _ := p["overrides"].([]string); len(f) > 0 {
							d.hint(d.T("ruleOverrides") + "  " + strings.Join(f, ", "))
						}
						break
					}
				})
			}
		}
		var freeze *ui.Signal[bool]
		if model != nil {
			freeze = d.flag("ruleFreeze", false)
			ui.Dynamic(func() {
				if freeze.Get() {
					d.hint(fmt.Sprintf(d.T("ruleRelease"), id, len(store.List(summaries[id]["ports"]))))
				}
			})
		}
		kind := d.enum("ruleLayout", store.Str(rule["kind"]), "grid repeat bars graph curve field", "ruleKind.")
		src := "series"
		if store.Has(rule, "input") {
			src = "rows"
		}
		mode := d.enum("ruleSource", src, "series rows", "ruleSource.")
		series := store.Obj(rule["series"])
		table := ruleTable(store.List(rule["input"]))
		if table == "" {
			table = "A,4\nB,7\nC,3"
		}
		var count, start, step, rows *inputValue
		ui.Dynamic(func() {
			if mode.Get() == "series" {
				count = d.num("ruleCount", store.Num(series["count"], 24))
				d.pair(func() { start = d.num("ruleStart", store.Num(series["start"], 0)) }, func() { step = d.num("ruleStride", store.Num(series["step"], 1)) })
				return
			}
			rows = d.area("ruleRows", table, 109, false)
			d.hint(d.T("ruleRowHelp"))
		})
		var cols, copies, transform, filter, exprX, exprY, groupBy, params *inputValue
		d.pair(func() { cols = d.field("ruleColumns", ifNumber(rule, "columns")) }, func() { copies = d.num("ruleCopies", store.Num(rule["copies"], 1)) })
		d.pair(func() { transform = d.field("ruleMap", store.Str(rule["map"])) }, func() { filter = d.field("ruleFilter", store.Str(rule["filter"])) })
		d.pair(func() { groupBy = d.field("ruleGroups", store.Str(rule["groupBy"])) }, func() { params = d.field("ruleParams", ruleArgs(store.Obj(rule["params"]))) })
		d.hint(d.T("ruleFormulaHelp"))
		ui.Dynamic(func() {
			k := kind.Get()
			if k != "field" && k != "curve" {
				return
			}
			d.pair(func() { exprX = d.field("ruleX", store.Str(rule["exprX"])) }, func() { exprY = d.field("ruleY", store.Str(rule["exprY"])) })
			d.hint(d.T("ruleKindHint." + k))
		})
		tpl := store.Obj(rule["template"])
		var size, bg, accent, shape, color, fontSize, radius *inputValue
		d.pair(func() {
			shape = d.enum("ruleShape", cmp.Or(store.Str(tpl["shape"]), "auto"), "auto rect ellipse diamond hexagon blockArrow", "ruleShape.")
		}, func() { size = d.field("ruleSize", ifNumber(tpl, "size")) })
		d.pair(func() { bg = d.draftColor("ruleFill", store.Str(tpl["fill"]), "#42D4BF") }, func() { accent = d.draftColor("ruleAccent", store.Str(tpl["accent"]), "#FFBF67") })
		d.pair(func() { color = d.draftColor("ruleInk", store.Str(tpl["color"]), "#0B1525") }, func() { fontSize = d.field("ruleFontSize", ifNumber(tpl, "fontSize")) })
		var label *inputValue
		d.pair(func() { label = d.field("ruleLabel", store.Str(tpl["text"])) }, func() { radius = d.field("ruleRadius", ifNumber(tpl, "radius")) })
		d.hint(d.T("ruleLabelHelp"))
		frame := store.Obj(rule["frame"])
		var x, y, w, h *inputValue
		d.pair(func() { x = d.num("ruleLeft", store.Num(frame["x"], 90)) }, func() { y = d.num("ruleTop", store.Num(frame["y"], 210)) })
		d.pair(func() { w = d.num("ruleWidth", store.Num(frame["w"], 1100)) }, func() { h = d.num("ruleHeight", store.Num(frame["h"], 370)) })
		animate := d.flag("ruleAnimate", model == nil || model["animate"] == true)
		makeCommand = func() (O, error) {
			cmd := O{"type": "rebuild_generator", "scene_id": d.scene, "generator_id": id}
			if freeze != nil && freeze.Peek() {
				cmd["freeze"] = true
				return cmd, nil
			}
			r := store.Copy(rule)
			r["kind"] = kind.Peek()
			delete(r, "series")
			delete(r, "input")
			if mode.Peek() == "series" {
				n, err := d.integer(count, 1, 2048)
				if err != nil {
					return nil, err
				}
				lo, err := numberField(start, -1e6, 1e6)
				if err != nil {
					return nil, err
				}
				stepSize, err := numberField(step, -1e6, 1e6)
				if err != nil {
					return nil, err
				}
				r["series"] = O{"count": n, "start": lo, "step": stepSize}
			} else {
				items, err := parseRuleTable(rows.Peek())
				if err != nil {
					return nil, errors.New(d.T("ruleRowHelp"))
				}
				r["input"] = items
			}
			delete(r, "columns")
			if strings.TrimSpace(cols.Peek()) != "" {
				n, err := d.integer(cols, 1, 2048)
				if err != nil {
					return nil, err
				}
				r["columns"] = n
			}
			c, err := d.integer(copies, 1, 64)
			if err != nil {
				return nil, err
			}
			if c != 1 || store.Has(rule, "copies") {
				r["copies"] = c
			}
			for k, f := range map[string]*inputValue{"map": transform, "filter": filter, "groupBy": groupBy} {
				optString(r, k, strings.TrimSpace(f.Peek()))
			}
			if r["kind"] == "field" || r["kind"] == "curve" {
				optString(r, "exprX", strings.TrimSpace(exprX.Peek()))
				optString(r, "exprY", strings.TrimSpace(exprY.Peek()))
			} else {
				delete(r, "exprX")
				delete(r, "exprY")
			}
			values, err := parseRuleArgs(params.Peek())
			if err != nil {
				return nil, err
			}
			if len(values) > 0 || store.Has(r, "params") {
				r["params"] = values
			}
			t := store.Ensure(r, "template")
			if shape.Peek() == "auto" {
				delete(t, "shape")
			} else {
				t["shape"] = shape.Peek()
			}
			optString(t, "fill", strings.TrimSpace(bg.Peek()))
			optString(t, "accent", strings.TrimSpace(accent.Peek()))
			optString(t, "text", label.Peek())
			optString(t, "color", strings.TrimSpace(color.Peek()))
			for _, prop := range []struct {
				field  *inputValue
				key    string
				lo, hi float64
			}{{size, "size", .1, 4096}, {radius, "radius", 0, 2048}, {fontSize, "fontSize", 4, 512}} {
				delete(t, prop.key)
				if strings.TrimSpace(prop.field.Peek()) == "" {
					continue
				}
				n, err := numberField(prop.field, prop.lo, prop.hi)
				if err != nil {
					return nil, err
				}
				t[prop.key] = n
			}
			box := O{}
			for k, f := range map[string]*inputValue{"x": x, "y": y, "w": w, "h": h} {
				lo := -1e5
				if k == "w" || k == "h" {
					lo = 1
				}
				val, err := numberField(f, lo, 1e5)
				if err != nil {
					return nil, err
				}
				box[k] = val
			}
			r["frame"] = box
			cmd["rule"] = r
			cmd["animate"] = animate.Peek()
			return cmd, nil
		}
	})
	d.draft = func() ([]any, O, error) {
		c, err := makeCommand()
		if err != nil {
			return nil, nil, err
		}
		next, _, err := store.RebuildGenerator(sc, c)
		if err != nil {
			return nil, nil, err
		}
		c["accept_candidate"] = next.Digest
		opts := O{}
		if step := "rule_" + store.Str(c["generator_id"]); store.Find(next.Scene, "steps", step) != nil {
			opts["previewStep"] = step
		}
		return []any{c}, opts, nil
	}
	d.apply = func() error {
		c, err := makeCommand()
		if err != nil {
			return err
		}
		return d.reviewAlgorithm(c)
	}
}
func ifNumber(o O, k string) string {
	if !store.Has(o, k) {
		return ""
	}
	return numStr(store.Num(o[k], 0))
}
