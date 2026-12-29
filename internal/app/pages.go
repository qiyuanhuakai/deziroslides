package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

const pageNoteKey = "\x00page"

type pagePosition struct {
	index       int
	step, scope string
	selection   []string
}

func pagePosKey(page, scene string) string { return page + "\x00" + scene }

func (h *host) positionIndex(pos pagePosition, p *store.Plan) int {
	if pos.step != "" {
		if i := p.Index(pos.step); i > 0 {
			return i
		}
		if h.editor != nil && h.editor.hint != nil {
			h.editor.notify(h.prefs.T("timeRemoved"))
		}
	}
	return min(max(pos.index, 0), len(p.Steps))
}

type workspace struct {
	token                              string
	starterRevision                    uint64
	starterSlide                       string
	slideID, sceneID, routeID, suggest string
	positions                          map[string]pagePosition
	visited                            []string
	format                             O
}
type Navigator struct {
	Workspace string          `json:"workspace"`
	Indexing  bool            `json:"indexing,omitempty"`
	Current   string          `json:"current"`
	Scene     string          `json:"scene"`
	Sections  []Section       `json:"sections"`
	Scenes    []string        `json:"scenes"`
	Trail     []SceneCrumb    `json:"trail,omitempty"`
	Warnings  []store.Problem `json:"warnings,omitempty"`
	Layouts   []LayoutHint    `json:"layouts,omitempty"`
	Welcome   bool            `json:"welcome,omitempty"`
}
type LayoutHint struct {
	ID    string     `json:"id"`
	Title string     `json:"title"`
	Slots []SlotHint `json:"slots"`
}
type SlotHint struct {
	Role string  `json:"role"`
	X    float64 `json:"x"`
	Y    float64 `json:"y"`
	W    float64 `json:"w"`
	H    float64 `json:"h"`
}

// Only send layout hints for a newly created blank page. The chooser is
// transient editor UI and never becomes a placeholder in the document.
func starterLayouts(d O, lang string) []LayoutHint {
	var out []LayoutHint
	add := func(id, title string, slots []any) {
		hint := LayoutHint{ID: id, Title: title, Slots: []SlotHint{}}
		for _, v := range slots {
			s := store.Obj(v)
			role := store.Str(s["role"])
			key := store.Str(s["id"])
			if kind := store.SlotKind(key); kind != "" {
				role = kind
			}
			hint.Slots = append(hint.Slots, SlotHint{role, store.Num(s["x"], 0), store.Num(s["y"], 0), store.Num(s["w"], 0), store.Num(s["h"], 0)})
		}
		out = append(out, hint)
	}
	for _, id := range store.Layouts {
		if store.Find(d, "layouts", id) == nil {
			add(id, "", store.BuiltinSlots(id, lang))
		}
	}
	for _, v := range store.List(d["layouts"]) {
		o := store.Obj(v)
		add(store.Str(o["id"]), store.Str(o["title"]), store.List(o["slots"]))
	}
	return out
}

type SceneCrumb struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// The root page remains selected while editing a nested scene. Follow the
// author's event and view graph, including indirect links. An unlinked
// draft still has an explicit way back to the root.
func sceneTrail(b *store.Book, slide, sid string) []SceneCrumb {
	root := b.Get("slides", slide)
	base := store.Str(root["sceneId"])
	if base == "" || base == sid {
		return nil
	}
	seen := map[string]bool{}
	var trail []SceneCrumb
	var find func(string) bool
	find = func(id string) bool {
		if seen[id] {
			return false
		}
		seen[id] = true
		sc := b.Get("scenes", id)
		title := store.Str(sc["title"])
		if id == base {
			title = cmp.Or(store.Str(root["title"]), title)
		}
		trail = append(trail, SceneCrumb{ID: id, Title: title})
		if id == sid {
			return true
		}
		for _, v := range store.List(sc["views"]) {
			if find(store.Str(store.Obj(v)["sceneId"])) {
				return true
			}
		}
		for _, v := range store.List(sc["events"]) {
			for _, a := range store.List(store.Obj(v)["actions"]) {
				if store.Obj(a)["type"] == "openScene" && find(store.Str(store.Obj(a)["sceneId"])) {
					return true
				}
			}
		}
		trail = trail[:len(trail)-1]
		return false
	}
	if !find(base) {
		trail = []SceneCrumb{{base, store.Str(root["title"])}, {sid, store.Str(b.Get("scenes", sid)["title"])}}
	}
	return trail
}

