package app

import (
	"cmp"
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (e *nativeEditor) navigation() {
	p, w := e.h.prefs, e.h.shell
	ui.Dynamic(func() {
		// The thumbnail rail remains useful in every workspace. Expanding
		// it restores the navigator the user was working in.
		if e.collapsed.Get() {
			e.pageList(false)
			return
		}
		if w.Navigation.Get() == "linksNav" {
			ui.Row().Style(centeredRow, s.Padding(6, 4)).Children(func() {
				p.ToolAction("collapse", p.T("navReturn"), false, e.closeLinks)
			})
			e.dependencyList()
			return
		}
		keys := []string{"slidesNav", "treeNav"}
		if w.Workspace() == desktop.ReviewWorkspace {
			keys = append(keys, "reviewNav")
		}
		ui.Column().Style(s.NoShrink(true), s.Padding(p.Metrics().Padding, 5), s.Align(s.Stretch)).Children(func() {
			p.PanelTabs("navigationViews", keys, w.Navigation, nil)
		})
		ui.Divider()
		ui.Dynamic(func() {
			switch w.Navigation.Get() {
			case "treeNav":
				e.objectTree()
			case "reviewNav":
				e.proposalList()
			default:
				e.pageList(false)
			}
		})
	})
}

type navEntry struct {
	instance                       string
	owner                          *componentOwner
	id, parent, name, detail, kind string
	step                           int
	hidden, locked                 bool
}

func (e *nativeEditor) navScroll(state *ui.ScrollState, content func()) {
	p := e.h.prefs
	m := p.Metrics()
	ui.ScrollView().TrackScroll(state).ScrollbarStyle(p.Scrollbars()).Style(fillRest, s.Padding(m.Padding, 8), s.Gap(max(3, m.Gap/2)), s.Align(s.Stretch)).Children(content)
}
func (e *nativeEditor) navHint(text string) {
	ui.Text(text).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.NoShrink(true), s.Padding(4, 3), s.MinWidth(0))
}
func (e *nativeEditor) navTitle(key string) {
	ui.Text(e.h.prefs.T(key)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.NoShrink(true), s.Padding(5, 3))
}
func (e *nativeEditor) navItem(label, name, description string, current func() bool, run func()) {
	p := e.h.prefs
	if current == nil {
		current = func() bool { return false }
	}
	title := name
	if description != "" {
		title += "\n" + description
	}
	item := ui.ButtonBase().Label(label).Tooltip(title).FocusRing(true).AccessSelected(current)
	item.Style(fillRest, s.MinHeight(p.Metrics().Control), s.Radius(7), s.Padding(5, 7), s.Gap(3), s.Direction(s.Vertical), s.Justify(s.Center), s.Align(s.Stretch),
		s.Cursor(s.CursorPointer), s.Hover(s.Background(s.Palette.Border)), s.Dynamic(func() s.Attr {
			if current() {
				return s.Of(s.Background(s.Hex(e.cv.Theme.Selected)), s.TextColor(s.Palette.Accent))
			}
			return s.Of()
		})).OnClick(run)
	item.Children(func() {
		ui.Text(name).Style(s.MinWidth(0), s.FontSize(13), s.SingleLine(true), s.FontWeight(s.Bold)).PassThrough(true)
		if description != "" {
			ui.Text(description).Style(s.MinWidth(0), s.SingleLine(true), s.FontSize(11), s.TextColor(s.Palette.TextMuted)).PassThrough(true)
		}
	})
}
func (e *nativeEditor) navRow(label, name, description string, run func()) {
	ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() { e.navItem(label, name, description, nil, run) })
}

func objectName(o O) string {
	name := cmp.Or(store.Str(o["x-name"]), store.Str(o["name"]), store.Str(store.Obj(o["meta"])["name"]), shortLabel(o))
	if name != "" {
		name = strings.Join(strings.Fields(stage.ParseText(name, 14).String()), " ")
	}
	return cmp.Or(name, store.Str(o["id"]))
}

