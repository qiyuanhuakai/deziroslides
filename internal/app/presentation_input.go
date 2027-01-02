package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (a *audienceSurface) send(in presenter.Input) {
	if a.show.host.show != a.show {
		return
	}
	in.ID = store.Unique("input")
	a.show.host.input(a.show.leader.Session, in)
}
func (a *audienceSurface) event(kind string, fields O) {
	if fields == nil {
		fields = O{}
	}
	fields["type"] = kind
	a.send(presenter.Input{Type: "event", Event: fields})
}
func (a *audienceSurface) compare(mode string, ids ...string) {
	a.first = ""
	a.event("compare", O{"mode": mode, "ids": ids})
}
func (a *audienceSurface) focusView(id string, pair bool) {
	if pair {
		if a.first == "" || a.first == id {
			if a.first == id {
				a.first = ""
			} else {
				a.first = id
			}
			a.bar.Set("pair/" + a.first)
			a.wake()
			return
		}
		a.compare("pair", a.first, id)
	} else {
		a.compare("single", id)
	}
}
func (a *audienceSurface) column(delta int) bool {
	loc := a.local()
	ids := store.List(loc["active"])
	if loc["mode"] != "single" || len(ids) == 0 {
		return false
	}
	id := store.Str(ids[0])
	col := store.Obj(store.Obj(loc["columns"])[id])
	index := int(store.Num(col["step"], 0)) + delta
	p, _ := store.Obj(store.Obj(a.show.public.Doc["meta"])["x-subplans"])[store.Str(col["sceneId"])].(*store.Plan)
	if p == nil || (loc["soloClock"] == nil && (index < 0 || index > len(p.Steps))) {
		return false
	}
	a.event("columnStep", O{"viewId": id, "step": index, "play": true})
	return true
}
func (a *audienceSurface) jump(index int, temporary bool) {
	if index < 0 || index > len(a.show.public.Steps) {
		return
	}
	a.mapOpen.Set(false)
	a.toc.Set(false)
	a.find.Set(false)
	a.entry.Set("")
	if temporary && a.ink.Explore != nil {
		a.event("visitPage", O{"index": index})
	} else {
		a.send(presenter.Input{Type: "jump", Value: float64(index)})
	}
}
func (a *audienceSurface) multi() bool {
	stops := a.show.public.Stops
	return len(stops) > 1 && stops[0].SlideID != stops[len(stops)-1].SlideID
}
func (a *audienceSurface) locate(raw string, temporary bool) bool {
	page, step, has := strings.Cut(strings.TrimSpace(raw), ".")
	index, err := strconv.Atoi(page)
	if err != nil || index < 0 {
		return false
	}
	if !a.multi() {
		if has || index > len(a.show.public.Steps) {
			return false
		}
		a.jump(index, temporary)
		return true
	}
	at := 0
	if has {
		if at, err = strconv.Atoi(step); err != nil || at < 0 {
			return false
		}
	}
	for i, v := range a.show.public.Stops {
		if v.Number == index && v.Index == at {
			a.jump(i, temporary)
			return true
		}
	}
	return false
}
func (a *audienceSurface) orbitBy(x, y float64) {
	if a.current == nil {
		return
	}
	view := ""
	f := &a.current.Frame
	if len(f.Panes) > 0 && f.Panes[0].Frame != nil {
		view = f.Panes[0].ID
		f = f.Panes[0].Frame
	}
	a.event("camera", O{"viewId": view, "camera": O{"tiltX": store.Num(f.CameraState["tiltX"], 0) + y, "tiltY": store.Num(f.CameraState["tiltY"], 0) + x}})
}
func (a *audienceSurface) command(name string) {
	st := a.ink
	switch name {
	case "start":
		a.jump(0, false)
	case "current":
		i := a.index()
		if i >= 0 && i < len(a.show.public.Stops) {
			i -= a.show.public.Stops[i].Index
		}
		a.jump(i, false)
	case "pointer", "laser", "pen", "highlighter", "eraser":
		if st.Tool == name {
			name = "pointer"
		}
		a.send(presenter.Input{Type: "tool", Tool: name})
	case "grid", "map":
		a.selected.Set(a.index())
		if name == "map" {
			a.mapOpen.Set(!a.mapOpen.Peek())
		} else {
			a.toc.Set(!a.toc.Peek())
		}
	case "find":
		a.entry.Set("")
		a.find.Set(true)
	case "notes":
		if a.show.review == nil {
			a.note = a.show.leader.FloatingNote()
			a.floating.Set(!a.floating.Peek())
		}
	case "fullscreen":
		if a.show.audience != nil {
			a.show.audience.ToggleFullScreen()
		}
	case "reset":
		a.renderer.ResetDividers()
		a.repaint()
		a.orbit = false
		a.spread = false
		if st.Explore == nil {
			a.send(presenter.Input{Type: name})
		} else {
			a.event("restore", nil)
		}
	case "spread", "orbit":
		if name == "spread" {
			a.spread = !a.spread
			a.orbit = false
		} else {
			a.orbit = !a.orbit
			a.spread = false
		}
		a.bar.Set(fmt.Sprint(name, a.spread, a.orbit))
	case "left":
		a.orbitBy(-8, 0)
	case "right":
		a.orbitBy(8, 0)
	case "upView":
		a.orbitBy(0, 8)
	case "downView":
		a.orbitBy(0, -8)
	case "zoomIn", "zoomOut", "fanIn", "fanOut":
		factor := 1.16
		if name == "zoomOut" || name == "fanOut" {
			factor = 1 / factor
		}
		a.zoom(stage.Hit{}, presenter.Point{.5, .5}, factor, strings.HasPrefix(name, "fan") || a.spread)
	case "undo", "hold", "track", "resetControls", "return", "home":
		if name == "hold" && st.Explore == nil {
			a.send(presenter.Input{Type: "hold"})
		} else {
			a.event(name, nil)
		}
	case "backGroup":
		a.event("compare", O{"returnToGroup": true})
	case "escape":
		switch {
		case st.Blackout == "white" || st.Blackout == "black":
			a.command(st.Blackout)
		case a.entry.Peek() != "":
			a.entry.Set("")
		case a.widget.Peek():
			a.widget.Set(false)
		case a.mapOpen.Peek():
			a.mapOpen.Set(false)
		case a.toc.Peek():
			a.toc.Set(false)
		case a.find.Peek():
			a.find.Set(false)
		case st.Tool != "pointer":
			a.command("pointer")
		case a.spread || a.orbit:
			a.spread = false
			a.orbit = false
			a.bar.Set("no-tool")
		case a.first != "":
			a.first = ""
			a.bar.Set("reset-pair")
		case a.local()["beforeSolo"] != nil:
			a.command("backGroup")
		case len(store.List(st.Explore["stack"])) > 0:
			a.event("return", nil)
		case a.local()["mode"] == "single" && len(store.List(a.def()["views"])) > 1:
			a.compare("overview")
		default:
			a.command("exit")
		}
	case "next", "prev":
		if st.Blackout == "white" || st.Blackout == "black" {
			a.send(presenter.Input{Type: st.Blackout})
			return
		}
		if a.show.review == nil {
			delta := 1
			if name == "prev" {
				delta = -1
			}
			if a.column(delta) {
				return
			}
		}
		a.send(presenter.Input{Type: name})
	case "down":
		minutes, err := strconv.ParseFloat(a.minutes.Peek(), 64)
		if err == nil && !math.IsInf(minutes, 0) && minutes > 0 {
			a.send(presenter.Input{Type: "down", Value: minutes * 60000})
		}
	case "movie", "restartMovie":
		if a.current != nil {
			for _, n := range a.current.Nodes {
				if id := store.Str(n.Data["videoAssetId"]); id != "" {
					v := float64(0)
					if name == "restartMovie" {
						v = 1
					}
					a.send(presenter.Input{Type: "clip", ClipID: id, Value: v})
					return
				}
			}
		}
	default:
		a.send(presenter.Input{Type: name})
	}
}

