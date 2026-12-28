package main

import (
	"fmt"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
	"slices"
	"strconv"
	"strings"
)

// Mirrors the composition order in motion/evaluate.ts. Values in the
// inspector are already composed. Writing that value back to an additive
// track would apply the underlying field twice.
type fieldStack struct {
	base  bool
	top   *clockDriver
	lower []*clockDriver
}

func (s fieldStack) last() *clockDriver { return s.top }
func (s fieldStack) mixed() bool        { return s.top != nil && (s.base || len(s.lower) > 0) }
func (s fieldStack) count() int {
	n := len(s.lower)
	if s.top != nil {
		n++
	}
	if s.base {
		n++
	}
	return n
}
func (s *fieldStack) apply(m *clockDriver, combines bool) {
	if !combines {
		s.lower = s.lower[:0]
		s.base = false
	} else if s.top != nil {
		s.lower = append(s.lower, s.top)
	}
	s.top = m
}

func (e *nativeEditor) motionSources(id, key string) fieldStack {
	out := fieldStack{base: true}
	motions := e.driversFor(id)
	if key == "" || len(motions) == 0 {
		return out
	}
	src, offset := stepTiming(e.cv.Plan, e.cv.Index)
	at := e.clock.ms + offset
	leaf := key
	if id == "" {
		leaf = "camera." + key
	}
	var follower *clockDriver
	var cameraStack []fieldStack
	for _, m := range motions {
		a := m.Spec
		kind := store.Str(a["kind"])
		if e.ignoresCue(m) {
			continue
		}
		future := m.source == src && at < m.Start
		past := m.source != src || at >= m.End
		if future || kind == "camera.depth" {
			continue
		}
		if id == "" && strings.HasPrefix(kind, "camera.") {
			if kind == "camera.restore" {
				saved := fieldStack{base: true}
				if n := len(cameraStack); n > 0 {
					saved = cameraStack[n-1]
					cameraStack = cameraStack[:n-1]
				}
				if past {
					out = saved
				} else if saved.top != out.top {
					out.apply(m, true)
				}
			} else {
				saved := out
				saved.lower = slices.Clone(out.lower)
				cameraStack = append(cameraStack, saved)
				if writesCamera(a, key) {
					out.apply(m, !past && len(store.List(a["path"])) == 0)
				}
			}
			continue
		}
		if transformKind(kind) && past && a["to"] == nil && store.Obj(a["rect"])[leaf] != nil {
			out.apply(m, false)
			continue
		}
		if !slices.Contains(m.fields, leaf) {
			continue
		}
		switch kind {
		case "keyframes":
			out.apply(m, a["blend"] == "add")
		case "path":
			out.apply(m, a["relativePath"] == true && (key == "x" || key == "y" || key == "z"))
		case "follow":
			// Resolved after all ordinary cues, even when another
			// property channel is declared later.
			follower = m
		case "unfold", "reflow":
			out.apply(m, kind == "unfold" || !past || store.Obj(a["origin"])[key] == nil && firstMotionTarget(a["targets"]) == id)
		case "fade", "float", "fadeOut", "collapse", "wipe", "reveal":
			out.apply(m, false)
		case "color":
			if past && !(a["hold"] == true && m.source == src) {
				continue
			}
			if (key == "style.bg") != (e.stateAt().Elements[id]["type"] == "shape") {
				continue
			}
			out.apply(m, !past)
		}
	}
	if follower != nil {
		target := store.Str(follower.Spec["followId"])
		if target == "" {
			target = firstMotionTarget(follower.Spec["to"])
		}
		if e.stateAt().Elements[target] != nil {
			out.apply(follower, follower.source == src && at < follower.End)
		}
	}
	return out
}
func firstMotionTarget(v any) string {
	if name := store.Str(v); name != "" {
		return name
	}
	if ids := store.List(v); len(ids) > 0 {
		return store.Str(ids[0])
	}
	return ""
}
func writesCamera(a O, key string) bool {
	if store.Obj(a["camera"])[key] != nil {
		return true
	}
	if path := store.List(a["path"]); len(path) > 0 {
		for _, p := range path {
			if store.Obj(p)[key] != nil {
				return true
			}
		}
	}
	switch key {
	case "tiltX", "tiltY":
		return a["kind"] == "camera.front" || a["kind"] == "camera.orbit" || len(store.List(a["lookPath"])) > 0
	case "roll":
		return a["kind"] == "camera.front"
	case "x", "y":
		return a["rect"] != nil || len(store.List(a["targets"])) > 0
	case "zoom":
		rect := store.Obj(a["rect"])
		return rect["w"] != nil && rect["h"] != nil || a["kind"] != "camera.track" && len(store.List(a["targets"])) > 0
	}
	return false
}

func timeFieldName(key string) string {
	k := strings.TrimPrefix(key, "style.")
	switch k {
	case "w":
		return "width"
	case "h":
		return "height"
	case "textAlign":
		return "align"
	case "strokeWidth":
		return "borderWidth"
	}
	return k
}

