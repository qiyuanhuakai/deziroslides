package main

import (
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type pageTransfer struct {
	IDs      []string
	Sections bool
}

// Every path that changes the selected pages must notify the old row too.
// A selected row need not read Navigator.Current to decide its appearance.
func (e *nativeEditor) setPick(p pagePick) {
	e.pick = p
	e.picked.Set(e.picked.Peek() + 1)
}
func (e *nativeEditor) pickIDs(id string, section bool) []string {
	if e.pick.sections == section && slices.Contains(e.pick.ids, id) {
		return slices.Clone(e.pick.ids)
	}
	return []string{id}
}
func (e *nativeEditor) pickPage(id string, section bool, mods ui.Modifiers) {
	old := e.pick
	ids := []string{id}
	if old.sections == section && mods&ui.Shift != 0 && old.anchor != "" {
		var list []string
		for _, ch := range e.cv.Navigator.Sections {
			if section {
				list = append(list, ch.ID)
			} else {
				for _, p := range ch.Pages {
					list = append(list, p.ID)
				}
			}
		}
		a, b := slices.Index(list, old.anchor), slices.Index(list, id)
		if a >= 0 && b >= 0 {
			ids = slices.Clone(list[min(a, b) : max(a, b)+1])
		}
	} else if old.sections == section && mods&(ui.Ctrl|ui.Cmd) != 0 {
		ids = selectedIDs(old.ids, id, true)
		if len(ids) == 0 {
			ids = []string{id}
		}
		if !slices.Contains(ids, id) {
			id = ids[len(ids)-1]
		}
	}
	anchor := id
	if mods&ui.Shift != 0 && old.anchor != "" && old.sections == section {
		anchor = old.anchor
	}
	e.setPick(pagePick{anchor: anchor, sections: section, ids: ids})
	if !section && e.h.slideID != id {
		e.do("page.select", id)
	}
}
func (e *nativeEditor) slideAction(id, k string, sections bool, fields O) {
	if fields == nil {
		fields = O{}
	}
	if sections {
		fields["section"] = id
	} else {
		fields["id"] = id
	}
	fields["ids"] = e.pickIDs(id, sections)
	e.do("page."+k, jsonText(fields))
}
func (e *nativeEditor) selectContext(id string, sections bool) {
	if e.pick.sections != sections || !slices.Contains(e.pick.ids, id) {
		e.setPick(pagePick{anchor: id, sections: sections, ids: []string{id}})
	}
}
func (e *nativeEditor) pageMenu(page PageInfo) []desktop.Command {
	t := e.h.prefs.T
	id := page.ID
	sel := e.pickIDs(id, false)
	item := func(label, k string) desktop.Command {
		return desktop.Command{Label: t(label), Run: func() { e.slideAction(id, k, false, nil) }}
	}
	hide := "hiddenPage"
	if page.Hidden {
		hide = "showPage"
	}
	rows := []desktop.Command{}
	if !e.cv.ReadOnly {
		rows = append(rows, item("newSlide", "add"),
			desktop.Command{Label: t("rename"), Disabled: len(sel) != 1, Run: func() { e.rename(id, page.Title, false) }},
			item("duplicate", "duplicate"), item("continueCopy", "continue"), item("cutPage", "cut"),
			item("copy", "copy"), item("paste", "paste"),
			desktop.Command{Label: t(hide), Run: func() { e.slideAction(id, "edit", false, O{"patch": O{"hidden": !page.Hidden}}) }},
			desktop.Command{Label: t("pageMoveUp"), Disabled: page.Number == 1 || len(sel) > 1, Run: func() { e.movePage(id, -1) }},
			desktop.Command{Label: t("pageMoveDown"), Disabled: page.Number == len(e.pages()) || len(sel) > 1, Run: func() { e.movePage(id, 1) }},
			desktop.Command{Label: t("delete"), Disabled: len(sel) >= len(e.pages()), Run: func() { e.slideAction(id, "delete", false, nil) }})
	}
	rows = append(rows, desktop.Command{Label: t("fromPage"), Run: func() {
		e.pickPage(id, false, 0)
		if e.h.slideID == id {
			e.do("current", "")
		}
	}})
	return rows
}
func (e *nativeEditor) sectionMenu(sec Section) []desktop.Command {
	id, t := sec.ID, e.h.prefs.T
	collapse, hide := "collapseSection", "hideSection"
	if sec.Collapsed {
		collapse = "expandSection"
	}
	if sec.Hidden {
		hide = "showSection"
	}
	if e.cv.ReadOnly {
		return []desktop.Command{{Label: t("pages"), Run: func() { e.sort.Set(true) }}}
	}
	item := func(label, cmd string) desktop.Command {
		return desktop.Command{Label: t(label), Run: func() { e.slideAction(id, cmd, true, nil) }}
	}
	patch := func(label, key string, on bool) desktop.Command {
		return desktop.Command{Label: t(label), Run: func() { e.slideAction(id, "sectionEdit", true, O{"patch": O{key: on}}) }}
	}
	return []desktop.Command{
		item("newSlide", "add"), item("newSection", "section"),
		{Label: t("sectionRename"), Run: func() { e.rename(id, sec.Title, true) }},
		patch(collapse, "collapsed", !sec.Collapsed), patch(hide, "hidden", !sec.Hidden),
		item("sectionCopy", "sectionCopy"), item("sectionCut", "sectionCut"), item("sectionDuplicate", "sectionDuplicate"), item("paste", "paste"),
		{Label: t("sectionMoveUp"), Run: func() { e.moveSection(id, -1) }},
		{Label: t("sectionMoveDown"), Run: func() { e.moveSection(id, 1) }},
		{Label: t("sectionDelete"), Disabled: len(e.cv.Navigator.Sections) < 2, Run: func() { e.slideAction(id, "sectionDelete", true, nil) }},
	}
}
func (e *nativeEditor) pageKey(v ui.KeyEvent) bool {
	id := e.h.slideID
	sections := e.pick.sections
	if len(e.pick.ids) > 0 {
		id = e.pick.ids[0]
	}
	if v.Mods&(ui.Ctrl|ui.Cmd) != 0 {
		cmd := map[ui.Key]string{ui.KeyC: "copy", ui.KeyV: "paste", ui.KeyD: "duplicate", ui.KeyX: "cut", ui.KeyM: "add"}[v.Key]
		if sections {
			cmd = map[ui.Key]string{ui.KeyC: "sectionCopy", ui.KeyV: "paste", ui.KeyD: "sectionDuplicate", ui.KeyX: "sectionCut", ui.KeyM: "add"}[v.Key]
		}
		if cmd != "" {
			e.slideAction(id, cmd, sections, nil)
			return true
		}
		return false
	}
	switch v.Key {
	case ui.KeyDelete, ui.KeyBackspace:
		cmd := "delete"
		if sections {
			cmd = "sectionDelete"
		}
		e.slideAction(id, cmd, sections, nil)
	case ui.KeyEnter, ui.KeyEscape:
		e.sort.Set(false)
		e.plane.Focus()
	case ui.KeyF2:
		for _, ch := range e.cv.Navigator.Sections {
			if sections && ch.ID == id {
				e.rename(id, ch.Title, true)
				return true
			}
			for _, p := range ch.Pages {
				if p.ID == id {
					e.rename(id, p.Title, false)
					return true
				}
			}
		}
	case ui.KeyDown, ui.KeyUp, ui.KeyRight, ui.KeyLeft:
		delta := 1
		if v.Key == ui.KeyLeft || v.Key == ui.KeyUp {
			delta = -1
		}
		pages := e.pages()
		for i, p := range pages {
			if p.ID == e.h.slideID && i+delta >= 0 && i+delta < len(pages) {
				e.pickPage(pages[i+delta].ID, false, v.Mods)
				return true
			}
		}
	default:
		return false
	}
	return true
}
func (e *nativeEditor) moveSection(id string, delta int) {
	list := e.cv.Navigator.Sections
	for i, v := range list {
		if v.ID != id || i+delta < 0 || i+delta >= len(list) {
			continue
		}
		after := ""
		if delta > 0 {
			after = list[i+1].ID
		} else if i > 1 {
			after = list[i-2].ID
		}
		e.slideAction(id, "sectionMove", true, O{"after": after})
		return
	}
}
func (e *nativeEditor) movePage(id string, delta int) {
	list := e.pages()
	for i, v := range list {
		if v.ID != id || i+delta < 0 || i+delta >= len(list) {
			continue
		}
		e.dropPages(pageTransfer{IDs: []string{id}}, list[i+delta].ID, delta < 0)
		return
	}
}
func (e *nativeEditor) dropPages(data pageTransfer, target string, before bool) {
	if data.Sections || slices.Contains(data.IDs, target) {
		return
	}
	for _, ch := range e.cv.Navigator.Sections {
		after := ""
		for _, page := range ch.Pages {
			if !before && !slices.Contains(data.IDs, page.ID) {
				after = page.ID
			}
			if page.ID == target {
				e.do("page.move", jsonText(O{"ids": data.IDs, "after": after, "section": ch.ID}))
				return
			}
			if !slices.Contains(data.IDs, page.ID) {
				after = page.ID
			}
		}
	}
}
func (e *nativeEditor) sidebar() {
	p, t := e.h.prefs, e.h.prefs.T
	m := p.Metrics()
	minWidth := max(136, 3*m.Control+42)
	if e.h.shell.Workspace() == desktop.ReviewWorkspace {
		minWidth = max(minWidth, 192)
	}
	width := ui.NewMemo(func() float32 {
		if e.collapsed.Get() {
			return m.Rail
		}
		return max(e.thumbWidth.Get(), minWidth)
	})
	body := ui.Column().Style(s.Dynamic(func() s.Attr { return s.Width(s.Length(width.Get())) }), s.NoShrink(true), p.Chrome(), s.Overflow(s.Clip))
	body.OnKey(func(ev ui.KeyEvent) bool {
		if e.collapsed.Peek() || e.h.shell.Navigation.Peek() == "slidesNav" {
			return e.pageKey(ev)
		}
		return false
	}).Children(func() {
		ui.Dynamic(func() {
			compact := e.collapsed.Get()
			ui.Row().Style(centeredRow, s.Padding(m.Padding-1, 5), s.Gap(2), s.Justify(s.Center)).Children(func() {
				nav := e.h.shell.Navigation.Get()
				if !compact && width.Get() >= 3*m.Control+66 {
					ui.Text(t("navHeader")).Style(fillRest, s.SingleLine(true), s.FontSize(13), s.FontWeight(s.Bold))
				}
				ro := e.state.Get().ReadOnly
				if compact || nav == "slidesNav" {
					p.ToolIcon("add", t("newSlide"), false, ro, func() { e.do("page.add", "") })
					if !compact {
						p.ToolIcon("book", t("newSection"), false, ro, func() { e.do("page.section", "") })
					}
				} else {
					switch nav {
					case "treeNav":
						p.ToolIcon("semanticObject", t("semanticObject"), false, ro, func() { e.tool("semanticObject") })
					case "linksNav":
						p.ToolIcon("relationEditor", t("relationEditor"), false, ro, func() { e.tool("relationEditor") })
					case "reviewNav":
						p.ToolIcon("proposalEditor", t("proposalEditor"), false, ro, func() { e.tool("proposalEditor") })
					}
				}
				id, label := "collapse", "collapsePages"
				if compact {
					id, label = "expand", "expandPages"
				}
				if e.h.shell.NavigatorRight.Get() {
					id = "expand"
					if compact {
						id = "collapse"
					}
				}
				p.ToolIcon(id, t(label), false, false, func() { e.collapsed.Set(!compact) })
			})
		})
		ui.Divider()
		e.navigation()
	})
	var start, initial float32
	var dragging bool
	ui.Box().Role(ui.RoleSplitter).Label(t("resizePages")).Tooltip(t("resizePages")).Focusable().Style(s.Width(m.Splitter), s.NoShrink(true), s.Cursor(s.CursorResizeEW), s.Hover(s.Background(s.Palette.Accent))).
		OnPointer(func(v ui.PointerEvent) {
			if v.Kind == ui.PointerCancel || v.Kind == ui.PointerRelease {
				dragging = false
				return
			}
			if v.Kind == ui.PointerPress && v.Button != 0 {
				return
			}
			if v.Kind == ui.PointerPress {
				dragging = true
				start = v.Window.X
				initial = width.Peek()
				if v.Clicks == 2 {
					dragging = false
					e.h.shell.ResetNavigationWidth()
				}
			}
			if v.Kind == ui.PointerMove && dragging {
				n := initial + e.h.shell.PaneDelta(v.Window.X-start)
				e.collapsed.Set(n < 110)
				if n >= 110 {
					e.thumbWidth.Set(max(minWidth, min(380, n)))
				}
			}
		}).OnKey(func(v ui.KeyEvent) bool {
		switch v.Key {
		case ui.KeyLeft, ui.KeyRight:
			delta := e.h.shell.PaneDelta(14)
			if v.Key == ui.KeyLeft {
				delta = -delta
			}
			if e.collapsed.Peek() {
				if delta > 0 {
					e.collapsed.Set(false)
				}
			} else if delta < 0 && width.Peek() <= minWidth {
				e.collapsed.Set(true)
			} else {
				e.thumbWidth.Set(max(minWidth, min(380, width.Peek()+delta)))
			}
		case ui.KeyEnter:
			e.collapsed.Set(!e.collapsed.Peek())
		default:
			return false
		}
		return true
	})
}
func (e *nativeEditor) sorter() {
	p := e.h.prefs
	ui.Column().Style(fillRest, p.Chrome()).OnKey(e.pageKey).Children(func() {
		ui.Row().Style(centeredRow, s.Padding(9, 15)).Children(func() {
			ui.Text(p.T("sorterView")).Style(fillRest, s.FontSize(16), s.FontWeight(s.Bold))
			p.ToolIcon("add", p.T("newSlide"), false, e.cv.ReadOnly, func() { e.do("page.add", "") })
			p.Button(p.T("normalView"), false, false, func() { e.sort.Set(false) })
		})
		e.pageList(true)
	})
}
func (e *nativeEditor) pageList(sorting bool) {
	p := e.h.prefs
	type listKey struct {
		workspace          string
		revision           uint64
		indexing, readOnly bool
	}
	revision := ui.NewMemo(func() listKey {
		v := e.state.Get()
		return listKey{v.Navigator.Workspace, v.Revision, v.Navigator.Indexing, v.ReadOnly}
	})
	m := p.Metrics()
	bottom, scroll := m.Gap, e.pageScroll
	if sorting {
		bottom = m.Control + 38
		scroll = e.sorterScroll
	}
	root := ui.Column().TrackScroll(scroll).ScrollbarStyle(p.Scrollbars()).Style(fillRest, s.Overflow(s.Scroll), s.Gap(m.Gap+1), s.Padding(m.Padding, m.Padding, bottom))
	p.ContextMenu(root, nil, func() []desktop.Command {
		return []desktop.Command{{Label: p.T("newSlide"), Disabled: e.cv.ReadOnly, Run: func() { e.do("page.add", "") }}, {Label: p.T("newSection"), Disabled: e.cv.ReadOnly, Run: func() { e.do("page.section", "") }}}
	})
	root.Children(func() {
		ui.Dynamic(func() {
			revision.Get()
			compact := !sorting && e.collapsed.Get()
			for _, ch := range e.cv.Navigator.Sections {
				e.sectionRow(ch, compact)
				if ch.Collapsed && !sorting {
					continue
				}
				if sorting {
					w := e.thumbSize.Get()
					ui.Row().Style(s.Wrap(true), s.Gap(13), s.NoShrink(true), s.Align(s.Start)).Children(func() {
						for _, page := range ch.Pages {
							e.thumbnail(page, ch.Hidden, w, sorting, false)
						}
					})
				} else {
					for _, page := range ch.Pages {
						e.thumbnail(page, ch.Hidden, 0, false, compact)
					}
				}
			}
		})
	})
}
func (e *nativeEditor) sectionRow(ch Section, compact bool) {
	p := e.h.prefs
	m := p.Metrics()
	ctx := e.ctx
	title := ch.Title
	if title == "" {
		title = p.T("sectionName")
	}
	el := ui.ButtonBase().Group().FocusRing(true).Style(s.Height(m.Section), s.Width(s.Fill), s.Justify(s.Start), s.NoShrink(true), s.Radius(6), s.Padding(0, 3), s.Dynamic(func() s.Attr {
		e.picked.Get()
		if e.pick.sections && slices.Contains(e.pick.ids, ch.ID) {
			return s.Background(s.Hex(e.cv.Theme.Selected))
		}
		return s.Of()
	}), s.Hover(s.Background(s.Palette.Border))).Label(title).Tooltip(title)
	el.OnClick(func() { e.pickPage(ch.ID, true, ctx.Modifiers()) }).OnMenuPress(func(ui.Point) { e.selectContext(ch.ID, true) })
	p.ContextMenu(el, nil, func() []desktop.Command { return e.sectionMenu(ch) })
	if !e.cv.ReadOnly {
		el.DragFrom(func() any { return pageTransfer{e.pickIDs(ch.ID, true), true} }).OnDrop(func(data pageTransfer, _ ui.Point) {
			if data.Sections {
				e.do("page.sectionMove", jsonText(O{"ids": data.IDs, "after": ch.ID}))
			} else {
				e.do("page.move", jsonText(O{"ids": data.IDs, "section": ch.ID, "after": ""}))
			}
		})
	}
	el.Children(func() {
		ui.Row().Style(centeredRow, s.Gap(4), s.Width(s.Fill)).Children(func() {
			k, label := "collapseOp", "collapseSection"
			if ch.Collapsed {
				k, label = "expandOp", "expandSection"
			}
			p.ToolIcon(k, p.T(label), false, e.cv.ReadOnly, func() {
				e.do("page.sectionEdit", jsonText(O{"ids": []string{ch.ID}, "patch": O{"collapsed": !ch.Collapsed}}))
			}).Style(s.Width(m.Target(24)), s.Height(m.Target(24)), s.NoShrink(true), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
			if !compact {
				ui.Text(title).Style(fillRest, s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Bold))
			}
			if !m.Touch || compact || e.sort.Peek() {
				ui.Text(strconv.Itoa(len(ch.Pages))).Style(smallLabel)
			}
			if !compact && !e.cv.ReadOnly {
				actions := e.sectionMenu(ch)
				choices := make([]desktop.Choice, 0, len(actions))
				for i, a := range actions {
					choices = append(choices, desktop.Choice{ID: strconv.Itoa(i), Label: a.Label, Disabled: a.Disabled})
				}
				tooltip := p.T("sectionActions") + " · " + title
				menu := p.ToolMenu("⋯", choices, func(id string) {
					i, err := strconv.Atoi(id)
					if err == nil && i >= 0 && i < len(actions) && !actions[i].Disabled {
						e.selectContext(ch.ID, true)
						actions[i].Run()
					}
				}).Label(tooltip).Tooltip(tooltip).Style(s.Width(m.Target(24)), s.Height(m.Target(24)), s.Padding(0))
				if !m.Touch {
					menu.Style(s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
				}
			}
		})
	})
}
func (e *nativeEditor) thumbnail(page PageInfo, hidden bool, width float32, sorting, compact bool) {
	p, ctx := e.h.prefs, e.ctx
	title := page.Title
	if title == "" {
		title = fmt.Sprintf(p.T("showSlide"), page.Number)
	}
	id := page.ID
	target := ui.ButtonBase().Label(fmt.Sprintf("%d  %s", page.Number, title)).Tooltip(title).FocusRing(true).
		Style(s.NoShrink(true), s.Radius(9), s.Padding(4), s.BorderWidth(1.6), s.BorderColor(s.Transparent), s.Gap(3), s.Direction(s.Vertical), s.Align(s.Stretch), s.Hover(s.Background(s.Palette.Border)), s.Dynamic(func() s.Attr {
			e.picked.Get()
			if e.state.Get().Navigator.Current == id {
				return s.BorderColor(s.Palette.Accent)
			}
			if !e.pick.sections && len(e.pick.ids) > 1 && slices.Contains(e.pick.ids, id) {
				return s.Of(s.BorderColor(s.Palette.Accent), s.Background(s.Hex(e.cv.Theme.Selected)))
			}
			return s.Of()
		}))
	if width != 0 {
		target.Style(s.Width(s.Length(width)))
	}
	if compact {
		target.Style(s.Padding(2))
	}
	target.OnClick(func() { e.pickPage(id, false, ctx.Modifiers()) }).OnMenuPress(func(ui.Point) { e.selectContext(id, false) })
	if sorting {
		target.OnPointer(func(ev ui.PointerEvent) {
			if ev.Button == 0 && ev.Kind == ui.PointerPress && ev.Clicks == 2 {
				e.pickPage(id, false, 0)
				e.sort.Set(false)
			}
		})
	}
	p.ContextMenu(target, nil, func() []desktop.Command { return e.pageMenu(page) })
	if !e.cv.ReadOnly {
		target.DragFrom(func() any { return pageTransfer{e.pickIDs(id, false), false} }).OnDrop(func(transfer pageTransfer, point ui.Point) {
			b := target.Bounds()
			before := point.Y < b.H/2
			if sorting {
				before = point.X < b.W/2
			}
			e.dropPages(transfer, id, before)
		})
	}
	ui.Effect(func() {
		// A model refresh, theme switch or density change must not scroll
		// an independently browsed list back to the active slide.
		pane := 0
		if sorting {
			pane = 1
		}
		if e.state.Get().Navigator.Current == id && e.lastRevealed[pane] != id {
			e.lastRevealed[pane] = id
			target.ScrollIntoView(ui.ScrollIntoViewOptions{NearestContainer: true})
		}
	})
	target.Children(func() {
		w, h := store.Viewport(e.cv.Plan.Doc)
		im := ui.Box().Style(s.Width(s.Fill), s.AspectRatio(float32(w/h)), s.Radius(4), s.Overflow(s.Clip), s.Background(s.Palette.Border))
		if page.Hidden || hidden {
			im.Style(s.Opacity(.44))
		}
		im.Draw(func(p *ui.Painter, r ui.Rect) { e.thumbs.draw(im, id, p, r) })
		ui.OnCleanup(func() { e.thumbs.forget(im, id) })
		ui.Row().Style(centeredRow, s.Padding(1, 1), s.Gap(5)).Children(func() {
			number := fmt.Sprintf("%02d", page.Number)
			if hidden || page.Hidden {
				number += "  ◌"
			}
			ui.Text(number).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true), s.Dynamic(func() s.Attr {
				if e.state.Get().Navigator.Current == id {
					return s.TextColor(s.Palette.Accent)
				}
				return s.TextColor(s.Palette.TextMuted)
			}))
			if !compact {
				ui.Text(title).Style(fillRest, s.SingleLine(true), s.FontSize(12))
				if page.Warning {
					ui.Text("!").Style(s.TextColor(s.RGB(213, 128, 30)), s.FontWeight(s.Bold))
				} else if page.Steps > 0 {
					ui.Text(fmt.Sprint(page.Steps)).Style(smallLabel)
				}
			}
		})
	})
}
