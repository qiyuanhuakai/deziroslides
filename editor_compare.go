package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type comparisonForm struct {
	*editDialog
	columns, stages   *rowEditor
	sources           []any
	created           []any
	sampleLink        O
	mode, arrangement *inputValue
	linked, cue       *ui.Signal[bool]
	initial           []string
}

func (d *editDialog) comparison() {
	d.width = 756
	sc := d.local()
	c := &comparisonForm{editDialog: d, initial: normalizeData[[]string](sc["initialViewIds"])}
	for _, v := range store.List(d.deck()["scenes"]) {
		if recID(store.Obj(v)) != d.scene || slices.ContainsFunc(store.List(sc["views"]), func(raw any) bool { return store.Obj(raw)["sceneId"] == d.scene }) {
			c.sources = append(c.sources, v)
		}
	}
	c.columns = d.rowsForm("viewLabel", store.List(sc["views"]), "", c.addView, c.columnFields)
	c.stages = d.rowsForm("phaseLabel", store.List(sc["stages"]), "", func() O {
		return O{"id": store.Unique("stage"), "title": fmt.Sprintf("%s %d", d.T("phaseLabel"), len(c.stages.rows)+1)}
	}, c.phaseFields)
	tab := ui.NewSignal("compareColumns")
	d.build = func() {
		d.pair(func() {
			mode := cmp.Or(store.Str(sc["mode"]), "four")
			if sc["mode"] == nil && len(c.columns.rows) == 2 {
				mode = "pair"
			}
			c.mode = d.enum("compareMode", mode, "four pair single focus overview summary row", "compare_")
		}, func() { c.arrangement = d.enum("compareArrange", store.Str(sc["arrangement"]), "row grid", "compare_") })
		d.pair(func() { c.linked = d.flag("cameraLink", sc["linked"] == true) }, func() { c.cue = d.flag("compareCue", len(store.List(sc["steps"])) == 0 && len(c.stages.rows) == 0) })
		ui.Dynamic(func() {
			k := tab.Get()
			ui.Row().Style(centeredRow).Children(func() {
				for _, name := range []string{"compareColumns", "comparePhases", "compareFirstStart"} {
					d.Button(d.T(name), k == name, false, func() {
						if tab.Peek() == name {
							return
						}
						if e := c.flush(); e != nil {
							d.report(e)
							return
						}
						c.columns.read = nil
						c.stages.read = nil
						d.report(nil)
						tab.Set(name)
					})
				}
			})
			switch k {
			case "compareColumns":
				ui.Dynamic(func() {
					c.columns.revision.Get()
					if len(c.columns.rows) == 0 {
						d.hint(d.T("newCompareHint"))
						if len(c.stages.rows) == 0 {
							d.Button(d.T("newCompare"), false, false, func() { c.columns.mutate(false, c.starter) })
						}
					} else {
						d.hint(d.T("compareCover"))
					}
				})
				c.columns.mount()
				d.hint(d.T("compareHint"))
			case "comparePhases":
				if len(c.columns.rows) == 0 {
					d.hint(d.T("compareSetup"))
					return
				}
				c.stages.mount()
				d.hint(d.T("phaseMapTip"))
				ui.Row().Style(centeredRow).Children(func() {
					for _, fraction := range []float64{0, .25, .5, .75, 1} {
						d.Button(fmt.Sprintf("%g%%", 100*fraction), false, false, func() { c.previewStage(fraction) })
					}
				})
			default:
				if len(c.columns.rows) == 0 {
					d.hint(d.T("compareSetup"))
					return
				}
				c.initial = c.order()
				repaint := ui.NewSignal(0)
				ui.Dynamic(func() {
					repaint.Get()
					var opts []desktop.Choice
					for _, rv := range c.columns.rows {
						view := store.Obj(rv)
						opts = append(opts, desktop.Choice{ID: recID(view), Label: componentName(view)})
					}
					for k, id := range c.initial {
						label := d.T([]string{"compareFirstStart", "compareSecondStart"}[k])
						d.header([]string{"compareFirstStart", "compareSecondStart"}[k])
						d.Select(label, id, opts, func(value string) {
							if j := slices.Index(c.initial, value); j >= 0 {
								c.initial[j] = c.initial[k]
							}
							c.initial[k] = value
							repaint.Set(repaint.Peek() + 1)
						})
					}
				})
			}
		})
	}
	d.transaction(c.compile)
}

