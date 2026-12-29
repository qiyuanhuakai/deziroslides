package app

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

type followSelection struct {
	target, source, label string
	blocked               map[string]bool
	rev                   uint64
	scene                 string
	params                O
}

func relationInputs(r O) []string {
	ids := vals(store.List(r["sourceIds"]))
	if k := store.Str(r["sourceId"]); k != "" {
		ids = append(ids, k)
	}
	return ids
}

func (e *nativeEditor) followRule(target string) O {
	for _, d := range e.controlled(target) {
		if d.Kind == "follow" && d.Relation != "" {
			root := e.h.doc.Visible()
			if root.Book != nil {
				return store.Find(root.Book.Get("scenes", e.h.sceneID), "relations", d.Relation)
			}
		}
	}
	return nil
}
func (e *nativeEditor) followLabel(rel O) string {
	ids := relationInputs(rel)
	if len(ids) == 0 {
		return e.h.prefs.T("followInvalid")
	}
	params := store.Obj(rel["params"])
	return fmt.Sprintf(e.h.prefs.T("followLabel"), cmp.Or(objectName(e.stateAt().Elements[ids[0]]), ids[0]), store.Num(params["dx"], 0), store.Num(params["dy"], 0))
}
func (e *nativeEditor) runLink(k string, ids []string) {
	if len(ids) == 0 {
		return
	}
	id := ids[0]
	switch k {
	case "", "followPick":
		if len(ids) == 1 {
			e.beginFollow(id)
		} else {
			e.tool("relationEditor")
		}
	case "diagramEditor":
		e.openDiagram(id)
	case "followOffset":
		e.followSettings(id)
	case "followClear":
		e.confirmDetach(id)
	case "linksNav":
		e.openLinks()
	case "pinAlignX", "pinAlignY", "pinSpaceX", "pinSpaceY":
		e.fail(e.pinArrangement(k, ids))
	default:
		e.tool(k)
	}
}

// Evaluated once per pick. Descendants and objects already downstream
// cannot become a source. The compiler also checks all affected steps.
func (e *nativeEditor) beginFollow(target string) {
	if e.cv == nil || e.cv.ReadOnly || !e.prepareSeek() {
		return
	}
	state := e.stateAt()
	if o := state.Elements[target]; o == nil || o["x-locked"] == true || o["type"] == "edge" {
		e.notify(e.h.prefs.T("followInvalid"))
		return
	}
	refs := map[string][]string{}
	for id, o := range state.Elements {
		for _, src := range []string{store.Str(o["parentId"]), store.Str(store.Obj(o["anchor"])["targetId"])} {
			if src != "" {
				refs[src] = append(refs[src], id)
			}
		}
	}
	for _, v := range store.List(e.cv.Plan.At(e.cv.Index).S.Camera["x-constraints"]) {
		r := store.Obj(v)
		if e.cv.Index < int(store.Num(r["first"], 0)) || e.cv.Index > int(store.Num(r["last"], 0)) {
			continue
		}
		for _, id := range relationInputs(r) {
			refs[id] = append(refs[id], store.Str(r["targetId"]))
		}
	}
	blocked := map[string]bool{target: true}
	stack := []string{target}
	for len(stack) > 0 {
		k := stack[0]
		stack = stack[1:]
		for _, id := range refs[k] {
			if !blocked[id] {
				blocked[id] = true
				stack = append(stack, id)
			}
		}
	}
	e.follow = &followSelection{target: target, blocked: blocked, rev: e.cv.Revision, scene: e.h.sceneID}
	e.plane.Focus()
	e.cursor.Set(s.CursorPointer)
	e.repaint()
}
func (e *nativeEditor) stopFollow() {
	e.follow = nil
	e.cursor.Set(s.CursorDefault)
	e.hover = ""
	e.repaint()
}
func (e *nativeEditor) hoverFollow(id string) {
	q := e.follow
	if q == nil || q.source == id {
		return
	}
	q.source = id
	q.params = nil
	q.label = ""
	if id != "" {
		if q.blocked[id] {
			q.label = fmt.Sprintf(e.h.prefs.T("followCross"), e.objectName(q.target), e.objectName(id))
		} else {
			d := e.newDialog("followPick", 410)
			params := store.With(store.Obj(e.followRule(q.target)["params"]), O{"u": .5, "v": .5})
			delta := store.Obj(d.placement("follow", q.target, id, params)["offset"])
			if delta == nil {
				q.label = e.h.prefs.T("followInvalid")
			} else {
				q.params = store.With(params, delta)
				q.label = e.followLabel(O{"sourceId": id, "params": q.params})
			}
		}
	}
	e.repaint()
}
func (e *nativeEditor) pickFollow(id string) {
	q := e.follow
	if q == nil {
		return
	}
	if q.rev != e.cv.Revision || e.h.sceneID != q.scene {
		e.stopFollow()
		return
	}
	e.hoverFollow(id)
	if id == "" || q.params == nil {
		return
	}
	rel := e.followRule(q.target)
	rec := store.With(rel, O{"type": "follow", "id": cmp.Or(recID(rel), store.Unique("follow")), "sourceId": id, "targetId": q.target, "params": q.params})
	delete(rec, "sourceIds")
	d := e.newDialog("followPick", 410)
	err := d.commit(sceneRecord(q.scene, "relations", rec))
	if err != nil {
		if strings.Contains(err.Error(), "CYCLE") {
			q.label = fmt.Sprintf(d.T("followCross"), e.objectName(q.target), e.objectName(id))
		} else {
			q.label = e.h.fileError(err)
		}
		e.repaint()
		return
	}
	e.stopFollow()
	e.choose([]string{q.target})
	e.notify(e.followLabel(rec))
}
func (e *nativeEditor) followTools(id string) {
	rule := e.followRule(id)
	if rule == nil {
		return
	}
	p := e.h.prefs
	ui.Text(e.followLabel(rule)).Style(s.Width(s.Fill), s.FontSize(12), s.FontWeight(s.Bold))
	ui.Row().Style(centeredRow, s.Wrap(true), s.NoShrink(true)).Children(func() {
		p.ToolAction("settings", p.T("followOffset"), e.cv.ReadOnly, func() { e.followSettings(id) })
		p.ToolAction("relink", p.T("followChange"), e.cv.ReadOnly, func() { e.beginFollow(id) })
		p.ToolAction("closeWindow", p.T("followClear"), e.cv.ReadOnly, func() { e.confirmDetach(id) })
		p.ToolIcon("relationEditor", p.T("linksNav"), false, false, e.openLinks)
	})
}

