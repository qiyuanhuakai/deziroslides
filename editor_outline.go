package main

import (
	"cmp"
	"errors"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) briefForm() {
	tab := ui.NewSignal("briefTab")
	deck := d.deck()
	old := store.Obj(deck["brief"])
	var audience, duration, output, goal, materials, notes *inputValue
	var sections *rowEditor
	var delegate func(string) error
	rules := append([]any{}, store.List(deck["protections"])...)
	d.build = func() {
		d.tabs(tab, []string{"briefTab", "outlineTab", "taskTab"})
		tabPane(tab, "briefTab", func() {
			audience = d.field("briefAudience", store.Str(old["audience"]))
			d.pair(func() { duration = d.num("briefDuration", store.Num(old["durationMs"], 0)/60000) }, func() { output = d.field("briefOutput", store.Str(old["output"])) })
			goal = d.area("briefGoal", store.Str(old["goal"]), 79, false)
			materials = d.area("briefMaterials", strings.Join(vals(store.List(old["materials"])), "\n"), 78, false)
			notes = d.area("briefDecisions", store.Str(old["decisions"]), 78, false)
			d.hint(d.T("taskStore"))
		})
		tabPane(tab, "outlineTab", func() {
			sections = d.rowsForm("outlineItem", store.List(deck["outline"]), "", func() O { return O{"id": store.Unique("part"), "title": d.T("outlineNew")} }, func(v *rowEditor, row O) rowReader {
				title := d.field("outlineTitle", store.Str(row["title"]))
				page := d.pick("outlinePage", store.Str(row["slideId"]), append([]desktop.Choice{{ID: "", Label: d.T("semNone")}}, d.pageChoices()...))
				match := func(raw any) bool {
					rule := store.Obj(raw)
					return page.Peek() != "" && rule["slideId"] == page.Peek() && rule["property"] == "object" && rule["elementId"] == nil && rule["stepId"] == nil && rule["level"] == "locked"
				}
				var guard *ui.Signal[bool]
				ui.Dynamic(func() {
					guard = nil
					if page.Get() != "" {
						guard = d.flag("outlineProtect", slices.ContainsFunc(rules, match))
					}
				})
				fields := map[string]*inputValue{}
				for _, line := range [][2]string{{"question", "outlineQuestion"}, {"conclusion", "outlineConclusion"}, {"source", "outlineSources"}, {"visual", "outlineVisual"}, {"optional", "outlineOptional"}} {
					fields[line[0]] = d.field(line[1], store.Str(row[line[0]]))
				}
				seconds := d.num("outlineDuration", store.Num(row["durationMs"], 0)/1000)
				if v.index > 0 {
					d.Button(d.T("outlineMerge"), false, false, func() { v.merge(false, nil) })
				}
				return func() (O, error) {
					if strings.TrimSpace(title.Peek()) == "" {
						return nil, errors.New(d.T("outlineMissing"))
					}
					n, err := numberField(seconds, 0, 1e7)
					if err != nil {
						return nil, err
					}
					result := store.With(row, O{"title": title.Peek()})
					if n > 0 || row["durationMs"] != nil {
						result["durationMs"] = math.Round(n * 1000)
					}
					for k, f := range fields {
						optString(result, k, f.Peek())
					}
					optString(result, "slideId", page.Peek())
					if guard != nil && guard.Peek() != slices.ContainsFunc(rules, match) {
						if guard.Peek() {
							rules = append(rules, O{"id": store.Unique("guard"), "slideId": page.Peek(), "property": "object", "level": "locked"})
						} else {
							rules = slices.DeleteFunc(rules, match)
						}
					}
					return result, nil
				}
			})
			sections.mount()
		})
		tabPane(tab, "taskTab", func() { delegate = d.agentTask() })
	}
	d.apply = func() error {
		if tab.Peek() == "taskTab" {
			return delegate("bind")
		}
		rows, err := sections.collect()
		if err != nil {
			return err
		}
		n, err := numberField(duration, 0, 1e6)
		if err != nil {
			return err
		}
		brief := O{}
		for k, v := range old {
			brief[k] = v
		}
		for k, f := range map[string]*inputValue{"audience": audience, "output": output, "goal": goal, "decisions": notes} {
			optString(brief, k, f.Peek())
		}
		if n > 0 || old["durationMs"] != nil {
			brief["durationMs"] = math.Round(n * 60000)
		}
		if materials.Peek() != "" || old["materials"] != nil {
			brief["materials"] = append([]string{}, lines(materials.Peek())...)
		}
		var cs []any
		if (len(brief) > 0 || old != nil) && store.Digest(brief) != store.Digest(old) {
			cs = append(cs, O{"type": "set_brief", "brief": brief})
		}
		if (len(rows) > 0 || deck["outline"] != nil) && store.Digest(rows) != store.Digest(deck["outline"]) {
			cs = append(cs, O{"type": "set_outline", "outline": rows})
		}
		if (len(rules) > 0 || deck["protections"] != nil) && store.Digest(rules) != store.Digest(deck["protections"]) {
			cs = append(cs, O{"type": "edit_protections", "protections": rules})
		}
		if len(cs) == 0 {
			return nil
		}
		return d.commands(cs, nil)
	}
}
func (d *editDialog) agentTask() func(string) error {
	if d.h.mcpCancel == nil {
		d.hint(d.T("taskConnect"))
		return func(string) error { return errors.New("MCP_DISCONNECTED") }
	}
	d.hint(d.T("taskConnected"))
	active := d.h.authorPolicy
	if active.ID != "" {
		d.hint(d.T("taskActive") + " · " + cmp.Or(active.Reason, d.T("taskMode."+active.Mode)))
	}
	choices := "scene book"
	steps := store.List(d.local()["steps"])
	if len(d.selection) > 0 {
		choices = "selection " + choices
	}
	if len(steps) > 0 {
		choices += " step"
	}
	if len(store.List(d.local()["instances"])) > 0 {
		choices += " instances"
	}
	if len(store.List(d.deck()["datasets"])) > 0 {
		choices += " data"
	}
	mode := d.enum("taskMode", "proposal", "suggest proposal direct", "taskMode.")
	scope := d.enum("taskScope", "", choices, "semScope.")
	var record, first, last *inputValue
	ui.Dynamic(func() {
		switch scope.Get() {
		case "step":
			d.pair(func() { first = d.listSelect("semFrom", "", steps, "") }, func() { last = d.listSelect("semTo", recID(recAt(steps, len(steps)-1)), steps, "") })
		case "instances":
			record = d.listSelect("paramSelect", "", store.List(d.local()["instances"]), "")
		case "data":
			record = d.listSelect("semDataset", "", store.List(d.deck()["datasets"]), "")
		}
	})
	var properties []any
	for _, key := range strings.Fields("text layout style animation data notes camera") {
		properties = append(properties, O{"id": key})
	}
	label := func(o O) string { return d.T("semProp." + recID(o)) }
	var allow, preserve func() []string
	d.pair(func() { d.header("taskEdit"); allow = d.setOf(properties, []string{"text"}, label) }, func() { d.header("taskProtect"); preserve = d.setOf(properties, nil, label) })
	route := d.flag("taskRoute", false)
	reason := d.area("taskPurpose", "", 78, false)
	d.hint(d.T("taskGuard"))
	run := func(action string) error {
		task := store.Task{}
		if action == "bind" {
			target := O{"properties": append([]string{}, allow()...), "create_routes": route.Peek()}
			if len(allow()) == 0 && !route.Peek() {
				return errors.New(d.T("taskSelect"))
			}
			if scope.Peek() != "book" && scope.Peek() != "data" {
				target["scene_ids"] = []string{d.scene}
			}
			switch scope.Peek() {
			case "selection":
				target["element_ids"] = d.selection
			case "step":
				from := slices.IndexFunc(steps, func(o any) bool { return recID(store.Obj(o)) == first.Peek() })
				to := slices.IndexFunc(steps, func(o any) bool { return recID(store.Obj(o)) == last.Peek() })
				if from < 0 || to < from {
					return errors.New(d.T("invalid"))
				}
				ids := []string{}
				for _, it := range steps[from : to+1] {
					ids = append(ids, recID(store.Obj(it)))
				}
				target["step_ids"] = ids
			case "instances":
				target["instance_ids"] = []string{record.Peek()}
			case "data":
				target["dataset_ids"] = []string{record.Peek()}
			}
			task = store.Task{Mode: mode.Peek(), Scope: target, Reason: reason.Peek(), Constraints: O{"preserve_properties": append([]string{}, preserve()...)}}
		}
		payload := jsonText(O{"revision": d.rev, "action": action, "task": task})
		d.async(func() error { return d.api.AgentPolicy(payload) }, d.dismiss)
		return nil
	}
	ui.Row().Style(centeredRow).Children(func() {
		if active.ID != "" {
			d.Button(d.T("taskDone"), false, false, func() { d.report(run("end")) })
		}
		d.Button(d.T("taskDisconnect"), false, false, func() { d.report(run("disconnect")) })
	})
	return run
}

