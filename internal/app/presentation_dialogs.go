package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (a *audienceSurface) dialogs() {
	p, t := a.prefs, a.prefs.T
	p.Dialog(a.find, func(panel ui.Element) {
		panel.Style(s.Width(376), s.MaxWidth(s.Percent(94)), s.Padding(22), s.Gap(13))
		ui.Text(t("menuJump")).Style(s.FontWeight(s.Bold), s.FontSize(18))
		label := t("jumpStep")
		if a.multi() {
			label = t("jumpPageStep")
		}
		ui.Text(label).Style(smallLabel)
		msg := ui.NewSignal("")
		goTo := func(temp bool) {
			if !a.locate(a.entry.Peek(), temp) {
				msg.Set(t("mapNotFound"))
			}
		}
		p.Field(label, a.entry).OnSubmit(func() { goTo(false) }).AutoFocus()
		ui.Dynamic(func() {
			if err := msg.Get(); err != "" {
				ui.Text(err).Style(smallLabel)
			}
		})
		ui.Row().Style(centeredRow, s.Justify(s.End)).Children(func() {
			p.Button(t("cancel"), false, false, func() { a.find.Set(false); a.entry.Set("") })
			if a.ink.Explore != nil {
				p.Button(t("mapTemp"), false, false, func() { goTo(true) })
			}
			p.Button(t("mapGo"), true, false, func() { goTo(false) })
		})
	})
	p.Dialog(a.widget, func(panel ui.Element) {
		panel.Style(s.Width(440), s.MaxWidth(s.Percent(95)), s.MaxHeight(s.Percent(90)), s.Padding(22), s.Gap(12))
		ui.Text(t("showWidgets")).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Column().Style(s.MinHeight(0), s.Overflow(s.Scroll), s.Gap(12)).Children(a.widgets)
		ui.Row().Style(centeredRow, s.Justify(s.End)).Children(func() {
			p.Button(t("showResetControls"), false, false, func() { a.command("resetControls"); a.widget.Set(false) })
			p.Button(t("close"), true, false, func() { a.widget.Set(false) })
		})
	})
	p.Dialog(a.toc, func(panel ui.Element) { a.navigator(panel, a.toc, false, false) })
	p.Dialog(a.mapOpen, func(panel ui.Element) { a.navigator(panel, a.mapOpen, true, false) })
}
func (a *audienceSurface) widgets() {
	spec, l, p := a.def(), a.local(), a.prefs
	active := store.Obj(l["vars"])
	if a.current != nil && a.current.Scene == store.Str(l["sceneId"]) && a.current.Variables != nil {
		active = a.current.Variables
	}
	vars := append([]any{}, store.List(store.Obj(a.show.public.Doc["meta"])["x-variables"])...)
	vars = append(vars, store.List(spec["variables"])...)
	for _, raw := range store.List(spec["controls"]) {
		w := store.Obj(raw)
		label, id, key := store.Str(w["label"]), store.Str(w["id"]), store.Str(w["variableId"])
		if label == "" {
			label = id
		}
		value := active[key]
		if value == nil {
			value = store.Obj(a.ink.Explore["shared"])[key]
		}
		send := func(v any) {
			e := O{"controlId": id}
			if v != nil {
				e["value"] = v
			}
			a.event("widget", e)
		}
		switch w["kind"] {
		case "switch":
			p.Toggle(label, value == true, func(on bool) { send(on) })
		case "button":
			p.Button(label, false, false, func() { send(nil) })
		case "options":
			options := store.List(w["options"])
			if len(options) == 0 {
				for _, r := range vars {
					if v := store.Obj(r); v["id"] == key {
						options = store.List(v["options"])
						break
					}
				}
			}
			var items []desktop.Choice
			for _, opt := range options {
				s := store.Str(opt)
				items = append(items, desktop.Choice{ID: s, Label: s})
			}
			ui.Text(label).Style(smallLabel)
			p.Select(label, store.Str(value), items, func(v string) { send(v) })
		default:
			lo, hi, step := store.Num(w["min"], 0), store.Num(w["max"], 100), store.Num(w["step"], 1)
			if hi <= lo || step <= 0 {
				continue
			}
			v := ui.NewSignal(store.Num(value, lo))
			ui.Dynamic(func() { ui.Text(fmt.Sprintf("%s   %g", label, v.Get())).Style(smallLabel) })
			gesture := store.Unique("slider")
			ui.StepSlider(v, lo, hi, step).Label(label).OnChange(func() { a.event("widget", O{"controlId": id, "value": v.Peek(), "gesture": gesture}) })
		}
	}
	if layers := store.List(spec["layers"]); len(layers) > 0 {
		ui.Text(p.T("showToggleLayer")).Style(smallLabel)
		for _, item := range layers {
			q := store.Obj(item)
			id, name := store.Str(q["id"]), store.Str(q["title"])
			if name == "" {
				name = id
			}
			p.Toggle(name, store.Obj(l["layers"])[id] != false, func(on bool) { a.event("toggleLayer", O{"layerId": id, "visible": on}) })
		}
	}
}
func (a *audienceSurface) mapKey(e ui.KeyEvent) bool {
	return a.navigatorKey(e, a.selected, nil, nil)
}
func (a *audienceSurface) navigatorKey(e ui.KeyEvent, selection *ui.Signal[int], open *ui.Signal[bool], only []int) bool {
	i := selection.Peek()
	delta := 0
	switch e.Key {
	case ui.KeyLeft, ui.KeyUp:
		delta = -1
	case ui.KeyRight, ui.KeyDown:
		delta = 1
	case ui.KeyPageUp:
		delta = -5
	case ui.KeyPageDown:
		delta = 5
	case ui.KeyEnter:
		if open != nil {
			open.Set(false)
		}
		a.jump(i, e.Mods&ui.Shift != 0)
		return true
	case ui.KeyEscape:
		if open != nil {
			open.Set(false)
		} else {
			a.mapOpen.Set(false)
			a.toc.Set(false)
		}
		return true
	default:
		return false
	}
	if only != nil {
		if len(only) == 0 {
			return true
		}
		j := 0
		for k, v := range only {
			if v == i {
				j = k
				break
			}
		}
		selection.Set(only[min(len(only)-1, max(0, j+delta))])
	} else {
		selection.Set(min(len(a.show.public.Steps), max(0, i+delta)))
	}
	return true
}

