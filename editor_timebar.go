package main

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (e *nativeEditor) timeCommand(op string) {
	c := &e.clock
	if i, ok := strings.CutPrefix(op, "timeStep/"); ok {
		if !e.prepareSeek() {
			return
		}
		if err := e.h.act("seek", i); err != nil {
			e.fail(err)
			return
		}
		if !c.enabled {
			e.scheduleSeek(0, true)
		}
		return
	}
	if uid, ok := strings.CutPrefix(op, "timeOp/"); ok {
		if e.inTime() && e.prepareSeek() {
			at := c.ms
			e.revealClockAction(uid, at)
			if t := e.seq; t != nil && t.current() != nil && t.current().uid == uid {
				l := t.current()
				if l.legacy && l.start == l.end && l.start == at+t.offset && len(store.OperationValues(l.raw)) > 0 {
					t.editValues(l)
				}
			}
		}
		return
	}
	d := e.cv.Plan.At(clockIndex(e.cv)).Duration
	switch op {
	case "entryView":
		e.inspectEntry("")
	case "entryStep":
		if e.inTime() {
			e.seekMoment(e.clock.ms)
		} else {
			e.seekMoment(0)
		}
	case "timeContent":
		e.contentView()
	case "timePlay", "pauseClock":
		e.toggleClock()
	case "timeStart":
		e.seekMoment(0)
	case "timeEnd":
		e.seekMoment(d)
	case "timePrevious", "timeNext":
		dir := 1
		if op == "timePrevious" {
			dir = -1
		}
		e.seekMoment(changeTime(e.timePoints(), c.ms, dir))
	case "seqPrevFrame", "seqNextFrame":
		dir := 1
		if op == "seqPrevFrame" {
			dir = -1
		}
		e.seekMoment(frameTime(c.ms, dir, store.Num(store.Obj(e.cv.Plan.Doc["meta"])["fps"], 60)))
	case "seqFilter":
		c.filter = !c.filter
		c.signal()
	case "timeLocate":
		ids := e.selection
		if len(c.focus) > 0 {
			ids = c.focus
		}
		if len(ids) > 0 {
			preferred := c.ms
			if t := e.seq; t != nil && t.active() && len(t.selected) > 0 {
				if lane := t.lookup[t.selected[0]]; lane != nil && slices.Contains(lane.targets, ids[0]) {
					preferred = (lane.start+lane.end)/2 - t.offset
				}
			}
			e.locateInStep(ids[0], preferred)
		}
	}
}
func (e *nativeEditor) locateInStep(id string, preferred int) {
	if !e.beginClock() {
		return
	}
	if ms, ok := e.visibleMoment(id, preferred); ok {
		if e.scheduleSeek(ms, true) {
			e.choose([]string{id})
		}
	} else {
		e.showHiddenOutline(id, preferred)
	}
}
func (e *nativeEditor) rulerKey(ev ui.KeyEvent) bool {
	if ev.Mods&(ui.Ctrl|ui.Cmd|ui.Alt) != 0 {
		return false
	}
	op := ""
	switch ev.Key {
	case ui.KeyLeft:
		op = "seqPrevFrame"
		if ev.Mods&ui.Shift != 0 {
			op = "timePrevious"
		}
	case ui.KeyRight:
		op = "seqNextFrame"
		if ev.Mods&ui.Shift != 0 {
			op = "timeNext"
		}
	case ui.KeyHome:
		op = "timeStart"
	case ui.KeyEnd:
		op = "timeEnd"
	case ui.KeySpace:
		op = "timePlay"
	case ui.KeyEscape:
		if e.clock.dragging {
			e.abortSeek()
		} else if e.clock.playing {
			e.clock.pause()
		} else {
			e.plane.Focus()
		}
		return true
	default:
		return false
	}
	e.timeCommand(op)
	return true
}
func (e *nativeEditor) abortSeek() {
	c := &e.clock
	old := c.origin
	c.cancelSeek()
	if old.enabled {
		c.focus = old.focus
		e.drawMoment(old.ms)
	} else {
		e.contentView()
	}
}
func (e *nativeEditor) rulerPointer(ev ui.PointerEvent) {
	c := &e.clock
	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 || !e.beginClock() {
			return
		}
		c.origin = c.clone()
		c.dragging = true
		c.rail.Focus()
	case ui.PointerCancel:
		if c.dragging {
			e.abortSeek()
		}
		return
	case ui.PointerMove, ui.PointerRelease:
		if !c.dragging {
			return
		}
	default:
		return
	}
	end := e.cv.Plan.At(clockIndex(e.cv)).Duration
	ratio := float64(end) / float64(max(1, c.width-16))
	ms := int(math.Round(float64(ev.X-8) * ratio))
	if ev.Mods&ui.Alt == 0 {
		ms = nearestTime(e.timePoints(), ms, ratio*6)
	}
	final := ev.Kind == ui.PointerRelease
	if final {
		c.dragging = false
	}
	e.scheduleSeek(ms, final)
}
func (e *nativeEditor) paintRuler(p *ui.Painter, b ui.Rect) {
	c := &e.clock
	c.width = b.W
	if b.W <= 16 || b.H <= 8 {
		return
	}
	theme := e.cv.Theme
	muted, accent := s.Hex(theme.Muted), s.Hex(theme.Accent)
	end := e.cv.Plan.At(clockIndex(e.cv)).Duration
	p.Clip(b, 6, func() {
		if c.focused {
			p.Fill(b, seqTint(accent, 24), 5)
		}
		x, y, w := b.X+8, b.Y+b.H*.5, b.W-16
		at := func(ms int) float32 { return x + w*float32(ms)/float32(max(1, end)) }
		p.Fill(ui.Rect{X: x, Y: y - 1.5, W: w, H: 3}, seqTint(muted, 85), 1.5)
		if end > 0 {
			tick := 100
			for k := 0; float64(end)/float64(tick) > float64(w)/13; k++ {
				tick *= []int{2, 5}[k%2]
			}
			for ms := tick; ms < end; ms += tick {
				p.Fill(ui.Rect{X: at(ms) - .5, Y: y - 3, W: 1, H: 6}, seqTint(muted, 120), .5)
			}
		}
		ink := muted
		if c.enabled {
			ink = accent
			p.Fill(ui.Rect{X: x, Y: y - 1.5, W: at(c.ms) - x, H: 3}, accent, 1.5)
		}
		last := x - 5
		for _, ms := range e.timePoints() {
			u := at(ms)
			if u-last < 3 && ms != end {
				continue
			}
			last = u
			color := muted
			if c.enabled && ms <= c.ms {
				color = accent
			}
			p.Fill(ui.Rect{X: u - 1, Y: y - 5, W: 2, H: 10}, seqTint(color, 195), 1)
		}
		if c.enabled || end == 0 {
			u := at(c.ms)
			p.Fill(ui.Rect{X: u - 6, Y: y - 6, W: 12, H: 12}, ink, 6)
			p.Fill(ui.Rect{X: u - 3, Y: y - 3, W: 6, H: 6}, s.Hex(theme.Background), 3)
		}
	})
}