func (v *rowEditor) merge(beat bool, steps []any) {
	if v.index <= 0 {
		return
	}
	v.mutate(true, func() {
		a, b := recAt(v.rows, v.index-1), recAt(v.rows, v.index)
		out := store.With(a, O{"title": store.Str(a["title"]) + " · " + store.Str(b["title"]), "durationMs": store.Num(a["durationMs"], 0) + store.Num(b["durationMs"], 0)})
		for _, k := range []string{"question", "source", "publicText", "conclusion", "visual", "optional"} {
			if s := store.Str(b[k]); s != "" {
				out[k] = strings.TrimSpace(store.Str(a[k]) + "\n" + s)
			}
		}
		if beat {
			ids := append(normalizeData[[]string](a["stepIds"]), normalizeData[[]string](b["stepIds"])...)
			var result []string
			if slices.Contains(ids, "") {
				result = append(result, "")
			}
			for _, step := range steps {
				if id := recID(store.Obj(step)); slices.Contains(ids, id) {
					result = append(result, id)
				}
			}
			out["stepIds"] = normalizeData[[]any](result)
			entities := vals(store.List(a["entityIds"]))
			for _, k := range vals(store.List(b["entityIds"])) {
				if !slices.Contains(entities, k) {
					entities = append(entities, k)
				}
			}
			if len(entities) > 0 {
				out["entityIds"] = normalizeData[[]any](entities)
			}
		}
		v.rows[v.index-1] = out
		v.rows = slices.Delete(v.rows, v.index, v.index+1)
		v.index--
	})
}

