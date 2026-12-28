package main

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	rt "github.com/egoist/mygo/ui/richtext"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func sourceKind(k string) bool { return k == "equation" || k == "code" || k == "markdown" }
func (e *nativeEditor) editingSource() *sourceStrip {
	if e.sourceBar != nil {
		return e.sourceBar.Peek()
	}
	return nil
}

type sourceState struct {
	text, language, lines, number, align, theme string
	nowrap                                      bool
	flag                                        bool
}

// Source changes have one private node, one replaceable layout and one
// transaction on commit. Invalid input never replaces the last good frame.
type sourceStrip struct {
	*editDialog
	parsing, pending                                     bool
	prepared                                             *stage.Equation
	base, ready                                          O
	editing, writing                                     bool
	timed                                                bool
	position                                             timeAddress
	sourceLabel                                          string
	at                                                   int
	original, last                                       sourceState
	input, language, lines, number, align, status, theme *inputValue
	nowrap                                               *ui.Signal[bool]
	flag, docked, enlarged                               *ui.Signal[bool]
	zoom                                                 *ui.Signal[float32]
	stamp                                                *ui.Signal[int]
	area                                                 *ui.TextAreaElement
	timer                                                func()
	shown                                                *stage.Node
	preview                                              *stage.Delta
	problem                                              error
	offset, length                                       int
}

func (d *editDialog) beginSource() error {
	e := d.nativeEditor
	if e.frame == nil || e.cv.ReadOnly {
		return errors.New(d.T("needSelection"))
	}
	if err := e.commitText(); err != nil {
		return err
	}
	if old := e.sheet.Peek(); old != nil {
		old.close()
	}
	e.clearPart()
	target := store.Str(d.request["target"])
	base := d.newContent(d.kind)
	if target != "" {
		base = store.Copy(store.Definition(d.local(), target))
		n := e.frame.ByID(target)
		if base == nil || n == nil || n.Master {
			return errors.New(d.T("needSelection"))
		}
		state := d.stateAt().Elements[target]
		for _, key := range []string{"source", "language", "codeLines", "data"} {
			if v, ok := state["x-"+key]; ok {
				base[key] = v
			}
		}
		for _, key := range []string{"x", "y", "w", "h", "style"} {
			if v, ok := state[key]; ok {
				base[key] = v
			}
		}
	}
	if source := store.Str(d.extra()["source"]); source != "" {
		base["source"] = source
	}
	data := store.Obj(base["data"])
	flag := d.kind == "equation" && data["display"] != false || d.kind == "code" && data["numbers"] != false
	align := store.Str(store.Obj(base["style"])["textAlign"])
	if align == "" {
		align = "center"
	}
	if e.sourceBar == nil {
		e.sourceBar = ui.NewSignal[*sourceStrip](nil)
	}
	s := &sourceStrip{editDialog: d, base: base, editing: target != "",
		theme: ui.NewSignal(store.Str(store.Obj(base["style"])["codeTheme"])), nowrap: ui.NewSignal(store.Obj(base["style"])["noWrap"] == true),
		input: ui.NewSignal(store.Str(base["source"])), language: ui.NewSignal(store.Str(base["language"])), lines: ui.NewSignal(store.Str(base["codeLines"])), number: ui.NewSignal(store.Str(data["number"])), align: ui.NewSignal(align), flag: ui.NewSignal(flag),
		status: ui.NewSignal(""), docked: ui.NewSignal(e.sourceDocked), enlarged: ui.NewSignal(false), zoom: ui.NewSignal(float32(1.8)), stamp: ui.NewSignal(0)}
	if d.kind == "equation" {
		syntax := "latex"
		if data["syntax"] == "typst" {
			syntax = "typst"
		}
		s.language.Set(syntax)
	}
	s.timed = e.inTime() && s.editing
	if s.timed {
		s.position = e.clock.address
		s.sourceLabel, _, _ = e.fieldExplanation(target, "source")
		s.at = e.clock.ms
	}
	s.original = s.values()
	e.sourceBar.Set(s)
	s.refreshSource()
	return nil
}
func (d *sourceStrip) values() sourceState {
	return sourceState{d.input.Peek(), d.language.Peek(), d.lines.Peek(), d.number.Peek(), d.align.Peek(), d.theme.Peek(), d.nowrap.Peek(), d.flag.Peek()}
}
func (d *sourceStrip) stop() {
	if d.timer != nil {
		d.timer()
		d.timer = nil
	}
}
func (d *sourceStrip) schedule() {
	d.stop()
	if d.editingSource() != d {
		return
	}
	d.timer = d.ctx.After(42*time.Millisecond, func() {
		d.timer = nil
		if d.editingSource() == d {
			d.requestPreview()
		}
	})
}

