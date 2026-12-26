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
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type linkPoint struct{ scene, object string }

func linkPoints(o O) []O {
	var result []O
	for _, k := range []string{"members", "from", "to"} {
		sides := store.List(o[k])
		if m := store.Obj(o[k]); m != nil {
			sides = []any{m}
		}
		for _, m := range sides {
			if p := store.Obj(m); p != nil {
				result = append(result, p)
			}
		}
	}
	return result
}

func (d *editDialog) linkSets() {
	original := store.List(d.deck()["links"])
	initial := ""
	for _, raw := range original {
		for _, p := range linkPoints(store.Obj(raw)) {
			if p["sceneId"] == d.scene && slices.Contains(d.selection, store.Str(p["elementId"])) {
				initial = recID(store.Obj(raw))
				break
			}
		}
		if initial != "" {
			break
		}
	}
	var edits *rowEditor
	edits = d.rowsForm("compareLinks", original, initial, func() O {
		members := []any{}
		for _, id := range d.selection {
			members = append(members, O{"sceneId": d.scene, "elementId": id})
		}
		return O{"id": store.Unique("link"), "title": fmt.Sprintf("%s %d", d.T("compareLinks"), len(edits.rows)+1), "members": members}
	}, d.linkFields)
	d.width = 810
	d.build = func() {
		d.hint(d.T("compareLinkHint"))
		edits.mount()
	}
	d.transaction(func() ([]any, O, error) {
		list, err := edits.collect()
		if err != nil {
			return nil, nil, err
		}
		var cmds []any
		for _, v := range original {
			if id := recID(store.Obj(v)); lookup(list, id) == nil {
				cmds = append(cmds, removeRecord("", "links", id))
			}
		}
		for _, v := range list {
			entry := store.Obj(v)
			if len(linkPoints(entry)) < 2 {
				return nil, nil, errors.New(d.T("linkMin"))
			}
			if store.Digest(lookup(original, recID(entry))) != store.Digest(entry) {
				cmds = append(cmds, upsert("links", entry))
			}
		}
		return cmds, nil, nil
	})
}

func (d *editDialog) linkFields(_ *rowEditor, row O) rowReader {
	title := d.field("compareLinkName", store.Str(row["title"]))
	selected := map[linkPoint]bool{}
	var keys []linkPoint
	for _, p := range linkPoints(row) {
		k := linkPoint{store.Str(p["sceneId"]), store.Str(p["elementId"])}
		if !selected[k] {
			keys = append(keys, k)
			selected[k] = true
		}
	}
	touched := false
	current := ui.NewSignal(0)
	members := func() []O {
		vals := []O{}
		for _, k := range keys {
			if selected[k] {
				vals = append(vals, O{"sceneId": k.scene, "elementId": k.object})
			}
		}
		return vals
	}
	var repaint func()
	flip := func(k linkPoint) {
		if _, ok := selected[k]; !ok {
			keys = append(keys, k)
		}
		touched = true
		selected[k] = !selected[k]
		current.Set(current.Peek() + 1)
		if repaint != nil {
			repaint()
		}
	}
	scenes := store.List(d.deck()["scenes"])
	init := cmp.Or(store.Str(recAt(store.List(d.local()["views"]), 0)["sceneId"]), d.scene)
	var src, query *inputValue
	d.pair(func() { src = d.listSelect("sceneSource", init, scenes, "") }, func() { query = d.field("linkSearch", "") })
	ui.Dynamic(func() {
		sid := src.Get()
		scene := lookup(scenes, sid)
		items := store.Definitions(scene)
		page := ui.NewSignal(0)
		ui.Watch(query.Get, func(_, _ string) { page.Set(0) })
		d.pair(func() {
			repaint = nil
			plan, err := d.h.doc.Read().InspectScene(sid)
			if err != nil {
				d.report(err)
				return
			}
			ev, err := stage.NewEvaluator(plan)
			if err != nil {
				d.report(err)
				return
			}
			_, renderer := stage.Select(plan, "stageNative")
			i := d.pick("step", strconv.Itoa(len(plan.Steps)), d.stopOptions(plan))
			var board ui.Element
			var frame *stage.Frame
			board = ui.Box().Style(s.Width(s.Fill), s.Height(208), s.Radius(6), s.Overflow(s.Clip), s.Cursor(s.CursorPointer)).
				Draw(func(p *ui.Painter, b ui.Rect) {
					if frame != nil {
						renderer.Paint(p, b, &stage.Delta{Frame: *frame})
					}
				}).
				OnPointer(func(e ui.PointerEvent) {
					if e.Kind != ui.PointerPress || e.Button != 0 || frame == nil {
						return
					}
					r := screenRect(board.Bounds(), frame.Width, frame.Height)
					if r.W <= 0 || r.H <= 0 {
						return
					}
					h := frame.Hit((e.X-r.X)*frame.Width/r.W, (e.Y-r.Y)*frame.Height/r.H, 4, nil)
					if h.Frame != nil && h.ID() != "" {
						flip(linkPoint{h.Frame.Scene, h.ID()})
					}
				})
			repaint = func() {
				if frame != nil {
					frame.Highlights = members()
					board.Repaint()
				}
			}
			load := func() {
				index, _ := strconv.Atoi(i.Peek())
				frame, err = ev.Sample(index, math.Inf(1), nil)
				d.report(err)
				repaint()
			}
			load()
			ui.Watch(i.Get, func(_, _ string) { load() })
		}, func() {
			ui.Dynamic(func() {
				current.Get()
				filter := strings.ToLower(strings.TrimSpace(query.Get()))
				list := []desktop.Choice{}
				for _, item := range items {
					id := recID(item)
					label := strings.TrimSpace(cmp.Or(store.Str(item["name"]), shortLabel(item), d.T(store.Str(item["type"]))) + "  ·  " + id)
					if id != "" && strings.Contains(strings.ToLower(label), filter) {
						list = append(list, desktop.Choice{ID: id, Label: label})
					}
				}
				if len(list) == 0 {
					d.hint(d.T("linkEmpty"))
					return
				}
				const pageSize = 30
				count := (len(list) + pageSize - 1) / pageSize
				num := min(count-1, page.Get())
				if count > 1 {
					ui.Row().Style(centeredRow).Children(func() {
						d.Button(d.T("prev"), false, num < 1, func() { page.Set(num - 1) })
						d.hint(fmt.Sprintf("%d / %d", num+1, count))
						d.Button(d.T("next"), false, num >= count-1, func() { page.Set(num + 1) })
					})
				}
				ui.Column().Style(s.Height(252), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
					for _, entry := range list[num*pageSize : min(len(list), (num+1)*pageSize)] {
						k := linkPoint{sid, entry.ID}
						d.Toggle(entry.Label, selected[k], func(bool) { flip(k) }).Style(s.NoShrink(true))
					}
				})
			})
		})
	})
	ui.Dynamic(func() {
		current.Get()
		d.hint(fmt.Sprintf("%d %s", len(members()), d.T("linkCount")))
		ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
			for _, pair := range keys {
				if selected[pair] {
					name := componentName(lookup(scenes, pair.scene)) + " / " + pair.object + "   ×"
					d.Button(name, false, false, func() { flip(pair) })
				}
			}
		})
	})
	return func() (O, error) {
		out := store.With(row, O{"title": title.Peek()})
		if touched {
			delete(out, "from")
			delete(out, "to")
			out["members"] = normalizeData[[]any](members())
		}
		return out, nil
	}
}