func (c *comparisonForm) order() []string {
	var ids []string
	add := func(id string) {
		if len(ids) < 2 && !slices.Contains(ids, id) && lookup(c.columns.rows, id) != nil {
			ids = append(ids, id)
		}
	}
	for _, id := range c.initial {
		add(id)
	}
	for _, raw := range c.columns.rows {
		add(recID(store.Obj(raw)))
	}
	return ids
}
func (c *comparisonForm) flush() error {
	if err := c.columns.save(); err != nil {
		return err
	}
	return c.stages.save()
}
func (c *comparisonForm) blankScene() O {
	source := O{"id": store.Unique("lane"), "title": fmt.Sprintf("%s %d", c.T("viewLabel"), len(c.columns.rows)+1), "base": O{"elements": []any{}}, "steps": []any{}}
	c.created = append(c.created, source)
	c.sources = append(c.sources, source)
	return source
}
func (c *comparisonForm) addView() O {
	var source O
	for _, v := range c.sources {
		sid := recID(store.Obj(v))
		if sid != c.scene && !slices.ContainsFunc(c.columns.rows, func(q any) bool { return store.Obj(q)["sceneId"] == sid }) {
			source = store.Obj(v)
			break
		}
	}
	if source == nil {
		source = c.blankScene()
	}
	return O{"id": store.Unique("view"), "sceneId": recID(source), "title": componentName(source)}
}
func (c *comparisonForm) columnFields(v *rowEditor, row O) rowReader {
	d := c.editDialog
	var title, source *inputValue
	d.pair(func() { source = d.listSelect("sceneSource", store.Str(row["sceneId"]), c.sources, "") }, func() { title = d.field("columnTitle", store.Str(row["title"])) })
	d.Button(d.T("blankCompare"), false, false, func() {
		v.mutate(true, func() {
			fresh := c.blankScene()
			v.rows[v.index] = store.With(store.Obj(v.rows[v.index]), O{"sceneId": recID(fresh), "title": fresh["title"], "stages": O{}})
		})
	})
	region := store.Obj(row["region"])
	crop := d.flag("compareCrop", region != nil)
	var adaptive *ui.Signal[bool]
	var accent *inputValue
	xy := numericFields{}
	w, h := store.Viewport(d.deck())
	ui.Column().Style(s.Gap(7), s.NoShrink(true)).Hidden(func() bool { return !crop.Get() }).Children(func() {
		d.pair(func() { xy.add(d, "x", "x", store.Num(region["x"], 0), 0, w) }, func() { xy.add(d, "y", "y", store.Num(region["y"], 0), 0, h) })
		d.pair(func() { xy.add(d, "w", "width", store.Num(region["w"], w), .001, w) }, func() { xy.add(d, "h", "height", store.Num(region["h"], h), .001, h) })
		adaptive = d.flag("compareAdaptive", row["adaptive"] == true)
		accent = d.field("compareAccent", store.Str(row["accent"]))
		d.hint(d.T("compareAdaptiveHint"))
	})
	return func() (O, error) {
		out := store.With(row, O{"title": title.Peek(), "sceneId": source.Peek()})
		if row["sceneId"] != source.Peek() {
			delete(out, "stages")
		}
		if crop.Peek() {
			r := O{}
			if err := xy.read(r); err != nil {
				return nil, err
			}
			if store.Num(r["x"], 0)+store.Num(r["w"], 0) > w+.00001 || store.Num(r["y"], 0)+store.Num(r["h"], 0) > h+.00001 {
				return nil, errors.New(d.T("cropInvalid"))
			}
			out["region"] = r
			if row["adaptive"] != nil || adaptive.Peek() {
				out["adaptive"] = adaptive.Peek()
			}
			optString(out, "accent", strings.TrimSpace(accent.Peek()))
		} else {
			delete(out, "region")
			delete(out, "adaptive")
		}
		return out, nil
	}
}
func sourcePoint(steps []any, x any) string {
	if id, ok := x.(string); ok {
		return id
	}
	return recID(recAt(steps, int(store.Num(x, 0))-1))
}
func (c *comparisonForm) mapping(phase, view O, index int) any {
	if val, ok := store.Obj(view["stages"])[recID(phase)]; ok {
		return val
	}
	if index == 0 {
		return ""
	}
	source := lookup(c.sources, store.Str(view["sceneId"]))
	if step := recAt(store.List(source["steps"]), index-1); step != nil {
		return step["id"]
	}
	return nil
}
func (c *comparisonForm) phaseFields(phases *rowEditor, phase O) rowReader {
	d := c.editDialog
	var name, ms *inputValue
	d.pair(func() { name = d.field("phaseTitle", store.Str(phase["title"])) }, func() { ms = d.num("stageTravelMs", store.Num(phase["durationMs"], 0)) })
	opts := []desktop.Choice{{ID: " ", Label: d.T("stageOrder")}, {ID: "", Label: d.T("base")}}
	for _, v := range store.List(d.local()["steps"]) {
		o := store.Obj(v)
		opts = append(opts, desktop.Choice{ID: recID(o), Label: componentName(o)})
	}
	sid := " "
	if store.Has(phase, "stepId") {
		sid = store.Str(phase["stepId"])
	}
	stop := d.pick("phaseStop", sid, opts)
	readers := []func() any{}
	for _, rv := range c.columns.rows {
		view := store.Obj(rv)
		src := lookup(c.sources, store.Str(view["sceneId"]))
		steps := store.List(src["steps"])
		val := c.mapping(phase, view, phases.index)
		k := "phaseFixed"
		a, b := val, val
		if span := store.List(val); len(span) > 0 {
			k = "phaseRange"
			a, b = span[0], span[len(span)-1]
		} else if val == nil {
			k = "noStage"
		}
		d.header(componentName(view))
		var kind, start, end *inputValue
		ui.Row().Style(centeredRow).Children(func() {
			ui.Column().Style(fillRest).Children(func() { kind = d.enum("", k, "phaseFixed phaseRange noStage", "") })
			ui.Column().Style(fillRest).Hidden(func() bool { return kind.Get() == "noStage" }).Children(func() {
				start = d.listSelect("", sourcePoint(steps, a), steps, "base")
			})
			ui.Column().Style(fillRest).Hidden(func() bool { return kind.Get() != "phaseRange" }).Children(func() {
				end = d.listSelect("", sourcePoint(steps, b), steps, "base")
			})
		})
		readers = append(readers, func() any {
			switch kind.Peek() {
			case "noStage":
				return nil
			case "phaseRange":
				return []any{start.Peek(), end.Peek()}
			}
			return start.Peek()
		})
	}
	return func() (O, error) {
		duration, err := numberField(ms, 0, 3600000)
		if err != nil {
			return nil, err
		}
		out := store.With(phase, O{"title": name.Peek()})
		if duration > 0 || phase["durationMs"] != nil {
			out["durationMs"] = duration
		}
		if stop.Peek() == " " {
			delete(out, "stepId")
		} else {
			out["stepId"] = stop.Peek()
		}
		for i, read := range readers {
			view := recAt(c.columns.rows, i)
			m := store.Copy(store.Obj(view["stages"]))
			m[recID(phase)] = read()
			c.columns.rows[i] = store.With(view, O{"stages": m})
		}
		return out, nil
	}
}