// At most one parse per editor, with one request for the newest input.
// Discard results after a new edit, cancellation or a revision change.
func (d *sourceStrip) requestPreview() {
	v := d.values()
	if v == d.last {
		return
	}
	if d.kind != "equation" || strings.TrimSpace(v.text) == "" || d.last.text == v.text && d.last.flag == v.flag && d.last.language == v.language {
		d.refreshSource()
		return
	}
	if d.parsing {
		d.pending = true
		return
	}
	d.parsing = true
	ctx := d.ctx
	go func() {
		result, err := stage.ParseMathSource(v.text, v.flag, v.language)
		ctx.Post(func() {
			d.parsing = false
			if d.editingSource() != d || d.rev != d.cv.Revision {
				return
			}
			if v == d.values() && v != d.last {
				d.prepared = result
				d.acceptPreview(v, err)
				d.prepared = nil
			}
			if d.pending {
				d.pending = false
				d.requestPreview()
			}
		})
	}()
}
func (d *sourceStrip) finish() {
	d.stop()
	if d.editingSource() == d {
		d.sourceBar.Set(nil)
		d.toolsChanged()
		d.repaint()
	}
}

func (d *sourceStrip) draftNode(v sourceState) (*stage.Node, O, error) {
	if strings.TrimSpace(v.text) == "" {
		return nil, nil, errors.New(d.T("emptyContent"))
	}
	o := store.Copy(d.base)
	o["source"] = v.text
	if v.nowrap != d.original.nowrap {
		store.Ensure(o, "style")["noWrap"] = v.nowrap
	}
	switch d.kind {
	case "equation":
		data := store.Ensure(o, "data")
		if !d.editing || v.flag != d.original.flag {
			data["display"] = v.flag
		}
		if v.language == "typst" {
			data["syntax"] = "typst"
		} else if data["syntax"] == "typst" {
			delete(data, "syntax")
		}
		if s := strings.TrimSpace(v.number); s != "" {
			data["number"] = s
		} else {
			delete(data, "number")
		}
		if v.align != d.original.align {
			store.Ensure(o, "style")["textAlign"] = v.align
		}
	case "code":
		if v.theme != d.original.theme {
			for k, value := range codeThemeStyle(v.theme) {
				store.Ensure(o, "style")[k] = value
			}
		}
		if !d.editing || d.original.language != v.language {
			o["language"] = strings.TrimSpace(v.language)
		}
		if !d.editing || d.original.lines != v.lines {
			o["codeLines"] = strings.TrimSpace(v.lines)
		}
		if !d.editing || v.flag != d.original.flag {
			store.Ensure(o, "data")["numbers"] = v.flag
		}
	case "markdown":
		if v.flag {
			o["type"] = "text"
			o["content"] = stage.EncodeText(rt.ParseMarkdown(v.text))
			delete(o, "source")
		}
	}
	x, y := float32(store.Num(o["x"], 0)), float32(store.Num(o["y"], 0))
	w, h := float32(store.Num(o["w"], 500)), float32(store.Num(o["h"], 200))
	n := stage.Node{ID: recID(o), Type: "text", Alpha: 1, Transform: [8]float32{1, 0, 0, 1, x, y}, Width: w, Height: h}
	if d.editing {
		original := d.frame.ByID(n.ID)
		if original == nil {
			return nil, nil, errors.New("CONFLICT")
		}
		n = *original
		n.Motion = nil
	}
	n.Kind = store.Str(o["type"])
	n.DraftText()
	n.Style = d.boxStyle(o)
	n.Data = store.Obj(o["data"])
	n.Language = store.Str(o["language"])
	n.CodeLines = o["codeLines"]
	n.Text = v.text
	if n.Kind == "text" {
		n.Text = store.Str(o["content"])
	}
	n.SourceText = n.Text
	rect := ui.Rect{W: n.Width, H: n.Height}
	if d.kind == "equation" {
		if d.prepared != nil {
			n.Equation = d.prepared
		} else if d.shown != nil {
			n.Equation = d.shown.Equation
		}
		if err := d.renderer.DraftEquation(&n); err != nil {
			return nil, nil, err
		}
		tw, th := d.renderer.EquationSize(&n)
		// Preserve the centre and the box of a manually sized existing formula.
		if !d.editing || n.Data["autoSize"] == true {
			vw, vh := store.Viewport(d.deck())
			rect.W = min(float32(vw)*.96, max(44, tw+22))
			rect.H = min(float32(vh)*.96, max(32, th+16))
			rect.X = (n.Width - rect.W) * .5
			rect.Y = (n.Height - rect.H) * .5
			o["x"], o["y"] = float64(x+rect.X), float64(y+rect.Y)
			o["w"], o["h"] = float64(rect.W), float64(rect.H)
			n.Data["autoSize"] = true
		}
	}
	return partNode(&n, rect), o, nil
}

