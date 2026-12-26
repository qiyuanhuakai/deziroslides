package main

import (
	"cmp"
	"errors"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"slices"
	"strconv"
	"strings"
)

// A mounted field is not a change. ui.Watch also fires once on mount.
func watchChange[T comparable](read func() T, fn func(T, T)) {
	started := false
	ui.Watch(read, func(v, prev T) {
		if started {
			fn(v, prev)
		}
		started = true
	})
}

type mapEdit struct {
	*editDialog
	canvas     *mapCanvas
	tiles      []*atlasTile
	frames     map[string]O
	changed    map[string]bool
	sections   map[string]O
	routes     []any
	routeID    string
	routeDirty map[string]bool
	active     *inputValue
	use        *ui.Signal[bool]
	tab        *inputValue
	redraw     *ui.Signal[int]
}

func (d *editDialog) spaceMap() {
	d.width = 1080
	doc := d.deck()
	w, h := store.Viewport(doc)
	m := &mapEdit{editDialog: d, frames: map[string]O{}, changed: map[string]bool{}, sections: map[string]O{}, active: ui.NewSignal(d.page), tab: ui.NewSignal("mapCoordinate"), redraw: ui.NewSignal(0), routeDirty: map[string]bool{}, use: ui.NewSignal(false)}
	pages, rows := []any{}, 0
	for _, raw := range store.List(doc["sections"]) {
		section := store.Obj(raw)
		key := recID(section)
		m.sections[key] = store.Copy(section)
		ids := store.List(section["slideIds"])
		for j, item := range ids {
			id := store.Str(item)
			o := store.Find(doc, "slides", id)
			if o == nil {
				continue
			}
			f := store.Copy(store.Obj(o["frame"]))
			m.frames[id] = f
			pages = append(pages, id)
			m.tiles = append(m.tiles, &atlasTile{id: id, number: len(pages), title: componentName(o), scene: store.Str(o["sceneId"]), section: key, box: mapRect(f, w*1.13*float64(j%5), h*1.23*float64(rows+j/5), w, h)})
		}
		rows += (len(ids) + 4) / 5
	}
	aux := 0
	for _, raw := range store.List(doc["scenes"]) {
		scene := store.Obj(raw)
		sid := recID(scene)
		if d.h.doc.Read().Book.Roots[sid] != nil {
			continue
		}
		id := "scene/" + sid
		f := store.Copy(store.Obj(scene["frame"]))
		m.frames[id] = f
		m.tiles = append(m.tiles, &atlasTile{id: id, title: componentName(scene), scene: sid, box: mapRect(f, -w*1.26, h*1.23*float64(aux), w, h)})
		aux++
	}
	if len(m.tiles) == 0 {
		d.noForm("mapNotFound")
		return
	}
	m.canvas = makeMap(d.Prefs, m.tiles)
	m.canvas.thumbs = &d.thumbs
	m.canvas.selected = []string{m.active.Peek()}
	m.canvas.change = m.selectIDs
	m.canvas.moved = m.move
	m.routes = normalizeData[[]any](doc["routes"])
	m.routeID = d.h.routeID
	if lookup(m.routes, m.routeID) == nil {
		m.routeID = ""
	}
	m.routes = append(m.routes, O{"id": store.Unique("route"), "title": d.T("routeNew"), "slideIds": pages})
	m.canvas.path = m.path()
	m.canvas.actions = func(id string) []desktop.Command {
		return []desktop.Command{
			{Label: d.T("mapLink"), Disabled: m.canvas.by[id].number == 0, Run: m.addToRoute},
			{Label: d.T("mapCapture"), Run: m.capture},
			{Label: d.T("mapGoEdit"), Run: m.goEdit},
		}
	}
	d.build = m.buildMap
	d.transaction(m.compile)
	apply := d.apply
	d.apply = func() error {
		if err := apply(); err != nil {
			return err
		}
		if m.use.Peek() {
			return d.h.act("page.route", cmp.Or(m.routeID, "defaultRoute"))
		}
		return nil
	}
}