var anchorPlaces = []struct {
	key  string
	u, v float64
}{{"center", .5, .5}, {"lt", 0, 0}, {"rt", 1, 0}, {"lb", 0, 1}, {"rb", 1, 1}}

func (e *nativeEditor) followSettings(id string) {
	r := e.followRule(id)
	if r == nil {
		return
	}
	d := e.newDialog("followOffset", 442)
	d.build = func() {
		d.hint(e.followLabel(r))
		params := store.Obj(r["params"])
		key := "custom"
		for _, pos := range anchorPlaces {
			if store.Num(params["u"], 0) == pos.u && store.Num(params["v"], 0) == pos.v {
				key = pos.key
			}
		}
		keys := "center lt rt lb rb"
		if pathShape(store.Str(store.Definition(d.local(), store.Str(r["sourceId"]))["shape"])) {
			keys += " firstPort lastPort"
			if store.Has(params, "port") {
				switch store.Num(params["port"], -2) {
				case 0:
					key = "firstPort"
				case -1:
					key = "lastPort"
				default:
					key = "custom"
				}
			}
		}
		if key == "custom" {
			keys += " custom"
		}
		anchor := d.enum("followAnchor", key, keys, "followAnchor.")
		var x, y *inputValue
		d.pair(func() { x = d.num("semOffsetX", store.Num(params["dx"], 0)) }, func() { y = d.num("semOffsetY", store.Num(params["dy"], 0)) })
		d.single(func() (O, error) {
			dx, err := numberField(x, -1e8, 1e8)
			if err != nil {
				return nil, err
			}
			dy, err := numberField(y, -1e8, 1e8)
			if err != nil {
				return nil, err
			}
			p := store.With(params, O{"dx": dx, "dy": dy})
			if key != anchor.Peek() {
				delete(p, "port")
				p["targetU"] = store.Num(params["targetU"], store.Num(params["u"], 0))
				p["targetV"] = store.Num(params["targetV"], store.Num(params["v"], 0))
				if anchor.Peek() == "firstPort" || anchor.Peek() == "lastPort" {
					p["targetU"], p["targetV"] = .5, .5
					p["port"] = 0.
					if anchor.Peek() == "lastPort" {
						p["port"] = -1.
					}
				}
				for _, a := range anchorPlaces {
					if a.key == anchor.Peek() {
						p["u"], p["v"] = a.u, a.v
					}
				}
			}
			return sceneRecord(d.scene, "relations", store.With(r, O{"params": p})), nil
		})
	}
	d.show()
}
func (e *nativeEditor) detachFollow(id string, keep bool) error {
	r := e.followRule(id)
	if r == nil {
		return errors.New("NOT_FOUND")
	}
	d := e.newDialog("followClear", 430)
	cmds := []any{removeRecord(d.scene, "relations", recID(r))}
	if keep {
		patch := d.unlinkRelation(r)
		if len(patch) == 0 {
			return errors.New(d.T("followInvalid"))
		}
		cmds = append(cmds, patch...)
	}
	return d.commands(cmds, nil)
}
func (e *nativeEditor) confirmDetach(id string) {
	r := e.followRule(id)
	if r == nil {
		return
	}
	d := e.newDialog("followClear", 450)
	d.ok = d.T("followClearKeep")
	d.build = func() {
		d.hint(e.followLabel(r))
		d.hint(d.T("followClearNote"))
		d.Button(d.T("followClearRevert"), false, false, func() {
			if err := e.detachFollow(id, false); err != nil {
				d.report(err)
			} else {
				d.dismiss()
			}
		})
	}
	d.apply = func() error { return e.detachFollow(id, true) }
	d.show()
}
func (e *nativeEditor) pinArrangement(k string, ids []string) error {
	axis := "x"
	if strings.HasSuffix(k, "Y") {
		axis = "y"
	}
	space := strings.HasPrefix(k, "pinSpace")
	if len(ids) < 2 || space && len(ids) < 3 {
		return errors.New(e.h.prefs.T("needSelection"))
	}
	order := slices.Clone(ids)
	if space {
		slices.SortStableFunc(order, func(a, b string) int {
			center := func(id string) float64 {
				r, _ := e.selectedBox(e.tr(), []string{id})
				if axis == "x" {
					return float64(r.Center().X)
				}
				return float64(r.Center().Y)
			}
			return cmp.Compare(center(a), center(b))
		})
	} else if i := slices.Index(order, e.keyObject); i > 0 {
		order[0], order[i] = order[i], order[0]
	}
	d := e.newDialog("linkTools", 440)
	var cmds []any
	for i, id := range order[1:] {
		if space && i+2 == len(order) {
			break
		}
		if e.stateAt().Elements[id]["x-locked"] == true {
			return errors.New(d.T("unlockFirst"))
		}
		src := []any{order[0]}
		params := O{"u": .5, "v": .5, "axis": axis}
		kind := "align"
		if space {
			kind = "distribute"
			src = append(src, order[len(order)-1])
			params["fraction"] = float64(i+1) / float64(len(order)-1)
		}
		r := O{"id": store.Unique(kind), "type": kind, "sourceIds": src, "targetId": id, "params": params}
		cmds = append(cmds, sceneRecord(d.scene, "relations", r))
	}
	return d.commands(cmds, nil)
}

