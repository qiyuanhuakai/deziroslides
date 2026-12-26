package main

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type inlineEdit struct {
	id, scene, property, raw string
	rev, initial             uint64
	doc                      *rt.Document
	element                  ui.Element
	box                      [4]float32
	style, initialStyle      O
}

func (e *nativeEditor) beforeAction(k, v string) (bool, error) {
	if err := e.endNudge(true); err != nil {
		return true, err
	}
	if e.text == nil {
		return false, nil
	}
	x := e.text
	switch k {
	case "undo":
		if x.doc.CanUndo() {
			x.doc.Undo()
			return true, nil
		}
	case "redo":
		if x.doc.CanRedo() {
			x.doc.Redo()
			return true, nil
		}
	case "style.fontSize", "style.fontFamily", "style.fontWeight", "style.color":
		size, err := strconv.ParseFloat(v, 32)
		color, ce := s.ParseHex(v)
		if k == "style.fontSize" && (err != nil || !(size > 0 && size < 10000)) || k == "style.color" && v != "" && ce != nil {
			return true, errors.New(e.h.prefs.T("invalid"))
		}
		x.doc.Format(func(a *rt.Attributes) {
			switch k {
			case "style.fontFamily":
				a.Font = v
			case "style.fontSize":
				a.Size = float32(size)
			case "style.fontWeight":
				a.Weight, _ = strconv.Atoi(v)
			case "style.color":
				a.Color = color
			}
		})
		x.element.Focus()
		return true, nil
	case "fontUnit", "wideDialog":
		return false, nil
	}
	if err := e.commitText(); err != nil {
		return true, err
	}
	return false, nil
}

// richtext.Document tracks formatting on runs. The scene can instead put
// weight and decorations on the containing shape or text box. Supply those
// defaults while editing so the menu, shortcuts and inspector agree.
func inlineContent(raw string, style O) rt.Text {
	text := stage.ParseText(raw, float32(store.Num(style["fontSize"], 26)))
	weight := stage.FontWeight(style)
	italic, underline := style["italic"] == true, style["underline"] == true
	if weight == 400 && !italic && !underline {
		return text
	}
	return text.Format(0, text.Len(), func(a *rt.Attributes) {
		if a.Weight == 0 && weight != 400 {
			a.Weight = weight
		}
		a.Italic = a.Italic || italic
		a.Underline = a.Underline || underline
	})
}

func (x *inlineEdit) patch() O {
	text := x.doc.Text()
	weight := stage.FontWeight(x.style)
	italic, underline := x.style["italic"] == true, x.style["underline"] == true
	if weight == 400 && !italic && !underline {
		return O{x.property: stage.EncodeText(text)}
	}
	// MyGo serializes normal weight and disabled decorations by omitting
	// the tag. If the author clears an inherited format, move that format
	// to the remaining runs so the cleared range really stays clear.
	reset := O{}
	for _, para := range text.Paragraphs() {
		for _, run := range para.Runs {
			a := run.Attributes
			if weight != 400 && (a.Weight == 0 || a.Weight == 400) {
				reset["fontWeight"] = 400
			}
			if italic && !a.Italic {
				reset["italic"] = false
			}
			if underline && !a.Underline {
				reset["underline"] = false
			}
		}
	}
	text = text.Format(0, text.Len(), func(a *rt.Attributes) {
		if reset["fontWeight"] == nil && a.Weight == weight {
			a.Weight = 0
		}
		if italic && reset["italic"] == nil {
			a.Italic = false
		}
		if underline && reset["underline"] == nil {
			a.Underline = false
		}
	})
	patch := O{x.property: stage.EncodeText(text)}
	if len(reset) > 0 {
		patch["style"] = reset
	}
	return patch
}

