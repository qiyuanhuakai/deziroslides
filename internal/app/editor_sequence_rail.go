package app

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"math"
	"slices"
	"strconv"
	"strings"
)

const rulerH, seqRowH float32 = 26, 27

func (t *motionTimeline) lead() float32 { return min(251, max(144, t.width*.32)) }
func (t *motionTimeline) advance() float32 {
	return max(1, t.width-t.lead()-22) * t.zoom / float32(max(1, t.limit))
}
func (t *motionTimeline) pos(ms int) float32 {
	return t.lead() + 9 + float32(ms-t.offset)*t.advance() - t.scroll
}
func (t *motionTimeline) at(x float32) int {
	return int(math.Round(float64((x-t.lead()-9+t.scroll)/t.advance()))) + t.offset
}
func (t *motionTimeline) fit(factor float32) {
	center := t.head + t.offset
	if factor == 0 {
		t.zoom = 1
		t.scroll = 0
	} else {
		before := t.pos(center)
		t.zoom = max(1, min(256, t.zoom*factor))
		t.scroll += t.pos(center) - before
	}
	t.clamp()
	t.paintRail()
}
func (t *motionTimeline) clamp() {
	t.scroll = min(max(0, t.scroll), max(0, (t.width-t.lead()-22)*(t.zoom-1)))
	t.top = min(max(0, t.top), max(0, len(t.rows)-max(1, int((t.height-rulerH)/seqRowH))))
}
func (t *motionTimeline) choices(list string) []desktop.Choice {
	var res []desktop.Choice
	for _, k := range strings.Fields(list) {
		res = append(res, desktop.Choice{ID: k, Label: t.msg(k), Selected: k == t.playRange || k == t.mode || k == "seqLoop" && t.loop || k == "seqAuto" && t.auto || k == "seqOnion" && t.onion})
	}
	return res
}
func (t *motionTimeline) stepMenu() []desktop.Choice {
	var items []desktop.Choice
	for i := 0; i <= len(t.cv.Plan.Steps); i++ {
		row := recAt(store.List(t.cv.Plan.Doc["steps"]), i-1)
		name := store.Str(row["title"])
		if i == 0 {
			name = t.msg("seqBase")
		}
		linked := false
		for _, list := range []string{"ops", "x-motion"} {
			for _, src := range store.List(row[list]) {
				a := store.Obj(src)
				if slices.Contains(t.selection, store.Str(a["targetId"])) || slices.Contains(t.selection, recID(store.Obj(a["element"]))) {
					linked = true
					break
				}
				for _, v := range store.List(a["targets"]) {
					if slices.Contains(t.selection, store.Str(v)) {
						linked = true
						break
					}
				}
			}
		}
		if linked {
			name = "◆  " + name
		}
		if store.Has(row, "x-joinNext") {
			name += "  +"
		}
		items = append(items, desktop.Choice{ID: "goto=" + strconv.Itoa(i), Label: fmt.Sprintf("%02d   %s", i, name), Selected: t.idx == i})
	}
	return items
}
func (t *motionTimeline) draw() {
	if t.lookup == nil && t.cv != nil {
		t.readLanes()
		t.rowsForSelection()
	}
	p := t.h.prefs
	// Keep the pointer owner stable while changing selection and controls.
	ui.Column().Style(p.Chrome(), s.Height(248), s.MaxHeight(s.Percent(43)), s.NoShrink(true), s.Align(s.Stretch), s.Padding(3, 7), s.Gap(3), s.Overflow(s.Clip)).Children(func() {
		ui.Dynamic(func() {
			t.change.Get()
			if t.isNextPose() {
				t.poseRailTools()
				return
			}
			if t.pose != nil {
				ui.Row().Style(centeredRow, s.NoShrink(true)).Children(func() {
					p.ToolKey(t.msg("seqPoseMode"), true, func() { t.warn("seqCaptureHint") })
					p.ToolKey(t.msg("seqPoseApply"), true, func() { t.run("seqEnd") })
					p.ToolKey(t.msg("cancel")+"  Esc", false, t.leave)
					ui.Text(t.readout.Get).Style(s.SingleLine(true), s.FontSize(12))
				})
				ui.Row().Style(centeredRow, s.NoShrink(true), s.Height(30)).Children(func() {
					ui.Text(t.notice.Get).Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(12)).Tooltip(t.notice.Get)
				})
				return
			}
			ui.Row().Style(centeredRow, s.Overflow(s.ScrollX), s.NoShrink(true)).Children(func() {
				icon := "collapseTimeline"
				if t.h.shell.TimelineTop.Get() {
					icon = "expandTimeline"
				}
				p.ToolIcon(icon, t.msg("collapseTimeline"), false, false, func() { t.leave(); t.h.shell.CollapseMotion() })
				mode := t.mode
				if t.playIndex != 0 {
					mode = "preview"
				}
				p.ToolKey(t.msg(mode), mode != "seqObject", func() {
					if t.playIndex != 0 {
						t.stopPlayback()
					} else {
						t.leave()
					}
				}).Tooltip(t.msg("seqReturn"))
				p.ToolIcon("prev", t.msg("prev"), false, t.idx <= 0, func() { t.seek(t.idx - 1) })
				p.ToolMenu(fmt.Sprintf("%s %d/%d", t.msg("step"), t.idx, len(t.cv.Plan.Steps)), t.stepMenu(), t.run)
				p.ToolIcon("next", t.msg("next"), false, t.idx >= len(t.cv.Plan.Steps), func() { t.seek(t.idx + 1) })
				p.ToolMenu(t.msg("seqStops"), t.stopChoices(), t.run)
				p.ToolIcon("seqPlayBack", t.msg("seqBack"), false, t.source == 0, func() { t.toggle(-1) })
				if t.playing {
					p.ToolIcon("seqPause", t.msg("pause"), true, false, func() { t.toggle(1) })
				} else {
					p.ToolIcon("preview", t.msg("preview"), false, t.source == 0 && !t.interactive(), func() { t.toggle(1) })
				}
				p.ToolIcon("seqStop", t.msg("seqStop"), false, false, t.stopPlayback)
				ui.Text(t.readout.Get).Style(s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Bold), s.MinWidth(87), s.NoShrink(true))
				opts := t.choices("seqStep seqSelected seqAcross seqLoop seqRegion seqIn seqOut seqPrevFrame seqNextFrame")
				for _, v := range []string{"0.25", "0.5", "1", "1.5", "2"} {
					opts = append(opts, desktop.Choice{ID: "speed=" + v, Label: v + "×", Selected: fmt.Sprint(t.speed) == v})
				}
				p.ToolMenu(fmt.Sprintf("%g×", t.speed), opts, t.run)
				ui.Box().Style(fillRest)
				p.ToolIcon("seqFilter", t.msg("seqFilter"), t.filter, false, func() { t.run("seqFilter") })
				p.ToolIcon("zoomOut", t.msg("zoomOut"), false, false, func() { t.fit(.7) })
				p.ToolIcon("seqFit", t.msg("seqFit"), false, false, func() { t.fit(0) })
				p.ToolIcon("zoomIn", t.msg("zoomIn"), false, false, func() { t.fit(1.45) })
			})
			ui.Row().Style(centeredRow, s.Overflow(s.ScrollX), s.NoShrink(true)).Children(func() {
				if t.playIndex != 0 && t.interactive() {
					t.trialTools()
					return
				}
				p.ToolAction("addMotion", t.msg("addMotion"), false, func() { t.openEffectPicker(false) })
				if l := t.current(); l != nil {
					if !l.legacy {
						p.ToolAction("replaceText", t.msg("seqReplace"), t.locked(l), func() { t.openEffectPicker(true) })
					}
					label := l.visualName(t)
					if len(t.selected) > 1 {
						label = fmt.Sprintf("%d ×", len(t.selected))
					}
					p.ToolMenu(label, t.laneChoices(l), t.run)
					mode, n := timeMode(l.timing())
					at := t.msg(mode)
					if mode == "at" {
						at = fmt.Sprintf("%d ms", l.start)
					} else if n > 0 {
						at += fmt.Sprintf(" +%d", n)
					}
					p.ToolMenu(at, t.choices("withPrev afterPrev atEnd seqAbsolute seqTiming seqClick"), t.run).Tooltip(fmt.Sprintf("%s   %d – %d ms", t.msg("seqReal"), l.start, l.end))
					p.ToolValue(fmt.Sprintf("%d ms", l.end-l.start), func() { t.run("seqTiming") }).Tooltip(t.msg("duration"))
					if !l.legacy {
						p.ToolMenu(t.msg("seqActionEdit"), t.specific(l), t.run)
					}
				}
				p.ToolIcon("seqKey", t.msg("seqKey"), t.auto, false, func() { t.run("seqKey") })
				p.ToolKey(t.msg("seqAuto"), t.auto, func() { t.run("seqAuto") })
				p.ToolMenu(t.msg("more"), t.choices("seqAuto seqOnion seqPaste seqRecord seqEnd seqPrevious motionBrush motionAdvanced timeEditor"), t.run)
				ui.Dynamic(func() {
					if text := t.notice.Get(); text != "" {
						ui.Text(text).Style(s.SingleLine(true), s.FontSize(12), s.FontWeight(s.Bold), s.MaxWidth(380), s.TextColor(s.Hex(t.cv.Theme.Text))).Tooltip(text)
					}
				})
			})
		})
		// The draft is a proposed new step, apart from the current timeline.
		// Keep the original pointer owner stable across normal frame changes.
		drafting := ui.NewMemo(func() bool { t.change.Get(); return t.isNextPose() })
		ui.Dynamic(func() {
			if drafting.Get() {
				t.poseRail()
				return
			}
			t.body = ui.Box().Style(fillRest, s.Width(s.Fill)).Focusable().Label(t.msg("timeline")).Draw(t.paint).OnKey(t.key).OnScroll(t.scrollEvent).OnPointer(t.pointer)
		})
	})
}
func (t *motionTimeline) scrollEvent(ev ui.ScrollEvent) bool {
	if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
		if ev.DY < 0 {
			t.fit(1.25)
		} else {
			t.fit(.8)
		}
	} else if ev.Mods&ui.Shift != 0 || ev.DX != 0 {
		t.scroll += ev.DX + ev.DY
	} else if ev.DY != 0 {
		t.top += int(math.Copysign(2, float64(ev.DY)))
	}
	t.clamp()
	t.paintRail()
	return true
}
func (t *motionTimeline) display(l *seqLane) seqTime {
	if d := t.drag; d != nil {
		if a, ok := d.times[l.uid]; ok {
			return a
		}
	}
	return seqTime{l.start, l.end}
}
func seqTint(c s.Color, a uint8) s.Color { c.A = a; return c }
func (t *motionTimeline) paint(p *ui.Painter, b ui.Rect) {
	t.width, t.height = b.W, b.H
	t.clamp()
	theme := t.cv.Theme
	ink, muted, accent, line := s.Hex(theme.Text), s.Hex(theme.Muted), s.Hex(theme.Accent), s.Hex(theme.Border)
	face := s.Hex(theme.Background)
	lead := t.lead()
	label := func(x, y, w, h float32, txt string, weight float32, col s.Color) {
		if w <= 5 {
			return
		}
		box := ui.Rect{X: b.X + x, Y: b.Y + y, W: w, H: h}
		p.Clip(box, 0, func() { t.renderer.Label(p, box, txt, 12, weight, col, "left") })
	}
	rect := func(x, y, w, h float32) ui.Rect { return ui.Rect{X: b.X + x, Y: b.Y + y, W: w, H: h} }
	pos := func(ms int) float32 { return b.X + t.pos(ms) }
	p.Clip(b, 5, func() {
		p.Fill(b, face, 4)
		p.Fill(rect(0, 0, b.W, rulerH), seqTint(line, 55), 0)
		label(8, 0, lead-14, rulerH, fmt.Sprintf("%s  ·  %d ms", t.msg("timeline"), t.duration), 620, ink)
		if len(t.rows) == 0 {
			label(12, rulerH+8, b.W-24, 32, t.msg("seqEmpty"), 480, muted)
		}
		p.Clip(rect(lead, 0, max(0, b.W-lead), b.H), 0, func() {
			ideal := max(1., float64(75/t.advance()))
			unit := math.Pow(10, math.Floor(math.Log10(ideal)))
			tick := max(1, int(math.Ceil(ideal/unit)*unit))
			first := max(0, (t.at(lead)-t.offset)/tick*tick)
			for ms := first; ms <= t.duration; ms += tick {
				x := pos(ms + t.offset)
				if x > b.X+b.W {
					break
				}
				p.Line(x, b.Y+rulerH-6, x, b.Y+b.H, 1, seqTint(line, 144))
				num := fmt.Sprint(ms)
				lx := x - b.X + 3
				if w := float32(8*len(num) + 3); lx+w > b.W {
					lx = x - b.X - w
				}
				if lx >= lead {
					label(lx, 0, 74, rulerH-3, num, 480, muted)
				}
			}
			if t.auto {
				x := pos(min(t.recordFrom, t.head+t.offset))
				stop := pos(t.head + t.offset)
				p.Fill(ui.Rect{X: x, Y: b.Y, W: max(2, stop-x), H: 3}, s.Hex("#f25551"), 1)
			}
			if t.playRange == "seqRegion" && t.loopB > t.loopA {
				p.Fill(rect(t.pos(t.offset+t.loopA), 0, float32(t.loopB-t.loopA)*t.advance(), b.H), seqTint(accent, 30), 0)
			}
			for _, ms := range []int{0, t.duration} {
				x := pos(t.offset + ms)
				p.Line(x, b.Y+rulerH-5, x, b.Y+b.H, 1.4, muted)
			}
		})
		for n := t.top; n < len(t.rows); n++ {
			item := t.rows[n]
			y := rulerH + seqRowH*float32(n-t.top)
			if y >= b.H {
				break
			}
			l := item.lane
			if l == nil {
				color := seqTint(line, 55)
				if slices.Contains(t.selection, item.owner) {
					color = seqTint(accent, 35)
				}
				p.Fill(rect(0, y, b.W, seqRowH), color, 0)
				x, y0 := b.X+13, b.Y+y+seqRowH/2
				if t.fold[item.owner] {
					drawSegment(p, x-2, y0-4, x+2, y0, 1.6, ink)
					drawSegment(p, x+2, y0, x-2, y0+4, 1.6, ink)
				} else {
					drawSegment(p, x-4, y0-2, x, y0+2, 1.6, ink)
					drawSegment(p, x, y0+2, x+4, y0-2, 1.6, ink)
				}
				label(27, y, lead-60, seqRowH, t.label(item.owner), 640, ink)
				label(lead-25, y, 25, seqRowH, strconv.Itoa(len(item.children)), 500, muted)
				for _, child := range item.children {
					a := t.display(child)
					x1, x2 := max(lead, t.pos(a.start)), min(b.W, t.pos(a.end))
					if x2 > x1 {
						p.Fill(rect(x1, y+11, x2-x1, 4), seqTint(muted, 135), 2)
					}
				}
				continue
			}
			active := slices.Contains(t.selected, l.uid)
			if active {
				p.Fill(rect(0, y, b.W, seqRowH), seqTint(accent, 31), 0)
				p.Fill(rect(0, y+2, 3, seqRowH-4), accent, 1)
			}
			name := l.visualName(t)
			if len(l.targets) > 1 {
				name += fmt.Sprintf(" ×%d", len(l.targets))
			}
			glyph := "•"
			if l.legacy {
				glyph = "↳"
			} else if l.kind == "keyframes" {
				glyph = "◇"
			} else if l.kind == "path" {
				glyph = "↗"
			} else if strings.HasPrefix(l.kind, "camera.") {
				glyph = "◎"
			}
			label(13, y, 16, seqRowH, glyph, 600, accent)
			label(30, y, lead-104, seqRowH, name, 520, ink)
			for j, on := range []bool{t.locked(l), t.muted[l.uid] || l.disabled, t.solo[l.uid]} {
				x := lead - 70 + float32(j)*22
				col := muted
				if on {
					col = ink
					p.Fill(rect(x, y+4, 19, 19), seqTint(accent, 68), 4)
				}
				p.Clip(rect(x, y+1, 20, seqRowH-2), 4, func() {
					t.renderer.Label(p, rect(x, y, 20, seqRowH), []string{"L", "M", "S"}[j], 12, 635, col, "center")
				})
			}
			p.Clip(rect(lead, y, max(0, b.W-lead), seqRowH), 0, func() {
				a := t.display(l)
				x := t.pos(a.start)
				end := max(x+6, t.pos(a.end))
				if end < lead || x > b.W {
					return
				}
				col := accent
				if !active {
					col = seqTint(accent, 96)
				}
				if l.disabled || t.muted[l.uid] {
					col = seqTint(muted, 55)
				}
				if a.start != l.start || a.end != l.end {
					p.Fill(rect(t.pos(l.start), y+1, max(2, t.pos(l.end)-t.pos(l.start)), 2), muted, 1)
				}
				p.Fill(rect(x, y+4, end-x, seqRowH-8), col, 5)
				col = ink
				if active && !l.disabled && !t.muted[l.uid] {
					// The lighter system accent in dark mode needs dark text.
					col = s.RGB(255, 255, 255)
					if 299*int(accent.R)+587*int(accent.G)+114*int(accent.B) >= 132000 {
						col = s.RGB(9, 25, 42)
					}
				}
				if end-x > 27 {
					for _, x0 := range []float32{x + 4, end - 5} {
						p.Fill(rect(x0, y+9, 1.6, 9), seqTint(col, 170), .8)
					}
				}
				if l.kind == "keyframes" {
					for k, ms := range t.keyTimes(l, a) {
						x0, y0 := pos(ms), b.Y+y+seqRowH/2
						v := col
						if active && (k == t.keyIndex || slices.Contains(t.keyMulti, k)) {
							v = s.Hex("#ffc355")
						}
						for u := -5; u <= 5; u++ {
							sz := float32(5) - float32(math.Abs(float64(u)))
							p.Line(x0-sz, y0+float32(u), x0+sz, y0+float32(u), 1.5, v)
						}
					}
				} else if end-x > 64 {
					m, _ := timeMode(l.timing())
					txt := fmt.Sprintf("%d ms", a.end-a.start)
					if end-x > 165 {
						label := t.msg(m)
						if m == "at" {
							label = fmt.Sprintf("%d ms", a.start)
						}
						txt = label + "   ·   " + txt
					}
					label(x+11, y, end-x-22, seqRowH, txt, 560, col)
				}
			})
		}
		p.Line(b.X+lead, b.Y, b.X+lead, b.Y+b.H, 1, line)
		ms := t.head
		if t.playIndex == max(1, t.idx) {
			ms = t.playTime
		}
		x := pos(ms + t.offset)
		if x >= b.X+lead && x < b.X+b.W {
			col := s.Hex("#ef7543")
			p.Line(x, b.Y+10, x, b.Y+b.H, 1.8, col)
			p.Fill(ui.Rect{X: x - 5, Y: b.Y + 1, W: 10, H: 11}, col, 3)
		}
		if rows := float32(len(t.rows)) * seqRowH; rows > b.H-rulerH {
			sub := b.H - rulerH
			ratio := sub / rows
			p.Fill(rect(b.W-5, rulerH+float32(t.top)*seqRowH*ratio, 4, max(9, sub*ratio)), seqTint(muted, 156), 2)
		}
	})
}
