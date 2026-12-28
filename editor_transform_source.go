package main

import (
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// A pair identifies the authors' two objects even when the compositor
// chooses to draw just one of them. A split or merge can have many pairs.
type transformPair struct {
	action, kind, from, to string
	start, end             int
}
type transformVisit struct {
	address      timeAddress
	step, object string
	pair         transformPair
	ms           int
}

func transformKind(k any) bool {
	switch k {
	case "transform", "match", "merge", "split", "copyTransform":
		return true
	}
	return false
}
func hasTransformTarget(a O, id string) bool {
	return transformKind(a["kind"]) && (a["to"] == id || slices.Contains(store.List(a["to"]), any(id)))
}
func transformIDs(v any) []string {
	if id := store.Str(v); id != "" {
		return []string{id}
	}
	return vals(store.List(v))
}

// Use the same cyclic mapping and max cardinality as morph() in
// motion/evaluate.ts. Return every applicable source (especially for a
// many-to-one merge). The originals of copyTransform stay independent.
func cuePairs(m *store.MotionTrack, id string) []transformPair {
	a := m.Spec
	if id == "" || !transformKind(a["kind"]) {
		return nil
	}
	from, to := transformIDs(a["targets"]), transformIDs(a["to"])
	if len(from) == 0 || len(to) == 0 && a["rect"] == nil {
		return nil
	}
	var out []transformPair
	for i := range max(len(from), len(to)) {
		pair := transformPair{action: recID(a), kind: store.Str(a["kind"]), from: from[i%len(from)], start: m.Start, end: m.End}
		if len(to) > 0 {
			pair.to = to[i%len(to)]
		}
		if id == pair.to || id == pair.from && (pair.kind != "copyTransform" || pair.to == "") {
			out = append(out, pair)
		}
	}
	return out
}

func (e *nativeEditor) transformPairs(id string) []transformPair {
	if id == "" || !e.inTime() || e.cv.Index <= 0 {
		return nil
	}
	src, off := stepTiming(e.cv.Plan, e.cv.Index)
	now := off + e.clock.ms
	var out []transformPair
	for _, m := range e.driversFor(id) {
		if len(m.pairs) == 0 || m.source != src || now <= m.Start || now >= m.End || e.ignoresCue(m) {
			continue
		}
		if out == nil {
			out = m.pairs[:len(m.pairs):len(m.pairs)]
		} else {
			out = append(out, m.pairs...)
		}
	}
	return out
}
func (e *nativeEditor) ignoresCue(m *clockDriver) bool {
	t := e.seq
	if t == nil || t.idx != e.cv.Index || m.source != t.source || len(t.muted)+len(t.solo) == 0 {
		return false
	}
	uid := "m" + recID(m.Spec)
	if t.lookup[uid] == nil {
		return false
	}
	return t.muted[uid] || !t.solo[uid] && slices.ContainsFunc(t.lanes, func(l *seqLane) bool { return t.solo[l.uid] })
}
func (e *nativeEditor) midTransform(id string) bool { return len(e.transformPairs(id)) > 0 }

func sameTransformScene(a, b timeAddress) bool { a.step = ""; b.step = ""; return a == b }
func (e *nativeEditor) transformVisitValid(v *transformVisit) bool {
	if v == nil || !e.inTime() || !sameTransformScene(v.address, e.clock.address) || e.cv.Plan.ID(srcStep(e.cv)) != v.step {
		return false
	}
	for _, m := range e.driversFor(v.object) {
		if m.source == srcStep(e.cv) && slices.Contains(m.pairs, v.pair) && !e.ignoresCue(m) {
			return true
		}
	}
	return false
}

// Resolve an authored instant to a specific compiled stop window.
// At a shared boundary prefer the current window if it includes the point.
func transformMoment(plan *store.Plan, index, ms int) (int, int) {
	src, off := stepTiming(plan, index)
	if ms >= off && ms <= off+plan.At(index).Duration {
		return index, ms - off
	}
	for i := src; i > 0; i-- {
		owner, offset := stepTiming(plan, i)
		if owner != src {
			break
		}
		if ms >= offset && ms <= offset+plan.At(i).Duration {
			return i, ms - offset
		}
	}
	return 0, 0
}

func (e *nativeEditor) gotoTransformMoment(index, ms int, id string) bool {
	if !e.prepareSeek() {
		return false
	}
	if index != e.cv.Index {
		if err := e.h.act("seek", strconv.Itoa(index)); err != nil {
			e.fail(err)
			return false
		}
	}
	if !e.seekMoment(ms) {
		return false
	}
	if clockVisible(&e.frame.Frame, e.stateAt(), id) {
		e.choose([]string{id})
	} else {
		e.showHiddenOutline(id, ms)
	}
	return true
}
func (e *nativeEditor) goToTransformEnd(id string, pair transformPair, atEnd bool) bool {
	if !slices.Contains(e.transformPairs(id), pair) {
		e.fail(outputProblem("CONFLICT"))
		return false
	}
	point, object := pair.start, pair.from
	if atEnd {
		point, object = pair.end, pair.to
	}
	if object == "" {
		return false
	}
	index, ms := transformMoment(e.cv.Plan, e.cv.Index, point)
	if index == 0 {
		e.fail(outputProblem("CONFLICT"))
		return false
	}
	v := &transformVisit{address: e.clock.address, step: e.cv.Plan.ID(srcStep(e.cv)), object: id, pair: pair, ms: e.clock.ms}
	if !e.gotoTransformMoment(index, ms, object) {
		return false
	}
	e.clock.transformBack = v
	e.clock.signal()
	return true
}
func (e *nativeEditor) backToTransform() {
	v := e.clock.transformBack
	if !e.transformVisitValid(v) {
		e.clock.transformBack = nil
		e.clock.signal()
		e.fail(outputProblem("CONFLICT"))
		return
	}
	index := e.cv.Plan.Index(v.address.step)
	if index <= 0 || v.ms > e.cv.Plan.At(index).Duration {
		e.fail(outputProblem("CONFLICT"))
		return
	}
	if e.gotoTransformMoment(index, v.ms, v.object) {
		e.clock.transformBack = nil
		e.clock.signal()
	}
}

func (e *nativeEditor) transformTools() {
	if e.clock.dragging || e.clock.playing {
		return
	}
	p := e.h.prefs
	if v := e.clock.transformBack; e.transformVisitValid(v) {
		p.ToolAction("seqPrevFrame", fmt.Sprintf(p.T("timePairReturn"), clockText(v.ms)), false, e.backToTransform)
	}
	if len(e.selection) != 1 {
		return
	}
	id := e.selection[0]
	if e.midTransform(id) {
		p.ToolAction("seqNextFrame", p.T("timePair"), false, func() { e.editTransformPair(id) })
	}
}
func (e *nativeEditor) editTransformPair(id string) {
	if !e.prepareSeek() {
		return
	}
	pairs := e.transformPairs(id)
	if len(pairs) == 0 {
		return
	}
	d := e.newDialog("timePair", 508)
	addr, ms := e.clock.address, e.clock.ms
	active := ui.NewSignal("0")
	label := func(pair transformPair) string {
		to := pair.to
		if to == "" {
			to = d.T("timePairRect")
		}
		return pair.from + "  →  " + to
	}
	d.build = func() {
		d.hint(d.T("timePairInfo"))
		if len(pairs) > 1 {
			items := make([]desktop.Choice, len(pairs))
			for i, pair := range pairs {
				items[i] = desktop.Choice{ID: strconv.Itoa(i), Label: label(pair) + " · " + pair.action}
			}
			active = d.pick("timePairObjects", "0", items)
		}
		ui.Dynamic(func() {
			idx, err := strconv.Atoi(active.Get())
			if err != nil || idx < 0 || idx >= len(pairs) {
				return
			}
			pair := pairs[idx]
			ui.Divider()
			ui.Text(label(pair)).Style(s.FontSize(16), s.FontWeight(s.Bold), s.Width(s.Fill))
			name := (&seqLane{kind: pair.kind}).visualName(e.seq)
			d.hint(fmt.Sprintf("%s · %s   ·   %s–%s s", name, pair.action, clockText(pair.start), clockText(pair.end)))
			run := func(fn func()) func() {
				return func() {
					if !e.inTime() || e.cv.Revision != d.rev || e.clock.address != addr || e.clock.ms != ms || !slices.Contains(e.transformPairs(id), pair) {
						d.report(outputProblem("CONFLICT"))
						return
					}
					d.dismiss()
					fn()
				}
			}
			ui.Row().Style(centeredRow).Children(func() {
				d.Button(d.T("timePairStart"), false, false, run(func() { e.goToTransformEnd(id, pair, false) }))
				if pair.to != "" {
					d.Button(d.T("timePairEnd"), false, false, run(func() { e.goToTransformEnd(id, pair, true) }))
				}
				ui.Box().Style(fillRest)
				d.Button(d.T("timeLocateSource"), false, false, run(func() { e.revealClockAction("m"+pair.action, ms) }))
			})
		})
	}
	d.show()
}
