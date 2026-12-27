package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"math"
	"slices"
	"strings"
)

type atlasTile struct {
	id, scene, title, section string
	number                    int
	box                       ui.Rect
	folded                    int
}

func mapRect(data O, x, y, w, h float64) ui.Rect {
	return ui.Rect{X: float32(store.Num(data["x"], x)), Y: float32(store.Num(data["y"], y)), W: max(1, float32(store.Num(data["w"], w))), H: max(1, float32(store.Num(data["h"], h)))}
}
func atRect(b ui.Rect, x, y float32) bool { return x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H }
func overlaps(a, b ui.Rect) bool {
	return a.X < b.X+b.W && a.X+a.W > b.X && a.Y < b.Y+b.H && a.Y+a.H > b.Y
}

type mapCanvas struct {
	desktop.Prefs
	tiles          []*atlasTile
	by             map[string]*atlasTile
	path, selected []string
	plane          ui.Element
	renderer       *stage.Renderer
	thumbs         *thumbnailBank
	cx, cy, z      float32

	marquee *ui.Rect
	snap    *ui.Signal[bool]
	change  func([]string)
	moved   func([]string)
	actions func(string) []desktop.Command
}

func makeMap(p desktop.Prefs, tiles []*atlasTile) *mapCanvas {
	m := &mapCanvas{Prefs: p, tiles: tiles, by: map[string]*atlasTile{}, renderer: stage.NewRenderer(), snap: ui.NewSignal(true)}
	for _, t := range tiles {
		m.by[t.id] = t
	}
	return m
}
func (m *mapCanvas) fit(b ui.Rect, selection bool) {
	var box ui.Rect
	for _, t := range m.tiles {
		if selection && !slices.Contains(m.selected, t.id) {
			continue
		}
		q := t.box
		if box.W == 0 {
			box = q
			continue
		}
		x, y := min(box.X, q.X), min(box.Y, q.Y)
		box = ui.Rect{X: x, Y: y, W: max(q.X+q.W, box.X+box.W) - x, H: max(q.Y+q.H, box.Y+box.H) - y}
	}
	if box.W == 0 || b.W <= 1 || b.H <= 1 {
		return
	}
	m.cx = box.X + box.W/2
	m.cy = box.Y + box.H/2
	m.z = max(.000001, min((b.W-38)/box.W, (b.H-45)/box.H))
}
func (m *mapCanvas) tile(b, r ui.Rect) ui.Rect {
	return ui.Rect{X: b.X + b.W/2 + (r.X-m.cx)*m.z, Y: b.Y + b.H/2 + (r.Y-m.cy)*m.z, W: r.W * m.z, H: r.H * m.z}
}
func (m *mapCanvas) center(b ui.Rect, t *atlasTile) (float32, float32) {
	v := m.tile(b, t.box)
	return v.X + v.W/2, v.Y + v.H/2
}

