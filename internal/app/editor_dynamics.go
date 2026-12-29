package app

import (
	"cmp"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) dynamicsForm() {
	sc := d.local()
	models := store.List(sc["simulations"])
	which := recID(recAt(models, 0))
	for _, v := range models {
		if m := store.Obj(v); m["targetId"] == d.targetID() || recID(m) == d.extra()["simulation"] {
			which = recID(m)
		}
	}
	d.recordForm("dynModel", which, models, "dynNew", func(m O) editDraft {
		id := cmp.Or(recID(m), store.Unique("sim"))
		remove := ui.NewSignal(false)
		if m != nil {
			remove = d.flag("dynRemove", false)
		}
		all := d.objectChoices()
		var bodies, shapes, texts []any
		for _, v := range all {
			n := store.Obj(v)
			switch n["type"] {
			case "group", "edge":
				continue
			case "shape":
				shapes = append(shapes, v)
			case "text":
				texts = append(texts, v)
			}
			bodies = append(bodies, v)
		}
		dest := cmp.Or(store.Str(m["targetId"]), d.targetID())
		if lookup(bodies, dest) == nil {
			dest = ""
		}
		target := d.listSelect("dynTarget", dest, bodies, "dynDot")
		kind := d.enum("dynKind", cmp.Or(store.Str(m["kind"]), "spring"), "spring field particle", "dynKind.")
		start := store.Obj(m["initial"])
		var px, py, vx, vy, coil, ax, ay, ox, oy *inputValue
		var parameters func(O) error
		ui.Dynamic(func() {
			k := kind.Get()
			d.hint(d.T("dynAbout." + k))
			vars := []any{}
			for _, row := range store.List(sc["variables"]) {
				if store.Obj(row)["type"] == "number" {
					vars = append(vars, row)
				}
			}
			keys := map[string][]string{"spring": {"omega", "damping"}, "field": {"spin", "radial"}, "particle": {"ax", "ay", "drag"}}[k]
			keys = append(keys, "jitter")
			defaults := O{"omega": 4., "damping": .12, "spin": 1.}
			params := store.Obj(m["params"])
			bindings := map[string]string{}
			for _, v := range store.List(m["controls"]) {
				b := store.Obj(v)
				bindings[store.Str(b["property"])] = store.Str(b["variableId"])
			}
			values := map[string]*inputValue{}
			links := map[string]*inputValue{}
			for _, key := range keys {
				v := store.Num(params[key], store.Num(defaults[key], 0))
				if row := lookup(vars, bindings[key]); row != nil {
					v = store.Num(row["initial"], v)
				}
				d.pair(func() { values[key] = d.num("dyn."+key, v) }, func() {
					if len(vars) > 0 {
						links[key] = d.listSelect("dynVariable", bindings[key], vars, "dynFixed")
					} else {
						d.hint(d.T("dynHelp." + key))
					}
				})
			}
			parameters = func(record O) error {
				p := O{}
				var controls []any
				for _, key := range keys {
					if link := links[key]; link != nil && link.Peek() != "" {
						controls = append(controls, O{"variableId": link.Peek(), "property": key})
					} else {
						n, err := numberField(values[key], -5000, 5000)
						if err != nil {
							return err
						}
						p[key] = n
					}
				}
				record["params"] = p
				delete(record, "controls")
				if len(controls) > 0 {
					record["controls"] = controls
				}
				return nil
			}
			pos, velocity := 120., 0.
			if k == "particle" {
				pos, velocity = 0., 65.
			}
			d.header("dynInitial")
			d.pair(func() { px = d.num("dynX", store.Num(start["x"], pos)) }, func() { py = d.num("dynY", store.Num(start["y"], 0)) })
			if k != "field" {
				d.pair(func() { vx = d.num("dynVX", store.Num(start["vx"], velocity)) }, func() { vy = d.num("dynVY", store.Num(start["vy"], 0)) })
			}
			origin := store.Obj(m["origin"])
			d.pair(func() { ox = d.field("dynOriginX", ifNumber(origin, "x")) }, func() { oy = d.field("dynOriginY", ifNumber(origin, "y")) })
			d.hint(d.T("dynOriginTip"))
			if k == "spring" {
				coil = d.listSelect("dynCoil", store.Str(m["coilId"]), shapes, "none")
				anchor := store.Obj(m["anchor"])
				d.pair(func() { ax = d.field("dynAnchorX", ifNumber(anchor, "x")) }, func() { ay = d.field("dynAnchorY", ifNumber(anchor, "y")) })
			}
		})
		d.header("dynTime")
		var delay, length, rate, speed, seed, period, integrator *inputValue
		d.pair(func() { delay = d.num("dynStart", store.Num(m["startMs"], 0)) }, func() { length = d.num("dynDuration", store.Num(m["durationMs"], 6000)) })
		d.pair(func() {
			rate = d.pick("dynRate", numStr(store.Num(m["rate"], 120)), []desktop.Choice{{ID: "60", Label: "60 Hz"}, {ID: "120", Label: "120 Hz"}, {ID: "240", Label: "240 Hz"}})
		}, func() { speed = d.num("dynSpeed", store.Num(m["speed"], 1)) })
		integrator = d.enum("dynIntegrator", cmp.Or(store.Str(m["integrator"]), "rk4"), "rk4 euler", "dynMethod.")
		d.pair(func() { seed = d.num("dynSeed", store.Num(m["seed"], 1)) }, func() { period = d.num("dynCheckpoint", store.Num(m["checkpointTicks"], store.Num(m["rate"], 120)/2)) })
		var times, schedule []string
		for _, n := range store.List(m["stopsMs"]) {
			times = append(times, valText(n))
		}
		for _, v := range store.List(m["events"]) {
			e := store.Obj(v)
			schedule = append(schedule, fmt.Sprintf("%v, %v, %v", e["atMs"], e["property"], e["value"]))
		}
		stops := d.field("dynStops", strings.Join(times, ", "))
		events := d.area("dynEvents", strings.Join(schedule, "\n"), 88, true)
		d.hint(d.T("dynEventsTip"))
		d.header("dynOutputs")
		d.hint(d.T("dynOutputsTip"))
		trail := d.listSelect("dynTrail", store.Str(m["trailId"]), shapes, "none")
		plot := d.listSelect("dynPlot", store.Str(m["plotId"]), shapes, "none")
		amplitude := d.field("dynPlotRange", ifNumber(m, "plotRange"))
		meter := d.listSelect("dynReadout", store.Str(m["readoutId"]), texts, "none")
		timeline := 0
		for _, step := range d.cv.Plan.Steps {
			timeline += step.Duration
		}
		extend := d.flag("dynExtend", timeline == 0 || m == nil)
		newDot, extraStep := store.Unique("mass"), store.Unique("motion")
		return func() ([]any, O, error) {
			if remove.Peek() {
				return []any{O{"type": "delete_scene_item", "scene_id": d.scene, "collection": "simulations", "id": id}}, nil, nil
			}
			var cmds []any
			dest := target.Peek()
			if dest == "" {
				dest = newDot
				cmds = append(cmds, O{"type": "create_base_element", "scene_id": d.scene, "element": O{"id": dest, "name": d.T("dynMass"), "type": "shape", "shape": "ellipse", "x": 610., "y": 330., "w": 60., "h": 60., "style": O{"bg": "#19A992", "borderWidth": 0.}}})
			}
			rec := store.With(m, O{"id": id, "version": 1., "kind": kind.Peek(), "targetId": dest, "integrator": integrator.Peek()})
			for _, key := range []string{"origin", "anchor", "initial", "plotRange", "coilId", "events", "stopsMs"} {
				delete(rec, key)
			}
			if err := parameters(rec); err != nil {
				return nil, nil, err
			}
			for _, x := range []struct {
				k      string
				v      *inputValue
				lo, hi float64
			}{
				{"startMs", delay, 0, 1e7}, {"durationMs", length, 1, 120000}, {"rate", rate, 60, 240}, {"speed", speed, .05, 8}, {"seed", seed, 0, 4294967295}, {"checkpointTicks", period, 6, 1200}, {"plotRange", amplitude, .01, 1e5},
			} {
				if x.k == "plotRange" && strings.TrimSpace(x.v.Peek()) == "" {
					continue
				}
				n, err := numberField(x.v, x.lo, x.hi)
				if err != nil {
					return nil, nil, err
				}
				rec[x.k] = n
			}
			for _, item := range []struct {
				key    string
				fields []*inputValue
			}{{"initial", []*inputValue{px, py, vx, vy}}, {"origin", []*inputValue{ox, oy}}, {"anchor", []*inputValue{ax, ay}}} {
				if item.key == "anchor" && kind.Peek() != "spring" {
					continue
				}
				for i, v := range item.fields {
					if i >= 2 && kind.Peek() == "field" || v == nil || strings.TrimSpace(v.Peek()) == "" {
						continue
					}
					n, err := numberField(v, -1e5, 1e5)
					if err != nil {
						return nil, nil, err
					}
					store.Ensure(rec, item.key)[[]string{"x", "y", "vx", "vy"}[i]] = n
				}
			}
			for key, v := range map[string]*inputValue{"plotId": plot, "trailId": trail, "readoutId": meter} {
				optString(rec, key, v.Peek())
			}
			if kind.Peek() == "spring" {
				optString(rec, "coilId", coil.Peek())
			}
			for _, timestr := range stringsOf(stops.Peek()) {
				n, err := strconv.ParseFloat(timestr, 64)
				if err != nil {
					return nil, nil, errors.New(d.T("dynEventsTip"))
				}
				rec["stopsMs"] = append(store.List(rec["stopsMs"]), n)
			}
			for _, row := range lines(events.Peek()) {
				terms := stringsOf(row)
				if len(terms) != 3 {
					return nil, nil, errors.New(d.T("dynEventsTip"))
				}
				t, err := strconv.ParseFloat(terms[0], 64)
				v, err2 := strconv.ParseFloat(terms[2], 64)
				if err != nil || err2 != nil {
					return nil, nil, errors.New(d.T("dynEventsTip"))
				}
				rec["events"] = append(store.List(rec["events"]), O{"atMs": t, "property": terms[1], "value": v})
			}
			end := int(store.Num(rec["durationMs"], 0) + store.Num(rec["startMs"], 0))
			opts := O{}
			if extend.Peek() && end > timeline {
				step := O{"type": "insert_step", "scene_id": d.scene, "after_step_id": nil, "step": O{"id": extraStep, "title": d.T("dynKind." + kind.Peek()), "ops": []any{}, "minDurationMs": end - timeline}}
				if steps := store.List(sc["steps"]); len(steps) > 0 {
					step["after_step_id"] = recID(store.Obj(steps[len(steps)-1]))
				}
				cmds = append(cmds, step)
				opts["previewStep"] = extraStep
			} else if d.cv.Index == 0 && len(d.cv.Plan.Steps) > 0 {
				opts["previewStep"] = recID(recAt(store.List(sc["steps"]), 0))
			}
			cmds = append(cmds, O{"type": "upsert_scene_item", "scene_id": d.scene, "collection": "simulations", "record": rec})
			return cmds, opts, nil
		}
	})
}