func (c *comparisonForm) previewStage(progress float64) {
	if phase := recAt(c.stages.rows, c.stages.index); phase != nil {
		c.simulateDraft(c.cv.Index, []O{{"type": "setStage", "stageId": recID(phase), "progress": progress}})
	}
}

func (c *comparisonForm) compile() ([]any, O, error) {
	if err := c.flush(); err != nil {
		return nil, nil, err
	}
	var cmds []any
	active := map[string]bool{}
	views := []any{}
	for _, raw := range c.columns.rows {
		view := store.Obj(raw)
		active[store.Str(view["sceneId"])] = true
		m := O{}
		for i, s := range c.stages.rows {
			phase := store.Obj(s)
			m[recID(phase)] = c.mapping(phase, view, i)
		}
		views = append(views, store.With(view, O{"stages": m}))
	}
	for _, src := range c.created {
		if o := store.Obj(src); active[recID(o)] {
			cmds = append(cmds, upsert("scenes", o))
		}
	}
	if c.sampleLink != nil {
		members := []any{}
		for _, p := range linkPoints(c.sampleLink) {
			if active[store.Str(p["sceneId"])] {
				members = append(members, p)
			}
		}
		if len(members) > 1 {
			cmds = append(cmds, upsert("links", store.With(c.sampleLink, O{"members": members})))
		}
	}
	sc := c.local()
	patch := O{"views": views, "stages": c.stages.rows, "mode": c.mode.Peek(), "linked": c.linked.Peek(), "arrangement": c.arrangement.Peek()}
	if sc["initialViewIds"] != nil || len(c.initial) > 0 || slices.Contains([]string{"single", "pair", "focus"}, c.mode.Peek()) {
		patch["initialViewIds"] = append([]string{}, c.order()...)
	}
	if c.cue.Peek() && len(views) > 0 {
		steps := slices.Clone(store.List(sc["steps"]))
		for j := len(steps) + 1; j < len(c.stages.rows); j++ {
			p := recAt(c.stages.rows, j)
			steps = append(steps, O{"id": "cue_" + recID(p), "title": p["title"], "ops": []any{}})
		}
		if len(steps) > len(store.List(sc["steps"])) {
			patch["steps"] = steps
		}
	}
	return append(cmds, c.setScene(patch)), nil, nil
}