// Pointer and wheel events are relative to the element. The painter
// receives a window rectangle, so only drawing includes its offset.
func (m *mapCanvas) viewport() ui.Rect { v := m.plane.Bounds(); return ui.Rect{W: v.W, H: v.H} }
func (m *mapCanvas) pick(x, y float32) *atlasTile {
	for i := len(m.tiles) - 1; i >= 0; i-- {
		t := m.tiles[i]
		if atRect(m.tile(m.viewport(), t.box), x, y) {
			return t
		}
	}
	return nil
}
func (m *mapCanvas) paint(p *ui.Painter, b ui.Rect) {
	if m.z <= 0 {
		m.fit(b, false)
	}
	if m.z <= 0 {
		return
	}
	fg, bg, accent, edge := s.RGB(31, 45, 72), s.RGB(238, 242, 250), s.RGB(19, 110, 226), s.RGB(157, 173, 202)
	if m.Dark {
		fg, bg, accent, edge = s.RGB(236, 240, 255), s.RGB(22, 29, 43), s.RGB(130, 182, 255), s.RGB(81, 97, 129)
	}
	p.Fill(b, bg, 6)
	for i := 1; i < len(m.path); i++ {
		a, c := m.by[m.path[i-1]], m.by[m.path[i]]
		if a == nil || c == nil {
			continue
		}
		x, y := m.center(b, a)
		u, v := m.center(b, c)
		drawSegment(p, x, y, u, v, 2, edge)
	}
	for _, t := range m.tiles {
		r := m.tile(b, t.box)
		if !overlaps(r, b) {
			continue
		}
		selected := slices.Contains(m.selected, t.id)
		color, width := edge, float32(1)
		if selected {
			color, width = accent, 2.5
		}
		if t.folded > 1 {
			p.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 4, W: r.W, H: r.H}, edge, 5)
		}
		if r.H < 16 || r.W < 20 {
			p.Fill(r, color, 2)
			continue
		}
		p.Fill(r, s.RGB(255, 255, 255), 5)
		if m.thumbs != nil && t.number > 0 && r.W >= 36 {
			m.thumbs.draw(m.plane, t.id, p, r)
		}
		text := t.title
		if t.number > 0 {
			text = fmt.Sprintf("%02d   %s", t.number, text)
		}
		if t.folded > 0 {
			text = fmt.Sprintf("▸  %s  ·  %d", t.title, t.folded)
		}
		if r.W < 88 && t.number > 0 {
			text = fmt.Sprint(t.number)
		}
		n := max(2, int(r.W/8))
		runes := []rune(strings.Join(strings.Fields(text), " "))
		if len(runes) > n {
			runes = append(runes[:n-1], '…')
		}
		if r.W > 26 {
			strip := ui.Rect{X: r.X, Y: r.Y + r.H - min(24, r.H), W: r.W, H: min(24, r.H)}
			paper, ink := bg, fg
			if selected {
				paper, ink = s.RGB(16, 98, 205), s.RGB(255, 255, 255)
			}
			p.Fill(strip, paper, 3)
			strip.X += 4
			strip.W -= 8
			m.renderer.Label(p, strip, string(runes), 12, 600, ink, "center")
		}
		p.Border(r, color, width, 5)
	}
	if m.marquee != nil {
		box := *m.marquee
		box.X += b.X
		box.Y += b.Y
		p.Fill(box, s.RGBA(34, 110, 237, .14), 3)
		p.Border(box, accent, 1, 3)
	}
}
func (m *mapCanvas) choose(ids []string) {
	if len(ids) == 0 {
		return
	}
	m.selected = ids
	if m.change != nil {
		m.change(ids)
	}
	m.plane.Repaint()
}
func (m *mapCanvas) zoom(k, x, y float32) {
	b := m.viewport()
	old := m.z
	if old <= 0 {
		return
	}
	m.z = max(.000001, min(24, old*k))
	m.cx += (x - b.X - b.W/2) * (1/old - 1/m.z)
	m.cy += (y - b.Y - b.H/2) * (1/old - 1/m.z)
	m.plane.Repaint()
}
func (m *mapCanvas) actionsFit(selected bool) { m.fit(m.viewport(), selected); m.plane.Repaint() }
func (m *mapCanvas) toolbar() {
	ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
		for _, k := range []float32{.8, 1.25} {
			label := "−"
			if k > 1 {
				label = "＋"
			}
			m.Button(label, false, false, func() { b := m.viewport(); m.zoom(k, b.X+b.W/2, b.Y+b.H/2) })
		}
		m.Button(m.T("mapFit"), false, false, func() { m.actionsFit(false) })
		m.Button(m.T("mapFocus"), false, false, func() { m.actionsFit(true) })
		if m.moved != nil {
			m.Toggle(m.T("mapSnap"), true, m.snap.Set)
		}
	})
}
func (m *mapCanvas) mount(layout s.Attr) {
	var down, pan, drag bool
	var x, y, cx, cy float32
	var origin map[string]ui.Rect
	m.plane = ui.Box().Focusable().Label(m.T("spaceMap")).Style(s.Width(s.Fill), s.Overflow(s.Clip), s.Radius(6), layout).
		Draw(m.paint).OnScroll(func(e ui.ScrollEvent) bool {
		if e.Mods&(ui.Ctrl|ui.Cmd) != 0 || m.moved == nil {
			m.zoom(float32(math.Exp(-float64(e.DY)*.003)), e.X, e.Y)
		} else if m.z > 0 {
			m.cx += e.DX / m.z
			m.cy += e.DY / m.z
			m.plane.Repaint()
		}
		return true
	}).OnPointer(func(e ui.PointerEvent) {
		if m.z <= 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			m.plane.Focus()
			item := m.pick(e.X, e.Y)
			extend := e.Mods&ui.Shift != 0
			if item != nil {
				if item.folded > 0 && m.moved != nil && e.Button == 0 {
					m.choose([]string{item.id})
					return
				}
				if extend && m.moved != nil {
					next := slices.Clone(m.selected)
					if i := slices.Index(next, item.id); i >= 0 && len(next) > 1 {
						next = slices.Delete(next, i, i+1)
					} else if i < 0 {
						next = append(next, item.id)
					}
					m.choose(next)
				} else if !slices.Contains(m.selected, item.id) || m.moved == nil {
					m.choose([]string{item.id})
				}
			}
			if e.Button != 0 {
				return
			}
			down = true
			drag = false
			x, y = e.X, e.Y
			cx, cy = m.cx, m.cy
			pan = m.moved == nil || item == nil && !extend
			origin = map[string]ui.Rect{}
			if !pan && item != nil {
				for _, id := range m.selected {
					if t := m.by[id]; t != nil {
						origin[id] = t.box
					}
				}
			}
		case ui.PointerMove:
			if !down {
				return
			}
			dx, dy := e.X-x, e.Y-y
			if !drag && dx*dx+dy*dy < 9 {
				return
			}
			drag = true
			if pan {
				m.cx = cx - dx/m.z
				m.cy = cy - dy/m.z
			} else if len(origin) == 0 {
				m.marquee = &ui.Rect{X: min(x, e.X), Y: min(y, e.Y), W: max(dx, -dx), H: max(dy, -dy)}
			} else {
				dx /= m.z
				dy /= m.z
				if m.snap.Peek() && e.Mods&ui.Alt == 0 {
					first := origin[m.selected[0]]
					dx = roundMap(first.X+dx, 24) - first.X
					dy = roundMap(first.Y+dy, 24) - first.Y
				}
				for id, q := range origin {
					q.X = roundMap(q.X+dx, .01)
					q.Y = roundMap(q.Y+dy, .01)
					m.by[id].box = q
				}
			}
			m.plane.Repaint()
		case ui.PointerRelease, ui.PointerCancel:
			if !down {
				return
			}
			down = false
			if e.Kind == ui.PointerCancel {
				for id, rect := range origin {
					m.by[id].box = rect
				}
				m.cx = cx
				m.cy = cy
			} else if m.marquee != nil {
				var ids []string
				for _, tile := range m.tiles {
					if overlaps(*m.marquee, m.tile(m.viewport(), tile.box)) {
						ids = append(ids, tile.id)
					}
				}
				m.choose(ids)
			} else if !pan && drag && len(origin) > 0 {
				m.moved(m.selected)
			}
			m.marquee = nil
			m.plane.Repaint()
		}
	})
	m.ContextMenu(m.plane, nil, func() []desktop.Command {
		list := []desktop.Command{
			{Label: m.T("mapFit"), Run: func() { m.actionsFit(false) }},
			{Label: m.T("mapFocus"), Run: func() { m.actionsFit(true) }},
		}
		if m.actions != nil && len(m.selected) > 0 {
			list = append(list, m.actions(m.selected[0])...)
		}
		return list
	})
}
func roundMap(v, step float32) float32 {
	return float32(math.Round(float64(v)/float64(step)) * float64(step))
}

