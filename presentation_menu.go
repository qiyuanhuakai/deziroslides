package main

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// The context menu and the compact toolbar use the same commands as
// shortcuts. Resolve labels and selection when the menu opens.
func (a *audienceSurface) label(id string) string {
	key := map[string]string{
		"pointer": "menuPointer", "clear": "menuClear", "speaker": "presenter", "notes": "menuNotes", "exit": "menuExit",
		"map": "showMap", "grid": "grid", "find": "menuJump", "start": "playStart", "current": "fromPage", "auto": "showAuto",
		"hold": "holdFrame", "reset": "menuReset", "home": "ctrlHome", "return": "mapReturn", "undo": "liveUndo", "track": "lockTrack",
		"spread": "fanTool", "orbit": "space_orbit", "fanIn": "menuFanPlus", "fanOut": "menuFanMinus", "fold": "menuFold",
		"left": "menuOrbitLeft", "right": "menuOrbitRight", "upView": "menuOrbitUp", "downView": "menuOrbitDown",
		"fullscreen": "showFullscreen", "pin": "showPin", "widgets": "showWidgets", "backGroup": "backToCompare",
		"movie": "showPauseMovie", "restartMovie": "showAgainMovie", "escape": "showBack",
	}[id]
	if key == "" {
		key = id
	}
	if id == "track" && a.local()["tracking"] == true {
		key = "unlockTrack"
	}
	if id == "pin" && a.pinned.Peek() {
		key = "showUnpin"
	}
	if id == "hold" && a.transportPaused() {
		key = "resumeFrame"
	}
	return a.prefs.T(key)
}
func (a *audienceSurface) opts(ids ...string) []desktop.Choice {
	out := make([]desktop.Choice, 0, len(ids))
	for _, id := range ids {
		on := id == a.ink.Tool || id == a.ink.Blackout
		switch id {
		case "auto":
			on = a.ink.Automatic
		case "notes":
			on = a.floating.Peek()
		case "pin":
			on = a.pinned.Peek()
		case "spread":
			on = a.spread
		case "orbit":
			on = a.orbit
		case "track":
			on = a.local()["tracking"] == true
		}
		out = append(out, desktop.Choice{ID: id, Label: a.label(id), Selected: on})
	}
	return out
}
func (a *audienceSurface) subPlan(id string) *store.Plan {
	p, _ := store.Obj(store.Obj(a.show.public.Doc["meta"])["x-subplans"])[id].(*store.Plan)
	return p
}
func (a *audienceSurface) panes() []desktop.Choice {
	var items []desktop.Choice
	for _, item := range store.List(a.def()["views"]) {
		v := store.Obj(item)
		id, title := store.Str(v["id"]), store.Str(v["title"])
		if title == "" {
			title = store.Str(store.Obj(store.Obj(store.Obj(a.show.public.Doc["meta"])["x-scenes"])[store.Str(v["sceneId"])])["title"])
		}
		if title == "" {
			title = id
		}
		items = append(items, desktop.Choice{ID: id, Label: title, Selected: a.first == id || slices.Contains(store.List(a.local()["active"]), any(id))})
	}
	return items
}
func (a *audienceSurface) modes() []desktop.Choice {
	var list []desktop.Choice
	for _, id := range []string{"single", "pair", "four", "overview", "focus", "summary", "row"} {
		if id == "four" && len(store.List(a.def()["views"])) < 3 {
			continue
		}
		list = append(list, desktop.Choice{ID: "mode:" + id, Label: a.prefs.T("compare_" + id), Selected: a.local()["mode"] == id})
	}
	return list
}
func (a *audienceSurface) phases() []desktop.Choice {
	var list []desktop.Choice
	local := a.local()
	if ids := store.List(local["active"]); local["mode"] == "single" && len(ids) > 0 {
		col := a.pose(store.Str(ids[0]))
		if plan := a.subPlan(store.Str(col["sceneId"])); plan != nil {
			step := int(store.Num(col["step"], 0))
			list = append(list, desktop.Choice{ID: "column:0", Label: a.prefs.T("base"), Selected: step == 0})
			for i, raw := range store.List(plan.Doc["steps"]) {
				title := store.Str(store.Obj(raw)["title"])
				if title == "" {
					title = a.prefs.T("step")
				}
				list = append(list, desktop.Choice{ID: "column:" + strconv.Itoa(i+1), Label: fmt.Sprintf("%d  %s", i+1, title), Selected: step == i+1})
			}
		}
		return list
	}
	for _, item := range store.List(a.def()["stages"]) {
		v := store.Obj(item)
		id, name := store.Str(v["id"]), store.Str(v["title"])
		if name == "" {
			name = id
		}
		list = append(list, desktop.Choice{ID: "stage:" + id, Label: name, Selected: id == local["stageId"]})
	}
	return list
}