// Display the contributors in composition order. Opening a lane selects
// an authored action. No computed value is used as its starting key.
func (e *nativeEditor) showFieldStack(id, key string, stack fieldStack) {
	if !e.inTime() || !stack.mixed() || e.seq == nil {
		return
	}
	d := e.newDialog("timeContributors", 540)
	addr, head := e.clock.address, e.clock.ms
	src, offset := stepTiming(e.cv.Plan, e.cv.Index)
	title := id
	if title == "" {
		title = d.T("camera")
	}
	jump := func(fn func()) func() {
		return func() {
			if !e.inTime() || e.cv.Revision != d.rev || e.clock.address != addr || e.clock.ms != head {
				d.report(outputProblem("CONFLICT"))
				return
			}
			d.dismiss()
			if e.prepareSeek() {
				fn()
			}
		}
	}
	d.build = func() {
		o := e.stateAt().Elements[id]
		if id == "" {
			o = e.stateAt().Camera
		}
		v := o[key]
		if field, style := strings.CutPrefix(key, "style."); style {
			v = store.Obj(o["style"])[field]
		}
		ui.Text(d.T(timeFieldName(key))+"   "+layerLabel(v, false)).Style(s.FontSize(15), s.FontWeight(s.Bold))
		d.hint(fmt.Sprintf("%s  ·  %s %d  ·  %s s", title, d.T("step"), e.cv.Index, clockText(head)))
		d.hint(d.T("timeLayerHelp"))
		if stack.base {
			f := e.clockSource(id, key)
			label := d.T("timeBase")
			index := 0
			if f.StepID != "" && f.OpID != "" {
				index = e.cv.Plan.Index(f.StepID)
				label = fmt.Sprintf("%s  ·  %s %d  ·  %s s", f.OpID, d.T("step"), index, clockText(f.Start))
			}
			ui.Divider()
			ui.Row().Style(centeredRow).Children(func() {
				ui.Text(label).Style(fillRest, s.FontSize(13))
				if index >= 0 && (index > 0 || e.clock.branch == nil) {
					d.Button(d.T("timeLayerOpen"), false, false, jump(func() {
						if index != e.cv.Index {
							if err := e.h.act("seek", fmt.Sprint(index)); err != nil {
								e.fail(err)
								return
							}
						}
						if index > 0 {
							e.revealClockAction("o"+f.OpID, f.Start)
						} else {
							if e.inTime() {
								e.contentView()
							}
							if id != "" && e.stateAt().Elements[id] != nil {
								e.choose([]string{id})
							}
						}
					}))
				}
			})
		}
		list := append(slices.Clone(stack.lower), stack.top)
		for _, m := range list {
			a := m.Spec
			uid := "m" + recID(a)
			kind := store.Str(a["kind"])
			name := (&seqLane{kind: kind, raw: a}).visualName(e.seq)
			if v := e.layerKeySample(m, id, key); v != "" {
				name += "   " + v
			}
			role := "timeLayerMotion"
			if kind == "keyframes" {
				role = "timeLayerValue"
				if a["blend"] == "add" {
					role = "timeLayerDelta"
				}
			}
			lo, hi := targetInterval(a, m.Start, m.End, id)
			summary := fmt.Sprintf("%s  ·  %s %d  ·  %.3f–%.3f s", d.T(role), d.T("step"), m.source, lo/1000, hi/1000)
			if n := len(store.List(a["targets"])); n > 1 {
				summary += "  ·  " + fmt.Sprintf(d.T("timeLayerShared"), n)
			}
			locked := a["locked"] == true || m.source == src && e.seq.lock[uid]
			if locked {
				summary += "  ·  " + d.T("seqLocked")
			}
			ui.Divider()
			ui.Row().Style(centeredRow).Children(func() {
				ui.Text(name+" · "+recID(a)).Style(fillRest, s.FontSize(13), s.FontWeight(s.Bold))
				if !e.cv.ReadOnly && !locked && kind == "keyframes" && m.source == src {
					if q := e.timeChannel(id, m); q.inside {
						button := "timeInsertKey"
						if q.index >= 0 {
							button = "timeKeyValue"
						}
						d.Button(d.T(button), false, false, jump(func() { e.editChannelAt(id, uid) }))
					}
				}
				d.Button(d.T("timeLayerOpen"), false, false, jump(func() {
					ms := max(0, min(head, m.End-offset))
					if m.source != src {
						if err := e.h.act("seek", fmt.Sprint(m.source)); err != nil {
							e.fail(err)
							return
						}
						ms = m.End
					}
					e.revealClockAction(uid, ms)
					if l := e.seq.current(); l != nil && l.uid == uid && slices.Contains(l.targets, id) {
						e.seq.keyTarget = id
					}
				}))
			})
			d.hint(summary)
		}
	}
	d.show()
}

func layerLabel(v any, signed bool) string {
	switch z := v.(type) {
	case float64:
		if math.IsNaN(z) || math.IsInf(z, 0) {
			return ""
		}
		n := strconv.FormatFloat(math.Round(z*10000)/10000, 'f', -1, 64)
		if signed && z > 0 {
			return "+" + n
		}
		return n
	case string:
		if len(z) <= 20 {
			return z
		}
	}
	return ""
}

// Source values are for inspection only. Use the same channel sampler as
// playback, including per-target timing, interpolation and vector fields.
func (e *nativeEditor) layerKeySample(m *clockDriver, id, key string) string {
	a := m.Spec
	if a["kind"] != "keyframes" {
		return ""
	}
	lo, hi := targetInterval(a, m.Start, m.End, id)
	src, off := stepTiming(e.cv.Plan, e.cv.Index)
	at := e.clock.ms + off
	if m.source != src {
		at = m.End
	}
	position := 0.
	if float64(at) >= hi {
		position = 1
	} else if float64(at) > lo {
		t := channelAt(a, lo, hi, at)
		if !t.inside {
			return ""
		}
		position = t.ratio
	}
	result, err := stage.AuthorMotion("sampleKeys", O{"keys": a["keys"], "property": a["property"], "t": position})
	if err != nil {
		return ""
	}
	val := result["value"]
	if v := store.Obj(val); v != nil {
		val = v[key]
	}
	return layerLabel(val, a["blend"] == "add")
}
