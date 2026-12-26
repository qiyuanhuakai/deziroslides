package main

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type checkedSample struct {
	issue          O
	before, after  *ui.Bitmap
	stale, blocked bool
}

func (d *editDialog) evidenceText(x O) string {
	code := store.Str(x["code"])
	if x["cameraCrop"] == true {
		code = "visualCamera"
	}
	line := fmt.Sprintf("%v.%v   %s   ·   %s", x["page"], x["step"], d.T("visual"+store.Str(x["severity"])), d.T(code))
	if ms := store.Num(x["position_ms"], 0); ms > 0 {
		line += fmt.Sprintf("  %.0f ms", ms)
	}
	if id := store.Str(x["id"]); id != "" {
		line += "   ·   " + id
	}
	if o := store.Str(x["other"]); o != "" {
		line += " / " + o
	}
	return line
}
func (d *editDialog) framePair(before, after *ui.Bitmap, first, last string) {
	if before == nil && after == nil {
		return
	}
	if before == nil {
		d.header(last)
		showBitmap(after, 225)
		return
	}
	if after == nil {
		d.header(first)
		showBitmap(before, 225)
		return
	}
	d.pair(func() { d.header(first); showBitmap(before, 185) }, func() { d.header(last); showBitmap(after, 185) })
}

// Issues, samples and fixes must all be evaluated against the same options
// and revision. Changing scope invalidates even a completed before/after pair.
func (d *editDialog) visualForm() {
	d.width = 875
	report := ui.NewSignal[*O](nil)
	sample := ui.NewSignal[*checkedSample](nil)
	var scope, route, target, minimum *inputValue
	epoch := 0
	reset := func() { epoch++; report.Set(nil); sample.Set(nil); d.msg.Set(""); d.err.Set("") }
	apply := func(x O, cmds []any) {
		if d.busy.Peek() {
			return
		}
		args := O{"step": x["stepId"]}
		if page := store.Str(x["slideId"]); page != "" {
			args["focus"] = page
		}
		if id := store.Str(x["id"]); id != "" {
			args["select"] = []string{id}
		}
		if err := d.commands(cmds, args); err != nil {
			d.report(err)
			return
		}
		d.dismiss()
	}
	scan := func(issue O, fix bool) {
		if d.busy.Peek() {
			return
		}
		px, err := numberField(minimum, 0, 512)
		if err != nil {
			d.report(err)
			return
		}
		if issue == nil {
			reset()
		} else {
			sample.Set(nil)
		}
		token := epoch
		options := O{"target": target.Peek(), "language": d.Language, "min_projected_px": px}
		if d.local()["supplement"] == true {
			options["supplements"] = true
		}
		switch scope.Peek() {
		case "visualPage", "visualSelection":
			options["scene_id"] = d.scene
			options["include_hidden"] = true
			if scope.Peek() == "visualSelection" {
				options["element_ids"] = d.selection
			}
		case "route":
			options["route"] = route.Peek()
		}
		req := O{"revision": d.rev, "options": options}
		if issue != nil {
			req["sample"] = issue["sample"]
			if fix {
				req["commands"] = issue["suggested_operations"]
			}
		}
		payload := jsonText(req)
		var out O
		packet := &checkedSample{issue: issue}
		d.msg.Set(d.T("visualBusy"))
		d.async(func() error {
			data, err := d.api.Visual(payload)
			if err != nil {
				return err
			}
			if issue == nil {
				out = data
				return nil
			}
			packet.before = dataPicture(data["before"])
			packet.after = dataPicture(data["after"])
			packet.blocked = len(store.List(data["newBlocks"])) > 0
			for _, v := range store.List(data["remaining"]) {
				x := store.Obj(v)
				if x["code"] == issue["code"] && x["scene"] == issue["scene"] && x["step"] == issue["step"] && x["id"] == issue["id"] {
					packet.stale = true
				}
			}
			return nil
		}, func() {
			d.msg.Set("")
			if epoch != token {
				return
			}
			if issue == nil {
				report.Set(&out)
			} else {
				sample.Set(packet)
			}
		})
		d.progress(d.api.VisualProgress)
	}
	d.cancel = func() {
		if d.busy.Peek() {
			d.api.CancelVisual()
		}
	}
	d.build = func() {
		routes := store.List(d.deck()["routes"])
		scopes := []string{"visualPage", "visualBook"}
		if len(d.selection) > 0 {
			scopes = append(scopes, "visualSelection")
		}
		if len(routes) > 0 {
			scopes = append(scopes, "route")
		}
		d.pair(func() { scope = d.pick("semScope", "visualPage", d.choices(scopes...)) }, func() { target = d.selectEnum("visualTarget", "auto", "auto=visualAuto native=visualNative html=HTML") })
		route = ui.NewSignal(d.h.routeID)
		ui.Dynamic(func() {
			if scope.Get() == "route" {
				route = d.listSelect("route", d.h.routeID, routes, "")
				ui.Watch(route.Get, func(v, old string) {
					if v != old {
						reset()
					}
				})
			}
		})
		ui.Row().Style(centeredRow).Children(func() {
			ui.Text(d.T("visualReading")).Style(smallLabel)
			minimum = ui.NewSignal("16")
			d.Field(d.T("visualReading"), minimum).Style(s.Width(88))
			ui.Box().Style(fillRest)
			ui.Dynamic(func() { d.Button(d.T("visualStart"), true, d.busy.Get(), func() { scan(nil, false) }) })
		})
		for _, f := range []*inputValue{scope, target, minimum} {
			ui.Watch(f.Get, func(v, old string) {
				if v != old {
					reset()
				}
			})
		}
		ui.Watch(d.busy.Get, func(b, old bool) {
			if !b && old {
				d.msg.Set("")
			}
		})
		if d.kind == "layoutProblems" {
			scan(nil, false)
		}
		ui.Dynamic(func() {
			ptr := report.Get()
			if ptr == nil {
				d.hint(d.T("visualStandby"))
				return
			}
			data := *ptr
			d.hint(fmt.Sprintf("%s    %v / %v    ·    %v", d.T("visualChecked"), data["stopsChecked"], data["statesChecked"], data["renderer"]))
			d.hint(d.T("visualNotice"))
			if data["samplingLimited"] == true {
				d.hint(d.T("visualLimited"))
			}
			filter := d.pick("", "visualAll", d.choices("visualAll", "visualblock", "visualreview", "visualadvice", "visualIgnored"))
			ui.Dynamic(func() {
				status := filter.Get()
				ignored := status == "visualIgnored"
				list := store.List(data["issues"])
				if ignored {
					list = store.List(data["ignored"])
				}
				var rows []O
				for _, item := range list {
					x := store.Obj(item)
					if ignored || status == "visualAll" || status == "visual"+store.Str(x["severity"]) {
						rows = append(rows, x)
					}
				}
				if len(rows) == 0 {
					d.hint(d.T("visualClear"))
					return
				}
				selected := ui.NewSignal(0)
				ui.Dynamic(func() {
					index := selected.Get()
					x := rows[index]
					ui.Row().Style(centeredRow).Children(func() {
						d.Icon("prev", d.T("prev"), false, index == 0, func() { selected.Set(max(0, index-1)) })
						ui.Text(fmt.Sprintf("%d / %d", index+1, len(rows))).Style(smallLabel)
						d.Icon("next", d.T("next"), false, index+1 == len(rows), func() { selected.Set(min(index+1, len(rows)-1)) })
						ui.Text(d.evidenceText(x)).Style(fillRest, s.FontWeight(s.Bold), s.SingleLine(true)).Tooltip(d.evidenceText(x))
					})
					if len(rows) > 1 {
						ui.Column().Style(s.MaxHeight(130), s.NoShrink(true), s.Overflow(s.Scroll), s.Gap(3)).Children(func() {
							for i := index / 50 * 50; i < min(index/50*50+50, len(rows)); i++ {
								text := d.evidenceText(rows[i])
								d.Button(text, i == index, false, func() { selected.Set(i) }).Style(s.Width(s.Fill)).Tooltip(text)
							}
						})
					}
					detail := []string{}
					for _, k := range []string{"scene", "variant", "position_ms", "renderer"} {
						if v := valText(x[k]); v != "" {
							if k == "position_ms" {
								v += " ms"
							}
							detail = append(detail, v)
						}
					}
					d.hint(strings.Join(detail, " · "))
					ui.Dynamic(func() {
						busy := d.busy.Get()
						packet := sample.Get()
						if packet != nil && (packet.issue["sample"] != x["sample"] || packet.issue["code"] != x["code"] || packet.issue["id"] != x["id"] || packet.issue["other"] != x["other"] || packet.issue["view_id"] != x["view_id"]) {
							packet = nil
						}
						ops := store.List(x["suggested_operations"])
						ui.Row().Style(centeredRow).Children(func() {
							d.Button(d.T("visualJump"), false, busy, func() { d.locate(store.Str(x["scene"]), store.Str(x["id"]), int(store.Num(x["step"], 0))) })
							if x["sample"] != nil {
								d.Button(d.T("visualFrame"), false, busy, func() { scan(x, false) })
							}
							if store.Str(x["signature"]) != "" {
								d.Button(d.T(map[bool]string{true: "visualRestore", false: "visualIntent"}[ignored]), false, busy || d.h.readonly, func() {
									cmd := O{"type": "visual_intent", "element_id": x["id"], "scene_id": x["scene"], "step": x["step"], "other": x["other"], "code": x["code"], "signature": x["signature"], "clear": ignored}
									apply(x, []any{cmd})
								})
							}
							if !ignored && len(ops) > 0 {
								if packet == nil || packet.after == nil {
									d.Button(d.T("visualFix"), true, busy, func() { scan(x, true) })
								} else {
									d.Button(d.T("applyPatch"), true, busy || d.h.readonly || packet.blocked || packet.stale, func() { apply(x, ops) })
								}
							}
						})
						if packet != nil {
							d.framePair(packet.before, packet.after, "visualBefore", "visualAfter")
							if packet.after != nil {
								label := "visualRechecked"
								if packet.stale {
									label = "visualNoChange"
								}
								if packet.blocked {
									label = "visualConflict"
								}
								d.hint(d.T(label))
							}
						}
					})
					if ev := store.Obj(x["evidence"]); len(ev) > 0 {
						d.Area(d.T("visualAffected"), ui.NewSignal(indentJSON(ev)), true, true).Style(s.Height(90), s.NoShrink(true))
					}
				})
			})
		})
	}
}