func (m *mapEdit) refresh() {
	var visible []*atlasTile
	seen := map[string]bool{}
	for _, tile := range m.tiles {
		tile.folded = 0
		group := ""
		for key, limit := tile.section, len(m.sections); key != "" && limit > 0; limit-- {
			sec := m.sections[key]
			if sec["spaceCollapsed"] == true {
				group = key
			}
			key = store.Str(sec["spaceParentId"])
		}
		if group == "" {
			visible = append(visible, tile)
			continue
		}
		if seen[group] {
			continue
		}
		seen[group] = true
		sec := m.sections[group]
		first := tile
		if t := m.canvas.by[store.Str(sec["spaceOverviewId"])]; t != nil {
			first = t
		}
		cover := *first
		cover.title = componentName(sec)
		cover.section = group
		cover.folded = len(store.List(sec["slideIds"]))
		visible = append(visible, &cover)
	}
	m.canvas.tiles = visible
	m.canvas.plane.Repaint()
}
func (m *mapEdit) selectIDs(ids []string) {
	if len(ids) == 0 {
		return
	}
	m.active.Set(ids[0])
	for key, limit := m.canvas.by[ids[0]].section, len(m.sections); key != "" && limit > 0; limit-- {
		sec := m.sections[key]
		if sec == nil {
			break
		}
		delete(sec, "spaceCollapsed")
		key = store.Str(sec["spaceParentId"])
	}
	m.refresh()
	m.redraw.Set(m.redraw.Peek() + 1)
}
func (m *mapEdit) move(ids []string) {
	for _, id := range ids {
		b := m.canvas.by[id].box
		frame := m.frames[id]
		frame["x"], frame["y"] = float64(b.X), float64(b.Y)
		m.changed[id] = true
	}
	m.redraw.Set(m.redraw.Peek() + 1)
}
func (m *mapEdit) capture() {
	for _, tile := range m.tiles {
		m.changed[tile.id] = true
	}
	m.msg.Set(m.T("mapCapture") + fmt.Sprintf("   ·   %d", len(m.tiles)))
}
func (m *mapEdit) path() []string {
	row := lookup(m.routes, m.routeID)
	if row == nil {
		row = recAt(m.routes, len(m.routes)-1)
	}
	return vals(store.List(row["slideIds"]))
}
func (m *mapEdit) changeRoute(key string, value any) {
	if m.routeID == "" {
		m.routeID = recID(recAt(m.routes, len(m.routes)-1))
	}
	row := lookup(m.routes, m.routeID)
	row[key] = value
	m.routeDirty[m.routeID] = true
	m.canvas.path = m.path()
	m.canvas.plane.Repaint()
}
func (m *mapEdit) addToRoute() {
	path := m.path()
	for _, key := range m.canvas.selected {
		if t := m.canvas.by[key]; t != nil && t.number > 0 {
			path = append(path, key)
		}
	}
	m.changeRoute("slideIds", normalizeData[[]any](path))
	m.tab.Set("mapTrail")
	m.redraw.Set(m.redraw.Peek() + 1)
}
func (m *mapEdit) goEdit() {
	if err := m.apply(); err != nil {
		m.report(err)
		return
	}
	m.dismiss()
	tile := m.canvas.by[m.active.Peek()]
	if tile.number > 0 {
		m.fail(m.h.act("page.select", tile.id))
	} else {
		m.locate(tile.scene, "", 0)
	}
}
func (m *mapEdit) buildMap() {
	d := m.editDialog
	c := m.canvas
	d.hint(d.T("mapDrag"))
	ui.Row().Style(s.Gap(17), s.Align(s.Start), s.NoShrink(true)).Children(func() {
		ui.Column().Style(fillRest, s.Gap(9), s.Align(s.Stretch)).Children(func() {
			c.toolbar()
			c.mount(s.Of(s.Height(356), s.NoShrink(true)))
			m.refresh()
			d.Button(d.T("mapCapture"), false, false, m.capture)
		})
		ui.Column().Style(s.Width(s.Percent(39)), s.Gap(7), s.MinWidth(260), s.Align(s.Stretch)).Children(func() {
			current := ui.NewSignal("")
			d.Field(d.T("mapFind"), current).Style(s.Width(s.Fill))
			ui.Dynamic(func() {
				q := strings.ToLower(strings.TrimSpace(current.Get()))
				opts := []desktop.Choice{}
				for _, t := range m.tiles {
					title := t.title
					if t.number > 0 {
						title = fmt.Sprintf("%d   %s", t.number, t.title)
					} else {
						title = d.T("subscene") + "   ·   " + title
					}
					if strings.Contains(strings.ToLower(title+" "+store.Str(m.sections[t.section]["title"])), q) {
						opts = append(opts, desktop.Choice{ID: t.id, Label: title})
					}
				}
				if len(opts) == 0 {
					d.hint(d.T("mapNotFound"))
					return
				}
				id := m.active.Get()
				selectID := func(id string) { c.choose([]string{id}); c.actionsFit(true) }
				ui.Row().Style(centeredRow).Children(func() {
					d.Select(d.T("mapFind"), id, opts, selectID).Style(fillRest)
					d.Button(d.T("mapGo"), false, false, func() { selectID(opts[0].ID) })
				})
			})
			d.tabs(m.tab, []string{"mapCoordinate", "mapNest", "mapTrail"})
			ui.Dynamic(func() {
				m.redraw.Get()
				tile := c.by[m.active.Get()]
				if tile == nil {
					return
				}

				switch m.tab.Get() {
				case "mapNest":
					m.chapter(tile)
				case "mapTrail":
					m.routeFields(tile)
				default:
					m.coordinates(tile)
				}
			})
		})
	})
	d.footer = func() { d.Button(d.T("mapGoEdit"), false, d.busy.Get(), m.goEdit) }
}
func (m *mapEdit) coordinates(tile *atlasTile) {
	d := m.editDialog
	f := m.frames[tile.id]
	b := tile.box

	add := func(k, label string, initial float32) func() {
		return func() {
			sig := d.num(label, store.Num(f[k], float64(initial)))

			watchChange(sig.Get, func(text, _ string) {
				f[k] = text
				m.changed[tile.id] = true
				n, err := strconv.ParseFloat(text, 64)
				if err != nil || n < -1e9 || n > 1e9 {
					return
				}
				if (k == "w" || k == "h") && n <= 0 {
					return
				}
				f[k] = n
				tile.box = mapRect(f, float64(tile.box.X), float64(tile.box.Y), float64(tile.box.W), float64(tile.box.H))
				m.canvas.plane.Repaint()
			})
		}
	}
	d.pair(add("x", "x", b.X), add("y", "y", b.Y))
	d.pair(add("w", "width", b.W), add("h", "height", b.H))
	if tile.number > 0 {
		d.Toggle(d.T("mapPersonal"), f["private"] == true, func(value bool) { f["private"] = value; m.changed[tile.id] = true })
		note := d.area("mapPositionNote", store.Str(f["note"]), 72, false)
		watchChange(note.Get, func(note, _ string) { f["note"] = note; m.changed[tile.id] = true })
		d.Button(d.T("mapLink"), false, false, m.addToRoute)
	}
}
func (m *mapEdit) chapter(tile *atlasTile) {
	d := m.editDialog
	sec := m.sections[tile.section]
	if sec == nil {
		d.hint(d.T("subscene"))
		return
	}
	d.header("mapNest")
	d.hint(componentName(sec))
	parents := []desktop.Choice{{ID: "", Label: d.T("mapRoot")}}
	for _, raw := range store.List(d.deck()["sections"]) {
		o := store.Obj(raw)
		if recID(o) != tile.section {
			parents = append(parents, desktop.Choice{ID: recID(o), Label: componentName(o)})
		}
	}
	d.Select(d.T("mapParent"), store.Str(sec["spaceParentId"]), parents, func(id string) { optString(sec, "spaceParentId", id); m.refresh() })
	var choices []any
	for _, raw := range store.List(sec["slideIds"]) {
		choices = append(choices, store.Find(d.deck(), "slides", store.Str(raw)))
	}
	top := d.listSelect("mapOverview", store.Str(sec["spaceOverviewId"]), choices, "none")
	watchChange(top.Get, func(k, _ string) { optString(sec, "spaceOverviewId", k); m.refresh() })
	d.Toggle(d.T("mapFold"), sec["spaceCollapsed"] == true, func(on bool) {
		if on {
			sec["spaceCollapsed"] = true
		} else {
			delete(sec, "spaceCollapsed")
		}
		m.refresh()
	})
}
func (m *mapEdit) routeFields(tile *atlasTile) {
	d := m.editDialog
	selected := d.listSelect("route", m.routeID, m.routes, "defaultRoute")
	watchChange(selected.Get, func(id, _ string) {
		m.routeID = id
		m.canvas.path = m.path()
		m.canvas.plane.Repaint()
		m.redraw.Set(m.redraw.Peek() + 1)
	})
	row := lookup(m.routes, m.routeID)
	if row != nil {
		title := d.field("routeTitle", store.Str(row["title"]))
		watchChange(title.Get, func(title, _ string) { m.changeRoute("title", title) })
	}
	d.Toggle(d.T("mapUseRoute"), m.use.Peek(), m.use.Set)
	d.Button(d.T("mapLink"), false, tile.number == 0, m.addToRoute)
	path := m.path()
	ui.Column().Style(s.MaxHeight(192), s.Gap(6), s.Overflow(s.Scroll)).Children(func() {
		for i, key := range path {
			row := m.canvas.by[key]
			if row == nil {
				continue
			}
			write := func(ids []string) {
				m.changeRoute("slideIds", normalizeData[[]any](ids))
				m.redraw.Set(m.redraw.Peek() + 1)
			}
			ui.Row().Style(centeredRow).Children(func() {
				d.Button(fmt.Sprintf("%d   %s", i+1, row.title), false, false, func() { m.canvas.choose([]string{key}); m.canvas.actionsFit(true) }).Style(fillRest, s.NoShrink(false))
				for _, dir := range []int{-1, 1} {
					j := i + dir
					icon := "↑"
					if dir > 0 {
						icon = "↓"
					}
					d.Button(icon, false, j < 0 || j >= len(path), func() { q := slices.Clone(path); q[i], q[j] = q[j], q[i]; write(q) })
				}
				d.Button("×", false, false, func() { write(slices.Delete(slices.Clone(path), i, i+1)) })
			})
		}
	})
}
func (m *mapEdit) compile() ([]any, O, error) {
	var cmds []any
	for _, tile := range m.tiles {
		if !m.changed[tile.id] {
			continue
		}
		b := tile.box
		patch := store.With(m.frames[tile.id], O{"x": float64(b.X), "y": float64(b.Y), "w": float64(b.W), "h": float64(b.H)})
		for _, k := range []string{"x", "y", "w", "h"} {
			if _, invalid := m.frames[tile.id][k].(string); invalid {
				return nil, nil, fmt.Errorf("%s · %s · %s", tile.title, k, m.T("invalid"))
			}
		}
		if tile.number > 0 {
			cmds = append(cmds, updateSlide(tile.id, O{"frame": patch}))
		} else {
			cmds = append(cmds, O{"type": "set_scene", "scene_id": tile.scene, "patch": O{"frame": patch}})
		}
	}
	for _, raw := range store.List(m.deck()["sections"]) {
		old := store.Obj(raw)
		id := recID(old)
		section := m.sections[id]
		patch := O{}
		var unset []string
		for _, k := range []string{"spaceParentId", "spaceOverviewId", "spaceCollapsed"} {
			if old[k] != section[k] {
				if section[k] == nil {
					unset = append(unset, k)
				} else {
					patch[k] = section[k]
				}
			}
		}
		if len(patch)+len(unset) > 0 {
			cmd := O{"type": "update_section", "section_id": id, "patch": patch}
			if len(unset) > 0 {
				cmd["unset"] = unset
			}
			cmds = append(cmds, cmd)
		}
	}
	for _, raw := range m.routes {
		route := store.Obj(raw)
		id := recID(route)
		if m.routeDirty[id] || m.use.Peek() && id == m.routeID && store.Find(m.deck(), "routes", id) == nil {
			if len(store.List(route["slideIds"])) == 0 || strings.TrimSpace(store.Str(route["title"])) == "" {
				return nil, nil, errors.New(m.T("routeNone"))
			}
			cmds = append(cmds, upsert("routes", route))
		}
	}
	return cmds, nil, nil
}
