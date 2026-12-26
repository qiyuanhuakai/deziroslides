package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Keep conditional fields mounted while editing so hiding an option and
// showing it again retains its value and its text-input history.
func showWhen(test func() bool, mount func()) {
	ui.Column().Style(s.Gap(7), s.Align(s.Stretch), s.NoShrink(true)).Hidden(func() bool { return !test() }).Children(mount)
}

func (d *editDialog) spaceStyle() {
	settings := store.Obj(d.local()["spatial"])
	toggles := map[string]*ui.Signal[bool]{}
	var focus, description *inputValue
	d.build = func() {
		for _, id := range []string{"shadows", "transparency", "parallax", "depthOfField"} {
			on, ok := settings[id].(bool)
			if !ok {
				on = id == "shadows" || id == "transparency"
			}
			toggles[id] = d.flag("space_"+id, on)
		}
		showWhen(toggles["depthOfField"].Get, func() { focus = d.num("focusZ", store.Num(settings["focusZ"], 0)) })
		description = d.area("spatialSummary", store.Str(settings["description"]), 96, false)
		d.hint(d.T("spatialSummaryHint"))
	}
	d.single(func() (O, error) {
		out := store.Copy(settings)
		for k, field := range toggles {
			out[k] = field.Peek()
		}
		if toggles["depthOfField"].Peek() {
			z, err := numberField(focus, -1e8, 1e8)
			if err != nil {
				return nil, err
			}
			out["focusZ"] = z
		}
		optString(out, "description", description.Peek())
		return d.setScene(O{"spatial": out}), nil
	})
}

