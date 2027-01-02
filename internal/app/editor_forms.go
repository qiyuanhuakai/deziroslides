package app

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// A form describes one transaction. Preview evaluates the same commands on
// an isolated snapshot. Only Apply can modify the live store.
type editDraft func() ([]any, O, error)
type inputValue = ui.Signal[string]

func (d *editDialog) transaction(makeDraft editDraft) {
	d.draft = makeDraft
	d.apply = func() error {
		commands, args, err := makeDraft()
		if err != nil {
			return err
		}
		if len(commands) == 0 && args["focus_scene"] == nil && args["focus"] == nil {
			return nil
		}
		return d.commands(commands, args)
	}
}
func (d *editDialog) single(makeCommand func() (O, error)) {
	d.transaction(func() ([]any, O, error) { c, err := makeCommand(); return []any{c}, nil, err })
}
func (d *editDialog) deck() O        { return d.h.doc.Read().Doc }
func (d *editDialog) local() O       { return store.Find(d.deck(), "scenes", d.scene) }
func (d *editDialog) slide() O       { return store.Find(d.deck(), "slides", d.page) }
func (d *editDialog) extra() O       { return store.Obj(d.request["extra"]) }
func (d *editDialog) currentStep() O { return recAt(store.List(d.local()["steps"]), d.cv.Index-1) }
func recAt(rows []any, i int) O {
	if i >= 0 && i < len(rows) {
		return store.Obj(rows[i])
	}
	return nil
}
func recID(row O) string { return store.Str(row["id"]) }
func lookup(rows []any, id string) O {
	for _, v := range rows {
		if e := store.Obj(v); recID(e) == id {
			return e
		}
	}
	return nil
}
func vals(rows []any) []string {
	var out []string
	for _, v := range rows {
		if str := store.Str(v); str != "" {
			out = append(out, str)
		}
	}
	return out
}
func stringsOf(raw string) []string {
	return strings.FieldsFunc(raw, func(r rune) bool { return strings.ContainsRune(",，;； \n\t", r) })
}
func normalizeData[T any](a any) (v T) {
	b, _ := json.Marshal(a)
	_ = json.Unmarshal(b, &v)
	return
}
func indentJSON(item any) string { b, _ := json.MarshalIndent(item, "", "  "); return string(b) }
func numStr(n float64) string    { return strconv.FormatFloat(n, 'f', -1, 64) }
func valText(v any) string {
	if v == nil {
		return ""
	}
	if n, ok := v.(float64); ok {
		return numStr(n)
	}
	return fmt.Sprint(v)
}
func numberField(field *inputValue, minN, maxN float64) (float64, error) {
	n, err := strconv.ParseFloat(strings.TrimSpace(field.Peek()), 64)
	if err != nil || math.IsNaN(n) || math.IsInf(n, 0) || n < minN || n > maxN {
		return 0, fmt.Errorf("INVALID_NUMBER · %s … %s", numStr(minN), numStr(maxN))
	}
	return n, nil
}
func (d *editDialog) integer(field *inputValue, lo, hi int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(field.Peek()))
	if err != nil || n < lo || n > hi {
		return 0, fmt.Errorf("%s · %d … %d", d.T("invalid"), lo, hi)
	}
	return n, nil
}
func (d *editDialog) num(key string, n float64) *inputValue { return d.field(key, numStr(n)) }
func (d *editDialog) pair(f, g func()) {
	ui.Row().Style(s.Gap(12), s.Align(s.Start), s.NoShrink(true)).Children(func() {
		for _, child := range []func(){f, g} {
			ui.Column().Style(fillRest, s.Gap(6), s.Align(s.Stretch)).Children(child)
		}
	})
}
func (d *editDialog) jsonArea(key string, data any, h float32) *inputValue {
	return d.area(key, indentJSON(data), h, true)
}
func (d *editDialog) listSelect(key, cur string, rows []any, add string) *inputValue {
	var options []desktop.Choice
	if add != "" {
		options = append(options, desktop.Choice{Label: d.T(add)})
	}
	for _, v := range rows {
		item := store.Obj(v)
		id := recID(item)
		if id == "" {
			continue
		}
		label := cmp.Or(store.Str(item["title"]), store.Str(item["name"]), store.Str(item["label"]), store.Str(item["caption"]), shortLabel(item), id)
		options = append(options, desktop.Choice{ID: id, Label: label})
	}
	if add == "" && cur == "" && len(options) > 0 {
		cur = options[0].ID
	}
	return d.pick(key, cur, options)
}
func (d *editDialog) selectEnum(label, value, dict string) *inputValue {
	options := []desktop.Choice{}
	for _, v := range strings.Fields(dict) {
		k, name, ok := strings.Cut(v, "=")
		if !ok {
			name = k
		}
		options = append(options, desktop.Choice{ID: k, Label: d.T(name)})
	}
	return d.pick(label, value, options)
}
func (d *editDialog) setOf(rows []any, selected []string, label func(O) string) func() []string {
	index := map[string]bool{}
	for _, id := range selected {
		index[id] = true
	}
	for _, raw := range rows {
		item := store.Obj(raw)
		id := recID(item)
		d.Toggle(label(item), index[id], func(v bool) { index[id] = v })
	}
	return func() []string {
		out := []string{}
		for _, raw := range rows {
			id := recID(store.Obj(raw))
			if index[id] {
				out = append(out, id)
			}
		}
		return out
	}
}
func (d *editDialog) objectChoices() []any {
	var result []any
	for _, v := range store.Definitions(d.local()) {
		if recID(v) != "" {
			result = append(result, v)
		}
	}
	return result
}
func (d *editDialog) targetID() string {
	if x := store.Str(d.request["target"]); x != "" {
		return x
	}
	if len(d.selection) > 0 {
		return d.selection[0]
	}
	return ""
}
func (d *editDialog) targetChoice(label string, allowNone bool) *inputValue {
	opt := ""
	if allowNone {
		opt = "none"
	}
	return d.listSelect(label, d.targetID(), d.objectChoices(), opt)
}
func (d *editDialog) requireSelection(n int) bool {
	if len(d.selection) >= n {
		return true
	}
	d.build = func() { d.hint(fmt.Sprintf(d.T("needNSelections"), n)) }
	return false
}
func (d *editDialog) confirmation(detail string, run func() error) {
	d.build = func() { d.hint(detail) }
	d.apply = run
}
func upsert(collection string, record O) O {
	return O{"type": "upsert_record", "collection": collection, "record": record}
}
func patchObject(scene, id string, patch O) O {
	return O{"type": "update_content", "scene_id": scene, "element_id": id, "patch": patch}
}
func (d *editDialog) setScene(patch O) O {
	return O{"type": "set_scene", "scene_id": d.scene, "patch": patch}
}
func (d *editDialog) editElement(o O, edit bool) (O, error) {
	id := recID(o)
	step := d.currentStep()
	patch := store.Copy(o)
	delete(patch, "id")
	if edit && (d.sourceTime != nil || d.inTime()) {
		return d.elementAtTime(id, patch)
	}
	created := false
	ops := store.List(step["ops"])
	for _, v := range ops {
		op := store.Obj(v)
		if recID(store.Obj(op["element"])) == id {
			created = true
		}
	}
	scope := d.h.scope
	if step == nil || scope == "global" || edit && created && scope == "from-step" {
		if edit {
			return patchObject(d.scene, id, patch), nil
		}
		return O{"type": "create_base_element", "scene_id": d.scene, "element": o}, nil
	}
	if !edit && scope == "step-only" {
		return nil, errors.New(d.T("tempCreate"))
	}
	op := O{"op_id": store.Unique("op"), "action": "create", "element": o, "anim": O{"type": "fade"}}
	if edit {
		delete(patch, "type")
		delete(patch, "role")
		for i := len(ops) - 1; i >= 0; i-- {
			old := store.Obj(ops[i])
			if old["targetId"] == id && old["action"] == "update" && cmp.Or(store.Str(old["scope"]), "from-step") == scope {
				return O{"type": "update_op", "scene_id": d.scene, "step_id": recID(step), "op_id": old["op_id"], "patch": O{"set": store.With(store.Obj(old["set"]), patch)}}, nil
			}
		}
		op = O{"op_id": op["op_id"], "action": "update", "targetId": id, "scope": scope, "set": patch, "anim": O{"type": "morph", "duration": 260}}
	}
	return O{"type": "insert_op", "scene_id": d.scene, "step_id": recID(step), "after_op_id": recAt(ops, len(ops)-1)["op_id"], "op": op}, nil
}

