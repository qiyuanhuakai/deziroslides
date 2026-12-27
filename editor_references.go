package main

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) linkDecisions() {
	extra := d.extra()
	if d.kind == "unlink" {
		d.title = d.T("removeAssociation")
		d.ok = d.T("unlinkDelete")
		d.confirmation(d.T("confirmUnlink"), func() error {
			if cs := store.List(extra["commands"]); len(cs) > 0 {
				return d.commands(cs, O{"focus": extra["focus"]})
			}
			return d.act("unlinkDelete", d.request)
		})
		return
	}
	d.title = d.T("outsideLinks")
	actions := normalizeData[[]string](extra["available"])
	missing := normalizeData[[]string](extra["problems"])
	objects := extra["objects"] == true
	op := cmp.Or(store.Str(extra["operation"]), "page.paste")
	d.ok = d.T("pasteWithChoices")
	if op != "page.paste" {
		d.ok = d.T("copyWithChoices")
	}
	if objects {
		op = "paste"
	}
	keep := make([]*ui.Signal[bool], len(actions))
	for i := range keep {
		keep[i] = ui.NewSignal(true)
	}
	d.build = func() {
		if len(actions) > 0 {
			d.hint(d.T("chooseAssociations"))
		}
		if len(actions) > 1 {
			ui.Row().Style(centeredRow).Children(func() {
				for _, on := range []bool{true, false} {
					d.Button(d.T(map[bool]string{true: "keepAllLinks", false: "detachAllLinks"}[on]), false, false, func() {
						for _, s := range keep {
							s.Set(on)
						}
					})
				}
			})
		}
		for i, line := range actions {
			ui.Dynamic(func() { d.Toggle(line, keep[i].Get(), keep[i].Set) })
		}
		if len(missing) > 0 {
			d.hint(d.T(map[bool]string{true: "pasteObjectsHint", false: "pasteLinksHint"}[objects]))
			for _, problem := range missing {
				d.hint("• " + problem)
			}
		}
	}
	d.apply = func() error {
		detach := O{}
		for i, checked := range keep {
			if !checked.Peek() {
				detach[strconv.Itoa(i)] = true
			}
		}
		args := O{"scene": d.scene, "revision": d.rev, "detach": detach}
		for _, k := range []string{"index", "id", "ids", "section", "receipt", "workspace"} {
			if v, ok := extra[k]; ok {
				args[k] = v
			}
		}
		return d.act(op, args)
	}
}

func (d *editDialog) referencesForm() {
	original := store.Definition(d.local(), store.Str(d.request["target"]))
	if d.kind == "citation" {
		d.citations(original)
		return
	}
	if d.kind == "reference" && store.Str(store.Obj(original["data"])["variant"]) == "" {
		d.crossReference(original)
		return
	}
	d.referenceList(original)
}
func (d *editDialog) referenceDraft(original O, data O, library []any) ([]any, O, error) {
	id := recID(original)
	if id != "" {
		if incoming := store.Obj(data["data"]); incoming != nil {
			data["data"] = store.With(store.Obj(original["data"]), incoming)
		}
		return append(library, patchObject(d.scene, id, data)), O{"select": []string{id}}, nil
	}
	w, h := store.Viewport(d.deck())
	k := min(w/1280, h/720)
	id = store.Unique(d.kind)
	cmd, err := d.editElement(store.With(O{"type": d.kind, "id": id, "role": "Citation", "x": w/2 - 88*k, "y": h/2 - 20*k, "w": 176 * k, "h": 40 * k}, data), false)
	return append(library, cmd), O{"select": []string{id}}, err
}

