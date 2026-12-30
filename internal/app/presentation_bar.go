package app

import (
	"fmt"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

var centeredRow = s.Of(s.Align(s.Center), s.Gap(6))
var fillRest = s.Of(s.Basis(0), s.Grow(1), s.MinWidth(0), s.MinHeight(0))
var smallLabel = s.Of(s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted))

func (a *audienceSurface) soloNumber() int {
	l := a.local()
	if active := store.List(l["active"]); l["mode"] == "single" && len(active) > 0 {
		return int(store.Num(a.pose(store.Str(active[0]))["step"], 0))
	}
	return -1
}
func (a *audienceSurface) title(i int) string {
	p, t := a.show.public, a.prefs.T
	if i > len(p.Steps) {
		return t("showLast")
	}
	page, num, name := "", i, ""
	if i >= 0 && i < len(p.Stops) {
		stop := p.Stops[i]
		if a.multi() {
			page = strconv.Itoa(stop.Number)
			if stop.Index > 0 {
				page += "." + strconv.Itoa(stop.Index)
			}
			page += "   "
		}
		name, num = stop.Title, stop.Index
	}
	if steps := store.List(p.Doc["steps"]); num > 0 && i > 0 && i <= len(steps) {
		if s := store.Str(store.Obj(steps[i-1])["title"]); s != "" {
			name = s
		}
	}
	if name == "" {
		if num == 0 {
			name = t("base")
		} else {
			name = t("step") + " " + strconv.Itoa(num)
		}
	}
	return page + name
}
func (a *audienceSurface) count() string {
	i, p := a.index(), a.show.public
	if solo := a.soloNumber(); solo >= 0 {
		active := store.List(a.local()["active"])
		if plan := a.subPlan(store.Str(a.pose(store.Str(active[0]))["sceneId"])); plan != nil && len(plan.Steps) > 0 {
			return fmt.Sprintf("%d / %d", solo, len(plan.Steps))
		}
	}
	if len(p.Steps) == 0 {
		return "1 / 1"
	}
	if a.multi() && i >= 0 && i < len(p.Stops) {
		v := p.Stops[i]
		n := strconv.Itoa(v.Number)
		if v.Count > 0 {
			n += "." + strconv.Itoa(v.Index)
		}
		return fmt.Sprintf("%s / %d", n, p.Stops[len(p.Stops)-1].Number)
	}
	return fmt.Sprintf("%d / %d", i, len(p.Steps))
}
func (a *audienceSurface) icon(id string) ui.Element {
	icon := id
	switch id {
	case "hold":
		icon = "pause"
		if a.transportPaused() {
			icon = "play"
		}
	case "speaker":
		icon = "popout"
	case "zoomIn":
		icon = "add"
	case "reset":
		icon = "fit"
	}
	return a.prefs.Icon(icon, a.label(id), a.opts(id)[0].Selected, false, func() { a.choose(id) })
}
func (a *audienceSurface) boardTools(w float32) {
	p := a.prefs
	views := a.panes()
	if len(views) == 0 || w < 748 {
		return
	}
	ctx := ui.Current()
	p.DropMenu(a.choices, p.T("compare_"+store.Str(a.local()["mode"])), a.modes(), a.choose).Style(s.MaxWidth(158))
	if slots := a.slots(); len(slots) > 0 {
		for i, slot := range slots {
			for j, item := range slot.Children {
				if !item.Selected {
					continue
				}
				name := p.T([]string{"showFirstSlot", "showSecondSlot"}[i]) + " " + strconv.Itoa(j+1)
				desc := slot.Label + " · " + item.Label
				p.DropMenu(a.slotOpen[i], name, slot.Children, a.choose).Style(s.Padding(0, 7)).Label(desc).Tooltip(desc)
			}
		}
	} else if w >= 970 {
		for j, v := range views {
			if j >= 4 {
				break
			}
			p.Button(strconv.Itoa(j+1), v.ID == a.first || v.Selected && a.local()["mode"] == "single", false, func() {
				a.focusView(v.ID, a.first != "" || ctx.Modifiers()&ui.Shift != 0)
			}).Style(s.Width(31), s.Padding(0)).Tooltip(v.Label)
		}
	}
	if phases := a.phases(); len(phases) > 0 && w >= 940 {
		label := p.T("showStageShort")
		if k := a.soloNumber(); k >= 0 {
			label = p.T("step") + " " + strconv.Itoa(k)
		}
		p.DropMenu(a.phaseOpen, label, phases, a.choose).Style(s.MaxWidth(114))
	}
}
func (a *audienceSurface) bottom() {
	size := ui.Current().Size()
	// Keep popup hosts mounted while a menu is in use. Pointer exit and
	// animation ticks must not tear down its trigger or lose the selection.
	ui.Dynamic(func() {
		if !a.awake.Get() {
			return
		}
		width := size.Get().Width
		p := a.prefs
		if a.show.review != nil && width < 855 {
			ui.Row().Style(s.Position(s.Absolute), s.Bottom(78), s.Left(0), s.Right(0), s.Justify(s.Center)).Children(func() {
				ui.Dynamic(func() {
					ui.Text(a.clock.Get()).Style(p.FloatingBar(), s.Padding(5, 10), s.SingleLine(true), s.Radius(8), s.FontSize(13))
				})
			})
		}
		ui.Row().Style(s.Position(s.Absolute), s.Bottom(15), s.Left(0), s.Right(0), s.Justify(s.Center)).Children(func() {
			row := ui.Row().Style(p.FloatingBar(), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Radius(14), s.Padding(7, 9), s.MaxWidth(s.Percent(99)), s.Align(s.Center), s.Gap(4))
			p.GlassRim(row)
			row.OnHover(func(on bool) { a.hovered = on; a.wake() })
			p.ContextMenu(row, a.barMenu, a.menuItems)
			row.Children(func() {
				layout := &desktop.PlaybackBar
				review := a.show.review != nil
				for _, id := range layout.Navigation {
					if width < layout.MinWidth[id] || review && (id == "grid" || id == "map") {
						continue
					}
					if id == "find" {
						ui.Dynamic(func() {
							a.bar.Get()
							p.Button(a.count(), false, false, func() { a.choose("find") }).Style(s.MinWidth(67)).Tooltip(a.title(a.index()))
						})
					} else {
						a.icon(id)
					}
				}
				if review {
					ui.Dynamic(func() { a.bar.Get(); a.icon("hold") })
					if width >= 855 {
						ui.Dynamic(func() { ui.Text(a.clock.Get()).Style(smallLabel, s.SingleLine(true)) })
					}
					if width >= 565 && a.canEditReplay() {
						p.Button(p.T("recEditSource"), false, false, a.editReplaySource)
					}
				} else {
					ui.Dynamic(func() {
						a.marks.Get()
						a.boardTools(width)
					})
					ui.Dynamic(func() {
						a.bar.Get()
						limit := layout.MinWidth["ink"]
						if len(store.List(a.def()["views"])) > 0 {
							limit = layout.MinWidth["inkWithViews"]
						}
						if width >= limit {
							for _, id := range layout.Ink {
								a.icon(id)
							}
						}
					})
				}
				for _, id := range layout.Window {
					if width < layout.MinWidth[id] || review && id == "speaker" {
						continue
					}
					switch id {
					case "pin":
						ui.Dynamic(func() { a.pinned.Get(); a.icon(id) })
					case "more":
						ui.Dynamic(func() {
							a.marks.Get()
							p.DropMenu(a.more, p.T("showMenuShort"), a.options(), a.choose).Style(s.NoShrink(true)).Label(p.T("showMore"))
						})
					default:
						a.icon(id)
					}
				}
			})
		})
	})
}
func (a *audienceSurface) noteText() string {
	if strings.TrimSpace(a.note) == "" {
		return a.prefs.T("showEmptyNotes")
	}
	return a.note
}
func (a *audienceSurface) floatingNote() {
	ui.Dynamic(func() {
		if !a.floating.Get() || a.show.review != nil {
			return
		}
		p := a.prefs
		bar := ui.Row().Style(s.Position(s.Absolute), s.Bottom(82), s.Left(s.Percent(8)), s.Right(s.Percent(8)), s.MaxHeight(s.Percent(38)), s.Padding(12, 16), s.Radius(14), s.Gap(12), s.Background(s.RGBA(15, 23, 38, .94)))
		p.ContextMenu(bar, nil, a.menuItems)
		bar.Children(func() {
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Overflow(s.Scroll)).Children(func() {
				ui.Dynamic(func() {
					a.bar.Get()
					ui.Text(a.noteText()).Style(s.FontSize(a.noteSize.Get()), s.TextColor(s.RGB(241, 245, 250)))
				})
			})
			p.Button("×", false, false, func() { a.floating.Set(false) }).Label(p.T("close"))
		})
	})
}
func (a *audienceSurface) indicators() {
	ui.Dynamic(func() {
		a.bar.Get()
		text := a.warning.Get()
		switch {
		case a.entry.Get() != "" && !a.find.Get():
			text = a.entry.Peek()
		case a.first != "":
			text = a.prefs.T("showPair")
		case len(store.List(a.ink.Explore["stack"])) > 0:
			text = a.prefs.T("showTempReturn")
		}
		if text != "" && a.ink.Blackout != "white" && a.ink.Blackout != "black" {
			ui.Text(text).Style(s.Position(s.Absolute), s.Top(14), s.Left(14), s.Padding(8, 13), s.MaxWidth(s.Percent(75)), s.FontSize(14), s.Radius(9), s.Background(s.RGBA(14, 20, 35, .92)), s.TextColor(s.RGB(247, 250, 255)))
		}
	})
}
