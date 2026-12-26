package main

import (
	"cmp"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Hit testing, marquee and Select All stop at the same editing boundary.
// A click outside the open group never moves an unrelated root object.
func (e *nativeEditor) member(id string, state store.State) string {
	scope := e.group.Peek()
	if scope == "" {
		return ownerOf(id, state)
	}
	for depth := 0; depth < 64 && id != ""; depth++ {
		obj := state.Elements[id]
		if obj == nil || obj["x-plane"] == true {
			return ""
		}
		parent := store.Str(obj["parentId"])
		if parent == scope {
			return id
		}
		id = parent
	}
	return ""
}
func (e *nativeEditor) enterGroup(id string) {
	if e.cv.ReadOnly {
		return
	}
	state := e.stateAt()
	if o := state.Elements[id]; o["type"] != "group" || o["x-locked"] == true {
		return
	}
	e.group.Set(id)
	e.choose(nil)
	e.plane.Focus()
}
func (e *nativeEditor) leaveGroup() {
	id := e.group.Peek()
	if id == "" {
		return
	}
	state := e.stateAt()
	parent := store.Str(state.Elements[id]["parentId"])
	if o := state.Elements[parent]; o["type"] != "group" || o["x-plane"] == true {
		parent = ""
	}
	e.group.Set(parent)
	e.choose([]string{id})
	e.plane.Focus()
}
func (e *nativeEditor) groupBar() {
	p := e.h.prefs
	ui.Dynamic(func() {
		id := e.group.Get()
		if id == "" {
			return
		}
		e.state.Get()
		state := e.stateAt()
		var ids []string
		for len(ids) < 64 && id != "" {
			o := state.Elements[id]
			if o == nil || o["type"] != "group" || o["x-plane"] == true {
				break
			}
			ids = append(ids, id)
			id = store.Str(o["parentId"])
		}
		slices.Reverse(ids)
		if len(ids) == 0 {
			return
		}
		ui.Row().Style(centeredRow, s.Position(s.Absolute), s.Top(20), s.Left(20), s.MaxWidth(s.Percent(90)), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Padding(4), s.Radius(9), s.Overflow(s.Scroll), p.Chrome()).Children(func() {
			p.Button(p.T("wholePage"), false, false, func() { e.group.Set(""); e.choose([]string{ids[0]}); e.plane.Focus() })
			for i, key := range ids {
				ui.Text("›").Style(s.TextColor(s.Palette.TextMuted))
				o := state.Elements[key]
				p.Button(cmp.Or(store.Str(o["name"]), store.Str(o["label"]), key), key == e.group.Peek(), false, func() {
					if i+1 < len(ids) {
						e.group.Set(key)
						e.choose([]string{ids[i+1]})
					}
					e.plane.Focus()
				}).Style(s.MaxWidth(185))
			}
			p.Icon("closeWindow", p.T("leaveGroup"), false, false, e.leaveGroup)
		})
	})
}