func (d *editDialog) crossReference(original O) {
	key, data := store.Obj(original["referenceKey"]), store.Obj(original["data"])
	var scenes []desktop.Choice
	targets := map[string][]any{}
	pages := map[string]string{}
	for i, p := range d.h.doc.Read().Book.Pages {
		pages[p.SceneID()] = fmt.Sprintf("%02d · %s", i+1, cmp.Or(p.Title(), p.ID()))
	}
	for _, v := range store.List(d.deck()["scenes"]) {
		sc := store.Obj(v)
		sid := recID(sc)
		for _, o := range store.Definitions(sc) {
			switch o["type"] {
			case "image", "svg", "chart", "table", "figure", "equation":
				targets[sid] = append(targets[sid], o)
			}
		}
		if len(targets[sid]) > 0 {
			scenes = append(scenes, desktop.Choice{ID: sid, Label: cmp.Or(pages[sid], store.Str(sc["name"]), sid)})
		}
	}
	if len(scenes) == 0 {
		d.build = func() { d.hint(d.T("noTargets")) }
		return
	}
	sid := cmp.Or(store.Str(key["sceneId"]), d.scene)
	if targets[sid] == nil {
		sid = scenes[0].ID
	}
	var scene, object, panel, prefix, suffix *inputValue
	d.build = func() {
		scene = d.pick("targetPage", sid, scenes)
		ui.Dynamic(func() {
			list := targets[scene.Get()]
			id := cmp.Or(store.Str(key["elementId"]), d.targetID())
			if lookup(list, id) == nil {
				id = recID(recAt(list, 0))
			}
			options := []desktop.Choice{}
			for _, raw := range list {
				item := store.Obj(raw)
				options = append(options, desktop.Choice{ID: recID(item), Label: d.T(store.Str(item["type"])) + " · " + cmp.Or(shortLabel(item), recID(item)) + "  (" + recID(item) + ")"})
			}
			object = d.pick("targetObject", id, options)
			ui.Dynamic(func() {
				obj := lookup(list, object.Get())
				panel = ui.NewSignal("")
				if parts := store.List(store.Obj(obj["data"])["items"]); len(parts) > 0 {
					choices := []desktop.Choice{{ID: "", Label: d.T("figName")}}
					for i, p := range parts {
						choices = append(choices, desktop.Choice{ID: recID(store.Obj(p)), Label: fmt.Sprintf("%c   %s", 'A'+i, recID(store.Obj(p)))})
					}
					init := ""
					if key["sceneId"] == scene.Peek() && key["elementId"] == object.Peek() {
						init = store.Str(key["itemId"])
					}
					panel = d.pick("refItem", init, choices)
				}
				before, ok := data["prefix"].(string)
				if !ok {
					before = d.T(cmp.Or(map[string]string{"equation": "eqName", "table": "tableName"}[store.Str(obj["type"])], "figName")) + " "
				}
				d.pair(func() { prefix = d.field("prefix", before) }, func() { suffix = d.field("suffix", store.Str(data["suffix"])) })
			})
		})
		d.hint(d.T("refGlobal"))
	}
	d.transaction(func() ([]any, O, error) {
		return d.referenceDraft(original, O{"referenceKey": O{"sceneId": scene.Peek(), "elementId": object.Peek(), "itemId": panel.Peek()}, "data": O{"prefix": prefix.Peek(), "suffix": suffix.Peek()}}, nil)
	})
}

func (d *editDialog) referenceList(original O) {
	data := store.Obj(original["data"])
	agenda := d.kind == "autoAgenda" || data["variant"] == "agenda"
	variant, title := "bibliography", "references"
	book := d.h.doc.Read().Book
	count := len(book.Cited())
	prev := d.page
	if agenda {
		variant, title = "agenda", "agenda"
		d.title = d.T("autoAgenda")
		count = 0
		for _, p := range book.Pages {
			if !p.Hidden() && p.Slide["x-agenda"] != true {
				count++
			}
		}
	} else {
		d.title = d.T("bibliography")
		if len(book.Pages) > 0 {
			prev = book.Pages[len(book.Pages)-1].ID()
		}
	}
	if count == 0 {
		d.build = func() { d.hint(d.T(map[bool]string{true: "agendaHint", false: "noCitations"}[agenda])) }
		return
	}
	var start, limit *inputValue
	d.ok = d.T(map[bool]string{true: "setList", false: "newList"}[original != nil])
	d.build = func() {
		d.hint(d.T(map[bool]string{true: "agendaHint", false: "bibHint"}[agenda]))
		if original != nil {
			start = d.num("startAt", store.Num(data["start"], 0)+1)
		}
		limit = d.num("rowsPerSlide", store.Num(data["limit"], map[bool]float64{true: 10, false: 5}[agenda]))
		ui.Dynamic(func() {
			limit.Get()
			if n, err := d.integer(limit, 1, 50); err == nil {
				d.hint(fmt.Sprintf("%s  %d", d.T("pages"), (count+n-1)/n))
			}
		})
	}
	d.transaction(func() ([]any, O, error) {
		n, err := d.integer(limit, 1, 50)
		if err != nil {
			return nil, nil, err
		}
		if original != nil {
			offset, err := d.integer(start, 1, count)
			if err != nil {
				return nil, nil, err
			}
			return d.referenceDraft(original, O{"data": O{"variant": variant, "limit": n, "start": offset - 1}}, nil)
		}
		w, h := store.Viewport(d.deck())
		k := min(w/1280, h/720)
		batch := []any{}
		after := prev
		total := (count + n - 1) / n
		for i := range total {
			label := d.T(title)
			if total > 1 {
				label += fmt.Sprintf("  %d / %d", i+1, total)
			}
			slide := O{"id": store.Unique("p"), "title": label, "x-agenda": agenda}
			head := O{"id": store.Unique("heading"), "type": "text", "role": "Heading", "content": label, "x": 72 * k, "y": 50 * k, "w": w - 144*k, "h": 74 * k}
			list := O{"id": store.Unique("list"), "type": "reference", "role": map[bool]string{true: "Body", false: "Citation"}[agenda], "x": 75 * k, "y": 145 * k, "w": w - 150*k, "h": h - 218*k, "style": O{"verticalAlign": "top"}, "data": O{"variant": variant, "limit": n, "start": i * n}}
			sc := O{"id": store.Unique("s"), "base": O{"elements": []any{head, list}}, "steps": []any{}}
			batch = append(batch, O{"type": "insert_slide", "after_slide_id": after, "slide": slide, "scene": sc})
			after = recID(slide)
		}
		return batch, O{"focus": recID(store.Obj(recAt(batch, 0)["slide"]))}, nil
	})
}