type Section struct {
	ID        string     `json:"id"`
	Title     string     `json:"title"`
	Pages     []PageInfo `json:"pages"`
	Collapsed bool       `json:"collapsed"`
	Hidden    bool       `json:"hidden"`
}
type PageInfo struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Number      int    `json:"number"`
	Steps       int    `json:"steps"`
	Hidden      bool   `json:"hidden"`
	Interactive bool   `json:"interactive"`
	Warning     bool   `json:"warning"`
}

func (h *host) navigator(r store.Snapshot) Navigator {
	b := r.Book
	if b == nil {
		return Navigator{}
	}
	nav := Navigator{Workspace: h.token, Indexing: r.Origin.Indexing(), Current: h.slideID, Scene: h.sceneID, Warnings: b.Warnings}
	nav.Trail = sceneTrail(b, h.slideID, h.sceneID)
	if h.starterRevision == r.Revision && (h.starterSlide == "" || h.starterSlide == h.slideID) && len(nav.Trail) == 0 && !h.readonly {
		nav.Welcome = h.starterSlide == ""
		nav.Layouts = starterLayouts(r.Doc, h.prefs.Language)
	}
	for _, item := range store.List(r.Doc["scenes"]) {
		nav.Scenes = append(nav.Scenes, store.Str(store.Obj(item)["id"]))
	}
	n := 0
	for _, v := range store.List(r.Doc["sections"]) {
		s := store.Obj(v)
		section := Section{ID: store.Str(s["id"]), Title: store.Str(s["title"]), Hidden: s["hidden"] == true, Collapsed: s["collapsed"] == true, Pages: []PageInfo{}}
		for range store.List(s["slideIds"]) {
			p := b.Pages[n]
			n++
			o := b.Get("scenes", p.SceneID())
			issue := slices.ContainsFunc(b.Warnings, func(w store.Problem) bool { return slices.Contains(w.IDs, p.SceneID()) })
			section.Pages = append(section.Pages, PageInfo{ID: p.ID(), Title: p.Title(), Number: n, Steps: len(b.Scenes[p.SceneID()].Steps), Hidden: p.Hidden(), Interactive: len(store.List(o["events"]))+len(store.List(o["views"])) > 0, Warning: issue})
		}
		nav.Sections = append(nav.Sections, section)
	}
	return nav
}

func (h *host) local(r store.Snapshot) store.Snapshot {
	if r.Book == nil {
		return r
	}
	b := r.Book
	page, ok := b.Page(h.slideID)
	if !ok {
		page = b.Pages[0]
		for _, id := range slices.Backward(h.visited) {
			if other, found := b.Page(id); found {
				page = other
				break
			}
		}
		h.slideID = page.ID()
		h.sceneID = page.SceneID()
		pos := h.positions[pagePosKey(h.slideID, h.sceneID)]
		h.selection = slices.Clone(pos.selection)
		h.index = h.positionIndex(pos, b.Scenes[h.sceneID])
		h.scope = cmp.Or(pos.scope, "global")
	}
	if b.Scenes[h.sceneID] == nil || b.Roots[h.sceneID] != nil && h.sceneID != page.SceneID() {
		h.sceneID = page.SceneID()
	}
	r.Plan = b.Scenes[h.sceneID]
	return r
}

func (h *host) changeScene(rev uint64, sceneID string, edit func(O, *store.Plan) error) (uint64, error) {
	return h.doc.ChangeScene(rev, sceneID, edit)
}

