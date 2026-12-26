package main

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func moveEffect(ops []any, from, to int) []any {
	if from < 0 || to < 0 || from >= len(ops) || to >= len(ops) || from == to {
		return ops
	}
	list := slices.Clone(ops)
	entry := list[from]
	list = slices.Delete(list, from, from+1)
	list = slices.Insert(list, to, entry)
	if first := recAt(list, 0); strings.HasPrefix(store.Str(first["at"]), "<") {
		_, n := timeMode(first["at"])
		list[0] = store.With(first, O{"at": n})
	}
	return list
}

func timeMode(at any) (string, int) {
	if at == nil {
		return "atEnd", 0
	}
	if raw, ok := at.(string); ok {
		switch raw {
		case "<":
			return "afterPrev", 0
		case "<<":
			return "withPrev", 0
		}
		prefix, text, _ := strings.Cut(raw, "+=")
		n, _ := strconv.Atoi(text)
		switch prefix {
		case "<<":
			return "delayStart", n
		case "<":
			return "delayAfter", n
		default:
			return "delayEnd", n
		}
	}
	return "at", int(store.Num(at, 0))
}
func applyTiming(mode string, n int, out O) {
	switch mode {
	case "at":
		out["at"] = n
	case "afterPrev":
		out["at"] = "<"
	case "withPrev":
		out["at"] = "<<"
	case "delayStart":
		out["at"] = "<<+=" + strconv.Itoa(n)
	case "delayAfter":
		out["at"] = "<+=" + strconv.Itoa(n)
	case "delayEnd":
		out["at"] = "+=" + strconv.Itoa(n)
	default:
		delete(out, "at")
	}
}
func (d *editDialog) timingFields(raw any, first bool) func(O) error {
	initial, n := timeMode(raw)
	names := "at atEnd delayEnd"
	if !first {
		names += " withPrev afterPrev delayStart delayAfter"
	} else if !slices.Contains(strings.Fields(names), initial) {
		initial = "at"
	}
	var kind, value *inputValue
	d.pair(func() { kind = d.enum("startTime", initial, names, "") }, func() {
		showWhen(func() bool { k := kind.Get(); return k == "at" || strings.HasPrefix(k, "delay") }, func() { value = d.num("delayMs", float64(n)) })
	})
	return func(out O) error {
		mode := kind.Peek()
		val, e := d.integer(value, 0, 600000)
		if e != nil && (mode == "at" || strings.HasPrefix(mode, "delay")) {
			return e
		}
		applyTiming(mode, val, out)
		return nil
	}
}

type timeTrack struct {
	label      string
	start, end int
}

func (d *editDialog) trackList(items []timeTrack, active int, selectItem func(int), move func(int, int)) {
	const rowHeight = 34
	total := 1
	for _, item := range items {
		total = max(total, item.end)
	}
	ui.Column().Style(s.MaxHeight(192), s.Gap(0), s.Overflow(s.Scroll), s.NoShrink(true)).Children(func() {
		for i, item := range items {
			var el ui.Element
			pressed := false
			el = ui.Box().Focusable().Label(item.label).Tooltip(fmt.Sprintf("%s    %d – %d ms", item.label, item.start, item.end)).Style(s.Width(s.Fill), s.NoShrink(true), s.Height(rowHeight), s.Radius(5), s.Hover(s.Background(s.Palette.Border))).
				Draw(func(p *ui.Painter, r ui.Rect) {
					ink, track, fill := s.RGB(60, 73, 93), s.RGB(215, 224, 240), s.RGB(107, 162, 230)
					if d.Dark {
						ink, track = s.RGB(213, 219, 235), s.RGB(65, 78, 105)
					}
					if i == active {
						p.Fill(r, s.RGBA(47, 132, 227, .14), 6)
						fill = s.RGB(26, 115, 220)
					}
					w := r.W * .48
					label := []rune(item.label)
					n := max(4, int((w-23)/10))
					if len(label) > n {
						label = append(label[:n-1], '…')
					}
					d.renderer.Label(p, ui.Rect{X: r.X + 6, Y: r.Y + 5, W: w - 10, H: r.H - 9}, fmt.Sprintf("%02d  %s", i+1, string(label)), 12, 500, ink, "left")
					bar := ui.Rect{X: r.X + w, Y: r.Y + 11, W: max(6, r.W-w-60), H: 12}
					p.Fill(bar, track, 4)
					bar.X += bar.W * float32(item.start) / float32(total)
					bar.W = max(3, bar.W*float32(item.end-item.start)/float32(total))
					p.Fill(bar, fill, 4)
					d.renderer.Label(p, ui.Rect{X: r.X + r.W - 57, Y: r.Y + 7, W: 52, H: 20}, fmt.Sprintf("%d ms", item.end-item.start), 11, 500, ink, "right")
				}).OnPointer(func(e ui.PointerEvent) {
				switch e.Kind {
				case ui.PointerPress:
					pressed = e.Button == 0
				case ui.PointerCancel:
					pressed = false
				case ui.PointerRelease:
					if !pressed {
						return
					}
					pressed = false
					j := max(0, min(len(items)-1, i+int((e.Y+rowHeight*float32(len(items)))/rowHeight)-len(items)))
					if j != i {
						move(i, j)
					} else {
						selectItem(i)
					}
				}
			}).OnKey(func(e ui.KeyEvent) bool {
				switch e.Key {
				case ui.KeyEnter, ui.KeySpace:
					selectItem(i)
				case ui.KeyUp:
					move(i, max(0, i-1))
				case ui.KeyDown:
					move(i, min(len(items)-1, i+1))
				default:
					return false
				}
				return true
			})
			d.ContextMenu(el, nil, func() []desktop.Command {
				return []desktop.Command{
					{Label: d.T("motionModify"), Run: func() { selectItem(i) }},
					{Label: d.T("motionUp"), Disabled: i == 0, Run: func() { move(i, i-1) }},
					{Label: d.T("motionDown"), Disabled: i == len(items)-1, Run: func() { move(i, i+1) }},
				}
			})
			if i == active {
				el.ScrollIntoView(ui.ScrollIntoViewOptions{})
			}
		}
	})
}

