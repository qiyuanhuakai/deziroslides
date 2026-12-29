package app

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A marker can own several operations. Keep compilation order inside the
// marker. The time index is computed per revision, independent of zoom.
type clockMark struct {
	ms               int
	op, object, kind string
	instant, finish  bool
}
type clockEvents struct {
	all    []clockMark
	show   []int
	focus  []string
	filter bool
	valid  bool
}

func stepTiming(p *store.Plan, index int) (int, int) {
	w := p.At(index).Window
	if w == nil {
		return index, 0
	}
	return index + w.Ahead, w.Offset
}
func compileEvents(p *store.Plan, index int) *clockEvents {
	e := &clockEvents{}
	duration := p.At(index).Duration
	src, offset := stepTiming(p, index)
	step := p.At(src)
	add := func(ms int, op, owner, kind string, instant, finish bool) {
		ms -= offset
		if ms >= 0 && ms <= duration {
			e.all = append(e.all, clockMark{ms, op, owner, kind, instant, finish})
		}
	}
	for _, tr := range step.Tracks {
		add(tr.Start, "o"+tr.OpID, tr.ID, tr.Action, tr.End == tr.Start, false)
		if tr.End != tr.Start {
			add(tr.End, "o"+tr.OpID, tr.ID, tr.Action, false, true)
		}
	}
	for _, tr := range step.Motion {
		a := tr.Spec
		id := "m" + recID(a)
		targets := vals(store.List(a["targets"]))
		if len(targets) == 0 {
			targets = []string{""}
		}
		ratios := nodeRatios(a)
		for i, owner := range targets {
			start, end := targetClock(tr, i, len(targets))
			add(int(math.Round(start)), id, owner, store.Str(a["kind"]), tr.Start == tr.End, false)
			if tr.End != tr.Start {
				for _, t := range ratios {
					if t > 0 && t < 1 {
						add(int(math.Round(start+(end-start)*t)), id, owner, store.Str(a["kind"]), false, false)
					}
				}
				add(int(math.Round(end)), id, owner, store.Str(a["kind"]), false, false)
			}
		}
	}
	slices.SortStableFunc(e.all, func(a, b clockMark) int {
		// The compiler completes running operations before applying new
		// operations at the same boundary. Preserve authored order at ties.
		if a.ms == b.ms && a.finish != b.finish {
			if a.finish {
				return -1
			}
			return 1
		}
		return a.ms - b.ms
	})
	return e
}
func targetClock(tr store.MotionTrack, i, n int) (float64, float64) {
	start, end := float64(tr.Start), float64(tr.End)
	if n <= 1 || start >= end {
		return start, end
	}
	gap := min(.88*(end-start)/float64(n-1), max(0., store.Num(tr.Spec["staggerMs"], 0)))
	return start + gap*float64(i), end - gap*float64(n-1-i)
}
func nodeRatios(a O) []float64 {
	rows := store.List(a["keys"])
	if a["kind"] == "shapePath" {
		rows = store.List(a["shapeKeys"])
	}
	path := a["kind"] == "path" || a["kind"] == "camera.path"
	if path {
		rows = store.List(a["path"])
	}
	if len(rows) < 2 {
		return nil
	}
	r := make([]float64, len(rows))
	for i, k := range rows {
		r[i] = store.Num(store.Obj(k)["t"], float64(i)/float64(len(rows)-1))
		if a["kind"] == "shapePath" && a["reverse"] == true {
			r[i] = 1 - r[i]
		}
	}
	if a["ease"] == "linear" {
		return r
	}
	keys := make([]any, len(r))
	for i, t := range r {
		keys[i] = O{"t": t}
	}
	// Invert with the animation engine, including custom easing.
	if o, err := stage.AuthorMotion("keyClock", O{"action": store.With(a, O{"keys": keys}), "t": 0}); err == nil {
		for i, v := range store.List(o["times"]) {
			if i < len(r) {
				r[i] = store.Num(v, r[i])
			}
		}
	}
	return r
}
func (e *nativeEditor) timePoints() []int {
	c := &e.clock
	if c.events == nil {
		c.events = compileEvents(e.cv.Plan, clockIndex(e.cv))
	}
	m := c.events
	focus := e.selection
	if c.enabled {
		focus = c.focus
	}
	if !m.valid || m.filter != c.filter || !slices.Equal(m.focus, focus) {
		m.focus = slices.Clone(focus)
		m.filter, m.valid = c.filter, true
		m.show = []int{0}
		for _, r := range m.all {
			if c.filter && len(focus) > 0 && !slices.Contains(focus, r.object) {
				continue
			}
			m.show = append(m.show, r.ms)
		}
		m.show = slices.Compact(append(m.show, e.cv.Plan.At(clockIndex(e.cv)).Duration))
		c.stats.ChangePoints = len(m.show)
	}
	return m.show
}
func changeTime(points []int, ms, dir int) int {
	if len(points) == 0 {
		return 0
	}
	i, same := slices.BinarySearch(points, ms)
	if dir < 0 {
		i--
	} else if same {
		i++
	}
	return points[min(len(points)-1, max(0, i))]
}
func nearestTime(points []int, ms int, threshold float64) int {
	out := ms
	i, _ := slices.BinarySearch(points, ms)
	for j := max(0, i-1); j <= min(len(points)-1, i); j++ {
		if d := math.Abs(float64(points[j] - ms)); d <= threshold {
			out = points[j]
			threshold = d
		}
	}
	return out
}
func frameTime(ms, dir int, fps float64) int {
	if fps <= 0 || math.IsNaN(fps) || math.IsInf(fps, 0) {
		fps = 60
	}
	tick := 1000 / min(fps, 1000)
	frame := math.Round(float64(ms) / tick)
	f := int(math.Round(frame * tick))
	if dir < 0 && f >= ms || dir > 0 && f <= ms {
		frame += float64(dir)
	}
	return max(0, int(math.Round(frame*tick)))
}
func clockText(ms int) string { return fmt.Sprintf("%02d.%03d", ms/1000, ms%1000) }
func readMilliseconds(raw string, limit int) (int, bool) {
	v := strings.TrimSpace(strings.ToLower(raw))
	scale := 1000.
	if strings.HasSuffix(v, "ms") {
		scale = 1
		v = strings.TrimSuffix(v, "ms")
	} else {
		v = strings.TrimSuffix(v, "s")
	}
	n, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
	if err != nil || math.IsNaN(n) || n < 0 || math.Round(n*scale) > float64(limit) {
		return 0, false
	}
	return int(math.Round(n * scale)), true
}