func (d *editDialog) showDraft() {
	if d.fieldDraft != nil {
		d.timedPreview()
		return
	}
	if d.draft == nil {
		return
	}
	commands, args, err := d.draft()
	if err != nil {
		d.report(err)
		return
	}
	r := d.h.doc.Read()
	if r.Revision != d.rev {
		d.report(errors.New("CONFLICT"))
		return
	}
	commands = normalizeData[[]any](commands)
	scene := cmp.Or(store.Str(args["previewScene"]), store.Str(args["focus_scene"]), d.scene)
	if focus := store.Str(args["focus"]); focus != "" && scene == d.scene {
		if page, ok := r.Book.Page(focus); ok {
			scene = page.SceneID()
		} else {
			for _, raw := range commands {
				cmd := store.Obj(raw)
				if recID(store.Obj(cmd["slide"])) == focus {
					scene = cmp.Or(recID(store.Obj(cmd["scene"])), scene)
				}
			}
		}
	}
	index := d.cv.Index
	player := d.player
	targetPage := d.page
	ms := math.Inf(1)
	var previewOptions O
	if d.sourceTime != nil && (args["previewAtSource"] == true || slices.ContainsFunc(commands, func(raw any) bool { o := store.Obj(raw); return o["type"] == "update_content" && store.Has(o, "at_ms") })) {
		ms = float64(d.sourceTime.ms)
		previewOptions = d.editOptions(index, O{})
	}
	var playback *draftPlayback
	var bitmap preparedPreview
	d.async(func() error {
		var plan *store.Plan
		var err error
		if from := store.Str(args["previewFrom"]); from != "" && player != nil {
			candidate, e := store.PreviewBook(r.Plan, commands)
			if e != nil {
				return e
			}
			a, ok := candidate.Book.Page(from)
			b, ok2 := candidate.Book.Page(targetPage)
			if !ok || !ok2 {
				return errors.New("NOT_FOUND")
			}
			plan, e = candidate.ForPages([]store.Page{a, b}).Playback(false)
			if e != nil {
				return e
			}
			playback = &draftPlayback{plan, max(0, plan.Locate(targetPage, 0))}
			return nil
		}
		if len(commands) > 0 {
			plan, err = store.PreviewCommands(r.Plan, scene, commands)
		} else {
			plan, err = r.InspectScene(scene)
		}
		if err != nil {
			return err
		}
		if store.Has(args, "previewStep") {
			index = plan.Index(store.Str(args["previewStep"]))
		} else if store.Has(args, "step") {
			index = plan.Index(store.Str(args["step"]))
		}
		if player != nil {
			if match := store.Str(args["previewAction"]); match != "" {
				for i, s := range plan.Steps {
					for _, m := range s.Motion {
						if m.Spec["id"] == match {
							index = i + 1
						}
					}
				}
			}
			playback = &draftPlayback{plan, max(0, min(index, len(plan.Steps)))}
			return nil
		}
		bitmap, err = prepareDraft(plan, max(0, min(index, len(plan.Steps))), ms, previewOptions)
		return err
	}, func() {
		if player != nil {
			player.Set(playback)
		} else {
			d.previewImage.Set(bitmap.bitmap())
		}
	})
}
func prepareDraft(plan *store.Plan, index int, ms float64, opts O) (preparedPreview, error) {
	ev, err := stage.NewEvaluator(plan)
	if err != nil {
		return nil, err
	}
	f, err := ev.Sample(index, ms, opts)
	if err != nil {
		return nil, err
	}
	_, renderer := stage.Select(plan, "stageNative")
	if err := renderer.CheckPreview(f, 900, 540); err != nil {
		renderer.Release()
		return nil, fmt.Errorf("%s · %s · %s", err.Code, err.ID, err.Detail)
	}
	k := min(900/f.Width, 540/f.Height)
	return stagePreview(func() *ui.Bitmap {
		defer renderer.Release()
		return ui.NewBitmap(renderer.Render(&stage.Delta{Frame: *f}, max(1, int(k*f.Width)), max(1, int(k*f.Height))))
	}), nil
}
func showBitmap(bitmap *ui.Bitmap, height float32) {
	ui.Box().Style(s.Height(s.Length(height)), s.NoShrink(true), s.Width(s.Fill), s.Overflow(s.Clip), s.Radius(7), s.Background(s.RGB(29, 34, 43))).Draw(func(p *ui.Painter, r ui.Rect) { p.Image(bitmap, r, ui.Contain) })
}

