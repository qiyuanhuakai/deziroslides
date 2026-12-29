package app

import (
	"cmp"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"slices"
)

type seqGesture struct {
	rev      uint64
	start    float32
	lane     *seqLane
	mode     string
	times    map[string]seqTime
	keys     []any
	keyClock []any
	cmds     []any
	anchors  []int
	head     int
}

func (t *motionTimeline) keyTimes(l *seqLane, a seqTime) []int {
	keys := store.List(l.raw["keys"])
	times := l.times
	if d := t.drag; d != nil && d.lane == l && d.keys != nil {
		keys = d.keys
		times = d.keyClock
	}
	lo, hi := t.keyBounds(l, a)
	xs := make([]int, 0, len(keys))
	for i, v := range keys {
		ratio := store.Num(store.Obj(v)["t"], 0)
		if i < len(times) {
			ratio = store.Num(times[i], ratio)
		}
		xs = append(xs, int(math.Round(lo+ratio*(hi-lo))))
	}
	return xs
}
func (t *motionTimeline) magnets(key bool) []int {
	points := []int{t.offset, t.offset + t.duration, t.offset + t.head}
	for _, l := range t.lanes {
		if !key && slices.Contains(t.selected, l.uid) {
			continue
		}
		points = append(points, l.start, l.end)
		points = append(points, t.keyTimes(l, seqTime{l.start, l.end})...)
	}
	slices.Sort(points)
	return slices.Compact(points)
}
func (t *motionTimeline) snapTime(ms int, ev ui.PointerEvent, points []int) int {
	if ev.Mods&ui.Alt != 0 {
		return ms
	}
	i, _ := slices.BinarySearch(points, ms)
	best := float32(7)
	out := ms
	for _, target := range points[max(0, i-1):min(len(points), i+1)] {
		if dist := float32(math.Abs(float64(target-ms))) * t.advance(); dist < best {
			out = target
			best = dist
		}
	}
	return out
}
func (t *motionTimeline) pointer(ev ui.PointerEvent) {
	switch ev.Kind {
	case ui.PointerCancel:
		t.abort()
		return
	case ui.PointerRelease, ui.PointerMove:
		if t.drag != nil {
			t.dragging(ev)
		}
		return
	case ui.PointerPress:
		t.clock.pause()
		t.clock.cancelSeek()
		if !t.finishPose() {
			return
		}
	default:
		return
	}
	if ev.Button != 0 {
		return
	}
	if err := t.commitText(); err != nil {
		t.report(err)
		return
	}
	t.body.Focus()
	if t.playIndex != 0 {
		t.stopPlayback()
	}
	if t.idx == 0 && t.source > 0 {
		if err := t.h.act("seek", "1"); err != nil {
			t.report(err)
			return
		}
	}
	t.notice.Set("")
	x, y := ev.X, ev.Y
	begin := func(l *seqLane, mode string) {
		t.drag = &seqGesture{rev: t.cv.Revision, start: x, lane: l, mode: mode, anchors: t.magnets(mode == "keys"), head: t.head}
	}
	if y < rulerH {
		if x >= t.lead() {
			begin(nil, "ruler")
			t.mode = "seqAction"
			t.dragging(ev)
			t.touch()
		}
		return
	}
	i := t.top + int((y-rulerH)/seqRowH)
	if i < 0 || i >= len(t.rows) {
		return
	}
	row := t.rows[i]
	l := row.lane
	extend := ev.Mods&(ui.Cmd|ui.Shift|ui.Ctrl) != 0
	if l == nil {
		if x < 26 {
			t.fold[row.owner] = !t.fold[row.owner]
			t.rowsForSelection()
			t.touch()
			return
		}
		if row.owner != "" {
			t.choose(selectedIDs(t.selection, row.owner, extend))
		}
		if x >= t.lead() {
			t.moveHead(t.at(x) - t.offset)
		}
		return
	}
	if x < t.lead() && x >= t.lead()-70 {
		group := []map[string]bool{t.lock, t.muted, t.solo}[min(2, int((x-t.lead()+70)/22))]
		if group[l.uid] {
			delete(group, l.uid)
		} else {
			group[l.uid] = true
		}
		if t.mode == "seqObject" {
			t.mode = "seqAction"
		}
		t.sampleAt(t.head, nil)
		t.touch()
		return
	}
	a, b := t.pos(l.start), t.pos(l.end)
	if x >= t.lead() && (x < a-5 || x > b+6) {
		begin(nil, "ruler")
		t.mode = "seqAction"
		t.dragging(ev)
		t.touch()
		return
	}
	if l.kind == "keyframes" && x >= t.lead() {
		for j, ms := range t.keyTimes(l, seqTime{l.start, l.end}) {
			if math.Abs(float64(x-t.pos(ms))) <= 6 {
				if t.current() != l || !extend {
					t.selectLane(l, false, false)
				}
				if extend && !slices.Contains(t.keyMulti, j) {
					if t.keyIndex >= 0 && !slices.Contains(t.keyMulti, t.keyIndex) {
						t.keyMulti = append(t.keyMulti, t.keyIndex)
					}
					t.keyMulti = append(t.keyMulti, j)
				}
				t.keyIndex = j
				t.sampleAt(ms-t.offset, nil)
				t.touch()
				if ev.Clicks >= 2 {
					t.run("seqKeyValue")
					return
				}
				if !t.locked(l) && !l.disabled {
					begin(l, "keys")
				}
				return
			}
		}
	}
	if extend || !slices.Contains(t.selected, l.uid) || x < t.lead() {
		t.selectLane(l, extend, true)
	}
	if ev.Clicks >= 2 {
		t.run("seqTiming")
		return
	}
	if t.locked(l) || l.disabled {
		t.warn("seqLocked")
		return
	}
	if extend || x < t.lead() {
		return
	}
	mode := "shift"
	if b-a > 14 {
		if x <= a+7 {
			mode = "left"
		} else if x >= b-7 {
			mode = "right"
		}
	}
	begin(l, mode)
}
func (t *motionTimeline) abort() {
	if d := t.drag; d != nil {
		if d.mode == "ruler" {
			t.clock.cancelSeek()
		}
		t.drag = nil
		t.notice.Set("")
		t.sampleAt(d.head, nil)
		t.touch()
	}
}
func (t *motionTimeline) dragging(ev ui.PointerEvent) {
	d := t.drag
	if d.rev != t.cv.Revision {
		t.abort()
		t.report(errors.New("CONFLICT"))
		return
	}
	final := ev.Kind == ui.PointerRelease
	if d.mode == "ruler" {
		ms := t.snapTime(t.at(ev.X), ev, d.anchors)
		if ev.Mods&ui.Alt == 0 {
			ms = t.offset + nearestTime(t.timePoints(), ms-t.offset, 7/float64(t.advance()))
		}
		t.scheduleSeek(ms-t.offset, final)
		if final {
			t.drag = nil
			t.touch()
		}
		return
	}
	if math.Abs(float64(ev.X-d.start)) < 2 {
		if d.times != nil || d.keys != nil {
			t.sampleAt(d.head, nil)
			d.times = nil
			d.keys = nil
			d.keyClock = nil
			d.cmds = nil
			t.notice.Set("")
		}
		if final {
			t.drag = nil
			t.touch()
		}
		return
	}
	l := d.lane
	dx := t.at(ev.X) - t.at(d.start)
	var err error
	d.cmds = nil
	from := l.start
	if d.mode == "right" {
		from = l.end
	}
	if d.mode == "keys" {
		lo, hi := t.keyBounds(l, seqTime{l.start, l.end})
		from = int(math.Round(lo + l.displayRatio(t.keyIndex)*(hi-lo)))
	}
	to := t.snapTime(from+dx, ev, d.anchors)
	if d.mode == "shift" && from+dx == to {
		alt := t.snapTime(l.end+dx, ev, d.anchors)
		to = from + alt - l.end
	}
	to = max(t.offset, to)
	// Moving beyond a window must not silently move an action to a new stop.
	if t.cv.Plan.At(t.idx).Window != nil {
		to = min(to, t.offset+t.duration)
	}
	dx = to - from
	var overlay map[string]O
	if d.mode == "keys" {
		d.keys, err = t.adjustKeys(l, dx, false)
		if err == nil {
			d.cmds = []any{l.patch(O{"keys": d.keys}, "preset")}
			overlay = map[string]O{l.uid: {"spec": O{"keys": d.keys}}}
		}
	} else {
		d.times, d.cmds, overlay, err = t.retime(d.mode, dx, false)
	}
	if err != nil {
		d.cmds = nil
		d.times = nil
		d.keys = nil
		t.report(err)
		if final {
			t.drag = nil
			t.sampleAt(d.head, nil)
		}
		return
	}
	t.sampleAt(to-t.offset, overlay)
	t.notice.Set(fmt.Sprintf("%d → %d ms   (%+d)", from, to, dx))
	if final {
		t.drag = nil
		if len(d.cmds) > 0 {
			if err := t.apply(d.cmds, "", d.rev); err != nil {
				t.report(err)
				t.sampleAt(d.head, nil)
			}
		} else {
			t.sampleAt(d.head, nil)
		}
		t.touch()
	}
}

