package main

import (
	"cmp"
	"errors"
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"math"
	"slices"
	"strconv"
	"strings"
)

func (d *editDialog) motionLibrary() {
	d.ok = d.T("galleryInsert")
	width, height := store.Viewport(d.deck())
	entries, e := store.MotionExamples(d.Language, width, height)
	if e != nil {
		d.build = func() { d.report(e) }
		return
	}
	var draft editDraft
	d.build = func() {
		chosen := ui.NewSignal("")
		filter := d.field("galleryFind", "")
		ui.Dynamic(func() {
			query := strings.ToLower(strings.TrimSpace(filter.Get()))
			var options []desktop.Choice
			var current *store.Example
			for i := range entries {
				x := &entries[i]
				words := fmt.Sprintf("%s %s %s %s %v", x.Title, x.Use, x.Kind, d.T("fx."+x.Style), x.Features)
				if !strings.Contains(strings.ToLower(words), query) {
					continue
				}
				options = append(options, desktop.Choice{ID: x.Kind, Label: x.Title})
				if current == nil || x.Kind == chosen.Get() {
					current = x
				}
			}
			// Keep the selection signal live when only one item matches.
			chosen.Get()
			draft = nil
			if current == nil {
				d.hint(d.T("galleryNone"))
				return
			}
			d.Select(d.T("motionLibrary"), current.Kind, options, chosen.Set)
			d.hint(current.Use)
			d.hint(d.T("galleryHint"))
			draft = d.galleryEntry(*current)
		})
	}
	d.transaction(func() ([]any, O, error) {
		if draft == nil {
			return nil, nil, errors.New(d.T("galleryNone"))
		}
		return draft()
	})
}