// Both windows use the active view IDs (in display order), even when
// the board was entered from an independently advanced single view.
func (a *audienceSurface) slots() []desktop.Choice {
	l := a.local()
	active := store.List(l["active"])
	if l["mode"] != "pair" || len(active) != 2 {
		return nil
	}
	views := a.panes()
	slots := make([]desktop.Choice, 2)
	for i, key := range []string{"viewLabel1", "viewLabel2"} {
		slots[i].Label = a.prefs.T(key)
		for j, v := range views {
			slots[i].Children = append(slots[i].Children, desktop.Choice{
				ID: fmt.Sprintf("slot%d:%s", i, v.ID), Label: fmt.Sprintf("%d · %s", j+1, v.Label),
				Selected: active[i] == v.ID,
			})
		}
	}
	return slots
}

func (a *audienceSurface) setSlot(i int, id string) {
	local := a.local()
	active := store.List(local["active"])
	if local["mode"] != "pair" || len(active) != 2 || !slices.ContainsFunc(a.panes(), func(p desktop.Choice) bool { return p.ID == id }) {
		return
	}
	ids := []string{store.Str(active[0]), store.Str(active[1])}
	if ids[i] == id {
		return
	}
	// Selecting the other visible view exchanges the two positions.
	if ids[1-i] == id {
		ids[1-i] = ids[i]
	}
	ids[i] = id
	a.compare("pair", ids...)
}