func (d *sourceStrip) refreshSource() {
	d.stop()
	v := d.values()
	if v == d.last && (d.problem != nil || d.shown != nil) {
		return
	}
	d.acceptPreview(v, nil)
}
func (d *sourceStrip) acceptPreview(v sourceState, err error) {
	d.last = v
	var n *stage.Node
	var o O
	if err == nil {
		n, o, err = d.draftNode(v)
	}
	d.problem = err
	d.offset, d.length = -1, 0
	if err != nil {
		msg := err.Error()
		var issue *stage.MathError
		if errors.As(err, &issue) {
			d.offset, d.length = issue.Offset, max(1, utf8.RuneCountInString(issue.Token))
			msg = fmt.Sprintf("%s %d · %s %s", d.T("sourceAt"), issue.Offset+1, issue.Reason, issue.Token)
		}
		if d.shown != nil {
			msg += "  ·  " + d.T("sourceLast")
		}
		d.status.Set(msg)
	} else {
		d.shown, d.ready = n, o
		view := *d.frame
		view.Nodes = slices.Clone(view.Nodes)
		if d.editing {
			for i, old := range view.Nodes {
				if !old.Master && old.ID == n.ID {
					view.Nodes[i] = n
					break
				}
			}
		} else {
			view.Nodes = append(view.Nodes, n)
		}
		d.preview = &view
		d.status.Set("")
	}
	d.stamp.Set(d.stamp.Peek() + 1)
	d.repaint()
}
func (d *sourceStrip) confirm(explicit bool) error {
	if d.editingSource() != d || d.writing {
		return nil
	}
	if d.area != nil && d.area.Composing() {
		return errors.New(d.T("imeFinish"))
	}
	if (!explicit || d.editing) && d.values() == d.original {
		d.finish()
		return nil
	}
	if d.rev != d.h.doc.Read().Revision || d.scene != d.h.sceneID || d.timed && (!d.inTime() || d.clock.address != d.position || d.clock.ms != d.at) {
		return errors.New("CONFLICT")
	}
	d.refreshSource()
	if d.problem != nil {
		return d.problem
	}
	o := store.Copy(d.ready)
	if d.editing {
		for key, v := range o {
			if key != "id" && key != "type" && reflect.DeepEqual(v, d.base[key]) {
				delete(o, key)
			}
		}
	}
	d.writing = true
	defer func() { d.writing = false }()
	if d.timed {
		if err := d.applySourceAtTime(o); err != nil {
			return err
		}
	} else {
		cmd, err := d.editElement(o, d.editing)
		if err != nil {
			return err
		}
		if err = d.commands([]any{cmd}, O{"select": []string{recID(d.ready)}}); err != nil {
			return err
		}
	}
	if d.kind == "equation" {
		d.renderer.AcceptEquation(d.shown)
		src := d.last.text
		if len(src) <= 4096 {
			list := &d.sourceRecent
			if d.last.language == "typst" {
				list = &d.typstRecent
			}
			recent := slices.DeleteFunc(*list, func(s string) bool { return s == src })
			*list = append([]string{src}, recent[:min(5, len(recent))]...)
		}
	}
	d.finish()
	return nil
}

func codeThemeStyle(key string) O {
	switch key {
	case "light":
		return O{"codeTheme": key, "color": "#172544", "bg": "#f2f5fa"}
	case "dark":
		return O{"codeTheme": key, "color": "#e9eff8", "bg": "#101c2e"}
	case "plain":
		return O{"codeTheme": key, "color": "#161d25", "bg": "#ffffff"}
	}
	return nil
}

func (t *contextTarget) restoreEquationBox() error {
	n := t.frame.ByID(t.id)
	if n == nil || n.Kind != "equation" {
		return errors.New("CONFLICT")
	}
	width, height := t.renderer.EquationSize(n)
	w, h := store.Viewport(t.h.doc.Read().Doc)
	width = min(float32(w)*.96, max(44, width+22))
	height = min(float32(h)*.96, max(32, height+16))
	patch := t.localRectPatch(n, ui.Rect{X: (n.Width - width) * .5, Y: (n.Height - height) * .5, W: width, H: height})
	patch[t.field("data")] = store.With(n.Data, O{"autoSize": true})
	return t.patchAll(map[string]O{t.id: patch})
}

// An inline editor owns the displayed time. Pass only the changed leaves
// through the same controller as the inspector, keeping simultaneous edits
// to a formula and its presentation in one history entry.
func (d *sourceStrip) applySourceAtTime(o O) error {
	if o["type"] != d.base["type"] {
		return errors.New(d.T("timeConvertSource"))
	}
	id := recID(o)
	delete(o, "id")
	delete(o, "type")
	if st := store.Obj(o["style"]); st != nil {
		for key, value := range st {
			if reflect.DeepEqual(store.Obj(d.base["style"])[key], value) {
				delete(st, key)
			}
		}
		if len(st) == 0 {
			delete(o, "style")
		}
	}
	if data := store.Obj(o["data"]); len(data) == 0 && d.base["data"] == nil {
		delete(o, "data")
	}
	if len(o) == 0 {
		return nil
	}
	return d.localData(id, o)
}
