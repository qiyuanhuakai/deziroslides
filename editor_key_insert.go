package main

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type channelMoment struct {
	ratio  float64
	inside bool
}

func targetInterval(a O, start, end int, owner string) (float64, float64) {
	ids := store.List(a["targets"])
	if len(ids) < 2 || strings.HasPrefix(store.Str(a["property"]), "camera.") {
		return float64(start), float64(end)
	}
	index := max(0, slices.Index(ids, any(owner)))
	return targetClock(store.MotionTrack{Spec: a, Start: start, End: end}, index, len(ids))
}

// Reverse playback changes the direction in which we visit the step, not
// the stored time at the playhead. Work from that absolute position once.
func channelAt(a O, lo, hi float64, ms int) channelMoment {
	if ms < int(math.Round(lo)) || ms > int(math.Round(hi)) {
		return channelMoment{}
	}
	if hi <= lo || ms == int(math.Round(hi)) {
		return channelMoment{1, true}
	}
	if ms == int(math.Round(lo)) {
		return channelMoment{0, true}
	}
	u := (float64(ms) - lo) / (hi - lo)
	if a["ease"] != "linear" {
		got, err := stage.AuthorMotion("clockPositions", O{"action": a, "times": []any{u}})
		if err != nil || len(store.List(got["keys"])) != 1 {
			return channelMoment{}
		}
		u = store.Num(store.List(got["keys"])[0], u)
	}
	return channelMoment{min(1., max(0., u)), true}
}
func (t *motionTimeline) focusTarget(l *seqLane) string {
	if t.keyTarget != "" && slices.Contains(l.targets, t.keyTarget) {
		return t.keyTarget
	}
	if len(t.selection) == 1 && slices.Contains(l.targets, t.selection[0]) {
		return t.selection[0]
	}
	return l.owner
}
func (t *motionTimeline) keyBounds(l *seqLane, span seqTime) (float64, float64) {
	return targetInterval(l.spec, span.start, span.end, t.focusTarget(l))
}
func (t *motionTimeline) keyMoment(l *seqLane) channelMoment {
	lo, hi := t.keyBounds(l, seqTime{l.start, l.end})
	return channelAt(l.spec, lo, hi, t.head+t.offset)
}

type keyProposal struct {
	index   int
	command O
	review  bool
	detail  O
}

func (t *motionTimeline) planKey(l *seqLane, value any, overwrite bool) (keyProposal, error) {
	plan := keyProposal{index: -1}
	keys := slices.Clone(store.List(l.raw["keys"]))
	at := t.keyMoment(l)
	if len(keys) < 2 || !at.inside {
		return plan, errors.New(t.msg("seqOutside"))
	}
	if t.locked(l) || l.disabled || t.cv.ReadOnly {
		return plan, errors.New(t.msg("seqLocked"))
	}
	plan.index = t.keyAt(l)
	if plan.index >= 0 {
		if !overwrite || value == nil {
			return plan, errors.New(t.msg("seqOccupied"))
		}
		keys[plan.index] = store.With(recAt(keys, plan.index), O{"value": value})
	} else {
		if len(keys) >= 512 {
			return plan, errors.New(t.msg("kf.limit"))
		}
		out, err := stage.AuthorMotion("splitKey", O{"action": l.spec, "property": l.raw["property"], "keys": keys, "t": at.ratio})
		if err != nil {
			return plan, err
		}
		keys = store.List(out["keys"])
		plan.index = int(store.Num(out["index"], -1))
		if plan.index < 1 || plan.index >= len(keys)-1 {
			return plan, errors.New(t.msg("MOTION_KEY_TIME"))
		}
		if value != nil {
			keys[plan.index] = store.With(recAt(keys, plan.index), O{"value": value})
		}
		plan.detail = out
		plan.review = out["exact"] != true || out["folded"] == true || len(l.targets) > 1
	}
	if err := t.validateKeys(keys); err != nil {
		return plan, err
	}
	plan.command = l.patch(O{"keys": keys}, "preset")
	return plan, nil
}
func (t *motionTimeline) focusKey(l *seqLane, i int) {
	t.selected = []string{l.uid}
	t.keyMulti = nil
	t.keyIndex = i
	t.touch()
	t.repaint()
}
func (t *motionTimeline) insertAtHead(l *seqLane) {
	if len(l.targets) > 1 {
		t.reviewInsertion(l)
		return
	}
	if i := t.keyAt(l); i >= 0 {
		t.focusKey(l, i)
		t.warn("seqKeyOccupied")
		return
	}
	p, err := t.planKey(l, nil, false)
	if err != nil {
		t.report(err)
		return
	}
	if p.review {
		t.reviewInsertion(l)
		return
	}
	if t.commit([]any{p.command}) {
		t.focusKey(l, p.index)
	}
}

