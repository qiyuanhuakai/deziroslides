package main

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (e *nativeEditor) startKey() string {
	return fmt.Sprintf("%s/%s/%d", e.cv.Navigator.Workspace, e.cv.Navigator.Current, e.cv.Revision)
}
func (e *nativeEditor) starter() {
	p := e.h.prefs
	ui.Dynamic(func() {
		v := e.state.Get()
		items := v.Navigator.Layouts
		key := e.startKey()
		if len(items) == 0 || e.starterHidden.Get() == key || e.previewing.Get() {
			return
		}
		hide := func() { e.starterHidden.Set(key); e.plane.Focus() }
		choose := func(hint LayoutHint) {
			if hint.ID == "blank" && hint.Title == "" {
				hide()
				return
			}
			e.do("page.layout", jsonText(O{"id": v.Navigator.Current, "layout": hint.ID, "revision": v.Revision}))
		}
		option := func(hint LayoutHint, close func()) {
			label := cmp.Or(hint.Title, p.T(hint.ID))
			launch := func() { close(); choose(hint) }
			button := ui.ButtonBase().Label(label).Tooltip(label).OnClick(launch).Style(s.Padding(5), s.Radius(9), s.Width(125), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Hover(s.BorderColor(s.Palette.Accent)), s.Direction(s.Vertical), s.Gap(5))
			p.ContextMenu(button, nil, func() []desktop.Command {
				return []desktop.Command{{Label: label, Run: launch}, {Label: p.T("blank"), Run: func() { close(); hide() }}}
			})
			button.Children(func() {
				ui.Box().Style(s.Width(111), s.Height(63), s.Radius(5), s.Overflow(s.Clip)).Draw(func(g *ui.Painter, r ui.Rect) {
					g.Fill(r, s.RGB(242, 247, 255), 4)
					for _, slot := range hint.Slots {
						x, y, w, h := float32(slot.X/1280)*r.W+r.X, float32(slot.Y/720)*r.H+r.Y, float32(slot.W/1280)*r.W, float32(slot.H/720)*r.H
						switch slot.Role {
						case "image", "figure", "chart", "table":
							g.Fill(ui.Rect{X: x, Y: y, W: w, H: h}, s.RGB(139, 181, 242), 2)
						case "Title", "Heading":
							g.Fill(ui.Rect{X: x, Y: y + h*.22, W: w * .7, H: min(5, max(2, h*.55))}, s.RGB(47, 87, 154), 1)
						default:
							for i := 0; i < min(4, max(1, int(h/5))); i++ {
								g.Fill(ui.Rect{X: x, Y: y + float32(i)*4.4, W: w * (.9 - float32(i%2)*.14), H: 2.3}, s.RGB(154, 178, 209), 1)
							}
						}
					}
				})
				ui.Text(label).Style(s.SingleLine(true), s.FontSize(12))
			})
		}
		ui.Column().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(s.Percent(26)), s.Align(s.Center)).Children(func() {
			ui.Column().Style(p.Chrome(), s.BorderColor(s.Palette.Border), s.BorderWidth(1), s.Radius(15), s.Padding(15), s.Gap(13), s.Width(568), s.MaxWidth(s.Percent(95)), s.Align(s.Stretch)).Children(func() {
				ui.Row().Style(centeredRow).Children(func() {
					ui.Text(p.T("starterLayout")).Style(fillRest, s.FontWeight(s.Bold), s.SingleLine(true))
					p.Button(p.T("allLayouts"), false, false, func() {
						d := e.newDialog("allLayouts", 760)
						d.build = func() {
							ui.Row().Style(s.Wrap(true), s.Gap(10)).Children(func() {
								for _, hint := range items {
									option(hint, d.dismiss)
								}
							})
						}
						d.show()
					})
					p.Icon("closeWindow", p.T("close"), false, false, hide)
				})
				ui.Row().Style(centeredRow, s.Gap(10), s.Overflow(s.ScrollX)).Children(func() {
					for _, hint := range items {
						if slices.Contains([]string{"blank", "cover", "content", "split"}, hint.ID) {
							option(hint, func() {})
						}
					}
				})
				if v.Navigator.Welcome {
					ui.Row().Style(centeredRow, s.Wrap(true), s.Gap(8)).Children(func() {
						p.Button(p.T("openProject"), true, false, func() { e.do("open", "") })
						p.Button(p.T("fileLibrary"), false, false, func() { e.do("fileLibrary", "") })
						p.Button(p.T("tryExample"), false, false, func() { e.do("example", "") })
						if e.drafts.Get() > 0 {
							p.Button(p.T("lostDraft"), false, false, e.recover)
						}
					})
				}
			})
		})
	})
}
func (e *nativeEditor) recover() {
	drafts := e.api.Drafts()
	if len(drafts) == 0 {
		e.drafts.Set(0)
		return
	}
	d := e.newDialog("lostDraft", 535)
	d.ok = d.T("recoverFile")
	items := []desktop.Choice{}
	for _, item := range drafts {
		label := fmt.Sprintf("%s    %d KB", time.UnixMilli(item.Modified).Format("2006-01-02   15:04:05"), (item.Bytes+1023)/1024)
		items = append(items, desktop.Choice{ID: item.ID, Label: label})
	}
	var chosen *inputValue
	var discard *ui.Signal[bool]
	d.build = func() {
		chosen = d.pick("lostDraft", items[0].ID, items)
		d.Button(d.T("draftPreview"), false, false, func() {
			id := chosen.Peek()
			var bitmap preparedPreview
			var title string
			d.async(func() error {
				details, err := e.api.InspectDraft(id)
				if err != nil {
					return err
				}
				title = store.Str(details["title"])
				p, _ := details["plan"].(*store.Plan)
				if p == nil {
					return fmt.Errorf("CORRUPT")
				}
				bitmap, err = prepareDraft(p, 0, math.Inf(1), nil)
				return err
			}, func() {
				if id == chosen.Peek() {
					d.previewImage.Set(bitmap.bitmap())
					d.msg.Set(title)
				}
			})
		})
		discard = d.flag("confirmDraft", false)
		ui.Watch(chosen.Get, func(_, _ string) { d.previewImage.Set(nil); d.msg.Set("") })
		d.Button(d.T("removeDraft"), false, false, func() {
			if !discard.Peek() {
				d.err.Set(d.T("confirmDraft"))
				return
			}
			_, err := e.api.RecoverDraft(chosen.Peek(), true)
			if err != nil {
				d.report(err)
				return
			}
			e.drafts.Set(len(e.api.Drafts()))
			d.dismiss()
		})
	}
	d.apply = func() error {
		id := chosen.Peek()
		var restored bool
		d.async(func() error { var err error; restored, err = e.api.RecoverDraft(id, false); return err }, func() {
			if restored {
				d.dismiss()
			}
		})
		return nil
	}
	d.show()
}