func (e *nativeEditor) displayObjectName(o O) string {
	name := objectName(o)
	if name != recID(o) {
		return name
	}
	kind := cmp.Or(store.Str(o["x-kind"]), store.Str(o["type"]))
	if kind == "shape" {
		shape := store.Str(o["shape"])
		if shape == "rect" {
			shape = "rectangle"
		}
		if s := e.h.prefs.T("geo." + shape); s != "" && s != "geo."+shape {
			return s
		}
	}
	if kind != "" && strings.HasPrefix(name, kind+"_") {
		return e.h.prefs.T(kind)
	}
	return name
}

// Keep the current step's object order and group hierarchy. Resolve references
// by scene and ID. Repeated element IDs on other slides are valid.
func (e *nativeEditor) treeEntries() []navEntry {
	m := e.h.shell.Model.Peek()
	root := e.h.doc.Visible()
	roles := map[string]O{}
	if root.Book != nil {
		scene := root.Book.Get("scenes", e.h.sceneID)
		for _, a := range store.List(scene["occurrences"]) {
			use := store.Obj(a)
			roles[store.Str(use["elementId"])] = root.Book.Get("entities", store.Str(use["entityId"]))
		}
	}
	objects := m.Objects
	if e.seq.isNextPose() {
		st := e.stateAt()
		objects = make([]O, 0, len(st.Order))
		for _, id := range st.Order {
			if o := st.Elements[id]; o != nil {
				objects = append(objects, o)
			}
		}
	}
	entries := make([]navEntry, 0, len(objects))
	for _, o := range objects {
		id := recID(o)
		entity := roles[id]
		name := cmp.Or(store.Str(o["x-name"]), store.Str(o["name"]), store.Str(entity["name"]), e.displayObjectName(o))
		kind := e.h.prefs.T(cmp.Or(store.Str(o["x-kind"]), store.Str(o["type"])))
		if role := store.Str(entity["role"]); role != "" {
			kind = e.h.prefs.T("semRole." + role)
		}
		if o["x-locked"] == true || o["locked"] == true {
			kind += " · " + e.h.prefs.T("navLocked")
		}
		if id != name {
			kind += " · " + id
		}
		entries = append(entries, navEntry{kind: cmp.Or(store.Str(o["x-kind"]), store.Str(o["type"])), id: id, parent: store.Str(o["parentId"]), name: name, detail: kind, step: m.Index, hidden: o["visible"] == false, locked: o["x-locked"] == true || o["locked"] == true})
	}
	slices.Reverse(entries)
	return e.groupInstances(e.addStepObjects(entries))
}

type navSource struct {
	document, scene string
	revision        uint64
	step            int
	indexing        bool
	draft           int
}