// Compute all relative followers in source order. The new delay is relative
// to the retimed predecessor. Changing the anchor requires an explicit opt-in.
func (t *motionTimeline) retime(method string, n int, absolute bool) (map[string]seqTime, []any, map[string]O, error) {
	fail := func(k string) (map[string]seqTime, []any, map[string]O, error) {
		return nil, nil, nil, errors.New(t.msg(k))
	}
	changes := map[string]seqTime{}
	draft := map[string]O{}
	var cmds []any
	var sel []*seqLane
	skip := 0
	for _, k := range t.selected {
		if l := t.lookup[k]; l != nil {
			if t.locked(l) || l.disabled || l.raw["durationLock"] == true && slices.Contains([]string{"left", "right", "scale", "duration"}, method) {
				skip++
				continue
			}
			sel = append(sel, l)
		}
	}
	if len(sel) == 0 {
		return fail("seqLocked")
	}
	slices.SortStableFunc(sel, func(a, b *seqLane) int { return cmp.Compare(a.start, b.start) })
	lo, hi := sel[0].start, sel[0].end
	for _, l := range sel {
		hi = max(hi, l.end)
	}
	desired := map[string]seqTime{}
	for i, l := range sel {
		a, b := l.start, l.end
		switch method {
		case "shift":
			a += n
			b += n
		case "left":
			a += n
		case "right":
			b += n
		case "duration":
			b = a + n
		case "seqAlignStart":
			a, b = lo, lo+b-a
		case "seqAlignEnd":
			a, b = hi-(b-a), hi
		case "seqStagger":
			a, b = lo+i*n, lo+i*n+b-a
		case "scale":
			a = lo + int(math.Round(float64(a-lo)*float64(n)/100))
			b = lo + int(math.Round(float64(b-lo)*float64(n)/100))
		}
		if a < 0 || a > b || b > 600000 {
			return fail("MOTION_TIME")
		}
		desired[l.uid] = seqTime{a, b}
	}
	var prev *store.Track
	end := 0
	for _, l := range t.lanes {
		if l.order == 0 {
			prev = nil
			end = 0
		}
		if l.disabled {
			continue
		}
		start, ok := store.MotionPosition(l.raw, prev, end)
		if !ok {
			return fail("MOTION_TIME")
		}
		dur := l.end - l.start
		if target, yes := desired[l.uid]; yes {
			patch := O{}
			var unset []string
			if target.start != start || absolute {
				mode, delta := timeMode(l.timing())
				if mode == "at" || absolute {
					patch["at"] = target.start
					if !l.legacy {
						unset = []string{"delayMs", "trigger"}
					}
				} else {
					offset := target.start - start + delta + int(store.Num(l.raw["delayMs"], 0))
					if offset < 0 {
						return fail("seqNegative")
					}
					switch mode {
					case "afterPrev", "delayAfter":
						mode = "delayAfter"
					case "withPrev", "delayStart":
						mode = "delayStart"
					default:
						mode = "delayEnd"
					}
					applyTiming(mode, offset, patch)
					if !l.legacy {
						unset = []string{"delayMs"}
					}
				}
			}
			if length := target.end - target.start; length != dur {
				if l.legacy && store.Obj(l.raw["anim"]) == nil {
					return fail("seqNoAnim")
				}
				l.duration(length, patch)
				dur = length
			}
			start = target.start
			if len(patch) > 0 {
				cmds = append(cmds, l.patch(patch, unset...))
			}
		}
		stop := start + dur
		if stop > 600000 {
			return fail("MOTION_TIME")
		}
		if start != l.start || stop != l.end {
			changes[l.uid] = seqTime{start, stop}
			draft[l.uid] = O{"start": start, "end": stop}
		}
		prev = &store.Track{Start: start, End: stop}
		end = max(end, stop)
	}
	if skip > 0 {
		t.notice.Set(fmt.Sprintf(t.msg("seqSkipped"), skip))
	}
	return changes, cmds, draft, nil
}
func (t *motionTimeline) key(ev ui.KeyEvent) bool {
	if t.pose == nil && t.reorderKey(ev) {
		return true
	}
	if t.trialKey(ev) {
		return true
	}
	if t.pose != nil {
		if ev.Key == ui.KeyEscape {
			t.leave()
		} else if ev.Key == ui.KeyEnter {
			t.run("seqEnd")
		}
		return true
	}
	if ev.Mods&(ui.Ctrl|ui.Cmd) != 0 {
		switch ev.Key {
		case ui.KeyC:
			t.run("copy")
			return true
		case ui.KeyV:
			t.run("seqPaste")
			return true
		}
	}
	switch ev.Key {
	case ui.KeyEscape:
		if t.drag != nil {
			t.abort()
		} else {
			t.leave()
		}
	case ui.KeyLeft, ui.KeyRight, ui.KeyHome, ui.KeyEnd, ui.KeySpace:
		return t.rulerKey(ev)
	case ui.KeyDelete, ui.KeyBackspace:
		if t.keyIndex >= 0 {
			t.run("seqDeleteKey")
		} else {
			t.run("seqRemove")
		}
	case ui.KeyEnter:
		t.run("seqTiming")
	case ui.KeyDown, ui.KeyUp:
		i := slices.Index(t.lanes, t.current())
		if ev.Key == ui.KeyDown {
			i++
		} else if i < 0 {
			i = len(t.lanes) - 1
		} else {
			i--
		}
		if i >= 0 && i < len(t.lanes) {
			t.selectLane(t.lanes[i], false, true)
		}
	default:
		return false
	}
	return true
}
