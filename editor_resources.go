package main

import (
	"cmp"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (d *editDialog) locate(scene, id string, step int) {
	err := d.act("page.locate", O{"scene": scene, "element": id, "step": step})
	if err != nil {
		d.report(err)
	} else {
		d.dismiss()
	}
}
func (d *editDialog) describeUse(scene, id string, step int) string {
	page := scene
	if root := d.h.doc.Read().Book.Roots[scene]; root != nil {
		page = cmp.Or(store.Str(root["title"]), recID(root))
	}
	return fmt.Sprintf("%s · %s · %d", page, id, step)
}
func (d *editDialog) resourceForm() {
	r := d.h.doc.Read()
	var makeDraft editDraft
	uses := ui.NewSignal[*[]store.FontUse](nil)
	d.build = func() {
		var fonts []store.FontUse
		ui.Watch(d.dialogOpen.Get, func(open, _ bool) {
			if open {
				d.async(func() error { fonts = r.Plan.FontReport(); return nil }, func() { uses.Set(&fonts) })
			}
		})
		mode := d.pick("", "fontInventory", d.choices("fontInventory", "fontEmbed", "embeddedFiles"))
		ui.Dynamic(func() {
			makeDraft = nil
			switch mode.Get() {
			case "fontInventory":
				if report := uses.Get(); report != nil {
					makeDraft = d.inventory(*report)
				} else {
					d.hint(d.T("fontScan"))
				}
			case "fontEmbed":
				makeDraft = d.assetPicker(true)
			case "embeddedFiles":
				makeDraft = d.assetPicker(false)
			}
		})
	}
	d.transaction(func() ([]any, O, error) {
		if makeDraft == nil {
			return nil, nil, errors.New(d.T("invalid"))
		}
		return makeDraft()
	})
}

func (d *editDialog) inventory(uses []store.FontUse) editDraft {
	groups := map[string][]store.FontUse{}
	preferred := ""
	options := []desktop.Choice{}
	for _, use := range uses {
		if len(groups[use.Family]) == 0 {
			options = append(options, desktop.Choice{ID: use.Family, Label: use.Family})
		}
		groups[use.Family] = append(groups[use.Family], use)
		if preferred == "" && use.Code != "" {
			preferred = use.Family
		}
	}
	if len(options) == 0 {
		d.hint(d.T("noFontUse"))
		return nil
	}
	from := d.pick("fontInventory", cmp.Or(preferred, options[0].ID), options)
	replacement := ui.NewSignal("")
	d.header("fontReplace")
	if len(d.h.fonts) > 0 {
		d.FontPicker(replacement, d.h.fonts)
	} else {
		d.Field(d.T("fontReplace"), replacement)
	}
	d.hint(d.T("fontScope"))
	var target store.FontUse
	ui.Dynamic(func() {
		rows := groups[from.Get()]
		target = rows[0]
		glyphs := []rune{}
		unique := map[rune]bool{}
		problems := map[string]bool{}
		for _, r := range rows {
			if r.Code != "" && !problems[r.Code] {
				d.hint(d.T(r.Code))
				problems[r.Code] = true
			}
			for _, ch := range r.Glyphs {
				if !unique[ch] && len(glyphs) < 180 {
					glyphs = append(glyphs, ch)
					unique[ch] = true
				}
			}
		}
		if len(glyphs) > 0 {
			d.hint(d.T("charFallback") + " · " + string(glyphs))
		}
		ui.Text(fmt.Sprintf("%s  %d", d.T("affectedUses"), len(rows))).Style(s.FontWeight(s.Bold))
		ui.Column().Style(s.Overflow(s.Scroll), s.MaxHeight(240), s.Gap(6), s.NoShrink(true)).Children(func() {
			for _, r := range rows {
				ui.Row().Style(centeredRow).Children(func() {
					label := d.describeUse(r.Scene, r.ID, r.Step)
					ui.Text(label).Style(fillRest, s.SingleLine(true)).Tooltip(label)
					if r.Embedded {
						d.hint(d.T("fontEmbed"))
					}
					d.Button(d.T("masterPreview"), false, false, func() { target = r; d.showDraft() })
					d.Button(d.T("findUse"), false, false, func() { d.locate(r.Scene, r.ID, r.Step) })
				})
			}
		})
	})
	return func() ([]any, O, error) {
		var cs []any
		if to := strings.TrimSpace(replacement.Peek()); to != "" && from.Peek() != to {
			cs = append(cs, O{"type": "replace_font", "family": from.Peek(), "replacement": to})
		}
		return cs, d.useTarget(target.Scene, target.Step), nil
	}
}
func (d *editDialog) useTarget(scene string, index int) O {
	if scene == "" {
		return nil
	}
	obj := store.Find(d.deck(), "scenes", scene)
	return O{"previewScene": scene, "previewStep": recID(recAt(store.List(obj["steps"]), index-1))}
}

func (d *editDialog) assetPicker(font bool) editDraft {
	book := d.h.doc.Read().Book
	assets := store.List(d.deck()["assets"])
	choices := []desktop.Choice{}
	known := map[string]bool{}
	uses := store.AssetUses(d.deck())
	init := ""
	if !font {
		for _, p := range book.Warnings {
			if p.Code == "MISSING_ASSET" && len(p.IDs) > 2 && !known[p.IDs[2]] {
				id := p.IDs[2]
				known[id] = true
				choices = append(choices, desktop.Choice{ID: id, Label: d.T("MISSING_ASSET") + " · " + id})
			}
		}
	}
	for _, raw := range assets {
		a := store.Obj(raw)
		mt := store.Str(a["mediaType"])
		if font && !strings.HasPrefix(mt, "font/") || !font && !strings.HasPrefix(mt, "image/") {
			continue
		}
		id := recID(a)
		choices = append(choices, desktop.Choice{ID: id, Label: cmp.Or(store.Str(a["filename"]), id)})
		if !font {
			for _, u := range uses[id] {
				if u["scene"] == d.scene && u["element"] == d.targetID() {
					init = id
				}
			}
		}
	}
	var current, which *inputValue
	var allow *ui.Signal[bool]
	if font {
		d.hint(d.T("fontHint"))
		allow = d.flag("fontConsent", false)
		current = d.pick("removeEmbedded", "", append([]desktop.Choice{{ID: "", Label: d.T("none")}}, choices...))
	} else {
		if len(choices) == 0 {
			d.hint(d.T("noPictures"))
			return nil
		}
		current = d.pick("assetSource", cmp.Or(init, choices[0].ID), choices)
		ui.Dynamic(func() {
			id := current.Get()
			locs := uses[id]
			rows := []desktop.Choice{{ID: "all", Label: fmt.Sprintf("%s  (%d)", d.T("replaceEverywhere"), len(locs))}}
			initial := "all"
			for i, u := range locs {
				sid, object := store.Str(u["scene"]), store.Str(u["element"])
				if sid == "" || object == "" {
					continue
				}
				key := strconv.Itoa(i + 1)
				if sid == d.scene && object == d.targetID() {
					initial = key
				}
				rows = append(rows, desktop.Choice{ID: key, Label: d.describeUse(sid, object, 0)})
			}
			which = d.pick("assetScope", initial, rows)
			ui.Dynamic(func() {
				if n, e := strconv.Atoi(which.Get()); e == nil && n > 0 && n <= len(locs) {
					u := locs[n-1]
					d.Button(d.T("findUse"), false, false, func() { d.locate(store.Str(u["scene"]), store.Str(u["element"]), 0) })
				}
			})
		})
	}
	var asset O
	selected := ui.NewSignal("")
	ui.Dynamic(func() {
		disabled := font && !allow.Get()
		d.Button(d.T(map[bool]string{true: "fontEmbed", false: "image"}[font])+"…", false, disabled, func() {
			suffixes := []string{"png", "jpg", "jpeg", "webp", "gif", "svg"}
			if font {
				suffixes = []string{"ttf", "otf", "woff", "woff2"}
			}
			paths, err := d.openFile(d.kind, false, suffixes...)
			if err != nil || len(paths) == 0 {
				d.report(err)
				return
			}
			filename := paths[0]
			var added O
			consent := font && allow.Peek()
			d.async(func() error {
				if font {
					data, err := readInputFile(filename, 64<<20)
					if err != nil {
						return err
					}
					added, err = store.EmbeddedFont(filepath.Base(filename), data, consent)
					return err
				}
				var err error
				added, err = store.ResourceFile(filename, imageType(filename))
				return err
			}, func() {
				asset = added
				selected.Set(store.Str(asset["filename"]) + " · " + cmp.Or(store.Str(asset["family"]), store.Str(asset["mediaType"])))
			})
		})
	})
	ui.Dynamic(func() { d.hint(selected.Get()) })
	return func() ([]any, O, error) {
		var cs []any
		if asset != nil && lookup(assets, recID(asset)) == nil {
			cs = append(cs, upsert("assets", asset))
		}
		id := current.Peek()
		if font {
			if asset != nil && !allow.Peek() {
				return nil, nil, errors.New("FONT_EMBEDDING")
			}
			if id != "" && id != recID(asset) {
				cs = append(cs, O{"type": "delete_record", "collection": "assets", "id": id})
			}
			return cs, nil, nil
		}
		var args O
		if asset != nil && id != recID(asset) {
			cmd := O{"type": "replace_asset", "id": id, "replacement": recID(asset)}
			if n, e := strconv.Atoi(which.Peek()); e == nil && n > 0 && n <= len(uses[id]) {
				use := uses[id][n-1]
				cmd["scene_id"] = use["scene"]
				cmd["element_id"] = use["element"]
				args = d.useTarget(store.Str(use["scene"]), 0)
			}
			cs = append(cs, cmd)
		}
		return cs, args, nil
	}
}