func (h *host) pageModel(root store.Snapshot, m *desktop.Model) {
	if root.Book == nil {
		return
	}
	b := root.Book
	page, _ := b.Page(h.slideID)
	o := page.Slide
	m.PageID, m.PageTitle, m.PageNumber, m.PageCount = page.ID(), page.Title(), page.Number, len(b.Pages)
	if page.SceneID() != h.sceneID {
		m.Subscene = true
		o = b.Get("scenes", h.sceneID)
		m.PageTitle = store.Str(o["title"])
	}
	m.Layout = cmp.Or(store.Str(o["layoutId"]), "blank")
	m.Background = cmp.Or(store.Str(store.Obj(b.Scenes[h.sceneID].Doc["meta"])["x-background"]), "#ffffff")
	m.Transition = cmp.Or(store.Str(store.Obj(o["transition"])["type"]), "cut")
	m.Cards[0] = desktop.Card{ID: pageNoteKey, Note: store.Str(o["note"])}
	m.ThemeID = store.Str(store.Obj(root.Doc["meta"])["themeId"])
	if h.routeID != "" && b.Get("routes", h.routeID) == nil {
		h.routeID = ""
	}
	m.RouteID = h.routeID
	m.Labels = map[string]string{}
	for _, v := range store.List(root.Doc["layouts"]) {
		l := store.Obj(v)
		id := store.Str(l["id"])
		m.CustomLayouts = append(m.CustomLayouts, id)
		m.Labels["pageLayout."+id] = store.Str(l["title"])
	}
	for _, v := range store.List(root.Doc["routes"]) {
		id := store.Str(store.Obj(v)["id"])
		m.Routes = append(m.Routes, id)
		m.Labels["route."+id] = store.Str(store.Obj(v)["title"])
	}
	for _, id := range store.List(o["unplaced"]) {
		m.Unplaced = append(m.Unplaced, store.Str(id))
	}
}

func (h *host) switchPage(id, scene string) error {
	r := h.doc.Read()
	if other := r.Book.Roots[scene]; other != nil {
		id = store.Str(other["id"])
	}
	page, ok := r.Book.Page(id)
	if !ok {
		return fmt.Errorf("NOT_FOUND /slide_id %s", id)
	}
	if scene == "" {
		scene = page.SceneID()
	}
	local := r.Book.Scenes[scene]
	if local == nil {
		return fmt.Errorf("NOT_FOUND /scene_id %s", scene)
	}
	if h.positions == nil {
		h.positions = map[string]pagePosition{}
	}
	posBefore := pagePosition{index: h.index, scope: h.scope, selection: slices.Clone(h.selection)}
	if prev := r.Book.Scenes[h.sceneID]; prev != nil {
		posBefore.step = prev.ID(h.index)
	}
	h.positions[pagePosKey(h.slideID, h.sceneID)] = posBefore
	if h.slideID != "" && h.slideID != id {
		h.visited = append(slices.DeleteFunc(h.visited, func(s string) bool { return s == h.slideID }), h.slideID)
	}
	pos := h.positions[pagePosKey(id, scene)]
	h.slideID, h.sceneID = id, scene
	h.index, h.scope, h.selection = h.positionIndex(pos, local), cmp.Or(pos.scope, "global"), slices.Clone(pos.selection)
	return nil
}

func thumbnailPlan(r store.Snapshot, slide string, revision uint64) (*store.Plan, error) {
	if r.Revision != revision {
		return nil, errors.New("CONFLICT")
	}
	p, err := r.Local(slide, "")
	if err != nil {
		return nil, err
	}
	if r.Book != nil {
		sid := store.Str(r.Book.Get("slides", slide)["sceneId"])
		sc := r.Book.Get("scenes", sid)
		if r.Book.NeedsRuntime(sc) {
			return r.InspectScene(sid)
		}
	}
	// A future entrance or term mapping hides its destination at entry.
	// Dropping these tracks would draw every line of a derivation together.
	if !p.OrdinarySlide() && slices.ContainsFunc(p.Steps, func(st store.Step) bool { return len(st.Motion) > 0 }) {
		return p, nil
	}
	base := p.Base
	if len(p.Steps) > 0 && p.Steps[0].Enter {
		base = p.Steps[0].S
	}
	return &store.Plan{Base: base, Steps: []store.Step{}, Doc: O{"meta": p.Doc["meta"], "steps": []any{}}}, nil
}