// Prefer the current visible pose. Otherwise test the stable side of each
// event and interval interiors. A fade boundary or removed endpoint alone
// is insufficient. These are pure samples with no playback side effects.
func (e *nativeEditor) visibleMoment(id string, preferred int) (int, bool) {
	if e.cv == nil || e.cv.Index == 0 || e.eval == nil || id == "" {
		return 0, false
	}
	i := e.cv.Index
	st := e.cv.Plan.At(i)
	if e.inTime() && e.frame != nil && clockVisible(&e.frame.Frame, e.stateAt(), id) {
		return e.clock.ms, true
	}
	e.timePoints()
	points := []int{0}
	owners := map[string]bool{"": true, id: true}
	for _, state := range []store.State{st.P, st.S, e.stateAt()} {
		owner := id
		for i := 0; owner != "" && i < 64; i++ {
			owners[owner] = true
			owner = store.Str(state.Elements[owner]["parentId"])
		}
	}
	for _, m := range e.clock.events.all {
		if owners[m.object] {
			points = append(points, m.ms)
		}
	}
	points = slices.Compact(append(points, st.Duration))
	// Search the local action first, then nearby intervals. Test each
	// coordinate at most once, even with many coincident updates.
	type interval struct{ lo, hi, cost int }
	var groups []interval
	for j, lo := range points {
		hi := lo
		if j+1 < len(points) {
			hi = points[j+1]
		}
		groups = append(groups, interval{lo, hi, max(lo-preferred, preferred-hi+1, 0)})
	}
	slices.SortStableFunc(groups, func(a, b interval) int { return a.cost - b.cost })
	seen := map[int]bool{}
	for _, v := range groups {
		mid := v.lo + (v.hi-v.lo)/2
		for _, ms := range []int{mid, v.hi - 1, v.lo, v.hi} {
			if ms < 0 || ms > st.Duration || seen[ms] {
				continue
			}
			seen[ms] = true
			f, err := e.eval.Sample(i, float64(ms), e.editOptions(i, O{"editClock": true, "flat": e.cv.Ortho}))
			if err == nil && f != nil && f.EditFrame != nil && clockVisible(f, f.EditFrame.State(st.S), id) {
				return ms, true
			}
		}
	}
	return 0, false
}
