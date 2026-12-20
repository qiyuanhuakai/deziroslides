package ui

import (
	"cmp"
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"slices"
	"strings"
)

func (p panel) inspector() {
	tab := p.tab.Get()
	ui.Row().Style(row, s.Padding(10, 12), s.Gap(4)).Children(func() {
		for _, k := range []string{"properties", "motion", "layers"} {
			p.button(k, k == tab, func() { p.inspectorScroll.ScrollTo(0, 0); p.tab.Set(k) }).Style(s.Grow(1), s.Padding(0, 6))
		}
	})
	ui.Divider()
	ui.ScrollView().TrackScroll(p.inspectorScroll).Style(flex, s.Padding(16), s.Gap(11)).Children(func() {
		switch tab {
		case "motion":
			p.effects()
		case "layers":
			if len(p.Objects) == 0 {
				p.caption("emptyLayers")
			}
			for i := len(p.Objects) - 1; i >= 0; i-- {
				o := p.Objects[i]
				id := str(o["id"])
				b := ui.ButtonBase().Style(row, s.Height(34), s.Padding(0, 8), s.Radius(7), s.Hover(s.Background(s.Hex(p.palette.Selected)))).OnClick(func() { p.Do("select", id) })
				if slices.Contains(p.Selected, id) {
					b.Style(s.Background(s.Hex(p.palette.Selected)), s.TextColor(s.Palette.Accent))
				}
				b.Children(func() {
					icon(str(o["type"]))
					ui.Text(id).Style(s.SingleLine(true), flex)
					if o["visible"] == false {
						p.caption("hide")
					}
				})
			}
			if len(p.Objects) > 1 {
				p.button("layout", false, p.run("layout"))
			}
		default:
			for _, o := range p.Objects {
				if slices.Contains(p.Selected, str(o["id"])) {
					p.object(o)
					return
				}
			}
			p.heading("scene")
			p.property("title", p.Title, "title")
			p.pair(Object{"w": p.Width, "h": p.Height}, "viewport.", "w", "h")
			if p.Index > 0 {
				p.property("step", p.Cards[p.Index].Title, "stepTitle")
			}
			ui.Divider()
			p.heading("camera")
			p.pair(p.Camera, "camera.", "x", "y")
			for _, k := range []string{"zoom", "perspective", "tiltX", "tiltY", "roll"} {
				p.property(k, p.Camera[k], "camera."+k)
			}
			ui.Divider()
			p.caption("empty")
		}
	})
}
func (p panel) object(o Object) {
	typ := str(o["type"])
	ui.Row().Style(row).Children(func() {
		icon(typ)
		p.heading(typ)
		ui.Spacer()
		if len(p.Selected) > 1 {
			p.caption("× " + str(len(p.Selected)))
		} else {
			p.caption(str(o["id"]))
		}
	})
	if typ != "edge" {
		p.heading("geometry")
		p.pair(o, "prop.", "x", "y")
		if typ == "group" {
			p.pair(o, "prop.", "pivotX", "pivotY")
		} else {
			p.pair(o, "prop.", "w", "h")
		}
		meta, _ := o["meta"].(Object)
		p.toggle("lockedLayout", meta["lockedLayout"] == true)
		ui.Divider()
		p.heading("spatial")
		p.pair(o, "prop.", "z", "scale")
		p.pair(o, "prop.", "rotateX", "rotateY", "rotateZ")
	} else {
		p.property("label", o["label"], "prop.label")
		p.property("curve", o["curve"], "prop.curve")
	}
	ui.Divider()
	p.heading("style")
	if typ == "shape" {
		p.choice("shape", []string{"rect", "pill", "ellipse", "diamond"}, str(o["shape"]), func(v string) { p.Do("prop.shape", v) })
	}
	if typ != "group" {
		style, _ := o["style"].(Object)
		if typ != "edge" {
			ui.Row().Style(row).Children(func() {
				p.caption("fontFamily")
				font := cmp.Or(str(style["fontFamily"]), "Segoe UI")
				fonts := []string{font}
				for _, f := range p.Fonts {
					if f != font {
						fonts = append(fonts, f)
					}
				}
				p.choice("fontFamily", fonts, font, func(v string) { p.Do("style.fontFamily", v) })
			})
			p.property("fontSize", store.Num(style["fontSize"], 26), "style.fontSize")
			p.property("backContent", o["backContent"], "prop.backContent")
		}
		for _, key := range []string{"color", "bg", "border"} {
			if typ == "edge" && key != "color" {
				continue
			}
			ui.Row().Style(row).Children(func() {
				val := str(style[key])
				c, err := s.ParseHex(val)
				if err != nil {
					c = s.Hex(p.palette.Background)
				}
				ui.Box().Style(s.Width(18), s.Height(18), s.Radius(5), s.Background(c), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
				ui.Text(p.T(key)).Style(s.Width(66), s.FontSize(12))
				p.field(key, val, "style."+key)
			})
		}
	}
	opacity := o["opacity"]
	if opacity == nil {
		opacity = 1
	}
	p.property("opacity", opacity, "prop.opacity")
	p.toggle("visible", o["visible"] != false)
	ui.Row().Style(row).Children(func() {
		if typ == "group" {
			p.button("ungroup", false, p.run("ungroup"))
		} else {
			p.button("duplicate", false, p.run("duplicate"))
		}
		p.button("delete", false, p.run("delete"))
	})
}
func (p panel) effects() {
	if p.Index == 0 {
		p.caption("needStep")
		p.button("add", true, p.run("add"))
		return
	}
	c := p.Cards[p.Index]
	p.property("step", c.Title, "stepTitle")
	if len(c.Ops) == 0 {
		p.caption("noMotion")
	}
	for i, o := range c.Ops {
		a := str(o["action"])
		id := str(o["targetId"])
		if e, ok := o["element"].(Object); ok {
			id = str(e["id"])
		}
		prefix := fmt.Sprintf("op.%d.", i)
		ui.Divider()
		ui.Row().Style(row).Children(func() {
			ui.Text(fmt.Sprintf("%02d   %s   %s", i+1, p.T(a), id)).Style(flex, s.SingleLine(true), s.FontWeight(s.Bold))
			p.tool("delStep", false, false, p.run(prefix+"remove")).Tooltip(p.T("removeOp"))
		})
		p.property("at", o["at"], prefix+"at")
		if a == "reparent" {
			continue
		}
		anim, _ := o["anim"].(Object)
		typ := str(anim["type"])
		if typ == "" {
			typ = "none"
		}
		opts := "fade scale slide"
		kind := str(store.Obj(o["element"])["type"])
		for _, entry := range p.Objects {
			if entry["id"] == id {
				kind = str(entry["type"])
				break
			}
		}
		if kind == "edge" {
			opts = "fade"
		}
		switch a {
		case "camera":
			opts = "camera3d"
		case "create":
			if kind == "edge" {
				opts += " draw"
			} else {
				opts += " spawnFrom"
			}
		case "update":
			opts = "morph"
			if kind == "text" || kind == "shape" {
				opts += " flip3d"
			}
			if kind != "group" {
				opts += " highlight"
			}
			if kind != "edge" {
				opts += " elevate tilt3d"
			}
		}
		ui.Row().Style(row).Children(func() {
			p.caption("anim")
			p.choice("anim", strings.Fields("none "+opts), typ, func(v string) { p.Do(prefix+"type", v) })
		})
		if typ != "none" {
			p.property("duration", store.Duration(anim), prefix+"duration")
			ease := "inOutQuad"
			if a == "camera" {
				ease = "outCubic"
			}
			p.property("ease", cmp.Or(str(anim["ease"]), ease), prefix+"ease")
			switch typ {
			case "slide":
				p.choice("direction", []string{"left", "right", "up", "down"}, cmp.Or(str(anim["direction"]), "left"), func(v string) { p.Do(prefix+"direction", v) })
			case "flip3d":
				p.choice("axis", []string{"X", "Y"}, cmp.Or(str(anim["axis"]), "Y"), func(v string) { p.Do(prefix+"axis", v) })
			case "spawnFrom":
				src, _ := anim["source"].(Object)
				p.property("source", src["elementId"], prefix+"source")
				p.property("range", strings.Trim(str(src["range"]), "[]"), prefix+"range")
			}
		}
	}
	if len(p.Selected) > 0 {
		ui.PopoverMenuButton(p.T("addMotion"), func(m *ui.Menu) {
			for _, k := range []string{"morph", "flip3d", "elevate", "tilt3d", "highlight", "hide", "show", "camera3d"} {
				m.Item(p.T(k)).OnClick(func() { p.Do("effect", k) })
			}
		})
	}
}