// Each lane has a different number of updates. Keep the same object ID in
// each scene so the example also exercises scene-qualified selections.
func (c *comparisonForm) starter() {
	w, h := store.Viewport(c.deck())
	u := math.Min(w/1280, h/720)
	a, b, z := store.Unique("stage"), store.Unique("stage"), store.Unique("stage")
	c.stages.rows = []any{
		O{"id": a, "title": c.T("compareStart")},
		O{"id": b, "title": c.T("compareMove"), "durationMs": 1400.},
		O{"id": z, "title": c.T("compareEnd")},
	}
	var marks []any
	for i, color := range []string{"#2554AC", "#047568", "#A54E1E", "#6F49A0"} {
		name := string(rune('A' + i))
		title := c.T("viewLabel") + " " + name
		x, y := w/2, h/2
		id := store.Unique("lane")
		el := []any{
			O{"id": "track", "type": "shape", "shape": "rect", "x": x - 7*u, "y": y - 210*u, "w": 14 * u, "h": 420 * u, "style": O{"bg": "#E3EAF4", "radius": 7 * u}},
			O{"id": "goal", "type": "shape", "shape": "ellipse", "x": x - 56*u, "y": y + 154*u, "w": 112 * u, "h": 112 * u, "style": O{"bg": "#E3EAF4"}},
			O{"id": "point", "type": "shape", "shape": "ellipse", "name": c.T("linkDefault") + " " + name, "x": x - 56*u, "y": y - 266*u, "w": 112 * u, "h": 112 * u, "text": name, "style": O{"fontSize": 50 * u, "fontWeight": 700., "color": "#FFFFFF", "bg": color}},
		}
		steps := []any{}
		for j := 0; j <= i; j++ {
			op := O{"op_id": store.Unique("op"), "action": "update", "targetId": "point", "set": O{"y": y + (420*float64(j+1)/float64(i+1)-266)*u}, "at": 0., "anim": O{"type": "morph", "duration": 520., "ease": "linear"}}
			steps = append(steps, O{"id": store.Unique("step"), "title": fmt.Sprintf("%s %d", c.T("compareMove"), j+1), "ops": []any{op}})
		}
		src := O{"id": id, "title": title, "base": O{"elements": el}, "steps": steps}
		c.sources = append(c.sources, src)
		c.created = append(c.created, src)
		span := []any{recID(recAt(steps, 0)), recID(recAt(steps, i))}
		c.columns.rows = append(c.columns.rows, O{"id": store.Unique("view"), "title": title, "sceneId": id, "accent": color,
			"region": O{"x": x - 148*u, "y": y - 316*u, "w": 296 * u, "h": 632 * u}, "stages": O{a: "", b: span, z: span[1]}})
		marks = append(marks, O{"sceneId": id, "elementId": "point"})
	}
	c.stages.index = 1
	c.sampleLink = O{"id": store.Unique("link"), "members": marks, "title": c.T("linkDefault")}
}