func (e *nativeEditor) navSource() navSource {
	v := e.state.Get()
	draft := 0
	if e.seq != nil {
		gen := e.seq.change.Get()
		if e.seq.isNextPose() {
			draft = gen + 1
		}
	}
	return navSource{v.Navigator.Workspace, v.Navigator.Scene, v.Revision, v.Index, v.Navigator.Indexing, draft}
}
func (e *nativeEditor) objectTree() {
	p := e.h.prefs
	q := e.navFilter
	m := p.Metrics()
	ui.Column().Style(s.NoShrink(true), s.Padding(m.Padding+2, 8, 0, 8), s.Gap(m.Gap), s.Align(s.Stretch)).Children(func() {
		p.PanelSearch("navQuery", "objectSearchShort", q)
		ui.Dynamic(func() { p.PanelScope("treeNav", "navCurrent", "navAll", e.wholeTree.Get(), false, e.wholeTree.Set) })
	})
	key := ui.NewMemo(e.navSource)
	// Share one membership pass across all row icons. Seeking inside a
	// stationary visibility interval leaves the mounted controls intact.
	type visibility struct{ ids map[string]bool }
	var prior *visibility
	visible := ui.NewMemo(func() *visibility {
		key.Get()
		if c := e.clock.changed; c != nil {
			c.Get()
		}
		if !e.inTime() || e.frame == nil || e.seq.isNextPose() {
			prior = nil
			return nil
		}
		ids := map[string]bool{}
		for _, n := range e.frame.Nodes {
			if n.Alpha <= .002 || n.Master || n.ComparisonOnly || n.Box[2] <= 0 || n.Box[3] <= 0 {
				continue
			}
			id := n.ID
			for depth := 0; id != "" && depth < 64 && !ids[id]; depth++ {
				ids[id] = true
				id = store.Str(e.clock.logical.Elements[id]["parentId"])
			}
		}
		if prior == nil || !maps.Equal(prior.ids, ids) {
			prior = &visibility{ids}
		}
		return prior
	})
	watchChange(q.Get, func(_, _ string) { e.treeScroll.ScrollTo(0, 0) })

	type objectRow struct {
		navEntry
		depth          int
		branch, closed bool
		scene          string
	}
	type objectIndex struct {
		entries  []navEntry
		children map[string][]navEntry
	}
	merged := ui.NewMemo(func() *objectIndex {
		key.Get()
		entries := e.treeEntries()
		ids := make(map[string]bool, len(entries))
		for _, r := range entries {
			ids[r.id] = true
		}
		children := map[string][]navEntry{}
		for _, r := range entries {
			parent := r.parent
			if !ids[parent] {
				parent = ""
			}
			children[parent] = append(children[parent], r)
		}
		return &objectIndex{entries, children}
	})
	type treeMatches struct{ items []objectRow }
	changed := ui.NewSignal(0)
	rows := ui.NewMemo(func() *treeMatches {
		changed.Get()
		list := merged.Get()
		query := strings.ToLower(strings.TrimSpace(q.Get()))
		out := &treeMatches{items: make([]objectRow, 0, len(list.entries))}
		var appendRow func(navEntry, int)
		appendRow = func(o navEntry, depth int) {
			if depth > 64 {
				return
			}
			branch := len(list.children[o.id]) > 0 && query == ""
			closed, ok := e.foldedObjects[e.h.sceneID+"\x00"+o.id]
			if o.instance != "" && !ok {
				closed = e.componentScope.Get() != o.instance
			}
			out.items = append(out.items, objectRow{o, depth, branch, closed, e.h.sceneID})
			if branch && !closed {
				for _, child := range list.children[o.id] {
					appendRow(child, depth+1)
				}
			}
		}
		if query != "" {
			for _, r := range list.entries {
				if strings.Contains(strings.ToLower(r.id+" "+r.name+" "+r.detail), query) {
					appendRow(r, 0)
				}
			}
		} else {
			for _, r := range list.children[""] {
				appendRow(r, 0)
			}
		}
		return out
	})
	ui.Column().Style(s.Align(s.Stretch), s.Padding(2, 6), s.NoShrink(true)).Children(func() {
		ui.Dynamic(func() { e.objectTreeTools(len(rows.Get().items)) })
	})
	ui.Divider()
	ui.Column().Style(fillRest, s.Align(s.Stretch), s.Padding(5, 5, 3, 6)).Children(func() {
		ui.Dynamic(func() {
			if len(rows.Get().items) == 0 {
				e.navHint(p.T("navNoMatch"))
			}
		})
		list := ui.List(func() []objectRow { return rows.Get().items }, func(o objectRow) string { return o.scene + "\x00" + o.id }, func(o objectRow, _ ui.ListRow) {
			selected := func() bool {
				ids := e.h.shell.Model.Get().Selected
				scope := e.componentScope.Get()
				if o.instance != "" {
					return scope == "" && o.owner == e.selectedComponent(ids)
				}
				return (o.owner == nil || scope == recID(o.owner.instance)) && slices.Contains(ids, o.id)
			}
			rowHeight := m.Layer
			ui.Row().Style(p.PaneRow(selected), s.Height(rowHeight), s.Padding(0, 2, 0, 4+float32(min(o.depth, 4))*9)).Children(func() {
				if o.branch {
					icon, title := "collapseOp", "navFold"
					if o.closed {
						icon, title = "expandOp", "navOpen"
					}
					p.ToolIcon(icon, p.T(title)+" · "+o.name, false, false, func() {
						e.foldedObjects[o.scene+"\x00"+o.id] = !o.closed
						changed.Set(changed.Peek() + 1)
					}).Style(s.Width(m.Target(21)))
				}
				item := ui.ButtonBase().Label(o.name+" · "+strings.TrimPrefix(o.id, "\x00")).Tooltip(o.name+"\n"+o.detail).
					FocusRing(true).AccessSelected(selected).Style(fillRest, s.Direction(s.Horizontal), s.Height(rowHeight), s.Align(s.Center), s.Cursor(s.CursorPointer), s.Radius(6), s.Gap(6), s.Padding(0, 2)).
					OnClick(func() { e.chooseTreeObject(o.navEntry) })
				item.Children(func() {
					if !o.branch {
						id := o.kind
						if o.locked {
							id = "ratioLock"
						}

						p.PaneGlyph(id, false)
					}
					ui.Text(o.name).Style(fillRest, s.SingleLine(true), s.FontSize(13), s.Dynamic(func() s.Attr {
						if selected() {
							return s.FontWeight(600)
						}
						if o.hidden {
							return s.TextColor(s.Palette.TextMuted)
						}
						return s.Of()
					})).PassThrough(true)
					if o.step != e.cv.Index {
						ui.Text(strconv.Itoa(o.step)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted)).PassThrough(true)
					}
				})
				if o.instance == "" {
					ui.Dynamic(func() {
						if e.thumbWidth.Get() < 164+float32(min(o.depth, 4)*12) && !o.hidden {
							return
						}
						v := visible.Get()
						if o.step != e.cv.Index || e.stateAt().Elements[o.id] == nil || v != nil && !v.ids[o.id] {
							p.ToolIcon("preview", p.T("navVisible")+" · "+o.name, false, false, func() { e.locateObject(o.navEntry) }).Style(s.Width(m.Target(26)))
							return
						}
						// Eye depicts the current visibility. The accessible name always
						// describes the action a click will perform.
						icon, action := "show", "hide"
						if o.hidden {
							icon, action = "hide", "show"
						}
						p.ToolIcon(icon, p.T(action)+" · "+o.name, false, e.cv.ReadOnly || o.locked, func() {
							if e.seq.isNextPose() {
								e.seq.togglePoseVisibility(o.id)
								return
							}
							e.do("layerVisibility", o.id)
						}).Style(s.Width(m.Target(26)), s.Opacity(.69))
					})
				}
			})
		}).RowHeight(m.Layer).Overscan(3).Style(fillRest, s.Gap(2)).Label(p.T("treeNav"))
		list.Element.TrackScroll(e.treeScroll).ScrollbarStyle(p.Scrollbars())
		// Follow a new canvas selection, while leaving a manual scroll alone.
		ui.Watch(func() int {
			items := rows.Get().items
			selected := e.h.shell.Model.Get().Selected
			if len(selected) == 0 {
				return -1
			}
			id := selected[len(selected)-1]
			if owner := e.selectedComponent(selected); owner != nil && e.componentScope.Get() == "" {
				for i, row := range items {
					if row.instance != "" && row.owner == owner {
						return i
					}
				}
			}
			return slices.IndexFunc(items, func(row objectRow) bool { return row.id == id })
		}, func(i, _ int) {
			if i >= 0 {
				list.ScrollTo(i, 0)
			}
		})
	})
}

