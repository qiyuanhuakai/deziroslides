package app

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type shelfRow struct {
	pkg                   pkgmanager.Record
	entry                 pkgmanager.Entry
	binding               string
	title, summary, badge string
}
type libraryIndex struct {
	index    pkgmanager.Index
	bindings []compose.Description
}

func (d *editDialog) shelfRows(lib *libraryIndex, tab, query string, versions bool) []shelfRow {
	rows := []shelfRow{}
	terms := strings.Fields(strings.ToLower(query))
	if len(terms) > 32 || len(query) > 2048 {
		return nil
	}
	if tab == "pkgDeck" {
		for _, b := range lib.bindings {
			desc := d.T("pkgAuthor")
			if b.Kind == "package" && len(b.Sources) > 0 {
				v := b.Sources[0]
				desc = packageVersion(v.Package) + "/" + v.Export
			}
			if !pkgmanagerRecordMatches(b.ID+" "+desc, terms) {
				continue
			}
			status := fmt.Sprintf(d.T("pkgLinked"), b.Objects)
			if b.Reason != "" {
				status = d.T("pkgUnavailable") + "  " + b.Reason
			} else if b.Built != "" {
				status = d.T("pkgChanged")
			}
			rows = append(rows, shelfRow{binding: b.ID, title: b.ID, badge: desc, summary: status})
		}
		return rows
	}
	prev := ""
	for _, rec := range lib.index.Packages {
		if tab == "pkgManage" {
			if !rec.Matches(pkgmanager.Entry{}, terms) && !slices.ContainsFunc(rec.Exports, func(x pkgmanager.Entry) bool { return rec.Matches(x, terms) }) {
				continue
			}
			source := "pkgLocal"
			if rec.Source == pkgmanager.Verified {
				source = "pkgSigned"
			}
			rows = append(rows, shelfRow{pkg: rec, title: packageName(d.Language, rec.Name, rec.Package.ID), summary: packageVersion(rec.Package), badge: d.T(source)})
			continue
		}
		if !versions && rec.Package.ID == prev {
			continue
		}
		prev = rec.Package.ID
		for _, x := range rec.Exports {
			if !rec.Matches(x, terms) || x.Output == "records.v1" {
				continue
			}
			label := "pkgEntryComponent"
			switch x.Kind {
			case "handler", "asset", "theme", "style", "dataset":
				continue
			case "template", "recipe":
				label = "pkgEntryTemplate"
			case "example":
				if x.Output == "dzs.gallery.v1" {
					continue
				}
				label = "pkgEntryExample"
			case "scene":
				label = "pkgEntryScene"
			case "generator":
				label = "pkgEntryGenerator"
			default:
				if x.Output != "scene.v1" && x.Output != "events.v1" {
					continue
				}
			}
			rows = append(rows, shelfRow{pkg: rec, entry: x, title: packageName(d.Language, x.Name, x.ID), badge: d.T(label), summary: packageVersion(rec.Package) + "/" + x.ID})
		}
	}
	// Lead with editable components and templates. Examples follow in their original order.
	if tab == "pkgBrowse" {
		slices.SortStableFunc(rows, func(a, b shelfRow) int {
			if a.entry.Kind == "example" && b.entry.Kind != "example" {
				return 1
			}
			if b.entry.Kind == "example" && a.entry.Kind != "example" {
				return -1
			}
			return 0
		})
	}
	return rows
}

func pkgmanagerRecordMatches(name string, terms []string) bool {
	text := strings.ToLower(name)
	return !slices.ContainsFunc(terms, func(q string) bool { return !strings.Contains(text, q) })
}

