package main

import (
	"fmt"
	"slices"
	"strconv"

	s "github.com/egoist/mygo/style"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Never use an effect's transient index or a matching ID from another
// step. Validate the displayed object and cue against the compiled owner.
func (e *nativeEditor) effectLane(hit stage.EffectHit) string {
	if !e.inTime() || e.cv.Index == 0 || hit.Action == "" || hit.Object == "" || e.stateAt().Elements[hit.Object] == nil {
		return ""
	}
	src, off := stepTiming(e.cv.Plan, e.cv.Index)
	ms := off + e.clock.ms
	e.timeDriver(hit.Object, "")
	for _, m := range e.clock.drivers[hit.Object] {
		if m.source != src || recID(m.Spec) != hit.Action || m.Spec["kind"] != hit.Kind || ms < m.Start {
			continue
		}
		return "m" + hit.Action
	}
	return ""
}
func (e *nativeEditor) openFrameEffect(hit stage.EffectHit) bool {
	if e.seq == nil || e.seq.pose != nil || e.previewing.Peek() {
		return false
	}
	uid := e.effectLane(hit)
	if uid == "" || !e.prepareSeek() {
		return false
	}
	e.revealClockAction(uid, e.clock.ms)
	l := e.seq.current()
	if l == nil || l.uid != uid {
		return false
	}
	if slices.Contains(l.targets, hit.Object) {
		e.seq.keyTarget = hit.Object
	}
	e.notify(fmt.Sprintf(e.h.prefs.T("timeEffectSource"), l.visualName(e.seq), hit.Action))
	return true
}
func (e *nativeEditor) pickFrameEffect(d *editGesture) bool {
	if !e.inTime() || e.cv.Index == 0 || d.frame == nil || d.rev != e.cv.Revision || d.tr.k <= 0 {
		return false
	}
	pt := d.tr.local(d.start.X, d.start.Y)
	return e.openFrameEffect(d.frame.PickEffect(pt.X, pt.Y, 3/d.tr.k))
}
func (e *nativeEditor) effectChoices(id string) {
	if e.frame == nil || e.seq == nil || e.clock.playing || e.clock.dragging {
		return
	}
	n := e.frame.ByID(id)
	if n == nil || n.Master || n.ComparisonOnly {
		return
	}
	var hits []stage.EffectHit
	var choices []desktop.Choice
	for _, m := range n.Motion {
		if m["future"] == true {
			continue
		}
		switch m["kind"] {
		case "particles", "glow", "shadow", "indicate", "surround", "mask", "wipe", "reveal", "trace", "write", "paragraphs", "levels", "count", "pulse", "blur", "underline", "spotlight":
		default:
			continue
		}
		kind := store.Str(m["kind"])
		if m["past"] == true && kind != "trace" && kind != "write" && m["hold"] != true {
			continue
		}
		hit := stage.EffectHit{Object: id, Action: recID(m), Kind: kind}
		if uid := e.effectLane(hit); uid != "" {
			l := &seqLane{kind: kind}
			choices = append(choices, desktop.Choice{Label: l.visualName(e.seq) + " · " + hit.Action, ID: strconv.Itoa(len(hits))})
			hits = append(hits, hit)
		}
	}
	if len(choices) == 0 {
		return
	}
	p := e.h.prefs
	p.Select(fmt.Sprintf(p.T("timeEffects"), len(choices)), "", choices, func(key string) {
		if i, err := strconv.Atoi(key); err == nil && i >= 0 && i < len(hits) {
			e.openFrameEffect(hits[i])
		}
	}).Style(s.Width(s.Fill)).Tooltip(p.T("timeEffectHelp"))
}