// Keep hexadecimal input for precise data work and give the same swatch
// and picker as the inspector. Opening it never changes the draft.
func (d *editDialog) draftColor(key, current, fallback string) *inputValue {
	return d.colorParameter(d.T(key), current, fallback)
}
func (d *editDialog) colorParameter(label, current, fallback string) *inputValue {
	return d.colorInput(label, ui.NewSignal(current), fallback)
}
func (d *editDialog) colorInput(label string, v *inputValue, fallback string) *inputValue {
	ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Bold))
	ui.Row().Style(centeredRow).Children(func() {
		open := ui.NewSignal(false)
		swatch := d.Button("", false, false, func() { open.Set(true) }).Label(label).Tooltip(label).Style(s.Width(34), s.Height(32), s.Padding(0), s.Align(s.Center), s.Justify(s.Center))
		swatch.Children(func() {
			ui.Dynamic(func() {
				ink, err := s.ParseHex(strings.TrimSpace(v.Get()))
				if err != nil {
					ink, _ = s.ParseHex(fallback)
				}
				ui.Box().PassThrough(true).Style(s.Width(23), s.Height(21), s.Radius(4), s.Background(ink))
			})
		})
		ui.Popover(swatch, open, func(panel ui.Element) {
			panel.Style(s.Padding(10), s.Width(265), s.Gap(8), s.Align(s.Stretch))
			ink, err := s.ParseHex(strings.TrimSpace(v.Peek()))
			if err != nil {
				ink, _ = s.ParseHex(fallback)
			}
			picked := ui.NewSignal(ink)
			ui.ColorPicker(picked).Label(label)
			d.Button(d.T("apply"), true, false, func() {
				ink := picked.Peek()
				ink.A = 255
				v.Set(strings.ToUpper(hexColorTool(ink)))
				open.Set(false)
			})
		})
		d.Field(label, v).Style(fillRest)
	})
	return v
}