func (d *editDialog) citations(original O) {
	d.width = 810
	d.title = d.T("referencesMenu")
	if original == nil {
		d.ok = d.T("insertCite")
	}
	list := normalizeData[[]O](d.deck()["references"])
	changed := map[string]bool{}
	selection := vals(store.List(original["citationIds"]))
	if len(selection) == 0 && store.Str(original["referenceId"]) != "" {
		selection = append(selection, store.Str(original["referenceId"]))
	}
	revision := ui.NewSignal(0)
	refresh := func() { revision.Set(revision.Peek() + 1) }
	search := ui.NewSignal("")
	var draft O
	keys := []string{"doi", "title", "author", "year", "journal"}
	fields := map[string]*inputValue{}
	for _, k := range keys {
		fields[k] = ui.NewSignal("")
	}
	load := func(item O) {
		draft = item
		for _, k := range keys {
			fields[k].Set(store.Str(item[k]))
		}
		refresh()
	}
	modified := func() bool {
		for _, k := range keys {
			if fields[k].Peek() != store.Str(draft[k]) {
				return true
			}
		}
		return false
	}
	merge := func(items []O) error {
		next := slices.Clone(list)
		edits := maps.Clone(changed)
		ids := slices.Clone(selection)
		duplicate := 0
		for _, item := range items {
			id := recID(item)
			doi := store.NormalizeDOI(store.Str(item["doi"]))
			index, existing := -1, ""
			for i, old := range next {
				if recID(old) == id {
					index = i
				}
				if doi != "" && store.NormalizeDOI(store.Str(old["doi"])) == doi {
					existing = recID(old)
				}
			}
			if existing != "" && existing != id {
				if index >= 0 {
					return errors.New("DUPLICATE_DOI")
				}
				duplicate++
				id = existing
			} else {
				if id == "" {
					id = store.Unique("ref")
				}
				o := store.With(item, O{"id": id, "doi": doi})
				if index < 0 {
					next = append(next, o)
				} else {
					next[index] = o
				}
				edits[id] = true
			}
			if !slices.Contains(ids, id) {
				ids = append(ids, id)
			}
		}
		selection, list, changed = ids, next, edits
		search.Set("")
		refresh()
		d.msg.Set("")
		if duplicate > 0 {
			d.msg.Set(fmt.Sprintf("%s · %d", d.T("doiDuplicates"), duplicate))
		}
		return nil
	}
	commands := func() ([]any, error) {
		if modified() {
			return nil, errors.New(d.T("refPending"))
		}
		var cs []any
		for _, row := range list {
			if changed[recID(row)] {
				cs = append(cs, upsert("references", row))
			}
		}
		return cs, nil
	}
	d.build = func() {
		d.Field(d.T("findReference"), search).Style(s.Width(s.Fill))
		ui.Dynamic(func() {
			revision.Get()
			query := strings.ToLower(strings.TrimSpace(search.Get()))
			ui.Column().Style(s.MaxHeight(155), s.NoShrink(true), s.Overflow(s.Scroll), s.Gap(4)).Children(func() {
				count := 0
				for _, row := range list {
					label := store.FormatReference(row)
					if query != "" && !strings.Contains(strings.ToLower(label), query) {
						continue
					}
					count++
					ui.Row().Style(centeredRow).Children(func() {
						id := recID(row)
						d.Toggle(label, slices.Contains(selection, id), func(on bool) {
							selection = slices.DeleteFunc(selection, func(v string) bool { return v == id })
							if on {
								selection = append(selection, id)
							}
							refresh()
						}).Style(fillRest).Tooltip(label)
						d.Button(d.T("refEdit"), false, false, func() {
							if modified() {
								d.report(errors.New(d.T("refPending")))
								return
							}
							load(row)
						})
					})
				}
				if count == 0 {
					d.hint(d.T("noRefResults"))
				}
			})
			d.hint(fmt.Sprintf("%s  %d   ·   %s", d.T("refSelected"), len(selection), d.T("refHint")))
		})
		ui.Divider()
		ui.Dynamic(func() {
			revision.Get()
			if draft == nil {
				d.header("newReference")
			} else {
				d.header("refEdit")
			}
		})
		field := func(k string) {
			label := "DOI"
			if k != "doi" {
				label = d.T("ref" + strings.ToUpper(k[:1]) + k[1:])
			}
			d.Field(label, fields[k]).Style(s.Width(s.Fill))
		}
		ui.Row().Style(centeredRow).Children(func() {
			d.Field("DOI", fields["doi"]).Style(fillRest)
			d.Button(d.T("lookupDOI"), false, false, func() {
				q := fields["doi"].Peek()
				var result O
				before := map[string]string{}
				for k, v := range fields {
					before[k] = v.Peek()
				}
				d.async(func() error { var err error; result, err = d.api.LookupDOI(q); return err }, func() {
					if q != fields["doi"].Peek() {
						return
					}
					for k, v := range fields {
						if val := store.Str(result[k]); val != "" && before[k] == v.Peek() {
							v.Set(val)
						}
					}
				})
			})
		})
		d.hint(d.T("doiPrivacy"))
		field("title")
		d.pair(func() { field("author") }, func() { field("year") })
		field("journal")
		ui.Row().Style(centeredRow).Children(func() {
			d.Button(d.T("cancel"), false, false, func() { load(nil); d.report(nil) })
			ui.Dynamic(func() {
				revision.Get()
				label := "appendToLibrary"
				if draft != nil {
					label = "refEdit"
				}
				d.Button(d.T(label), false, false, func() {
					row := O{}
					maps.Copy(row, draft)
					for k, v := range fields {
						row[k] = strings.TrimSpace(v.Peek())
					}
					if row["title"] == "" {
						d.report(errors.New(d.T("refEmpty")))
						return
					}
					err := merge([]O{row})
					d.report(err)
					if err == nil {
						load(nil)
					}
				})
			})
		})
		bib := d.area("BibTeX", "", 93, true)
		applyBib := func(text string) error {
			records, err := d.api.ImportBibTeX(text)
			if err == nil {
				err = merge(records)
			}
			if err == nil {
				bib.Set("")
			}
			return err
		}
		ui.Row().Style(centeredRow).Children(func() {
			d.Button(d.T("importBib"), false, false, func() { d.report(applyBib(bib.Peek())) })
			d.Button(d.T("open")+" .bib", false, false, func() {
				paths, err := d.openFile("importBib", false, "bib")
				if err != nil || len(paths) == 0 {
					d.report(err)
					return
				}
				data, err := readInputFile(paths[0], 8<<20)
				if err == nil {
					err = applyBib(string(data))
				}
				d.report(err)
			})
		})
	}
	d.footer = func() {
		revision.Get()
		d.Button(d.T("saveLibrary"), false, len(changed) == 0 || d.busy.Peek(), func() {
			cs, err := commands()
			if err == nil {
				err = d.commands(cs, nil)
			}
			d.report(err)
			if err == nil {
				d.dismiss()
			}
		})
	}
	d.transaction(func() ([]any, O, error) {
		cs, err := commands()
		if err != nil {
			return nil, nil, err
		}
		if len(selection) == 0 {
			return nil, nil, errors.New(d.T("selectCite"))
		}
		return d.referenceDraft(original, O{"citationIds": slices.Clone(selection)}, cs)
	})
}