func (e *nativeEditor) chooseTreeObject(o navEntry) {
	p := e.h.prefs
	if o.instance != "" {
		e.componentScope.Set("")
		if o.step != e.cv.Index {
			e.do("seek", strconv.Itoa(o.step))
		}
		e.choose(e.componentMembers(o.owner.instance, o.owner.definition, ""))
		e.plane.Focus()
		return
	}
	if o.owner != nil {
		e.componentScope.Set(recID(o.owner.instance))
	} else {
		e.componentScope.Set("")
	}
	if o.step != e.cv.Index || e.stateAt().Elements[o.id] == nil || e.inTime() && !clockVisible(&e.frame.Frame, e.stateAt(), o.id) {
		if e.seq.isNextPose() {
			e.notify(p.T("poseConfirm"))
			return
		}
		e.locateObject(o)
		return
	}
	ids := []string{o.id}
	if e.ctx.Modifiers()&(ui.Shift|ui.Cmd|ui.Ctrl) != 0 {
		ids = selectedIDs(e.selection, o.id, true)
	}
	e.choose(ids)
}

// Both proposal differences and dependency traces use stable, JSON
// Pointer-escaped record paths. Never treat a page-local ID as global.
func navPath(path string) (scene, id string) {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	unescape := func(v string) string {
		return strings.ReplaceAll(strings.ReplaceAll(strings.TrimPrefix(v, "@"), "~1", "/"), "~0", "~")
	}
	if len(parts) < 2 || parts[0] != "scenes" || !strings.HasPrefix(parts[1], "@") {
		return "", ""
	}
	scene = unescape(parts[1])
	for i := 2; i+1 < len(parts); i++ {
		if parts[i] == "elements" && strings.HasPrefix(parts[i+1], "@") {
			return scene, unescape(parts[i+1])
		}
	}
	return scene, ""
}