func (a *audienceSurface) key(e ui.KeyEvent) bool {
	k := e.Key
	if k == ui.KeyEscape && a.live != nil && a.live.visible.Peek() && a.live.opened.Peek() {
		a.live.opened.Set(false)
		return true
	}
	if a.find.Peek() || a.widget.Peek() {
		return false
	}
	if a.show.review != nil && k == ui.KeySpace {
		a.command("hold")
		return true
	}
	if e.Mods&(ui.Cmd|ui.Ctrl) != 0 {
		if k == ui.KeyZ {
			a.command("undo")
			return true
		}
		return false
	}
	shift := e.Mods&ui.Shift != 0
	if e.Mods&ui.Alt != 0 {
		views := store.List(a.def()["views"])
		if k >= ui.Key1 && k <= ui.Key9 && int(k-ui.Key1) < len(views) {
			a.focusView(store.Str(store.Obj(views[k-ui.Key1])["id"]), shift)
			return true
		}
		action := map[ui.Key]string{ui.KeyLeft: "left", ui.KeyRight: "right", ui.KeyDown: "downView", ui.KeyUp: "upView"}[k]
		if action != "" {
			a.command(action)
			return true
		}
		return false
	}
	if e.Repeat && k != ui.KeyBackspace {
		return false
	}
	if a.toc.Peek() || a.mapOpen.Peek() {
		return a.mapKey(e)
	}
	if k >= ui.Key0 && k <= ui.Key9 {
		if v := a.entry.Peek(); len(v) < 11 {
			a.entry.Set(v + strconv.Itoa(int(k-ui.Key0)))
		}
		return true
	}
	if raw := a.entry.Peek(); raw != "" {
		switch k {
		case ui.KeyPeriod:
			if a.multi() && !strings.Contains(raw, ".") {
				a.entry.Set(raw + ".")
			}
			return true
		case ui.KeyBackspace:
			a.entry.Set(raw[:len(raw)-1])
			return true
		case ui.KeyEnter:
			if !a.locate(raw, shift) {
				a.warning.Set(a.prefs.T("mapNotFound"))
			}
			return true
		case ui.KeyEscape:
			a.entry.Set("")
			return true
		default:
			a.entry.Set("")
		}
	}
	if a.current != nil {
		for _, on := range a.current.Events {
			if on["type"] == "key" && strings.EqualFold(store.Str(on["key"]), keyName(k)) {
				a.event("key", O{"key": on["key"], "elementId": on["elementId"]})
				return true
			}
		}
	}
	if k == ui.KeyHome {
		a.jump(0, false)
		return true
	}
	if k == ui.KeyEnd {
		a.jump(len(a.show.public.Steps), false)
		return true
	}
	cmd := map[ui.Key]string{
		ui.KeyRight: "next", ui.KeyPageDown: "next", ui.KeyDown: "next", ui.KeySpace: "next",
		ui.KeyLeft: "prev", ui.KeyPageUp: "prev", ui.KeyUp: "prev", ui.KeyEnter: "next",
		ui.KeyG: "grid", ui.KeyM: "map", ui.KeyR: "reset", ui.KeyB: "black", ui.KeyW: "white",
		ui.KeyL: "laser", ui.KeyP: "pen", ui.KeyH: "highlighter", ui.KeyE: "clear",
		ui.KeyN: "notes", ui.KeyS: "speaker", ui.KeyF: "fullscreen", ui.KeyK: "hold",
		ui.KeyA: "auto", ui.KeyT: "track", ui.KeyX: "spread", ui.KeyEscape: "escape",
		ui.KeyBackspace: "home", ui.KeyF5: "start", ui.KeyMinus: "zoomOut", ui.KeyEqual: "zoomIn", ui.KeyV: "movie",
	}[k]
	if shift {
		switch k {
		case ui.KeyE:
			cmd = "eraser"
		case ui.KeyV:
			cmd = "restartMovie"
		case ui.KeyF5:
			cmd = "current"
		}
	}
	if cmd == "" {
		return false
	}
	a.command(cmd)
	return true
}
func keyName(k ui.Key) string {
	if k >= ui.KeyA && k <= ui.KeyZ {
		return string(rune('a' + k - ui.KeyA))
	}
	return map[ui.Key]string{ui.KeyEnter: "Enter", ui.KeyEscape: "Escape", ui.KeySpace: " ", ui.KeyLeft: "ArrowLeft", ui.KeyRight: "ArrowRight", ui.KeyUp: "ArrowUp", ui.KeyDown: "ArrowDown"}[k]
}
func screenRect(b ui.Rect, w, h float32) ui.Rect {
	if w == 0 || h == 0 {
		return ui.Rect{}
	}
	k := min(b.W/w, b.H/h)
	return ui.Rect{X: (b.W - w*k) / 2, Y: (b.H - h*k) / 2, W: w * k, H: h * k}
}
func unit(v float64) float64 { return math.Max(0, math.Min(1, v)) }
func (a *audienceSurface) coords(b ui.Rect, x, y float32, speaker ...bool) (presenter.Point, stage.Hit) {
	f := a.current
	if len(speaker) > 0 && speaker[0] && a.play.monitor != nil {
		f = a.play.monitor
	}
	if f == nil {
		return presenter.Point{}, stage.Hit{}
	}
	rect := screenRect(b, f.Width, f.Height)
	if rect.W <= 0 || rect.H <= 0 {
		return presenter.Point{}, stage.Hit{}
	}
	pt := presenter.Point{unit(float64((x - rect.X) / rect.W)), unit(float64((y - rect.Y) / rect.H))}
	u, v, z := framePoint(f, pt)
	return pt, f.Hit(u, v, 4/float32(z), nil)
}
func framePoint(f *stage.Delta, pt presenter.Point) (float32, float32, float64) {
	z := math.Max(1, float64(f.View.Zoom))
	if f.View.Zoom < 1 {
		return float32(pt[0]) * f.Width, float32(pt[1]) * f.Height, z
	}
	u := float32(float64(f.View.Center[0])+(pt[0]-.5)/z) * f.Width
	v := float32(float64(f.View.Center[1])+(pt[1]-.5)/z) * f.Height
	return u, v, z
}
func (a *audienceSurface) divide(hit stage.Hit, pt presenter.Point) {
	x, y, _ := framePoint(a.current, pt)
	if v := hit.Pane; v != nil && v.Pose[2] > 0 {
		x, y = (x-v.Pose[0])/v.Pose[2], (y-v.Pose[1])/v.Pose[2]
	}
	if a.renderer.MoveDivider(hit, x, y) {
		a.repaint()
	}
}
func handleValue(sp O, initial, dx, dy float64) float64 {
	low, high := store.Num(sp["min"], 0), store.Num(sp["max"], 100)
	shift := dx
	switch sp["axis"] {
	case "left":
		shift = -dx
	case "up":
		shift = -dy
	case "down":
		shift = dy
	}
	return min(high, max(low, initial+shift/math.Max(1, store.Num(sp["travel"], 180))*(high-low)))
}
func handleSpec(hit stage.Hit) O {
	if hit.Frame != nil && hit.Node != nil {
		for _, c := range hit.Frame.Controls {
			if c["kind"] == "handle" && c["elementId"] == hit.ID() {
				return c
			}
		}
	}
	return nil
}
func accepts(hit stage.Hit, kinds ...string) bool {
	if hit.Frame == nil {
		return false
	}
	for _, e := range hit.Frame.Events {
		if slices.Contains(kinds, store.Str(e["type"])) && (store.Str(e["elementId"]) == "" || e["elementId"] == hit.ID()) {
			return true
		}
	}
	return false
}
func (a *audienceSurface) active(hit stage.Hit) bool {
	if hit.Head || handleSpec(hit) != nil || accepts(hit, "activate", "click", "selection", "drag") {
		return true
	}
	if hit.Node == nil {
		return false
	}
	if store.Str(hit.Node.Data["videoAssetId"]) != "" {
		return true
	}
	if hit.Pane != nil && a.local()["mode"] != "single" {
		return true
	}
	for _, link := range store.List(store.Obj(a.show.public.Doc["meta"])["x-links"]) {
		for _, m := range store.List(store.Obj(link)["members"]) {
			item := store.Obj(m)
			if item["sceneId"] == hit.Frame.Scene && item["elementId"] == hit.ID() {
				return true
			}
		}
	}
	return false
}
func (a *audienceSurface) pose(id string) O {
	if id == "" {
		return a.local()
	}
	return store.Obj(store.Obj(a.local()["columns"])[id])
}
func (a *audienceSurface) pointer(d *livePointer, b ui.Rect, e ui.PointerEvent, speaker bool) {
	if a.current == nil {
		return
	}
	pt, hit := a.coords(b, e.X, e.Y, speaker)
	switch e.Kind {
	case ui.PointerPress:
		if e.Button != 0 {
			return
		}
		tool := a.ink.Tool
		if e.Mods&(ui.Cmd|ui.Ctrl) != 0 {
			tool = "laser"
		}
		*d = livePointer{down: true, hit: hit, start: pt, tool: tool, gesture: store.Unique("gesture"), handle: handleSpec(hit), shift: e.Mods&ui.Shift != 0}
		if tool == "pointer" && hit.Node != nil && hit.Node.Comparison != nil {
			d.tool = "divider"
			a.cursor.Set("divider")
			a.divide(hit, pt)
			return
		}
		pose := a.pose(hit.View())
		d.fan = store.Num(pose["fan"], 0)
		if d.handle != nil {
			id := store.Str(d.handle["variableId"])
			vars := store.Obj(pose["vars"])
			if hit.Frame.Variables != nil {
				vars = hit.Frame.Variables
			}
			d.value = store.Num(vars[id], store.Num(store.Obj(a.ink.Explore["shared"])[id], store.Num(d.handle["min"], 0)))
		}
		switch tool {
		case "pen", "highlighter":
			a.send(presenter.Input{Type: "stroke", Point: pt})
		case "laser":
			a.send(presenter.Input{Type: "laser", Point: pt})
		case "eraser":
			a.erase(pt, b)
		}
	case ui.PointerMove:
		if d.down {
			a.drag(d, b, pt, hit)
		}
	case ui.PointerRelease, ui.PointerCancel:
		if !d.down {
			return
		}
		d.down = false
		if d.tool == "laser" && a.ink.Tool != "laser" {
			a.command("off")
		}
		if e.Kind == ui.PointerCancel || d.tool != "pointer" || d.moved || d.handle != nil {
			return
		}
		hit = d.hit
		if hit.Head {
			a.focusView(hit.View(), d.shift)
			return
		}
		if hit.Node != nil {
			if movie := store.Str(hit.Node.Data["videoAssetId"]); movie != "" {
				a.send(presenter.Input{Type: "clip", ClipID: movie})
				return
			}
		}
		if a.active(hit) {
			a.event("activate", O{"viewId": hit.View(), "elementId": hit.ID(), "x": hit.X, "y": hit.Y})
		} else if !speaker {
			a.command("next")
		}
	}
}
func (a *audienceSurface) drag(d *livePointer, b ui.Rect, pt presenter.Point, hit stage.Hit) {
	if d.hit.Frame == nil {
		return
	}
	if d.tool == "divider" {
		a.divide(d.hit, pt)
		return
	}
	if d.tool == "pen" || d.tool == "highlighter" {
		a.send(presenter.Input{Type: "point", Point: pt})
		return
	}
	if d.tool == "laser" {
		a.send(presenter.Input{Type: "laser", Point: pt})
		return
	}
	if d.tool == "eraser" {
		a.erase(pt, b)
		return
	}
	if math.Hypot((pt[0]-d.start[0])*float64(b.W), (pt[1]-d.start[1])*float64(b.H)) < 3 {
		return
	}
	d.moved = true
	if time.Since(d.last) < 12*time.Millisecond {
		return
	}
	d.last = time.Now()
	dx, dy := float64(hit.X-d.hit.X), float64(hit.Y-d.hit.Y)
	ev := O{"viewId": d.hit.View(), "gesture": d.gesture}
	switch {
	case d.handle != nil:
		sp := d.handle
		ev["controlId"] = sp["id"]
		ev["value"] = handleValue(sp, d.value, dx, dy)
		a.event("widget", ev)
	case accepts(d.hit, "drag"):
		ev["elementId"] = d.hit.ID()
		ev["dx"] = dx
		ev["dy"] = dy
		ev["x"] = hit.X
		ev["y"] = hit.Y
		a.event("drag", ev)
	case a.spread:
		ev["spacing"] = d.fan + dx - dy
		a.event("fan", ev)
	case a.orbit || len(store.List(a.def()["planes"])) > 1:
		c := d.hit.Frame.CameraState
		if d.shift {
			z := store.Num(c["zoom"], 1)
			ev["camera"] = O{"x": store.Num(c["x"], float64(d.hit.Frame.Width)/2) - dx/z, "y": store.Num(c["y"], float64(d.hit.Frame.Height)/2) - dy/z}
		} else {
			ev["camera"] = O{"tiltX": store.Num(c["tiltX"], 0) - dy*.3, "tiltY": store.Num(c["tiltY"], 0) + dx*.3}
		}
		a.event("camera", ev)
	}
}
func (a *audienceSurface) move(d *livePointer, b ui.Rect, x, y float32, speaker bool) {
	if !speaker && !d.down && y >= b.H-desktop.PlaybackBar.EdgeHeight {
		a.wake()
	}
	if d.down || a.current == nil {
		return
	}
	pt, hit := a.coords(b, x, y, speaker)
	if a.ink.Tool == "laser" {
		a.send(presenter.Input{Type: "laser", Point: pt})
		return
	}
	if a.ink.Tool != "pointer" {
		return
	}
	if hit.Node != nil && hit.Node.Comparison != nil {
		a.cursor.Set("divider")
	} else if a.active(hit) {
		a.cursor.Set("link")
	} else {
		a.cursor.Set("pointer")
	}
	id := hit.View() + "/" + hit.ID()
	if a.hover != id {
		a.hover = id
		if accepts(hit, "hover") {
			a.event("hover", O{"elementId": hit.ID(), "viewId": hit.View(), "x": hit.X, "y": hit.Y})
		}
	}
}
func (a *audienceSurface) erase(pt presenter.Point, b ui.Rect) {
	rect := screenRect(b, a.current.Width, a.current.Height)
	for i := len(a.ink.Strokes) - 1; i >= 0; i-- {
		st := a.ink.Strokes[i]
		for j, v := range st.Points {
			u := st.Points[max(0, j-1)]
			dx, dy := (v[0]-u[0])*float64(rect.W), (v[1]-u[1])*float64(rect.H)
			x, y := (pt[0]-u[0])*float64(rect.W), (pt[1]-u[1])*float64(rect.H)
			t := unit((x*dx + y*dy) / max(.0001, dx*dx+dy*dy))
			if math.Hypot(x-t*dx, y-t*dy) <= 12 {
				a.send(presenter.Input{Type: "erase", StrokeID: st.ID})
				return
			}
		}
	}
}
func (a *audienceSurface) zoom(hit stage.Hit, pt presenter.Point, factor float64, fan bool) {
	id := hit.View()
	if hit.Pane != nil {
		box := hit.Pane.Clip
		pt = presenter.Point{unit((pt[0]*float64(a.current.Width) - float64(box[0])) / float64(box[2])), unit((pt[1]*float64(a.current.Height) - float64(box[1])) / float64(box[3]))}
	}
	if fan {
		a.event("fan", O{"viewId": id, "spacing": store.Num(a.pose(id)["fan"], 0) + math.Log(factor)*120})
		return
	}
	if a.ink.Explore != nil {
		a.event("viewport", O{"viewId": id, "factor": factor, "point": pt})
	} else {
		v := a.ink.View
		z := min(8, max(1, v.Zoom*factor))
		for i := range pt {
			pt[i] = unit(v.Center[i] + (pt[i]-.5)*(1/v.Zoom-1/z))
		}
		a.send(presenter.Input{Type: "zoom", Value: z, Point: pt})
	}
}
func (a *audienceSurface) scroll(b ui.Rect, e ui.ScrollEvent, speaker ...bool) bool {
	pt, hit := a.coords(b, e.X, e.Y, speaker...)
	dy := e.DY
	if a.prefs.ReverseWheel {
		dy = -dy
	}
	if dy == 0 {
		return false
	}
	ctrl := e.Mods&(ui.Ctrl|ui.Cmd) != 0
	if ctrl || e.Mods&ui.Alt != 0 || a.prefs.WheelZoom {
		a.zoom(hit, pt, math.Exp(-float64(dy)*.0025), !ctrl && (e.Mods&ui.Alt != 0 || a.spread))
		return true
	}
	now := time.Now()
	if e.Momentum {
		return true
	}
	if now.Sub(a.lastWheel) > 180*time.Millisecond || a.wheel*dy < 0 {
		a.wheel = 0
		a.wheelAt = time.Time{}
	}
	a.wheel += dy
	a.lastWheel = now
	if e.Precise && (math.Abs(float64(a.wheel)) < 44 || !a.wheelAt.IsZero()) || now.Sub(a.wheelAt) < 115*time.Millisecond {
		return true
	}
	a.wheelAt = now
	if dy > 0 {
		a.command("next")
	} else {
		a.command("prev")
	}
	return true
}
