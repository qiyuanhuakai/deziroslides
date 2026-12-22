package presenter

import (
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// FloatingNote returns only the displayed position. Never put private notes
// into audience state, including the scene map and synchronization packets.
func (l *Leader) FloatingNote() string {
	plan, at := l.Plan, l.index
	local := store.Obj(l.Explore["local"])
	stack := store.List(l.Explore["stack"])
	target := store.O(nil)
	if n := len(stack); n > 0 && store.Obj(stack[n-1])["route"] != true {
		target = local
	}
	if active := store.List(local["active"]); local["mode"] == "single" && len(active) > 0 {
		col := store.Obj(store.Obj(local["columns"])[store.Str(active[0])])
		if col != nil && col["missing"] != true {
			target = col
		}
	}
	if target != nil {
		sub := store.Obj(store.Obj(plan.Doc["meta"])["x-subplans"])
		if p, ok := sub[store.Str(target["sceneId"])].(*store.Plan); ok {
			plan, at = p, int(store.Num(target["step"], 0))
		}
	}
	if target == nil || store.Str(target["sceneId"]) == store.Str(local["sceneId"]) {
		if l.Status == "playing" && l.Direction == "reverse" && at > 0 {
			at--
		}
	}
	read := func(i int) string {
		if i == 0 {
			return store.Str(store.Obj(plan.Doc["meta"])["x-baseNote"])
		}
		if steps := store.List(plan.Doc["steps"]); i > 0 && i <= len(steps) {
			return store.Str(store.Obj(steps[i-1])["note"])
		}
		return ""
	}
	if note := read(at); strings.TrimSpace(note) != "" {
		return note
	}
	if at >= 0 && at < len(plan.Stops) {
		return read(at - plan.Stops[at].Index)
	}
	return read(0)
}