func (e *nativeEditor) locateNav(scene, id string) {
	r := e.h.doc.Visible()
	if r.Book == nil {
		return
	}
	plan := r.Book.Scenes[scene]
	if plan != nil {
		if scene == e.h.sceneID && e.h.index >= 0 && e.h.index <= len(plan.Steps) && plan.At(e.h.index).S.Elements[id] != nil {
			e.choose([]string{id})
			return
		}
		for step := 0; step <= len(plan.Steps); step++ {
			if plan.At(step).S.Elements[id] != nil {
				e.do("page.locate", jsonText(O{"scene": scene, "step": step, "element": id}))
				return
			}
		}
	}
	e.notify(e.h.prefs.T("navMissing"))
}

func (e *nativeEditor) dependencyList() {
	p := e.h.prefs
	scene := ui.NewMemo(e.navSource)
	selected := ui.NewMemo(func() string { return strings.Join(e.h.shell.Model.Get().Selected, "\x00") })
	e.navScroll(e.linkScroll, func() {
		ui.Dynamic(func() {
			k := scene.Get()
			r := e.h.doc.Visible()
			if r.Book == nil {
				return
			}
			pick := selected.Get()
			if pick == "" {
				e.navHint(p.T("navPick"))
				for _, v := range e.treeEntries() {
					e.navRow(v.name+" · "+v.id, v.name, v.detail, func() { e.locateNav(k.scene, v.id) })
				}
				return
			}
			ids := e.h.shell.Model.Peek().Selected
			ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
				e.navTitle("selection")
				ui.Spacer()
				p.ToolIcon("closeWindow", p.T("reviewClear"), false, false, func() { e.choose(nil) })
			})
			for _, id := range ids {
				name := objectName(store.Definition(r.Book.Get("scenes", k.scene), id))
				e.navHint(cmp.Or(name, id))
			}
			total := 0
			for _, dir := range []string{"upstream", "downstream"} {
				paths := []string{}
				for _, id := range ids {
					trace, err := r.Dependencies(O{"direction": dir, "scene_id": k.scene, "element_id": id})
					if err != nil {
						continue
					}
					for _, path := range trace {
						if !slices.Contains(paths, path) {
							paths = append(paths, path)
						}
					}
				}
				if len(paths) == 0 {
					continue
				}
				total += len(paths)
				ui.Divider()
				if dir == "upstream" {
					e.navTitle("navUp")
				} else {
					e.navTitle("navDown")
				}
				for _, path := range paths {
					sid, target := navPath(path)
					if target != "" {
						sc := r.Book.Get("scenes", sid)
						label := cmp.Or(objectName(store.Definition(sc, target)), target)
						page := cmp.Or(store.Str(r.Book.Roots[sid]["title"]), store.Str(sc["title"]), sid)
						if sid == k.scene {
							page = p.T("navCurrentScene")
						}
						e.navRow(label+" · "+path, label, page+" · "+target, func() { e.locateNav(sid, target) })
					} else {
						e.navHint(navReference(p, r, path))
					}
				}
			}
			if total == 0 {
				e.navHint(p.T("navNone"))
			}
			ui.Divider()
			p.Button(p.T("relationEditor"), false, e.cv.ReadOnly, func() { e.tool("relationEditor") }).Style(s.Height(p.Metrics().Control), s.MinWidth(0))
		})
	})
}

