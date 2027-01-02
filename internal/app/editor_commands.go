package app

import (
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (e *nativeEditor) canvasMenu() []desktop.Command {
	p, t := e.h.prefs, e.h.prefs.T
	state := e.stateAt()
	ids := e.selection
	locked := slices.ContainsFunc(ids, func(id string) bool { return state.Elements[id]["x-locked"] == true })
	add := !e.cv.ReadOnly && e.cv.Scope != "step-only"
	book := len(e.cv.Navigator.Sections) > 0
	var rows []desktop.Command
	cmd := func(key string, disabled bool, run func()) desktop.Command {
		return desktop.Command{Label: t(key), Disabled: disabled, Run: run}
	}
	act := func(key string, blocked bool) desktop.Command {
		label := key
		if key == "cut" {
			label = "cutPage"
		}
		return cmd(label, blocked, func() { e.do(key, "") })
	}
	tool := func(k string) desktop.Command { return cmd(k, false, func() { e.tool(k) }) }
	if len(e.below) > 1 {
		var layers []desktop.Command
		for _, id := range e.below {
			label := e.objectName(id)
			if slices.Contains(ids, id) {
				label = "✓  " + label
			}
			layers = append(layers, desktop.Command{Label: label, Run: func() { e.choose([]string{id}); e.plane.Focus() }})
		}
		rows = append(rows, desktop.Command{Label: t("selectUnder"), Children: layers})
	}
	if e.group.Peek() != "" {
		rows = append(rows, cmd("leaveGroup", false, e.leaveGroup))
	}
	if len(ids) > 0 {
		rows = append(rows, cmd("contextBar", false, e.recallTools))
	}
	if len(ids) > 0 {
		if !e.cv.ReadOnly {
			if len(ids) == 1 && !locked {
				o := state.Elements[ids[0]]
				if o["type"] == "group" {
					rows = append(rows, cmd("enterGroup", false, func() { e.enterGroup(ids[0]) }), act("ungroup", !add || o["x-plane"] == true))
				}
				if o["type"] == "shape" {
					rows = append(rows, act("shapeMenu", false))
				}
				if o["type"] == "edge" {
					rows = append(rows, cmd("lineLabel", false, func() { e.targetTools().runTool("lineLabel") }), cmd("lineReverse", false, func() { e.targetTools().runTool("lineReverse") }))
				}
				if e.generatedOwner(ids[0]) != "" {
					rows = append(rows, tool("generatedItem"))
				}
				if o["type"] == "text" || o["type"] == "shape" || o["x-kind"] != nil {
					rows = append(rows, cmd("editContent", false, func() { e.editObject(ids[0]) }))
				}
			}
			rows = append(rows, act("cut", locked))
		}
		rows = append(rows, act("copy", false))
		if !e.cv.ReadOnly {
			rows = append(rows, act("duplicate", !add || locked))
		}
	} else if !e.cv.ReadOnly {
		rows = append(rows, act("undo", !e.h.doc.Read().Undo), act("redo", !e.h.doc.Read().Redo))
	}
	if !e.cv.ReadOnly {
		rows = append(rows, act("paste", !add))
		if len(ids) == 0 && add {
			insert := []desktop.Command{cmd("text", false, func() { e.do("placeText", "") }), cmd("shape", false, func() { e.do("shapeLibrary", "") })}
			if book {
				for _, k := range []string{"image", "table", "chart", "equation", "code", "figure", "componentShelf"} {
					insert = append(insert, tool(k))
				}
			}
			rows = append(rows, desktop.Command{Label: t("insertMenu"), Children: insert})
		}
		if len(ids) > 0 {
			arrange := []desktop.Command{}
			if book {
				arrange = append(arrange, tool("alignObjects"), tool("frameOrder"), tool("layoutBox"))
			}
			if len(ids) > 1 {
				arrange = append(arrange, e.keyMenu(), act("group", !add || locked))
			}
			if len(ids) == 1 {
				for _, kind := range []string{"styleBrush", "motionBrush"} {
					if kind == "motionBrush" && !book {
						continue
					}
					arrange = append(arrange, desktop.Command{Label: t(kind), Children: []desktop.Command{
						cmd("brushOnce", false, func() { e.fail(e.startBrush(kind, false)) }),
						cmd("brushMany", false, func() { e.fail(e.startBrush(kind, true)) }),
					}})
				}
			}
			arrange = append(arrange, act("lockObject", false), act("copyStyle", len(ids) != 1), act("pasteStyle", len(e.h.format) == 0 || locked))
			rows = append(rows, desktop.Command{Label: t("arrangeMenu"), Children: arrange})
			if book {
				rows = append(rows, tool("motionEditor"))
				if len(ids) == 1 && !locked {
					rows = append(rows, cmd("followPick", false, func() { e.beginFollow(ids[0]) }))
				}
				rows = append(rows, cmd("linksNav", false, e.openLinks), tool("relationEditor"), tool("semanticObject"))
			}
			rows = append(rows, act("delete", locked))
		}
	}
	rows = append(rows, cmd("fit", false, func() { e.setPan(editorZoom{scale: 1}) }), act("ortho", false), cmd("editGuide", false, e.guideOptions), cmd("playStart", false, func() { e.do("play", "") }), act("current", false))
	if e.cv.Ortho {
		rows[len(rows)-4].Label = "✓  " + p.T("ortho")
	}
	return rows
}
func (e *nativeEditor) keyUp(ev ui.KeyEvent) bool {
	if arrowKey(ev.Key) && e.keyMove != nil {
		e.fail(e.endNudge(true))
		return true
	}
	if ev.Key != ui.KeySpace {

		return false
	}
	e.panKey = false
	e.cursor.Set(s.CursorDefault)
	return true
}
func (e *nativeEditor) key(ev ui.KeyEvent) bool {
	if e.seq != nil && e.seq.trialKey(ev) {
		return true
	}
	k := ev.Key
	if k == ui.KeyEscape && e.follow != nil {
		e.stopFollow()
		return true
	}
	if k == ui.KeyEscape && e.seq != nil && e.seq.browser.picker.Peek() != nil {
		e.seq.browser.picker.Peek().cancel()
		return true
	}
	if k == ui.KeyEscape && e.h.shell.Navigation.Peek() == "linksNav" {
		e.closeLinks()
		return true
	}
	if e.crop != nil && e.cropKey(ev) {
		return true
	}
	if k == ui.KeyEscape && e.brush != nil {
		e.endBrush()
		return true
	}
	if k == ui.KeyEscape && e.placing != "" {
		e.placing = ""
		e.abandonDrag()
		e.hint.Set("")
		return true
	}
	if e.partKey(ev) {
		return true
	}
	if k == ui.KeyF8 {
		e.recallTools()
		return true
	}
	if k == ui.KeyEscape && e.keyMove != nil {
		e.fail(e.endNudge(false))
		return true
	}
	if k == ui.KeyEscape && len(e.cv.Navigator.Layouts) > 0 && e.starterHidden.Peek() != e.startKey() {
		e.starterHidden.Set(e.startKey())
		return true
	}
	ctrl, shift := ev.Mods&(ui.Cmd|ui.Ctrl) != 0, ev.Mods&ui.Shift != 0
	if ctrl {
		if e.cv.ReadOnly {
			switch k {
			case ui.KeyX, ui.KeyV, ui.KeyD, ui.KeyG, ui.KeyY, ui.KeyZ:
				return true
			}
		}
		switch k {
		case ui.KeyF, ui.KeyH:
			e.do(searchActionKey(k, shift), "")
		case ui.KeyA:
			var ids []string
			if e.frame != nil {
				state := e.stateAt()
				for _, n := range e.frame.Nodes {
					id := e.member(n.ID, state)
					if id != "" && !n.Master && !slices.Contains(ids, id) {
						ids = append(ids, id)
					}
				}
			}
			e.choose(ids)
		case ui.KeyC:
			if shift {
				e.do("copyStyle", "")
			} else {
				e.do("copy", "")
			}
		case ui.KeyV:
			if shift {
				e.do("pasteStyle", "")
			} else {
				e.do("paste", "")
			}
		case ui.KeyX:
			e.do("cut", "")
		case ui.KeyG:
			if shift && (len(e.selection) != 1 || e.stateAt().Elements[e.selection[0]]["type"] != "group") {
				e.notify(e.h.prefs.T("NOT_A_GROUP"))
				return true
			}
			if !shift && len(e.selection) < 2 {
				e.notify(e.h.prefs.T("chooseTwo"))
				return true
			}
			if shift {
				e.do("ungroup", "")
			} else {
				e.do("group", "")
			}
		case ui.KeyD:
			e.do("duplicate", "")
		case ui.Key0:
			e.setPan(editorZoom{scale: 1})
		case ui.KeyEqual, ui.KeyMinus:
			factor := float32(1.15)
			if k == ui.KeyMinus {
				factor = 1 / factor
			}
			b := e.plane.Bounds()
			e.zoom(factor, b.W/2, b.H/2)
		case ui.KeyZ:
			if shift {
				e.do("redo", "")
			} else {
				e.do("undo", "")
			}
		case ui.KeyY:
			e.do("redo", "")
		case ui.KeyS:
			if shift {
				e.do("saveAs", "")
			} else {
				e.do("save", "")
			}
		default:
			return false
		}
		return true
	}
	switch k {
	case ui.KeySpace:
		e.panKey = true
		e.cursor.Set(s.CursorGrab)
	case ui.KeyEscape:
		if e.previewing.Peek() {
			e.preview()
		} else if e.drag != nil {
			e.abandonDrag()
		} else if t := e.seq; t != nil && t.active() {
			t.leave()
		} else if e.group.Peek() != "" {
			e.leaveGroup()
		} else if e.componentScope.Peek() != "" {
			e.leaveComponent()
		} else if e.h.shell.FocusMode.Peek() {
			e.h.shell.ToggleFocus()
		} else {
			e.choose(nil)
		}
	case ui.KeyTab:
		if !e.cycleObject(shift) {
			return false
		}
	case ui.KeyEnter, ui.KeyF2:
		if k == ui.KeyEnter && e.openSelectedComponent() {
			return true
		}
		if len(e.selection) == 1 {
			e.editObject(e.selection[0])
		}
	case ui.KeyDelete, ui.KeyBackspace:
		if !e.cv.ReadOnly && len(e.selection) > 0 {
			e.do("delete", "")
		}
	case ui.KeyPageDown, ui.KeyPageUp:
		if k == ui.KeyPageUp {
			e.neighbor(-1)
		} else {
			e.neighbor(1)
		}
	case ui.KeyLeft, ui.KeyRight, ui.KeyUp, ui.KeyDown:
		if len(e.selection) == 0 {
			if k == ui.KeyUp || k == ui.KeyLeft {
				e.neighbor(-1)
			} else {
				e.neighbor(1)
			}
			return true
		}
		if e.cv.ReadOnly {
			return false
		}
		var dx, dy float32
		switch k {
		case ui.KeyLeft:
			dx = -1
		case ui.KeyRight:
			dx = 1
		case ui.KeyUp:
			dy = -1
		case ui.KeyDown:
			dy = 1
		}
		if shift {
			dx *= 10
			dy *= 10
		}
		e.nudge(dx, dy)
	default:
		return false
	}
	return true
}
func arrowKey(k ui.Key) bool {
	return k == ui.KeyLeft || k == ui.KeyRight || k == ui.KeyDown || k == ui.KeyUp
}

// A held arrow is a single gesture. Sample repeatedly against its original
// layout and commit on release, focus loss, or a command such as Save.
func (e *nativeEditor) nudge(dx, dy float32) {
	if e.frame == nil || e.drag != nil || e.cv.ReadOnly {
		return
	}
	if e.keyMove == nil {
		e.keyMove = &editGesture{mode: "move", tr: canvasTransform{k: 1}, state: e.stateAt(), frame: e.frame, rev: e.cv.Revision, ids: slices.Clone(e.selection)}
		if t := e.seq; t != nil && t.active() {
			e.keyMove.state.Elements = t.editingValues(e.keyMove.state.Elements)
		}
	}
	d := e.keyMove
	d.pt.X += dx
	d.pt.Y += dy
	d.patches = map[string]O{}
	for _, id := range d.ids {
		obj := d.state.Elements[id]
		if obj == nil || obj["x-locked"] == true || obj["type"] == "edge" {
			continue
		}
		d.patches[id] = d.patch(id, d.pt.X, d.pt.Y, false)
	}
	if len(d.patches) > 0 {
		if t := e.seq; t != nil && t.active() {
			t.sampleEdit(d.patches)
		} else {
			e.sample(math.Inf(1), d.patches)
		}
		e.repaint()
	}
}
func (e *nativeEditor) endNudge(commit bool) error {
	d := e.keyMove
	if d == nil {
		return nil
	}
	e.keyMove = nil
	if commit && len(d.patches) > 0 && (d.pt.X != 0 || d.pt.Y != 0) {
		return e.commitPatches(d.rev, d.patches)
	}
	e.frame = d.frame
	e.repaint()
	return nil
}
func (e *nativeEditor) neighbor(dir int) {
	pages := e.pages()
	for i, p := range pages {
		if p.ID == e.h.slideID {
			n := i + dir
			if n < 0 || n >= len(pages) {
				return
			}
			z := e.pan
			e.setPick(pagePick{anchor: pages[n].ID, ids: []string{pages[n].ID}})
			e.do("page.select", pages[n].ID)
			if e.h.slideID != pages[n].ID {
				return
			}
			if z.scale > 1 {
				z.y = float32(dir) * 1e6
				e.setPan(z)
			}
			e.plane.Focus()
			return
		}
	}
}
func (e *nativeEditor) onScroll(ev ui.ScrollEvent) bool {
	if e.text != nil {
		return false
	}
	if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 {
		e.zoom(float32(math.Exp(-float64(ev.DY)*.003)), ev.X, ev.Y)
		return true
	}
	dx, dy := ev.DX, ev.DY
	if ev.Mods&ui.Shift != 0 && dx == 0 {
		dx, dy = dy, 0
	}
	z := e.pan
	old := z.y
	z.x -= dx
	z.y -= dy
	e.setPan(z)
	now := time.Now()
	if now.Sub(e.lastScroll) > 225*time.Millisecond || e.wheel*dy < 0 {
		e.wheel = 0
	}
	e.lastScroll = now
	if dy == 0 || ev.Momentum || math.Abs(float64(e.pan.y-old)) > .1 || now.Sub(e.scroll) < 280*time.Millisecond {
		e.wheel = 0
		return true
	}
	e.wheel += dy
	if ev.Precise && math.Abs(float64(e.wheel)) < 70 {
		return true
	}
	e.wheel = 0
	e.scroll = now
	if dy > 0 {
		e.neighbor(1)
	} else {
		e.neighbor(-1)
	}
	return true
}
func (e *nativeEditor) pages() []PageInfo {
	var pages []PageInfo
	for _, s := range e.cv.Navigator.Sections {
		pages = append(pages, s.Pages...)
	}
	return pages
}