func (d *editDialog) opTimeline() {
	original := store.List(d.local()["steps"])
	if len(original) == 0 {
		d.noForm("baseTimelineHelp")
		return
	}
	steps := slices.Clone(original)
	index := max(0, d.cv.Index-1)
	active := 0
	refresh := ui.NewSignal(0)
	var get func() error
	change := func(save bool, fn func()) {
		if save && get != nil {
			if err := get(); err != nil {
				d.report(err)
				return
			}
		}
		fn()
		d.report(nil)
		refresh.Set(refresh.Peek() + 1)
	}
	d.build = func() {
		ui.Dynamic(func() {
			refresh.Get()
			before := recAt(steps, index)
			opts := []desktop.Choice{}
			for i, v := range steps {
				opts = append(opts, desktop.Choice{ID: strconv.Itoa(i), Label: fmt.Sprintf("%02d  %s", i+1, componentName(store.Obj(v)))})
			}
			d.header("stopPoint")
			ui.Row().Style(centeredRow).Children(func() {
				d.Select(d.T("stopPoint"), strconv.Itoa(index), opts, func(k string) { change(true, func() { index, _ = strconv.Atoi(k); active = 0 }) }).Style(fillRest)
				d.Button(d.T("resetEdits"), false, false, func() {
					change(false, func() { steps = slices.Clone(original); index = max(0, d.cv.Index-1); active = 0; d.player.Set(nil) })
				})
			})
			title := d.field("stepTitle", store.Str(before["title"]))
			ops := store.List(before["ops"])
			var read rowReader
			if len(ops) > 0 {
				d.header("arrangeEffects")
				seq := []timeTrack{}
				total, prev := 0, 0
				for _, raw := range ops {
					op := store.Obj(raw)
					obj := store.Obj(op["element"])
					if obj == nil {
						obj = store.Definition(d.local(), store.Str(op["targetId"]))
					}
					label := d.T("camera")
					if obj != nil {
						label = d.elementTitle(obj)
					}
					anim := store.Obj(op["anim"])
					label += " · " + d.T(cmp.Or(store.Str(anim["type"]), store.Str(op["action"])))
					mode, n := timeMode(op["at"])
					offset := total + n
					switch mode {
					case "at":
						offset = n
					case "withPrev", "delayStart":
						offset = prev + n
					case "afterPrev", "delayAfter":
						if len(seq) > 0 {
							offset = seq[len(seq)-1].end + n
						}
					}
					end := offset + store.Duration(anim)
					seq = append(seq, timeTrack{label, offset, end})
					prev = offset
					total = max(total, end)
				}
				d.trackList(seq, active, func(i int) {
					change(true, func() { active = i })
					if d.err.Peek() == "" {
						d.showDraft()
					}
				}, func(i, j int) {
					change(true, func() {
						s := recAt(steps, index)
						list := moveEffect(store.List(s["ops"]), i, j)
						steps[index] = store.With(s, O{"ops": list})
						active = j
					})
				})
				d.hint(d.T("dragEffects"))
				op := recAt(ops, active)
				when := d.timingFields(op["at"], active == 0)
				anim := store.Obj(op["anim"])
				var duration, ease, scope *inputValue
				if anim != nil {
					cur := cmp.Or(store.Str(anim["ease"]), "inOutQuad")
					if op["action"] == "camera" && anim["ease"] == nil {
						cur = "outCubic"
					}
					keys := "linear inOutQuad inCubic outCubic outBounce inOutSine inOutQuart outBack inOutCubic"
					if !slices.Contains(strings.Fields(keys), cur) {
						keys += " " + cur
					}
					d.pair(func() { duration = d.num("duration", float64(store.Duration(anim))) }, func() { ease = d.enum("ease", cur, keys, "") })
				}
				if slices.Contains([]string{"update", "camera", "hide", "show"}, store.Str(op["action"])) {
					scope = d.enum("scope", store.Str(op["scope"]), "from-step step-only", "")
				}
				read = func() (O, error) {
					out := store.Copy(op)
					if err := when(out); err != nil {
						return nil, err
					}
					if duration != nil {
						n, err := d.integer(duration, 0, 600000)
						if err != nil {
							return nil, err
						}
						out["anim"] = store.With(anim, O{"duration": n, "ease": ease.Peek()})
					}
					if scope != nil && (op["scope"] != nil || scope.Peek() != "from-step") {
						out["scope"] = scope.Peek()
					}
					return out, nil
				}
			} else {
				d.hint(d.T("motionEmpty"))
			}
			get = func() error {
				out := store.With(before, O{"title": title.Peek()})
				if read != nil {
					value, err := read()
					if err != nil {
						return err
					}
					updated := slices.Clone(ops)
					updated[active] = value
					out["ops"] = updated
				}
				steps[index] = out
				return nil
			}
		})
	}
	d.transaction(func() ([]any, O, error) {
		if e := get(); e != nil {
			return nil, nil, e
		}
		return []any{d.setScene(O{"steps": steps})}, O{"step": recID(recAt(steps, index))}, nil
	})
}