func navReference(p desktop.Prefs, r store.Snapshot, path string) string {
	parts := strings.Split(strings.TrimPrefix(path, "/"), "/")
	if len(parts) == 2 && strings.HasPrefix(parts[1], "@") {
		id := strings.ReplaceAll(strings.ReplaceAll(parts[1][1:], "~1", "/"), "~0", "~")
		record := r.Book.Get(parts[0], id)
		kind := p.T("navRef." + parts[0])
		if strings.HasPrefix(kind, "navRef.") {
			kind = parts[0]
		}
		return cmp.Or(store.Str(record["name"]), store.Str(record["title"]), id) + " · " + kind
	}
	if len(parts) == 4 && parts[0] == "scenes" && parts[2] == "instances" {
		return strings.TrimPrefix(parts[3], "@") + " · " + p.T("navRef.instances")
	}
	return path
}

type proposalGroupItem struct {
	id, title, detail string
}
type proposalNavItem struct {
	created           int64
	title, id, digest string
	groups            []proposalGroupItem
}

func listReviewGroups(ctx context.Context, doc string) ([]proposalNavItem, error) {
	cache := store.LocalReviews()
	var rows []proposalNavItem
	err := cache.Visit(ctx, doc, func(p *store.Proposal) {
		row := proposalNavItem{title: cmp.Or(p.Task.Reason, p.Task.ID, p.ID), id: p.ID, digest: p.Digest, created: p.Created}
		for _, g := range p.Groups {
			var objects []string
			for _, f := range g.Changes {
				sid, eid := navPath(f.Path)
				if sid != "" && eid != "" {
					label := sid + " / " + eid
					if !slices.Contains(objects, label) {
						objects = append(objects, label)
					}
				}
				if len(objects) >= 3 {
					break
				}
			}
			group := proposalGroupItem{id: g.ID, title: cmp.Or(g.Title, g.ID), detail: strings.Join(objects, " · ")}
			row.groups = append(row.groups, group)
		}
		rows = append(rows, row)
	})
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(rows, func(a, b proposalNavItem) int { return cmp.Compare(b.created, a.created) })
	return rows, nil
}
func (e *nativeEditor) proposalList() {
	p := e.h.prefs
	refresh := ui.NewSignal(0)
	type reviewSource struct {
		workspace        string
		rev              uint64
		pending, refresh int
		open             bool
	}
	key := ui.NewMemo(func() reviewSource {
		v := e.state.Get()
		return reviewSource{v.Navigator.Workspace, v.Revision, e.reviews.Get(), refresh.Get(), e.dialogOpen.Get()}
	})
	e.navScroll(e.reviewScroll, func() {
		ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
			e.navTitle("reviewGroups")
			ui.Spacer()
			p.ToolValue(p.T("reviewRefresh"), func() { refresh.Set(refresh.Peek() + 1) })
		})
		ui.Dynamic(func() {
			if key.Get().open {
				return
			}
			// Disposing this view cancels the previous query. No proposal
			// content or document identifier goes to workspace preferences.
			doc := e.h.doc.Read().DocumentID()
			source := ui.NewAsync(func() string { return doc }, listReviewGroups)
			ui.Loading(func() { e.navHint(p.T("navLoading")) }, func() {
				ui.Dynamic(func() {
					if source.Err() != nil {
						e.navHint(p.T("navProposalError"))
						return
					}
					rows := source.Get()
					if len(rows) == 0 {
						e.navHint(p.T("reviewEmpty"))
						e.navHint(p.T("reviewEmptyHint"))
						return
					}
					if e.h.readonly {
						e.navHint(p.T("readonly"))
					} else {
						e.navHint(p.T("navPickGroup"))
					}
					for _, a := range rows {
						ui.Divider()
						e.navHint(a.title)
						for _, g := range a.groups {
							detail := g.detail
							if detail == "" {
								detail = g.id
							}
							if e.h.readonly {
								e.navHint(g.title + " · " + detail)
								continue
							}
							e.navRow(p.T("navReviewGroup")+" · "+g.title, g.title, detail, func() {
								e.reviews.Set(0)
								e.fail(e.h.author("proposalEditor", O{"proposal": a.id, "digest": a.digest, "group": g.id}))
							})
						}
					}
				})
			})
		})
	})
}