func (d *editDialog) beatForm() {
	mode := ui.NewSignal("beatUnit")
	steps := store.List(d.local()["steps"])
	routes := store.List(d.deck()["routes"])
	required := map[string]bool{}
	for _, raw := range store.List(d.local()["events"]) {
		event := store.Obj(raw)
		on := store.Obj(event["on"])
		if event["required"] == true || slices.Contains([]string{"click", "activate", "control", "selection"}, store.Str(on["type"])) {
			required[store.Str(on["stepId"])] = true
		}
	}
	stepNames := func(step O) string {
		title := componentName(step)
		if required[recID(step)] {
			title += " · " + d.T("beatRequired")
		}
		return title
	}
	var builder *rowEditor
	var route, title *inputValue
	var stops func() []string
	fresh := store.Unique("route")
	d.build = func() {
		d.tabs(mode, []string{"beatUnit", "beatRoute"})
		tabPane(mode, "beatUnit", func() {
			d.hint(d.T("semActionsHint"))
			makeRow := func() O {
				first := recID(recAt(steps, max(0, d.cv.Index-1)))
				return O{"id": store.Unique("beat"), "title": d.T("beatNew"), "stepIds": []any{first}}
			}
			builder = d.rowsForm("beatSelect", store.List(d.local()["beats"]), "", makeRow, func(v *rowEditor, row O) rowReader {
				title := d.field("beatTitle", store.Str(row["title"]))
				question := d.field("outlineQuestion", store.Str(row["question"]))
				source := d.field("semSource", store.Str(row["source"]))
				body := d.area("beatPublic", store.Str(row["publicText"]), 80, false)
				duration := d.num("outlineDuration", store.Num(row["durationMs"], 0)/1000)
				route := d.listSelect("route", store.Str(row["routeId"]), routes, "defaultRoute")
				entities := store.List(d.deck()["entities"])
				if len(entities) > 0 {
					d.header("beatEntity")
				}
				choose := d.setOf(entities, vals(store.List(row["entityIds"])), componentName)
				d.header("beatStops")
				ids := normalizeData[[]string](row["stepIds"])
				selected := d.setOf(steps, ids, stepNames)
				base := ui.NewSignal(len(steps) == 0)
				if slices.Contains(ids, "") || len(steps) == 0 {
					base = d.flag("base", true)
				}
				if len(steps) > 1 {
					split := d.listSelect("beatSplit", "", steps, "semFind")
					d.Button(d.T("beatSplit"), false, false, func() {
						if split.Peek() == "" {
							return
						}
						v.mutate(true, func() {
							old := recAt(v.rows, v.index)
							all := normalizeData[[]string](old["stepIds"])
							idx := slices.Index(all, split.Peek())
							if idx <= 0 {
								return
							}
							ms := store.Num(old["durationMs"], 0)
							half := math.Floor(ms * float64(idx) / float64(len(all)))
							a := store.With(old, O{"stepIds": normalizeData[[]any](all[:idx]), "durationMs": half})
							b := store.With(old, O{"id": store.Unique("beat"), "title": store.Str(old["title"]) + " (2)", "stepIds": normalizeData[[]any](all[idx:]), "durationMs": ms - half})
							v.rows = slices.Replace(v.rows, v.index, v.index+1, any(a), any(b))
							v.index++
						})
					})
				}
				if v.index > 0 {
					d.Button(d.T("beatMerge"), false, false, func() { v.merge(true, steps) })
				}
				return func() (O, error) {
					keep := selected()
					if base.Peek() {
						keep = append([]string{""}, keep...)
					}
					if len(keep) == 0 || strings.TrimSpace(title.Peek()) == "" {
						return nil, errors.New(d.T("beatSelectSteps"))
					}
					n, err := numberField(duration, 0, 1e7)
					if err != nil {
						return nil, err
					}
					item := store.With(row, O{"title": title.Peek(), "durationMs": math.Round(n * 1000), "stepIds": normalizeData[[]any](keep), "entityIds": normalizeData[[]any](append([]string{}, choose()...))})
					for k, f := range map[string]*inputValue{"question": question, "source": source, "publicText": body, "routeId": route} {
						optString(item, k, f.Peek())
					}
					return item, nil
				}
			})
			builder.mount()
		})
		tabPane(mode, "beatRoute", func() {
			route = d.listSelect("beatSource", d.h.routeID, routes, "defaultRoute")
			title = d.field("beatName", d.T("beatRoute"))
			selected := []string{}
			for i, raw := range steps {
				if i == 0 || i == len(steps)-1 || i == len(steps)/2 || required[recID(store.Obj(raw))] {
					selected = append(selected, recID(store.Obj(raw)))
				}
			}
			d.header("beatStops")
			stops = d.setOf(steps, selected, stepNames)
			d.hint(d.T("beatPreserve"))
		})
	}
	d.single(func() (O, error) {
		if mode.Peek() == "beatUnit" {
			rows, err := builder.collect()
			if err != nil {
				return nil, err
			}
			return d.setScene(O{"beats": rows}), nil
		}
		if len(stops()) == 0 || strings.TrimSpace(title.Peek()) == "" {
			return nil, errors.New(d.T("beatSelectSteps"))
		}
		c := O{"type": "derive_route", "scene_id": d.scene, "target_route": fresh, "title": title.Peek(), "stops": stops(), "preserve_source": true}
		optString(c, "source_route", route.Peek())
		return c, nil
	})
}