type timeBarKey struct {
	page, scene, step string
	index, duration   int
	ordinary          bool
	count             int
}

// A memoized shell keeps the ruler and time input mounted during live
// updates. Only the readout and controls depend on the moving cursor.
func (e *nativeEditor) timeBar() {
	c := &e.clock
	view := ui.NewMemo(func() timeBarKey {
		v := e.state.Get()
		i := clockIndex(v)
		if i == 0 || e.sort.Get() || e.h.shell.FocusMode.Get() {
			return timeBarKey{}
		}
		return timeBarKey{v.Navigator.Current, v.Navigator.Scene, v.Plan.ID(i), i, v.Plan.At(i).Duration, v.Plan.OrdinarySlide(), len(v.Plan.Steps)}
	})
	ui.Dynamic(func() {
		k := view.Get()
		if k.index <= 0 {
			return
		}
		p := e.h.prefs
		t := p.T
		h := max(30, p.Metrics().Control)
		row := ui.Row().Style(p.Chrome(), s.Height(h+6), s.NoShrink(true), s.Align(s.Center), s.Padding(3, 7), s.Gap(3), s.Overflow(s.Clip))
		tier := ui.NewMemo(func() int {
			w := row.Size().Get().Width
			if w > 0 && w < 445 {
				return 0
			}
			if w < 720 {
				return 1
			}
			if w < 890 {
				return 2
			}
			return 3
		})
		row.Children(func() {
			run := e.timeCommand
			mode := ui.NewMemo(func() [4]bool {
				c.changed.Get()
				return [4]bool{c.enabled, c.playing, c.filter, len(c.focus) > 0 && len(e.selection) == 0}
			})
			stamp := ui.NewMemo(func() uint64 { return e.state.Get().Revision })
			// Rebuild the menu once at a boundary, never on every playback frame.
			marker := ui.NewMemo(func() int {
				c.changed.Get()
				if !c.enabled || c.playing || c.dragging || e.cv == nil || e.cv.Index == 0 {
					return -1
				}
				if _, ok := slices.BinarySearch(e.timePoints(), c.ms); ok {
					return c.ms
				}
				return -1
			})
			ui.Dynamic(func() {
				mode.Get()
				level := tier.Get()
				label := t("timeContentLabel")
				if c.enabled {
					label = t("timeMode")
				}
				if c.playing {
					label = t("timePlay")
				}
				if e.previewing.Get() {
					label = t("preview")
				}
				if k.duration == 0 {
					label = t("timeInstant")
				}
				cmd := func(icon, key string) { p.ToolIcon(icon, t(key), false, false, func() { run(key) }) }
				var items []desktop.Choice
				if k.ordinary {
					items = append(items, desktop.Choice{ID: "entryView", Label: t("entryView")}, desktop.Choice{ID: "entryStep", Label: t("entryStep"), Selected: c.enabled})
				}
				if k.ordinary && k.count > 1 {
					var cues []desktop.Choice
					for j := 1; j <= k.count; j++ {
						cues = append(cues, desktop.Choice{ID: "timeStep/" + strconv.Itoa(j), Label: fmt.Sprintf("%s %d", t("step"), j), Selected: k.index == j})
					}
					items = append(items, desktop.Choice{Label: t("step"), Children: cues})
				}
				if ms := marker.Get(); ms >= 0 {
					stamp.Get()
					if ops := e.clockChoices(ms); len(ops) > 0 {
						items = append(items, desktop.Choice{Label: fmt.Sprintf("%s · %d", t("timeChanges"), len(ops)), Children: ops})
					}
				}
				for _, key := range []string{"timeStart", "timePrevious", "seqPrevFrame", "seqNextFrame", "timeNext", "timeEnd", "seqFilter", "timeLocate", "timeContent"} {
					if k.duration == 0 && !slices.Contains([]string{"timeStart", "timeContent", "timeLocate"}, key) {
						continue
					}
					items = append(items, desktop.Choice{Label: t(key), ID: key, Selected: key == "seqFilter" && c.filter})
				}
				if level > 1 {
					label = fmt.Sprintf("%s %d · %s", t("step"), k.index, label)
				}
				button := p.ToolDropdown(label, items, run).Tooltip(t("timeHelp"))
				w := float32(99)
				if level > 1 {
					w = 143
				}
				if p.Locale() == "en" {
					w += 30
				}
				button.Style(s.Width(s.Length(w)))
				if k.duration == 0 {
					p.ToolKey(t("timeStart"), c.enabled, func() { run("timeStart") })
					return
				}
				if level == 3 {
					cmd("seqFirst", "timeStart")
				}
				if level >= 2 {
					cmd("timePrevious", "timePrevious")
					cmd("timeBack", "seqPrevFrame")
				}
				if c.playing {
					cmd("seqPause", "pauseClock")
				} else {
					cmd("preview", "timePlay")
				}
				if level >= 2 {
					cmd("timeForward", "seqNextFrame")
					cmd("timeNext", "timeNext")
				}
				if level == 3 {
					cmd("seqLast", "timeEnd")
				}
			})
			c.rail = ui.Box().Style(fillRest, s.Height(h), s.MinWidth(24), s.Cursor(s.CursorPointer)).Focusable().FocusRing(false).Label(t("timeRuler")).Draw(e.paintRuler).OnFocus(func(v bool) {
				c.focused = v
				if c.rail.Valid() {
					c.rail.Repaint()
				}
			}).OnPointer(e.rulerPointer).OnKey(e.rulerKey).Tooltip(t("timeHelp"))
			c.input = ui.NewSignal(clockText(c.ms))
			c.typing = false
			input := p.Field(t("timeSeconds"), c.input)
			c.field = input
			input.Style(s.Width(76), s.Height(h), s.Padding(3, 6), s.NoShrink(true)).Tooltip(t("timeInput"))
			submit := func() bool {
				if input != c.field || input.Composing() {
					return false
				}
				ms, ok := readMilliseconds(c.input.Peek(), k.duration)
				if !ok {
					e.notify(t("timeInvalid"))
					return false
				}
				if !e.seekMoment(ms) {
					return false
				}
				c.input.Set(clockText(ms))
				return true
			}
			input.OnFocus(func(on bool) {
				if input != c.field {
					return
				}
				if on {
					c.pause()
					c.typing = true
					return
				}
				if c.typing && (input.Composing() || c.input.Peek() != clockText(c.ms)) && !submit() {
					if e.ctx != nil {
						e.ctx.Post(func() {
							if c.typing && input == c.field {
								input.Focus()
							}
						})
					}
					return
				}
				c.typing = false
				c.input.Set(clockText(c.ms))
			})
			input.OnSubmit(func() {
				if submit() {
					c.rail.Focus()
				}
			})
			input.OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEscape && !input.Composing() {
					c.input.Set(clockText(c.ms))
					c.rail.Focus()
					return true
				}
				return false
			})
			ui.Dynamic(func() {
				level := tier.Get()
				if level > 0 {
					ui.Text("/ "+clockText(k.duration)+" s").Style(s.FontSize(12), s.SingleLine(true), s.NoShrink(true), s.TextColor(s.Palette.TextMuted))
				}
				mode.Get()
				if level >= 2 {
					p.ToolIcon("timeContent", t("timeContent"), false, !c.enabled, e.contentView)
				}
				if level >= 2 || level == 1 && mode.Get()[3] {
					p.ToolIcon("seqFit", t("timeLocate"), false, !mode.Get()[3], func() { run("timeLocate") })
				}
			})
		})
	})
}

func (e *nativeEditor) clockChoices(ms int) []desktop.Choice {
	e.timePoints()
	m := e.clock.events
	start, ok := slices.BinarySearchFunc(m.all, ms, func(a clockMark, b int) int { return a.ms - b })
	if !ok {
		return nil
	}
	var out []desktop.Choice
	seen := map[string]bool{}
	for _, event := range m.all[start:] {
		if event.ms != ms {
			break
		}
		if seen[event.op] || len(event.op) < 2 || m.filter && len(m.focus) > 0 && !slices.Contains(m.focus, event.object) {
			continue
		}
		seen[event.op] = true
		lane := &seqLane{kind: event.kind, legacy: event.op[0] == 'o'}
		name := lane.visualName(e.seq)
		if name == "" {
			name = event.kind
		}
		if event.object != "" {
			name += " · " + event.object
		}
		label := fmt.Sprintf("%d   %s · %s", len(out)+1, name, event.op[1:])
		out = append(out, desktop.Choice{ID: "timeOp/" + event.op, Label: label})
	}
	return out
}
