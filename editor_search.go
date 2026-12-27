package main

import (
	"cmp"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func searchActionKey(k ui.Key, shift bool) string {
	if k == ui.KeyF {
		return "findText"
	}
	if shift {
		return "replaceFonts"
	}
	return "replaceText"
}

func (e *nativeEditor) searchAction(kind string) error {
	q := e.lastSearch
	if kind == "replaceFonts" {
		q = store.SearchQuery{Font: true, Shared: true}
	} else if x := e.text; x != nil {
		a, b := x.span()
		if a != b {
			if v := x.doc.Text().Slice(a, b).PlainText(); len(v) <= 8192 && !strings.ContainsAny(v, "\n\r") {
				q.Find = v
			}
		}
	}
	if _, err := e.beforeAction(kind, ""); err != nil {
		return err
	}
	if err := e.h.flushNote(); err != nil {
		return err
	}
	d := e.newDialog(kind, 654)
	if q.Scene != "" {
		q.Scene = d.scene
	}
	d.searchForm(q)
	d.show()
	return nil
}

type searchPage struct {
	store.SearchResults
	query store.SearchQuery
	snap  store.Snapshot
}

func (d *editDialog) searchLabel(page *searchPage, m store.Match) string {
	if id := map[string]string{"meta": "searchDoc", "themes": "searchTheme", "masters": "searchMaster", "components": "searchComponent", "layouts": "searchLayout"}[m.Source]; id != "" {
		return strings.TrimSpace(d.T(id) + " " + m.Owner)
	}
	root := m.Scene
	if page.snap.Book != nil {
		if slide := page.snap.Book.Roots[m.Scene]; slide != nil {
			root = cmp.Or(store.Str(slide["title"]), m.Slide, root)
		}
	}
	if m.Field == "note" {
		return d.T("notes") + " · " + root
	}
	if m.Step != "" {
		return m.Step + " · " + root
	}
	return cmp.Or(root, m.Element, m.Field)
}
func (d *editDialog) showSearchMatch(page *searchPage, i int) {
	if page == nil || i < 0 || i >= len(page.Matches) || d.busy.Peek() {
		return
	}
	m := page.Matches[i]
	if m.Scene == "" || page.snap.Book == nil {
		return
	}
	p := page.snap.Book.Scenes[m.Scene]
	if p == nil {
		return
	}
	step := 0
	if m.Step != "" {
		step = max(0, p.Index(m.Step))
	}
	if err := d.act("page.locate", O{"scene": m.Scene, "element": m.Element, "step": step}); err != nil {
		d.report(err)
		return
	}
	d.dismiss()
	e := d.nativeEditor
	if m.Element == "" || m.Locked || page.query.Font || m.Field != "text" && m.Field != "content" {
		return
	}
	e.ctx.Post(func() {
		if e.cv.Navigator.Scene != m.Scene || e.cv.Revision != page.snap.Revision || e.dialogOpen.Peek() {
			return
		}
		if target := e.stateAt().Elements[m.Element]; target == nil || store.Str(target["x-kind"]) != "" {
			return
		}
		e.editObject(m.Element)
		if x := e.text; x != nil && x.id == m.Element && x.property == m.Field && x.doc.Text().Len() >= m.End && strings.EqualFold(x.doc.Text().Slice(m.Start, m.End).String(), page.query.Find) {
			x.doc.SetSelection(m.Start, m.End)
			e.repaint()
		}
	})
}

func (d *editDialog) searchForm(initial store.SearchQuery) {
	source := d.h.doc
	text := ui.NewSignal(initial.Find)
	replacement := ui.NewSignal(initial.Replacement)
	page := ui.NewSignal[*searchPage](nil)
	selected := ui.NewSignal(0)
	include := ui.NewSignal(initial.Shared)
	notes := ui.NewSignal(initial.Notes)
	titles := ui.NewSignal(initial.Titles)
	exact := ui.NewSignal(initial.Exact)
	word := ui.NewSignal(initial.Word)
	local := ui.NewSignal(initial.Scene != "")
	canEdit := !d.cv.ReadOnly && !d.cv.Navigator.Indexing
	edit := ui.NewSignal(canEdit && d.kind != "findText")
	query := func() store.SearchQuery {
		q := store.SearchQuery{Font: initial.Font, Find: text.Get(), Notes: notes.Get(), Titles: titles.Get(), Word: word.Get(), Exact: exact.Get(), Shared: include.Get()}
		if local.Get() {
			q.Scene = d.scene
			q.Shared = false
		}
		return q
	}
	epoch := 0
	var stop func()
	d.cancel = func() {
		epoch++
		if stop != nil {
			stop()
		}
	}
	lookup := func(q store.SearchQuery) {
		d.cancel()
		stamp := epoch
		page.Set(nil)
		d.err.Set("")
		if !q.Font {
			d.lastSearch = q
			d.lastSearch.Replacement = replacement.Peek()
		}
		if q.Find == "" && !q.Font {
			return
		}
		snapshot := source.Read()
		if snapshot.Revision != d.rev {
			d.err.Set(d.T("CONFLICT"))
			return
		}
		stop = d.ctx.After(100*time.Millisecond, func() {
			if stamp != epoch || !d.active() {
				return
			}
			ctx := d.ctx
			go func() {
				result, err := snapshot.Plan.FindDocument(q)
				ctx.Post(func() {
					if stamp != epoch || !d.active() {
						return
					}
					if err != nil {
						d.report(err)
						return
					}
					if q.Font && q.Find == "" && len(result.Fonts) > 0 {
						preferred := result.Fonts[0]
						name := cmp.Or(store.Str(store.Obj(snapshot.Doc["meta"])["x-defaultFont"]), "Segoe UI")
						for _, family := range result.Fonts {
							if strings.EqualFold(family, name) {
								preferred = family
								break
							}
						}
						text.Set(preferred)
						return
					}
					selected.Set(min(selected.Peek(), max(0, len(result.Matches)-1)))
					page.Set(&searchPage{result, q, snapshot})
				})
			}()
		})
	}
	change := func(all bool) {
		batch := page.Peek()
		if batch == nil || !canEdit || d.busy.Peek() || source != d.h.doc || batch.query != query() {
			return
		}
		q := batch.query
		q.Replacement = replacement.Peek()
		if !q.Font {
			d.lastSearch = q
		}
		which := selected.Peek()
		if all {
			which = -1
		}
		rev := d.rev
		var result store.SearchResults
		d.async(func() error { var err error; result, err = source.ReplaceDocument(rev, q, which); return err }, func() {
			d.h.refresh()
			msg := fmt.Sprintf(d.T("searchDone"), result.Changed)
			if all {
				d.dismiss()
				d.notify(msg)
				return
			}
			d.rev = source.Read().Revision
			d.msg.Set(msg)
			if strings.EqualFold(q.Find, q.Replacement) || strings.Contains(strings.ToLower(q.Replacement), strings.ToLower(q.Find)) {
				selected.Set(selected.Peek() + 1)
			}
			lookup(query())
		})
	}
	move := func(offset int) {
		if batch := page.Peek(); batch != nil && len(batch.Matches) > 0 {
			n := len(batch.Matches)
			selected.Set((selected.Peek() + n + offset) % n)
		}
	}
	jump := func() { d.showSearchMatch(page.Peek(), selected.Peek()) }
	d.build = func() {
		ui.Watch(query, func(q, _ store.SearchQuery) { selected.Set(0); d.msg.Set(""); lookup(q) })
		if initial.Font {
			d.header("fromFamily")
			families := ui.NewSignal[*[]string](nil)
			ui.Watch(page.Get, func(p, _ *searchPage) {
				if p != nil && families.Peek() == nil {
					families.Set(&p.Fonts)
				}
			})
			ui.Dynamic(func() {
				if list := families.Get(); list != nil && len(*list) > 0 {
					d.FontPicker(text, *list)
				} else {
					d.Field(d.T("fromFamily"), text).Style(s.Width(s.Fill))
				}
			})
			d.header("toFamily")
			if len(d.h.fonts) > 0 {
				d.FontPicker(replacement, d.h.fonts)
			} else {
				d.Field(d.T("toFamily"), replacement).Style(s.Width(s.Fill))
			}
			d.hint(d.T("fontScope"))
		} else {
			row := func(key string, value *ui.Signal[string], first bool) {
				ui.Row().Style(centeredRow).Children(func() {
					ui.Text(d.T(key)).Style(s.FontSize(13), s.Width(98), s.SingleLine(true))
					f := d.Field(d.T(key), value).OnSubmit(jump)
					if first {
						f.AutoFocus()
					}
					f.Style(fillRest)
				})
			}
			row("searchFor", text, true)
			ui.Dynamic(func() {
				if edit.Get() {
					row("replaceBy", replacement, false)
				}
			})
			ui.Row().Style(centeredRow, s.Gap(16)).Children(func() {
				ui.Box().Style(fillRest).Children(func() { d.Toggle(d.T("searchCase"), exact.Peek(), exact.Set) })
				ui.Box().Style(fillRest).Children(func() { d.Toggle(d.T("searchWholeWord"), word.Peek(), word.Set) })
				if d.scene != "" {
					ui.Box().Style(fillRest).Children(func() { d.Toggle(d.T("searchPage"), local.Peek(), local.Set) })
				}
			})
			ui.Row().Style(centeredRow, s.Gap(16)).Children(func() {
				ui.Box().Style(fillRest).Children(func() { d.Toggle(d.T("notes"), notes.Peek(), notes.Set) })
				ui.Box().Style(fillRest).Children(func() { d.Toggle(d.T("searchTitles"), titles.Peek(), titles.Set) })
				ui.Dynamic(func() {
					if !local.Get() {
						ui.Box().Style(fillRest).Children(func() { d.Toggle(d.T("searchShared"), include.Peek(), include.Set) })
					}
				})
			})
		}
		ui.Divider()
		ui.Dynamic(func() {
			batch := page.Get()
			if batch == nil {
				if text.Get() == "" && !initial.Font {
					d.hint(d.T("searchPrompt"))
				} else if d.err.Get() == "" {
					d.hint(d.T("working"))
				}
				return
			}
			n := len(batch.Matches)
			if n == 0 {
				d.hint(d.T("searchNone"))
				return
			}
			index := selected.Get()
			ui.Row().Style(centeredRow).Children(func() {
				total := d.T("searchTotal")
				if n == 1 {
					total = d.T("searchSingle")
				}
				ui.Text(fmt.Sprintf(total, n, batch.Skipped)).Style(fillRest, s.FontSize(13))
				d.Button(d.T("searchBack"), false, n < 2, func() { move(-1) })
				ui.Text(fmt.Sprintf("%d / %d", index+1, n)).Style(s.FontSize(13))
				d.Button(d.T("searchForward"), false, n < 2, func() { move(1) })
			})
			first := max(0, min(index-2, n-5))
			for i := first; i < min(n, first+5); i++ {
				m := batch.Matches[i]
				label := d.searchLabel(batch, m)
				ui.Row().Style(centeredRow).Children(func() {
					d.Button(fmt.Sprintf("%d", i+1), i == index, false, func() { selected.Set(i) }).Label(fmt.Sprintf(d.T("searchResult"), i+1)).Style(s.MinWidth(48))
					ui.Text(label).Style(s.Width(s.Percent(29)), s.FontSize(12), s.SingleLine(true), s.TextColor(s.Palette.TextMuted)).Tooltip(label)
					ui.Text(m.Text).Style(fillRest, s.FontSize(13), s.SingleLine(true)).Tooltip(m.Text)
					if m.Locked {
						d.hint(d.T("searchLocked"))
					}
					if m.Scene != "" && batch.snap.Book != nil {
						d.Button(d.T("searchShow"), false, false, func() { d.showSearchMatch(batch, i) })
					}
				})
			}
			if batch.query.Shared {
				d.hint(d.T("searchSharedHint"))
			} else if edit.Get() {
				d.hint(d.T("searchHint"))
			}
		})
	}
	d.footer = func() {
		batch := page.Get()
		if !canEdit {
			return
		}
		if !edit.Get() {
			d.Button(d.T("replaceText"), false, false, func() { edit.Set(true) })
			return
		}
		value := replacement.Get()
		disabled := d.busy.Get() || batch == nil || batch.Changed == 0 || batch.query != query() || initial.Font && (strings.TrimSpace(value) == "" || strings.EqualFold(value, batch.query.Find))
		one, all := "searchOne", "searchAll"
		if value == "" && !initial.Font {
			one, all = "searchDeleteOnce", "searchDelete"
		}
		if !initial.Font {
			d.Button(d.T(one), false, disabled || batch.Matches[selected.Get()].Locked, func() { change(false) })
		}
		d.Button(d.T(all), true, disabled, func() { change(true) })
	}
}