func (d *editDialog) galleryEntry(item store.Example) editDraft {
	row := recAt(item.Commands, len(item.Commands)-1)
	scene := store.Obj(row["scene"])
	style := d.enum("motionStyle", item.Style, "Academic Elegant Cinematic Technical Playful", "fx.")
	var predefined O
	for _, v := range item.Commands {
		cmd := store.Obj(v)
		if cmd["collection"] == "datasets" {
			predefined = store.Obj(cmd["record"])
		}
	}
	settings, amounts := map[string]*inputValue{}, map[string]*inputValue{}
	bind, series := ui.NewSignal(""), ui.NewSignal("")
	if item.Kind == "zoom" {
		var images []any
		for _, v := range store.List(d.deck()["assets"]) {
			asset := store.Obj(v)
			if strings.HasPrefix(cmp.Or(store.Str(asset["mime"]), store.Str(asset["mimeType"])), "image/") {
				images = append(images, v)
			}
		}
		if len(images) > 0 {
			bind = d.listSelect("image", "", images, "galleryDefault")
		}
	}
	if predefined != nil {
		tables := store.List(d.deck()["datasets"])
		if len(tables) > 0 {
			bind = d.listSelect("galleryBind", "", tables, "galleryDefault")
			ui.Dynamic(func() {
				table := lookup(tables, bind.Get())
				columns := store.List(table["columns"])
				if len(columns) > 1 {
					series = d.listSelect("galleryColumn", "", columns[1:], "")
				}
			})
		}
		showWhen(func() bool { return bind.Get() == "" }, func() {
			for _, v := range store.List(predefined["rows"]) {
				o := store.Obj(v)
				values := store.Obj(o["values"])
				d.hint(cmp.Or(store.Str(values["name"]), recID(o)))
				amounts[recID(o)] = d.field("fx.value", valText(values["value"]))
			}
		})
	}
	for _, raw := range store.List(store.Obj(scene["base"])["elements"]) {
		o := store.Obj(raw)
		id := recID(o)
		if o["type"] != "text" || slices.Contains([]string{"from", "to", "index"}, id) || strings.HasSuffix(id, "N") || strings.HasSuffix(id, "No") {
			continue
		}
		key := "galleryText"
		if id == "title" {
			key = "title"
		}
		settings[id] = d.field(key, store.Str(o["content"]))
	}
	d.player.Set(&draftPlayback{item.Cover, min(1, len(item.Cover.Steps))})
	route := store.Unique("route")
	return func() ([]any, O, error) {
		cmds := normalizeData[[]any](item.Commands)
		current := recAt(cmds, len(cmds)-1)
		sc, p := store.Obj(current["scene"]), store.Obj(current["slide"])
		current["after_slide_id"] = d.page
		if style.Peek() != item.Style {
			sc["motionStyle"] = O{"style": style.Peek()}
			ratio := store.Num(store.MotionDefaults(style.Peek())["durationMs"], 280) / store.Num(store.MotionDefaults(item.Style)["durationMs"], 280)
			for _, raw := range store.List(sc["steps"]) {
				for _, effect := range store.List(store.Obj(raw)["motion"]) {
					a := store.Obj(effect)
					for _, key := range []string{"at", "durationMs", "staggerMs"} {
						if num, ok := a[key].(float64); ok {
							a[key] = math.Round(ratio * num)
						}
					}
					delete(a, "ease")
				}
			}
		}
		table := store.Find(d.deck(), "datasets", bind.Peek())
		for _, raw := range store.List(store.Obj(sc["base"])["elements"]) {
			o := store.Obj(raw)
			id := recID(o)
			if id == "index" {
				o["content"] = strings.Replace(store.Str(o["content"]), strings.ToUpper(item.Style), strings.ToUpper(style.Peek()), 1)
			}
			if sig := settings[id]; sig != nil && store.Str(o["content"]) != sig.Peek() {
				o["content"] = sig.Peek()
				if id == "title" {
					sc["title"] = sig.Peek()
					p["title"] = sig.Peek()
				} else {
					for _, v := range store.List(sc["steps"]) {
						st := store.Obj(v)
						for _, motion := range store.List(st["motion"]) {
							if slices.Contains(vals(store.List(store.Obj(motion)["targets"])), id) {
								st["title"] = sig.Peek()
							}
						}
					}
				}
			}
			if id == "screen" && item.Kind == "zoom" && bind.Peek() != "" {
				o["assetId"] = bind.Peek()
			}
			if o["type"] == "chart" && table != nil {
				columns := store.List(table["columns"])
				if len(columns) < 2 || lookup(columns, series.Peek()) == nil {
					return nil, nil, errors.New(d.T("invalid"))
				}
				o["datasetId"] = recID(table)
				o["data"] = store.With(store.Obj(o["data"]), O{"x": recID(recAt(columns, 0)), "series": []any{series.Peek()}})
			}
		}
		var commands []any
		for _, raw := range cmds {
			cmd := store.Obj(raw)
			rec := store.Obj(cmd["record"])
			switch cmd["collection"] {
			case "assets":
				if item.Kind == "zoom" && bind.Peek() != "" || store.Find(d.deck(), "assets", recID(rec)) != nil {
					continue
				}
			case "datasets":
				if table != nil {
					continue
				}
				for _, v := range store.List(rec["rows"]) {
					entry := store.Obj(v)
					if sig := amounts[recID(entry)]; sig != nil {
						values := store.Obj(entry["values"])
						if strings.TrimSpace(sig.Peek()) == "" {
							values["value"] = nil
						} else {
							n, err := strconv.ParseFloat(sig.Peek(), 64)
							if err != nil || math.IsInf(n, 0) || math.IsNaN(n) {
								return nil, nil, errors.New(d.T("invalid"))
							}
							values["value"] = n
						}
					}
				}
			}
			commands = append(commands, cmd)
		}
		if item.Kind == "map" {
			w, _ := store.Viewport(d.deck())
			x := 0.
			pages := []any{}
			for _, page := range d.pages() {
				pages = append(pages, page.ID)
				if page.ID == d.page {
					pages = append(pages, item.Page)
				}
				if f := store.Obj(store.Find(d.deck(), "slides", page.ID)["frame"]); f != nil {
					x = max(x, store.Num(f["x"], 0)+store.Num(f["w"], w)+w*.14)
				}
			}
			if x == 0 {
				x = float64(len(pages)-1) * w * 1.15
			}
			p["frame"] = store.With(store.Obj(p["frame"]), O{"x": x})
			commands = append(commands, upsert("routes", O{"id": route, "title": p["title"], "slideIds": pages}))
		}
		return commands, O{"focus": item.Page, "previewScene": item.Scene, "previewStep": recID(recAt(store.List(sc["steps"]), 0))}, nil
	}
}