func (e *nativeEditor) editObject(id string) {
	if e.cv.ReadOnly || e.frame == nil {
		return
	}
	obj := e.stateAt().Elements[id]
	if obj == nil || obj["x-locked"] == true {
		return
	}
	if obj["type"] == "group" {
		e.enterGroup(id)
		return
	}
	e.choose([]string{id})
	if store.Str(obj["x-kind"]) != "" {
		e.tool("editContent")
		return
	}
	prop := "content"
	switch obj["type"] {
	case "text":
	case "shape":
		prop = "text"
	default:
		return
	}
	for _, n := range e.frame.Nodes {
		if n.ID != id || n.Master {
			continue
		}
		raw := store.Str(obj[prop])
		doc := rt.NewDocument(inlineContent(raw, n.Style))
		x := &inlineEdit{id: id, scene: e.h.sceneID, rev: e.cv.Revision, doc: doc, property: prop, raw: raw, initial: doc.Version(), style: n.Style, initialStyle: store.Obj(obj["style"]), box: n.Box}
		doc.SetSelection(0, doc.Text().Len())
		e.text = x
		e.inline.Set(x)
		e.repaint()
		return
	}
}
func (e *nativeEditor) cancelText() {
	e.text = nil
	e.inline.Set(nil)
	e.plane.Focus()
	e.repaint()
	e.h.shell.Model.Set(e.h.model())
}
func (e *nativeEditor) commitText() error {
	if err := e.endNudge(true); err != nil {
		return err
	}
	x := e.text
	if x == nil {
		return nil
	}
	if x.doc.Version() == x.initial {
		e.cancelText()
		return nil
	}
	patch := x.patch()
	if e.h.sceneID != x.scene || e.h.doc.Read().Revision != x.rev {
		// Non-overlapping MCP edits are safe. A conflict must keep typed
		// content on screen and never silently overwrite an external edit.
		o := e.stateAt().Elements[x.id]
		if e.h.sceneID != x.scene || o == nil || store.Str(o[x.property]) != x.raw {
			return errors.New(e.h.prefs.T("editConflict"))
		}
		for key := range store.Obj(patch["style"]) {
			if !reflect.DeepEqual(store.Obj(o["style"])[key], x.initialStyle[key]) {
				return errors.New(e.h.prefs.T("editConflict"))
			}
		}
	}
	e.text = nil
	e.inline.Set(nil)
	err := e.h.act("patch", jsonText(O{"revision": e.h.doc.Read().Revision, "patches": O{x.id: patch}}))
	if err != nil {
		e.text = x
		e.inline.Set(x)
	}
	e.repaint()
	return err
}
func (e *nativeEditor) inlineView() {
	p, t := e.h.prefs, e.h.prefs.T
	size := e.plane.Size()
	ui.Dynamic(func() {
		x := e.inline.Get()
		if x == nil {
			return
		}
		doc := x.doc
		foreground, err := s.ParseHex(store.Str(x.style["color"]))
		if err != nil {
			foreground = s.RGB(23, 34, 59)
		}
		bg, err := s.ParseHex(store.Str(x.style["bg"]))
		if err != nil && e.frame != nil {
			bg, err = s.ParseHex(e.frame.Background)
		}
		if err != nil || bg.A < 220 {
			if int(foreground.R)+int(foreground.G)+int(foreground.B) > 420 {
				bg = s.RGB(22, 28, 42)
			} else {
				bg = s.RGB(255, 255, 255)
			}
		}
		fontSize := float32(store.Num(x.style["fontSize"], 26))
		placement := func(toolbar bool) s.Attr {
			bounds := size.Get()
			e.display.Get()
			tr := e.transform(bounds.Width, bounds.Height)
			b := tr.rect(x.box)
			if toolbar {
				top := b.Y - 48
				if top < 4 {
					top = min(bounds.Height-50, b.Y+b.H+8)
				}
				return s.Of(s.Top(s.Length(max(2, top))), s.Left(s.Length(max(4, min(b.X, bounds.Width-280)))))
			}
			z := max(.35, min(2, tr.k))
			w := min(max(150, b.W), max(150, bounds.Width-12))
			h := min(max(max(58, fontSize*z*1.9), b.H), max(65, bounds.Height-15))
			left := max(4, min(b.X-3, bounds.Width-w-4))
			top := max(4, min(b.Y-3, bounds.Height-h-4))
			// Center-based compensation can create a negative layout inset,
			// which gets clamped even though the scaled box fits on screen.
			return s.Of(s.Width(s.Length(w/z)), s.Height(s.Length(h/z)), s.Left(s.Length(left)), s.Top(s.Length(top)), s.Origin(0, 0), s.Scale(z))
		}
		opt := rt.EditorOptions{Label: t("editContent"), NoMarkdown: true, Font: store.Str(x.style["fontFamily"]), FontSize: fontSize, LineHeight: float32(store.Num(x.style["lineHeight"], 1.2)),
			Theme:  &rt.Theme{Text: foreground, Caret: foreground, Selection: s.RGBA(60, 143, 242, .35)},
			OnLink: func(string) {}, OnKey: func(k ui.Key, mod ui.Modifiers) bool {
				if k == ui.KeyEscape {
					e.ctx.Post(e.cancelText)
					return true
				}
				if k == ui.KeyEnter && mod&(ui.Cmd|ui.Ctrl) != 0 {
					e.ctx.Post(func() { e.fail(e.commitText()); e.plane.Focus() })
					return true
				}
				return false
			},
			// MyGo beta.16 richtext.Editor hardcodes four English labels.
			// EditItems routes commands to the focused text client with the
			// application's locale and menu presentation, including IME.
			Menu: func(m *ui.Menu) {
				m.EditItems()
				m.Separator()
				m.Item(t("bold")).OnClick(doc.ToggleBold)
				m.Item(t("italic")).OnClick(doc.ToggleItalic)
				m.Item(t("underline")).OnClick(doc.ToggleUnderline)
			},
		}
		x.element = rt.EditorBase(doc, opt).AutoFocus().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr { return placement(false) }), s.Padding(4), s.Background(bg), s.BorderWidth(2), s.BorderColor(s.Palette.Accent), s.Radius(4))
		bar := ui.Row().Style(s.Position(s.Absolute), s.Dynamic(func() s.Attr { return placement(true) }), p.Chrome(), s.Radius(9), s.Padding(4), s.BorderWidth(1), s.BorderColor(s.Palette.Border), s.Align(s.Center), s.Gap(3))
		bar.Children(func() {
			ui.Dynamic(func() {
				f := doc.Formatting()
				p.Icon("bold", t("bold"), f.Bold == rt.FormatOn, false, func() { doc.ToggleBold(); x.element.Focus() })
				p.Button("I", f.Italic == rt.FormatOn, false, func() { doc.ToggleItalic(); x.element.Focus() }).Style(s.Italic(true), s.Width(31)).Tooltip(t("italic"))
				p.Button("U", f.Underline == rt.FormatOn, false, func() { doc.ToggleUnderline(); x.element.Focus() }).Style(s.Underline(true), s.Width(31)).Tooltip(t("underline"))
			})
			p.Button(t("cancel"), false, false, e.cancelText)
			p.Button(t("apply"), true, false, func() { e.fail(e.commitText()); e.plane.Focus() })
		})
		// Only the apply callback updates the shell. The dependency read may
		// run while laying out the editor or changing an IME selection.
		type currentStyle struct {
			version     uint64
			left, right int
			attrs       rt.Attributes
		}
		ui.Watch(func() currentStyle {
			left, right := doc.Selection()
			return currentStyle{doc.Version(), left, right, doc.Formatting().Attributes}
		}, func(_, _ currentStyle) {
			if e.text != x {
				return
			}
			// Drive the inspector from the selection, including mixed sizes and
			// colors, without changing the underlying document before commit.
			start, end := doc.Selection()
			f := doc.Formatting()
			sample := ""
			if start != end {
				sample = stage.EncodeText(doc.Text().Slice(min(start, end), max(start, end)))
			}
			model := e.h.model()
			model.Dirty = model.Dirty || doc.Version() != x.initial
			model.Undo = model.Undo || doc.CanUndo()
			model.Redo = model.Redo || doc.CanRedo()
			model.Objects = slices.Clone(model.Objects)
			for i, source := range model.Objects {
				if source["id"] != x.id {
					continue
				}
				o := maps.Clone(source)
				o[x.property] = sample
				style := maps.Clone(store.Obj(o["style"]))
				if style == nil {
					style = O{}
				}
				if f.Attributes.Font != "" {
					style["fontFamily"] = f.Attributes.Font
				}
				if f.Attributes.Weight != 0 {
					style["fontWeight"] = float64(f.Attributes.Weight)
				} else if f.Bold == rt.FormatOff {
					style["fontWeight"] = 400.
				}
				if start == end {
					if f.Attributes.Size > 0 {
						style["fontSize"] = float64(f.Attributes.Size)
					}
					if c := f.Attributes.Color; c.A > 0 {
						style["color"] = fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
					}
				}
				o["style"] = style
				model.Objects[i] = o
			}
			e.h.shell.Model.Set(model)
		})
	})
}