func (d *editDialog) packageShelf() {
	d.width = 870
	tab := ui.NewSignal(cmp.Or(store.Str(d.extra()["tab"]), "pkgBrowse"))
	query := ui.NewSignal("")
	page := ui.NewSignal(0)
	versions := ui.NewSignal(false)
	index := ui.NewSignal[*libraryIndex](nil)
	manager := pkgmanager.User()
	head := d.h.doc.Read()
	reload := func() {
		ctx := d.packageContext()
		var items libraryIndex
		d.async(func() error {
			idx, err := manager.List()
			if err != nil {
				return err
			}
			items.index = idx
			items.bindings = compose.Describe(head.Doc, d.scene, &idx)
			return ctx.Err()
		}, func() { index.Set(&items) })
	}
	d.footer = func() {
		busy := d.busy.Get()
		d.Button(d.T("pkgImport"), true, busy, d.choosePackage)
		d.Button(d.T("pkgRefresh"), false, busy, reload)
		if tab.Get() == "pkgManage" {
			d.Button(d.T("pkgCleanup"), false, busy, func() {
				ctx := d.packageContext()
				d.async(func() error { return manager.Clean(ctx) }, func() { d.msg.Set(d.T("pkgCleaned")); reload() })
			})
		}
	}
	d.build = func() {
		ui.Dynamic(func() {
			current := tab.Get()
			ui.Row().Style(centeredRow).Children(func() {
				for _, key := range []string{"pkgBrowse", "pkgDeck", "pkgManage"} {
					d.Button(d.T(key), current == key, false, func() {
						if tab.Peek() != key {
							query.Set("")
							page.Set(0)
							tab.Set(key)
						}
					})
				}
				ui.Box().Style(fillRest)
				if current == "pkgBrowse" {
					ui.Box().Style(s.Width(162), s.NoShrink(true)).Children(func() { d.Toggle(d.T("pkgShowall"), versions.Peek(), func(v bool) { versions.Set(v); page.Set(0) }) })
				}
			})
		})
		d.Field(d.T("pkgSearch"), query).Placeholder(d.T("pkgSearch")).Style(s.Width(s.Fill)).OnChange(func() { page.Set(0) })
		ui.Dynamic(func() {
			lib := index.Get()
			if lib == nil {
				return
			}
			current := tab.Get()
			rows := d.shelfRows(lib, current, query.Get(), versions.Get())
			if len(rows) == 0 {
				hint := "pkgNoMatch"
				if query.Peek() == "" {
					if current == "pkgDeck" {
						hint = "pkgNoBindings"
					} else if len(lib.index.Packages) == 0 {
						hint = "pkgEmpty"
					}
				}
				d.hint(d.T(hint))
				return
			}
			const size = 6
			maxPage := (len(rows) - 1) / size
			p := min(page.Get(), maxPage)
			ui.Divider()
			for _, r := range rows[p*size : min(len(rows), (p+1)*size)] {
				ui.Row().Style(centeredRow, s.MinHeight(44)).Children(func() {
					ui.Column().Style(fillRest, s.Gap(4)).Children(func() {
						ui.Text(r.title).Tooltip(r.title).Style(s.SingleLine(true), s.FontWeight(s.Bold), s.FontSize(14))
						ui.Text(r.summary).Tooltip(r.summary).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
					ui.Text(r.badge).Style(s.FontSize(12), s.SingleLine(true), s.MaxWidth(s.Percent(38))).Tooltip(r.badge)
					ui.Dynamic(func() {
						busy := d.busy.Get()
						switch current {
						case "pkgDeck":
							d.Button(d.T("pkgAccess"), false, busy, func() { d.openBinding(r.binding) })
						case "pkgManage":
							d.Button(d.T("pkgShowDetails"), false, busy, func() { d.manageRecord(r.pkg) })
						default:
							key := "pkgAccess"
							if fileExport(r.entry.Kind) {
								key = "pkgView"
							}
							d.Button(d.T(key), false, busy, func() { d.viewPackage(r.pkg, r.entry.ID, nil) })
						}
					})
				})
				ui.Divider()
			}
			if maxPage > 0 {
				ui.Row().Style(centeredRow, s.Justify(s.Center)).Children(func() {
					d.Button(d.T("pkgPrevious"), false, p == 0, func() { page.Set(p - 1) })
					d.hint(fmt.Sprintf(d.T("pkgPage"), p+1, maxPage+1))
					d.Button(d.T("pkgNext"), false, p == maxPage, func() { page.Set(p + 1) })
				})
			}
		})
		ui.Current().Post(func() {
			if d.active() && index.Peek() == nil {
				reload()
			}
		})
	}
}

func (d *editDialog) manageRecord(r pkgmanager.Record) {
	v := d.newDialog("pkgShowDetails", 650)
	v.build = func() { v.packageDetails(r) }
	v.footer = func() {
		v.Button(v.T("pkgShelve"), false, false, func() { v.shelf("pkgManage", "") })
		v.Button(v.T("pkgRemove"), false, false, func() { v.removePackage(r) })
	}
	v.show()
}
func (e *nativeEditor) generatedOwner(id string) string {
	if id == "" {
		return ""
	}
	return compose.Owner(e.stateAt().Elements[id])
}
func (d *editDialog) editorHead() (store.Snapshot, error) {
	head := d.h.doc.Read()
	if d.cv.ReadOnly || head.Book == nil || d.scene == "" {
		return head, fmt.Errorf("%s", d.T("pkgRequireBook"))
	}
	if head.Revision != d.rev || d.scene != d.cv.Navigator.Scene || d.page != d.cv.Navigator.Current {
		return head, contract.Error("source_changed", d.scene, "slide or revision changed after preview")
	}
	return head, nil
}
func (d *editDialog) openBinding(id string) {
	v := d.newDialog("generatedItem", 850)
	v.request = O{"extra": O{"binding_id": id}}
	v.generatedItem()
	v.show()
}
func (d *editDialog) generatedItem() {
	id := store.Str(d.extra()["binding_id"])
	if id == "" && len(d.selection) > 0 {
		id = d.generatedOwner(d.selection[0])
	}
	b, err := compose.Read(d.local(), id)
	if err != nil || b == nil {
		if err == nil {
			err = contract.Error("missing_binding", id, d.scene)
		}
		d.report(err)
		d.build = func() { d.hint(d.T("pkgUnavailable")) }
		return
	}
	d.width = 850
	d.boundParameters(b)
}