func (d *editDialog) spaceContainers() {
	layer := d.kind == "spaceLayers"
	key, label, add := "planes", "planeName", "addPlane"
	if layer {
		key, label, add = "layers", "layerName", "addInfoLayer"
	}
	sc := d.local()
	all := store.List(sc[key])
	state := d.stateAt()
	members := store.List(store.Obj(sc["base"])["elements"])
	if layer {
		members = d.objectChoices()
	}
	owner := func(o O) string {
		if layer {
			return store.Str(o["layerId"])
		}
		return cmp.Or(store.Str(o["planeId"]), store.Str(o["parentId"]))
	}
	var candidates []any
	current := ""
	for _, raw := range members {
		o := store.Obj(raw)
		id := recID(o)
		if state.Elements[id]["x-locked"] == true || o["locked"] == true {
			continue
		}
		if !layer && (o["type"] == "edge" || store.Str(o["containerId"]) != "" || store.Str(o["parentId"]) != "" && lookup(all, owner(o)) == nil) {
			continue
		}
		candidates = append(candidates, o)
		if slices.Contains(d.selection, id) && current == "" {
			current = owner(o)
		}
	}
	if lookup(all, d.targetID()) != nil {
		current = d.targetID()
	}
	if current == "" {
		current = recID(recAt(all, 0))
	}
	newID := store.Unique(key)
	d.recordForm(label, current, all, add, func(old O) editDraft {
		w, h := store.Viewport(d.deck())
		defaults := O{"pivotX": w / 2, "pivotY": h / 2, "scale": 1., "opacity": 1.}
		id := cmp.Or(recID(old), newID)
		title := d.field("name", cmp.Or(store.Str(old["title"]), fmt.Sprintf("%s %d", d.T(label), len(all)+1)))
		on := d.flag("initiallyVisible", old["visible"] != false)
		nums := numericFields{}
		var picked func() []string
		var assigned []string
		for _, raw := range candidates {
			o := store.Obj(raw)
			if owner(o) == id || slices.Contains(d.selection, recID(o)) {
				assigned = append(assigned, recID(o))
			}
		}
		showMembers := func() {
			ui.Column().Style(s.MaxHeight(213), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
				picked = d.setOf(candidates, assigned, func(o O) string { return d.elementTitle(o) })
			})
		}
		if layer {
			d.header("targetObjects")
			showMembers()
		} else {
			tab := ui.NewSignal("spaceTargets")
			d.tabs(tab, []string{"spaceTargets", "spatial"})
			tabPane(tab, "spaceTargets", showMembers)
			tabPane(tab, "spatial", func() {
				addCoord := func(k string) func() {
					return func() {
						low, hi := -1e8, 1e8
						if k == "scale" {
							low = .00001
						}
						if k == "opacity" {
							low, hi = 0, 1
						}
						def := store.Num(defaults[k], 0)
						if old != nil && strings.HasPrefix(k, "pivot") {
							def = 0
						}
						nums.add(d, k, k, store.Num(old[k], def), low, hi)
					}
				}
				for _, row := range [][2]string{{"x", "y"}, {"z", "scale"}, {"rotateX", "rotateY"}, {"rotateZ", "opacity"}, {"pivotX", "pivotY"}} {
					d.pair(addCoord(row[0]), addCoord(row[1]))
				}
				d.Button(d.T("resetPose"), false, false, func() {
					for k, n := range nums {
						n.v.Set(numStr(store.Num(defaults[k], 0)))
					}
				})
			})
		}
		drop := ui.NewSignal(false)
		if old != nil {
			drop = d.flag("delete", false)
			showWhen(drop.Get, func() { d.hint(d.T("dropLayerHelp")) })
		}
		return func() ([]any, O, error) {
			var cmds []any
			item := store.With(old, O{"id": id, "title": title.Peek(), "visible": on.Peek()})
			if !drop.Peek() {
				if e := nums.read(item); e != nil {
					return nil, nil, e
				}
				if old == nil {
					cmds = append(cmds, sceneRecord(d.scene, key, item))
				}
			}
			var joined, removed []any
			ids := picked()
			for _, raw := range candidates {
				o := store.Obj(raw)
				target := recID(o)
				before, after := owner(o) == id, slices.Contains(ids, target) && !drop.Peek()
				if before == after {
					continue
				}
				if layer {
					cmd := patchObject(d.scene, target, O{})
					if after {
						cmd["patch"] = O{"layerId": id}
					} else {
						cmd["unset"] = []string{"layerId"}
					}
					cmds = append(cmds, cmd)
				} else if after {
					joined = append(joined, target)
				} else {
					removed = append(removed, target)
				}
			}
			if len(joined) > 0 {
				cmds = append(cmds, O{"type": "assign_plane", "scene_id": d.scene, "element_ids": joined, "plane_id": id})
			}
			if len(removed) > 0 {
				cmds = append(cmds, O{"type": "assign_plane", "scene_id": d.scene, "element_ids": removed})
			}
			if drop.Peek() {
				cmds = append(cmds, removeRecord(d.scene, key, id))
			} else if old != nil {
				cmds = append(cmds, sceneRecord(d.scene, key, item))
			}
			return cmds, nil, nil
		}
	})
}
func (d *editDialog) elementTitle(o O) string {
	title := cmp.Or(store.Str(o["x-name"]), store.Str(o["name"]), store.Str(o["title"]), shortLabel(o), d.T(store.Str(o["type"])))
	if o["x-plane"] == true && title == "" {
		title = d.T("planeName")
	}
	if title == "" || title == recID(o) {
		return recID(o)
	}
	words := []rune(strings.Join(strings.Fields(title), " "))
	return string(words[:min(45, len(words))]) + "  ·  " + recID(o)
}