func (h *host) pageAction(k, v string) error {
	r := h.doc.Read()
	b := r.Book
	if b == nil {
		return errors.New("LEGACY_DOCUMENT")
	}
	page, _ := b.Page(h.slideID)
	req := O{}
	if strings.HasPrefix(v, "{") && strings.HasPrefix(k, "page.") {
		if err := json.Unmarshal([]byte(v), &req); err != nil {
			return err
		}
	}
	id := cmp.Or(store.Str(req["id"]), h.slideID)
	switch k {
	case "page.locate":
		sid := store.Str(req["scene"])
		if page := b.Roots[sid]; page != nil {
			id = store.Str(page["id"])
		}
		local := b.Scenes[sid]
		idx := int(store.Num(req["step"], 0))
		if local == nil || idx < 0 || idx > len(local.Steps) {
			return errors.New("NOT_FOUND")
		}
		if err := h.switchPage(id, sid); err != nil {
			return err
		}
		h.index = idx
		h.scope = "global"
		h.selection = nil
		if el := store.Str(req["element"]); local.At(idx).S.Elements[el] != nil {
			h.selection = []string{el}
		}
		if idx > 0 {
			h.scope = "from-step"
		}
		h.refresh()
		return nil
	case "page.select", "page.scene":
		target, scene := v, ""
		if k == "page.scene" {
			target, scene = h.slideID, v
		}
		if err := h.switchPage(target, scene); err != nil {
			return err
		}
		h.refresh()
		return nil
	case "page.route":
		if v == "defaultRoute" {
			v = ""
		}
		if _, err := r.Route(v, false); err != nil {
			return err
		}
		h.routeID = v
		h.refresh()
		return nil
	}
	if h.readonly {
		return errors.New(h.prefs.T("readonly"))
	}
	ids := store.List(req["ids"])
	if len(ids) == 0 {
		ids = []any{id}
	}
	commands := []any{}
	add := func(c O) { commands = append(commands, c) }
	next := ""
	switch k {
	case "page.add":
		next = store.Unique("page")
		record := O{"id": next, "title": h.prefs.T("page") + " " + fmt.Sprint(len(b.Pages)+1)}
		if layout := store.Str(req["layout"]); layout != "" {
			record["layoutId"] = layout
		}
		cmd := O{"type": "insert_slide", "slide": record, "after_slide_id": id, "language": h.prefs.Language}
		if key := store.Str(req["section"]); key != "" {
			cmd["section_id"] = key
			delete(cmd, "after_slide_id")
		}
		add(cmd)
	case "page.section":
		key := store.Unique("sec")
		add(O{"type": "insert_section", "section": O{"id": key, "title": h.prefs.T("sectionName") + " " + fmt.Sprint(len(store.List(r.Doc["sections"]))+1)}, "after_section_id": cmp.Or(store.Str(req["section"]), store.Str(page.Section["id"]))})
		next = store.Unique("page")
		add(O{"type": "insert_slide", "slide": O{"id": next}, "section_id": key})
	case "page.paste", "page.duplicate", "page.continue", "page.sectionDuplicate":
		var err error
		next, err = h.pasteSlides(r, k, id, ids, req)
		if err != nil || next == "" && h.doc.Read().Revision == r.Revision {
			return err
		}
	case "page.sectionCopy", "page.sectionCut", "page.sectionDelete", "page.copy", "page.cut", "page.delete":
		chapters := strings.HasPrefix(k, "page.section")
		keep := k == "page.copy" || k == "page.sectionCopy"
		deleting := ids
		if chapters {
			deleting = batchPages(b, ids)
		}
		if !keep && (len(deleting) >= len(b.Pages) || chapters && len(ids) >= len(store.List(r.Doc["sections"]))) {
			return errors.New(h.prefs.T("keepPage"))
		}
		if k != "page.delete" && k != "page.sectionDelete" {
			if err := h.copySlides(r.Plan, ids, chapters); err != nil {
				return err
			}
			if keep {
				return nil
			}
		}
		for _, x := range ids {
			if chapters {
				add(O{"type": "delete_section", "section_id": x, "delete_slides": true})
			} else {
				add(O{"type": "delete_slide", "slide_id": x})
			}
		}
		next = followingPage(b, page, deleting)
		ids = deleting
	case "page.move":
		after := req["after"]
		if slices.Contains(ids, after) {
			return nil
		}
		for _, x := range ids {
			add(O{"type": "move_slide", "slide_id": x, "section_id": req["section"], "after_slide_id": after})
			after = x
		}
	case "page.sectionMove":
		after := req["after"]
		if slices.Contains(ids, after) {
			return nil
		}
		for _, x := range ids {
			add(O{"type": "move_section", "section_id": x, "after_section_id": after})
			after = x
		}
	case "page.sectionEdit":
		for _, x := range ids {
			add(O{"type": "update_section", "section_id": x, "patch": req["patch"]})
		}
	case "page.edit":
		for _, x := range ids {
			add(O{"type": "update_slide", "slide_id": x, "patch": req["patch"]})
		}
	case "pageTitle", "background", "pageNote", "transition":
		key := map[string]string{"pageTitle": "title", "pageNote": "note", "background": "background", "transition": "transition"}[k]
		var val any = v
		if k == "transition" {
			val = O{"type": v}
		}
		if page.SceneID() != h.sceneID && k != "transition" {
			add(O{"type": "set_scene", "scene_id": h.sceneID, "patch": O{key: val}})
		} else {
			add(O{"type": "update_slide", "slide_id": id, "patch": O{key: val}})
		}
	case "page.layout":
		if store.Has(req, "revision") && store.Num(req["revision"], -1) != float64(r.Revision) {
			return errors.New("CONFLICT")
		}
		for _, x := range ids {
			add(O{"type": "apply_layout", "slide_id": x, "layout_id": cmp.Or(store.Str(req["layout"]), v), "language": h.prefs.Language})
		}
	case "page.theme":
		if b.Get("themes", v) == nil {
			add(O{"type": "upsert_record", "collection": "themes", "record": store.Theme(v)})
		}
		add(O{"type": "set_meta", "patch": O{"themeId": v}})
	case "page.restore":
		unplaced := slices.DeleteFunc(slices.Clone(store.List(page.Slide["unplaced"])), func(x any) bool { return x == v })
		add(O{"type": "update_slide", "slide_id": id, "patch": O{"unplaced": unplaced}})
	case "page.commands":
		if store.Num(req["revision"], -1) != float64(r.Revision) {
			return errors.New("CONFLICT")
		}
		commands = store.List(req["commands"])
		next = store.Str(req["focus"])
	default:
		return errors.New("INVALID_COMMAND")
	}
	if len(commands) > 0 {
		if _, err := h.doc.ManualCommands(r.Revision, commands, false); err != nil {
			if (k == "page.delete" || k == "page.cut" || k == "page.sectionDelete" || k == "page.sectionCut") && strings.HasPrefix(err.Error(), "DANGLING_REFERENCE /scenes/referenceKey") {
				return h.author("unlink", O{"commands": append(b.UnlinkPages(ids), commands...), "focus": next})
			}
			return err
		}
	}
	if next != "" && (k == "page.section" || k == "page.add" && store.Str(req["layout"]) == "") {
		h.starterRevision, h.starterSlide = h.doc.Read().Revision, next
	}
	if next != "" {
		if err := h.switchPage(next, ""); err != nil {
			return err
		}
	}
	if focus := store.Str(req["focus_scene"]); k == "page.commands" && focus != "" {
		if err := h.switchPage(h.slideID, focus); err != nil {
			return err
		}
	}
	if k == "page.commands" && store.Has(req, "step") {
		if plan := h.doc.Read().Book.Scenes[h.sceneID]; plan != nil {
			key := store.Str(req["step"])
			if key == "" {
				h.index, h.scope = 0, "global"
			} else if n := plan.Index(key); n > 0 {
				if h.index != n {
					h.scope = "from-step"
				}
				h.index = n
			}
		}
	}
	if k == "page.commands" && store.Has(req, "select") {
		h.selection = nil
		for _, x := range store.List(req["select"]) {
			h.selection = append(h.selection, store.Str(x))
		}
	}
	h.refresh()
	return nil
}