func (e *nativeEditor) connectionLine(p *ui.Painter, tr canvasTransform, a, b string, ink s.Color) {
	from, _ := e.selectedBox(tr, []string{a})
	to, _ := e.selectedBox(tr, []string{b})
	if from.W <= 0 || to.W <= 0 {
		return
	}
	dashed(p, from.Center(), to.Center(), ink, 1.6)
	drawSeqArrow(p, from.Center(), to.Center(), ink)
}
func (e *nativeEditor) drawLinks(p *ui.Painter, tr canvasTransform, ink s.Color) {
	for _, v := range store.List(e.cv.Plan.At(e.cv.Index).S.Camera["x-constraints"]) {
		q := store.Obj(v)
		target := store.Str(q["targetId"])
		for _, src := range relationInputs(q) {
			if slices.Contains(e.selection, src) || slices.Contains(e.selection, target) {
				e.connectionLine(p, tr, src, target, ink)
			}
		}
	}
}
func (e *nativeEditor) drawFollow(p *ui.Painter, tr canvasTransform, r ui.Rect, ink s.Color) {
	q := e.follow
	if q == nil {
		return
	}
	for _, n := range e.frame.Nodes {
		if n.Master || n.ComparisonOnly || n.Alpha <= .002 || q.blocked[n.ID] && n.ID != q.source {
			continue
		}
		b := tr.rect(n.Box)
		if b.W < 3 || b.H < 3 {
			continue
		}
		if n.ID == q.source {
			col := ink
			if q.params == nil {
				col = s.Hex("#e35c5a")
			}
			p.Fill(b, seqTint(col, 47), 4)
		} else {
			m := b.Center()
			p.Fill(ui.Rect{X: m.X - 3, Y: m.Y - 3, W: 6, H: 6}, ink, 3)
		}
	}
	if q.params != nil {
		e.connectionLine(p, tr, q.source, q.target, ink)
	}
	prompt := cmp.Or(q.label, fmt.Sprintf(e.h.prefs.T("followPickHint"), e.objectName(q.target)))
	box := ui.Rect{X: r.X + 13, Y: r.Y + 11, W: min(r.W-24, 514), H: 32}
	p.Fill(box, s.Hex(e.cv.Theme.Background), 7)
	box.X += 9
	box.W -= 18
	e.renderer.Label(p, box, prompt, 13, 550, s.Hex(e.cv.Theme.Text), "left")
}