func (d *editDialog) spaceTags() {
	state := d.stateAt()
	var rows []any
	for _, raw := range d.objectChoices() {
		item := store.Obj(raw)
		object := state.Elements[recID(item)]
		if object != nil && object["x-locked"] != true && item["locked"] != true && item["type"] != "group" {
			rows = append(rows, raw)
		}
	}
	if len(rows) == 0 {
		d.noForm("needSelection")
		return
	}
	id := d.targetID()
	if lookup(rows, id) == nil {
		id = recID(recAt(rows, 0))
	}
	d.recordForm("targetObjects", id, rows, "", func(item O) editDraft {
		if item == nil {
			return func() ([]any, O, error) { return nil, nil, errors.New(d.T("needSelection")) }
		}
		edge := item["type"] == "edge"
		a, z := store.Obj(item["anchor"]), store.Obj(item["semanticZoom"])
		next := O{}
		flags := map[string]*ui.Signal[bool]{}
		var follow, hide *inputValue
		var enabled, arrow, behind, fixed *ui.Signal[bool]
		fields := numericFields{}
		anchors := map[string]numericFields{}
		if edge {
			enabled = d.flag("edgeAnchors", a != nil)
		} else {
			d.pair(func() { flags["billboard"] = d.flag("billboard", item["billboard"] == true) }, func() { flags["slice"] = d.flag("slice", item["slice"] == true) })
			var targets []any
			for _, raw := range rows {
				q := store.Obj(raw)
				if recID(q) != recID(item) && q["type"] != "edge" {
					targets = append(targets, raw)
				}
			}
			follow = d.listSelect("anchorTarget", store.Str(a["targetId"]), targets, "noAnchor")
			showWhen(func() bool { return follow.Get() == "" }, func() { flags["screenFixed"] = d.flag("screenFixed", item["screenFixed"] == true) })
		}
		showWhen(func() bool {
			if edge {
				return enabled.Get()
			}
			return follow.Get() != ""
		}, func() {
			ratio := func(id, label string, pt O, u float64) {
				d.header(label)
				n := numericFields{}
				d.pair(func() { n.add(d, "u", "x", store.Num(pt["u"], u), 0, 1) }, func() { n.add(d, "v", "y", store.Num(pt["v"], .5), 0, 1) })
				anchors[id] = n
			}
			if edge {
				d.pair(func() { arrow = d.flag("edgeArrow", a["arrow"] != false) }, func() { behind = d.flag("edgeBehind", a["behind"] == true) })
				ratio("from", "anchor_from", store.Obj(a["from"]), 1)
				ratio("to", "anchor_to", store.Obj(a["to"]), 0)
			} else {
				ratio("", "anchorRatio", a, .5)
				d.pair(func() { fields.add(d, "dx", "offsetdx", store.Num(a["dx"], 0), -1e8, 1e8) }, func() { fields.add(d, "dy", "offsetdy", store.Num(a["dy"], -55), -1e8, 1e8) })
				fixed = d.flag("fixedLabel", a["fixed"] == true)
			}
			hide = d.selectEnum("hiddenAnchor", cmp.Or(store.Str(a["hidden"]), "hide"), "hide boundary=toEdge")
		})
		zoom := ui.NewSignal(false)
		levels := map[string]*inputValue{}
		invisible := map[string]*ui.Signal[bool]{}
		limits := numericFields{}
		if slices.Contains([]string{"text", "shape"}, store.Str(item["type"])) {
			zoom = d.flag("semanticZoom", z != nil)
			showWhen(zoom.Get, func() {
				d.hint(d.T("semanticHint"))
				d.pair(func() { limits.add(d, "labelAt", "labelAt", store.Num(z["labelAt"], 90), 0, 1e7) }, func() { limits.add(d, "detailAt", "detailAt", store.Num(z["detailAt"], 220), 0, 1e7) })
				limits.add(d, "hysteresis", "hysteresis", store.Num(z["hysteresis"], 5), 0, 1e6)
				for _, k := range []string{"overview", "label", "detail"} {
					d.pair(func() { levels[k] = d.field("level_"+k, store.Str(z[k])) }, func() { invisible[k] = d.flag("hide", z[k] == false) })
				}
			})
		}
		return func() ([]any, O, error) {
			next = O{}
			var unset []string
			for k, v := range flags {
				if v.Peek() {
					next[k] = true
				} else if store.Has(item, k) {
					unset = append(unset, k)
				}
			}
			if edge && enabled.Peek() || !edge && follow.Peek() != "" {
				point := store.With(a, O{"hidden": hide.Peek()})
				if edge {
					point["arrow"] = arrow.Peek()
					point["behind"] = behind.Peek()
				} else {
					point["targetId"] = follow.Peek()
					point["fixed"] = fixed.Peek()
					delete(next, "screenFixed")
					if item["screenFixed"] == true && !slices.Contains(unset, "screenFixed") {
						unset = append(unset, "screenFixed")
					}
					if e := fields.read(point); e != nil {
						return nil, nil, e
					}
				}
				for id, n := range anchors {
					q := point
					if id != "" {
						q = store.Copy(store.Obj(a[id]))
						point[id] = q
					}
					if e := n.read(q); e != nil {
						return nil, nil, e
					}
				}
				next["anchor"] = point
			} else if a != nil {
				unset = append(unset, "anchor")
			}
			if zoom.Peek() {
				cfg := store.Copy(z)
				if e := limits.read(cfg); e != nil {
					return nil, nil, e
				}
				for k, v := range levels {
					if invisible[k].Peek() {
						cfg[k] = false
					} else {
						optString(cfg, k, v.Peek())
					}
				}
				next["semanticZoom"] = cfg
			} else if z != nil && len(levels) > 0 {
				unset = append(unset, "semanticZoom")
			}
			cmd := patchObject(d.scene, recID(item), next)
			if len(unset) > 0 {
				cmd["unset"] = unset
			}
			return []any{cmd}, O{"select": []string{recID(item)}}, nil
		}
	})
}