// Public playback only sees the route-filtered frames. If the route visits a
// page twice, selecting that page on the board stays on the current visit.
func (a *audienceSurface) playbackMap(selected *ui.Signal[int], jump func(bool)) {
	p := a.show.public
	layout := store.Obj(store.Obj(p.Doc["meta"])["x-map"])
	width, height := store.Viewport(p.Doc)
	tiles := []*atlasTile{}
	path := []string{}
	indices := map[string][]int{}
	for index, pos := range p.Stops {
		if pos.Index != 0 {
			continue
		}
		id := pos.SlideID
		page := store.Obj(layout[id])
		path = append(path, id)
		if len(indices[id]) == 0 {
			j := len(tiles)
			tiles = append(tiles, &atlasTile{id: id, number: pos.Number, scene: pos.SceneID, title: pos.Title,
				box: mapRect(page, width*1.13*float64(j%5), height*1.23*float64(j/5), width, height)})
		}
		if index < len(p.Steps) && p.Steps[index].Enter {
			index++
		}
		indices[id] = append(indices[id], index)
	}
	if len(tiles) < 2 {
		return
	}
	m := makeMap(a.prefs, tiles)
	m.path = path
	m.change = func(ids []string) {
		id := ids[0]
		if pos := selected.Peek(); pos < len(p.Stops) && p.Stops[pos].SlideID == id {
			return
		}
		if rows := indices[id]; len(rows) > 0 {
			next := rows[0]
			for _, i := range rows {
				if i >= a.index() {
					next = i
					break
				}
			}
			selected.Set(next)
		}
	}
	m.actions = func(id string) []desktop.Command {
		return []desktop.Command{{Label: m.T("mapGo"), Run: func() { jump(false) }}, {Label: m.T("mapTemp"), Disabled: a.ink.Explore == nil, Run: func() { jump(true) }}}
	}
	m.mount(s.Of(s.Height(134), s.NoShrink(true)))
	ui.Effect(func() {
		if i := selected.Get(); i >= 0 && i < len(p.Stops) {
			m.selected = []string{p.Stops[i].SlideID}
			m.plane.Repaint()
		}
	})
}