// Map previews never dispatch a navigation event until the user confirms.
// An independent evaluator avoids disturbing the audience's playback clock.
func (a *audienceSurface) navigator(panel ui.Element, open *ui.Signal[bool], pages, speaker bool) {
	p, t := a.prefs, a.prefs.T
	title := t("grid")
	if pages {
		title = t("mapPreview")
	}
	if speaker {
		title = t("mapLocal")
	}
	selected := a.selected
	if speaker {
		selected = ui.NewSignal(a.index())
	}
	panel.Style(s.Width(925), s.Height(575), s.MaxWidth(s.Percent(95)), s.MaxHeight(s.Percent(92)), s.Padding(18), s.Gap(12))
	q := ui.NewSignal("")
	var list []int
	jump := func(temp bool) {
		if len(list) > 0 {
			open.Set(false)
			a.jump(selected.Peek(), temp)
		}
	}
	panel.OnKey(func(e ui.KeyEvent) bool { return a.navigatorKey(e, selected, open, list) })
	ui.Row().Style(centeredRow).Children(func() {
		ui.Text(title).Style(fillRest, s.SingleLine(true), s.FontSize(17), s.FontWeight(s.Bold))
		p.Icon("closeWindow", t("close"), false, false, func() { open.Set(false) })
	})
	ui.Row().Style(fillRest, s.Gap(16), s.Align(s.Stretch)).Children(func() {
		ui.Column().Style(s.Width(s.Percent(43)), s.Gap(8), s.MinWidth(0)).Children(func() {
			p.Field(t("showSearch"), q).OnSubmit(func() { jump(false) })
			if pages && a.multi() {
				a.playbackMap(selected, jump)
			}
			ui.Column().Style(fillRest, s.Overflow(s.Scroll), s.Gap(3)).Children(func() {
				ui.Dynamic(func() {
					filter := strings.ToLower(strings.TrimSpace(q.Get()))
					list = make([]int, 0)
					section := ""
					plan := a.show.public
					for i := 0; i <= len(plan.Steps); i++ {
						name, group := a.title(i), ""
						if i < len(plan.Stops) {
							pos := plan.Stops[i]
							if pages && a.multi() && pos.Index > 0 && i != a.index() {
								continue
							}
							group = pos.Section
						}
						if !strings.Contains(strings.ToLower(name+" "+group), filter) {
							continue
						}
						list = append(list, i)
						if group != "" && section != group {
							section = group
							ui.Text(group).Style(smallLabel, s.Padding(6, 4))
						}
						line := ui.ButtonBase().Label(name).Tooltip(name).OnClick(func() { selected.Set(i) }).Style(s.Height(34), s.NoShrink(true), s.Padding(5, 8), s.Radius(7), s.Justify(s.Center), s.Hover(s.Background(s.Palette.Border)), s.Dynamic(func() s.Attr {
							if selected.Get() == i {
								return s.Of(s.Background(s.Palette.Accent), s.TextColor(s.RGB(255, 255, 255)))
							}
							return s.Of()
						}))
						line.Children(func() { ui.Text(name).Style(s.SingleLine(true), s.FontSize(13)) })
						ui.Effect(func() {
							if selected.Get() == i {
								line.ScrollIntoView(ui.ScrollIntoViewOptions{})
							}
						})
						p.ContextMenu(line, nil, func() []desktop.Command {
							return []desktop.Command{{Label: t("mapGo"), Run: func() { selected.Set(i); jump(false) }}, {Label: t("mapTemp"), Disabled: a.ink.Explore == nil, Run: func() { selected.Set(i); jump(true) }}}
						})
					}
					if len(list) == 0 {
						ui.Text(t("mapNotFound")).Style(smallLabel)
					} else if filter != "" {
						selected.Set(list[0])
					}
				})
			})
		})
		ui.Column().Style(fillRest, s.Gap(12), s.Justify(s.Center)).Children(func() {
			ui.Dynamic(func() {
				ui.Text(a.title(selected.Get())).Style(s.FontWeight(s.Bold), s.FontSize(16), s.SingleLine(true))
			})
			preview := ui.NewSignal[*stage.Delta](nil)
			a.previewSelection(selected, preview)
			ui.Dynamic(func() {
				frame := preview.Get()
				ui.Box().Style(s.Width(s.Fill), s.AspectRatio(16.0/9), s.Background(s.RGB(0, 0, 0)), s.Radius(8), s.Overflow(s.Clip)).Draw(func(p *ui.Painter, r ui.Rect) {
					if frame != nil {
						a.renderer.Paint(p, r, frame)
					}
				})
			})
			ui.Row().Style(centeredRow, s.Justify(s.End)).Children(func() {
				p.Button(t("mapNow"), false, false, func() { q.Set(""); selected.Set(a.index()) })
				if a.ink.Explore != nil {
					p.Button(t("mapTemp"), false, false, func() { jump(true) })
				}
				p.Button(t("mapGo"), true, false, func() { jump(false) })
			})
		})
	})
}
func (a *audienceSurface) previewSelection(selected *ui.Signal[int], preview *ui.Signal[*stage.Delta]) {
	updates, done := make(chan int, 1), make(chan struct{})
	ui.OnCleanup(func() { close(done) })
	ui.Effect(func() {
		i := selected.Get()
		select {
		case <-updates:
		default:
		}
		updates <- i
	})
	go func() {
		ev, err := stage.NewEvaluator(a.show.public)
		if err != nil {
			return
		}
		for {
			select {
			case <-done:
				return
			case i := <-updates:
				f, err := ev.Sample(i, math.Inf(1), nil)
				if err == nil {
					mygo.RunOnMain(func() {
						select {
						case <-done:
							return
						default:
						}
						if i == selected.Peek() {
							preview.Set(&stage.Delta{Frame: *f})
						}
					})
				}
			}
		}
	}()
}