func (a *audienceSurface) viewOptions() []desktop.Choice {
	t, l := a.prefs.T, a.local()
	modes := a.modes()
	var single, pair []desktop.Choice
	for _, p := range a.panes() {
		single = append(single, desktop.Choice{ID: "focus:" + p.ID, Label: p.Label, Selected: p.Selected && l["mode"] == "single"})
		pair = append(pair, desktop.Choice{ID: "pair:" + p.ID, Label: p.Label, Selected: p.ID == a.first})
	}
	if len(single) > 0 {
		modes[0].Children = single
		modes[1].Children = pair
		if slots := a.slots(); len(slots) > 0 {
			modes = slices.Insert(modes, 2, slots...)
		}
	}
	if l["beforeSolo"] != nil {
		modes = append(modes, a.opts("backGroup")...)
	}
	if l["mode"] != "single" {
		modes = append(modes, desktop.Choice{ID: "link", Label: t("cameraLink"), Selected: l["linked"] == true})
		if sync := store.Obj(l["sync"]); sync != nil {
			for _, id := range []string{"stage", "time", "highlight"} {
				modes = append(modes, desktop.Choice{ID: "sync:" + id, Label: t("sync." + id), Selected: sync[id] == true})
			}
		}
	}
	return modes
}
func (a *audienceSurface) options() []desktop.Choice {
	st, t := a.ink, a.prefs.T
	if a.show.review != nil {
		ids := []string{"hold", "prev", "next"}
		if a.canEditReplay() {
			ids = append(ids, "recEditSource")
		}
		return a.opts(append(ids, "fullscreen", "exit")...)
	}
	if st.Blackout == "black" || st.Blackout == "white" {
		return []desktop.Choice{{ID: st.Blackout, Label: t("menuUnmask")}, {ID: "exit", Label: t("menuExit")}}
	}
	out := a.opts("next", "prev")
	if st.Status == "playing" || st.Status == "paused" {
		out = append(out, a.opts("hold")...)
	}
	group := func(k string, ch []desktop.Choice) {
		if len(ch) > 0 {
			out = append(out, desktop.Choice{Label: t(k), Children: ch})
		}
	}
	nav := a.opts("find", "grid", "map", "start", "current")
	if len(store.List(st.Explore["stack"])) > 0 {
		nav = append(nav, a.opts("return", "home")...)
	}
	if a.show.leader.TimingsEnabled() {
		nav = append(nav, a.opts("auto")...)
	}
	group("menuNavigate", nav)
	group("menuTools", a.opts("pointer", "laser", "pen", "highlighter", "eraser", "clear"))
	scene := a.def()
	if len(store.List(scene["views"])) > 0 {
		group("menuFocus", a.viewOptions())
		group("showStage", a.phases())
	}
	space := a.opts("zoomIn", "zoomOut", "reset")
	if st.Explore != nil {
		space = append(space, a.opts("spread", "fanIn", "fanOut", "fold", "orbit", "left", "right", "upView", "downView")...)
		if len(store.List(scene["controls"])) > 0 || len(store.List(scene["layers"])) > 0 {
			space = append(space, a.opts("widgets")...)
		}
		space = append(space, a.opts("track", "undo")...)
	}
	group("menuSpace", space)
	display := a.opts("fullscreen", "speaker", "notes", "pin", "black", "white")
	if a.current != nil {
		for _, n := range a.current.Nodes {
			if store.Str(n.Data["videoAssetId"]) != "" {
				display = append(display, a.opts("movie", "restartMovie")...)
				break
			}
		}
	}
	group("menuDisplay", display)
	return append(out, a.opts("escape", "exit")...)
}
func (a *audienceSurface) choose(cmd string) {
	a.wake()
	kind, id, _ := strings.Cut(cmd, ":")
	switch kind {
	case "recEditSource":
		a.editReplaySource()
	case "mode":
		var ids []string
		for _, raw := range store.List(a.local()["active"]) {
			ids = append(ids, store.Str(raw))
		}
		a.compare(id, ids...)
	case "slot0", "slot1":
		a.setSlot(int(kind[4]-'0'), id)
	case "focus", "pair":
		a.focusView(id, kind == "pair")
	case "sync":
		a.event("sync", O{"key": id, "value": store.Obj(a.local()["sync"])[id] != true})
	case "stage":
		a.event("setStage", O{"stageId": id, "progress": 1})
	case "column":
		ids := store.List(a.local()["active"])
		if len(ids) > 0 {
			view := store.Str(ids[0])
			step, _ := strconv.Atoi(id)
			d := step - int(store.Num(a.pose(view)["step"], 0))
			a.event("columnStep", O{"viewId": view, "step": step, "play": d == 1 || d == -1})
		}
	case "link":
		a.event("compare", O{"linked": a.local()["linked"] != true})
	case "pin":
		a.pinned.Set(!a.pinned.Peek())
	case "widgets":
		a.widget.Set(true)
	case "fold":
		a.spread = false
		a.event("fan", O{"spacing": 0})
	default:
		a.command(cmd)
	}
}
func actionsFor(items []desktop.Choice, run func(string)) []desktop.Command {
	if items == nil {
		return nil
	}
	list := make([]desktop.Command, 0, len(items))
	for _, item := range items {
		label := item.Label
		if item.Selected {
			label = "✓  " + label
		}
		cmd := desktop.Command{Label: label, Disabled: item.Disabled, Children: actionsFor(item.Children, run)}
		if item.Children == nil {
			cmd.Run = func() { run(item.ID) }
		}
		list = append(list, cmd)
	}
	return list
}
func (a *audienceSurface) menuItems() []desktop.Command { return actionsFor(a.options(), a.choose) }