// The review dialog previews a draft transaction and keeps the original
// absolute playhead, even for a second crossing on a spring clock.
func (t *motionTimeline) reviewInsertion(l *seqLane) {
	d := t.newDialog("seqReviewKey", 820)
	ms, index, step := t.head, t.idx, t.step
	target := ui.NewSignal(t.focusTarget(l))
	d.previewMS = &ms
	var pending keyProposal
	var reason error
	choose := func(id string) {
		old := t.keyTarget
		t.keyTarget = id
		pending, reason = t.planKey(l, nil, false)
		if pending.index >= 0 && pending.command == nil && t.keyAt(l) == pending.index {
			reason = nil
		}
		t.keyTarget = old
		target.Set(id)
	}
	choose(target.Peek())
	valid := func() error {
		if t.cv.Revision != d.rev || t.idx != index || t.step != step || t.head != ms || t.scene != d.scene {
			return errors.New(t.msg("CONFLICT"))
		}
		if reason != nil {
			return reason
		}
		if t.locked(l) || l.disabled {
			return errors.New(t.msg("seqLocked"))
		}
		return nil
	}
	d.build = func() {
		d.hint(l.visualName(t) + "    ·    " + clockText(ms) + " s")
		if len(l.targets) > 1 {
			d.hint(d.T("seqKeyShared"))
			choices := []desktop.Choice{}
			for _, id := range l.targets {
				choices = append(choices, desktop.Choice{Label: id, ID: id})
			}
			ui.Dynamic(func() { d.Prefs.Select(d.T("seqKeyTarget"), target.Get(), choices, choose).Style(s.Width(s.Fill)) })
		}
		ui.Dynamic(func() {
			owner := target.Get()
			if reason != nil {
				d.hint(reason.Error())
				return
			}
			if pending.command == nil {
				d.hint(d.T("seqKeyOccupied"))
				return
			}
			data := pending.detail
			lo, hi := targetInterval(l.spec, l.start, l.end, owner)
			i := pending.index
			msAt := func(r float64) int { return int(math.Round(lo+(hi-lo)*r)) - t.offset }
			d.hint(fmt.Sprintf("%s    %s – %s s", d.T("seqKeyRange"), clockText(msAt(l.displayRatio(i-1))), clockText(msAt(l.displayRatio(i)))))
			if data["folded"] == true {
				d.hint(d.T("seqKeyFolded"))
			}
			if data["rounded"] == true {
				d.hint(d.T("seqKeyRounded"))
			} else if data["exact"] != true {
				d.hint(d.T("seqKeyApprox"))
			}
			d.keyPlot(data, store.Str(l.spec["property"]))
		})
		d.single(func() (O, error) {
			if err := valid(); err != nil {
				return nil, err
			}
			if pending.command == nil {
				return nil, errors.New(d.T("seqKeyOccupied"))
			}
			return store.With(pending.command, O{"scene_id": t.scene, "step_id": step}), nil
		})
		d.apply = func() error {
			if err := valid(); err != nil {
				return err
			}
			if pending.command != nil {
				if err := t.apply([]any{pending.command}, "", d.rev); err != nil {
					return err
				}
			}
			t.keyTarget = target.Peek()
			t.focusKey(l, pending.index)
			return nil
		}
	}
	d.show()
}
func (d *editDialog) keyPlot(data O, property string) {
	old, proposed := store.List(data["before"]), store.List(data["after"])
	if len(old) < 2 || len(old) != len(proposed) {
		return
	}
	meta := store.Obj(propertyCatalog[property])
	color := meta["type"] == "color"
	channels := vals(store.List(meta["components"]))
	if len(channels) == 0 {
		channels = []string{""}
	}
	legend := "seqCurveLegend"
	if color {
		legend = "seqColorLegend"
	}
	ui.Text(d.T(legend)).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	for _, name := range channels {
		sample := func(x any) float64 {
			if name != "" {
				x = store.Obj(x)[name]
			}
			if x == true {
				return 1
			}
			return store.Num(x, 0)
		}
		lo, hi := math.Inf(1), math.Inf(-1)
		for _, row := range [][]any{old, proposed} {
			for _, v := range row {
				n := sample(v)
				lo = min(lo, n)
				hi = max(hi, n)
			}
		}
		if name != "" {
			d.hint(name)
		}
		ui.Box().Style(s.Width(s.Fill), s.Height(76)).Draw(func(p *ui.Painter, b ui.Rect) {
			if b.W < 16 || b.H < 16 {
				return
			}
			dx := (b.W - 12) / float32(len(old)-1)
			scale := func(x any) float32 { return b.Y + b.H - 8 - float32((sample(x)-lo)/max(hi-lo, .00000001))*(b.H-16) }
			key := recAt(store.List(data["keys"]), int(store.Num(data["index"], -1)))
			start := store.Num(data["from"], 0)
			ratio := (store.Num(key["t"], start) - start) / max(.00000001, store.Num(data["to"], 1)-start)
			cx := b.X + 6 + (b.W-12)*float32(ratio)
			p.Fill(ui.Rect{X: cx - .5, Y: b.Y + 4, W: 1, H: b.H - 8}, s.RGBA(100, 136, 173, .58), .5)
			for i, row := range [][]any{old, proposed} {
				ink := s.Hex("#8795ab")
				if i > 0 {
					ink = s.Hex("#2980f4")
				}
				for j, v := range row {
					x := b.X + 6 + float32(j)*dx
					if color {
						if col, err := s.ParseHex(store.Str(v)); err == nil {
							p.Fill(ui.Rect{X: x, Y: b.Y + 6 + float32(i)*32, W: dx + .5, H: 27}, col, 0)
						}
					} else if j > 0 {
						drawSegment(p, x-dx, scale(row[j-1]), x, scale(v), float32(3-i), ink)
					}
				}
			}
			if !color {
				cy := scale(key["value"])
				p.Fill(ui.Rect{X: cx - 4, Y: cy - 4, W: 8, H: 8}, s.Hex("#2980f4"), 4)
				p.Fill(ui.Rect{X: cx - 2, Y: cy - 2, W: 4, H: 4}, s.Hex("#ffffff"), 2)
			}
		})
	}
}
