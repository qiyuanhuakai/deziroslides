// Package inspection explains the measured results of a detached render.
// Diagnostics never rewrite facts or directly modify a document.
package inspection

import (
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type O = store.O
type report struct {
	plan              *store.Plan
	d                 *exporter.Delivery
	revision          any
	samples           map[int][]stage.Observation
	seen              map[string]bool
	findings, ignored []any
	counts            map[string]int
	signatures        map[string]string
}

const Version = "visual/1"

func Report(p *store.Plan, d *exporter.Delivery, raw []any, minimum float64, result O, stops int, capped bool) {
	r := report{plan: p, d: d, revision: result["revision"], samples: map[int][]stage.Observation{}, seen: map[string]bool{}, counts: map[string]int{}, signatures: map[string]string{}, findings: []any{}, ignored: []any{}}
	if r.revision == nil {
		r.revision = 0
	}
	for _, v := range d.Observations {
		r.samples[v.Sample] = append(r.samples[v.Sample], v)
	}
	for _, v := range raw {
		o := store.Obj(v)
		key := int(store.Num(o["sample"], 0))
		if key < 0 || key >= len(d.States) {
			continue
		}
		s := d.States[key]
		id, code := store.Str(o["id"]), store.Str(o["code"])
		severity, confidence := "block", .98
		if d.Options.Visual {
			if s.Position != nil {
				severity = "review"
				confidence = .83
				if code == "TEXT_OVERLAP" {
					code = "MOTION_COLLISION"
				}
			}
			if code == "OUTSIDE_PAGE" {
				for _, b := range r.samples[key] {
					if b.Camera && store.Str(o["scene"]) == b.Scene {
						severity = "advice"
						o["cameraCrop"] = true
					}
				}
			}
			if slices.Contains([]string{"MISSING_ASSET", "FONT_TOO_SMALL", "GLYPH_MISSING", "FONT_MISSING", "INVALID_EQUATION"}, code) {
				severity = "block"
			}
		}
		r.add(key, code, id, severity, confidence, o)
	}
	// A font can have the requested family name but lack specific glyphs.
	for _, warn := range d.Warnings {
		if warn.Code != "GLYPH_MISSING" || len(warn.IDs) < 3 {
			continue
		}
		for i, s := range d.States {
			if s.Scene != warn.IDs[0] && warn.IDs[0] != "" {
				continue
			}
			if !s.Subplan && d.Plan.At(s.Index).S.Elements[warn.IDs[1]] == nil {
				continue
			}
			r.add(i, warn.Code, warn.IDs[1], "block", .98, O{"family": warn.IDs[2]})
			break
		}
	}
	if d.Options.Visual {
		r.structure()
		r.visuals()
	}
	target := d.Options.Target
	if target == "" {
		target = "auto"
	}
	result["ok"] = r.counts["block"] == 0
	result["scope"] = "layout"
	out := O{"version": Version, "renderer": d.Renderer, "target": target, "fallback": d.Fallback, "statesChecked": len(d.States), "stopsChecked": stops, "minFontPx": minimum, "issues": r.findings, "ignored": r.ignored, "severity": r.counts, "viewport": []int{d.Width, d.Height}}
	if d.Options.Visual {
		result["scope"] = "visual"
		out["minProjectedPx"] = d.Options.MinProjected
		out["sampled"] = true
		out["samplingLimited"] = capped
		out["checked"] = []string{"structure", "layout", "glyphs", "bounds", "visibility", "projection", "sampled-motion", "connector-endpoints", "morph-pairs", "keyboard-targets", "overlap", "resource-loading"}
		out["manual"] = []string{"source-accuracy", "intentional-crop", "reading-order", "interaction-recovery", "unobserved-intervals"}
		cannot := []string{"all-possible-interactions", "non-solid-background-contrast"}
		if d.Renderer == "mygo.offscreen" {
			cannot = append(cannot, "browser-specific-appearance")
		}
		if len(d.Observations) == 0 {
			cannot = append(cannot, "frame-observations")
		}
		out["unavailable"] = cannot
		out["coverage"] = "Selected samples only. Untested times and interaction paths remain unverified."
	}
	result["layout"] = out
	if r.counts["block"] > 0 {
		result["code"] = "LAYOUT_FAILED"
	}
}
func milliseconds(d *exporter.Delivery, s exporter.Still) float64 {
	if s.Position != nil {
		return *s.Position
	}
	if d.Options.Position != nil {
		return *d.Options.Position
	}
	return float64(d.StepAt(s).Duration)
}

var advice = map[string]string{
	"CONTENT_OVERFLOW":  "Increase the text box or adjust wrapping.",
	"OUTSIDE_PAGE":      "Check camera cropping or move the object inside the page.",
	"TEXT_OVERLAP":      "Move the annotation or separate the lines.",
	"MOTION_COLLISION":  "Stagger the movements or rebind the annotation.",
	"FONT_TOO_SMALL":    "Increase the type size and reflow the box.",
	"PROJECTED_SMALL":   "Enlarge the view or show fewer columns.",
	"LOW_CONTRAST":      "Increase text and background contrast.",
	"PARTIAL_OCCLUSION": "Check layer order and transparency.",
	"KEYBOARD_TARGET":   "Provide a keyboard-reachable action.",
	"BLOCKED_CONTROL":   "Move the interactive object above the obstruction.",
	"LABEL_JUMP":        "Check follow offsets and step boundaries.",
	"EMPTY_STOP":        "Consider merging the stop with its neighbor.",
	"SHORT_STOP":        "Check the pace and allow reading time.",
	"REPEATED_FADE":     "Reduce repeated fades or consolidate stops.",
	"EMPTY_TITLE":       "Add a title for navigation.",
	"MISSING_SOURCE":    "Verify and cite the source.",
	"READING_ORDER":     "Review reading order.",
	"CAPTION_GAP":       "Check the distance to the referenced object.",
	"CONNECTOR_GAP":     "Check the endpoint binding and the target position.",
	"MORPH_MISMATCH":    "Choose compatible objects or explicitly disable the match.",
	"MISSING_ASSET":     "Restore or replace the missing media.",
	"FONT_MISSING":      "Install the requested font or choose an available family.",
	"INVALID_EQUATION":  "Correct the equation and preview the rendered result.",
	"GLYPH_MISSING":     "Use a font covering the characters.",
}

func (r *report) add(i int, code, id, severity string, confidence float64, evidence O) {
	s := r.d.States[i]
	if ids := r.d.Options.Elements; len(ids) > 0 && !slices.Contains(ids, id) && !slices.Contains(ids, store.Str(evidence["other"])) {
		return
	}
	scene := store.Str(evidence["scene"])
	if scene == "" {
		scene = s.Scene
	}
	key := fmt.Sprintf("%d/%s/%s/%s/%s/%s", i, scene, code, id, store.Str(evidence["other"]), store.Str(evidence["view_id"]))
	if r.seen[key] {
		return
	}
	r.seen[key] = true
	x := store.Copy(evidence)
	x["code"] = code
	x["page"] = s.Page
	x["scene"] = scene
	x["step"] = s.Step
	x["sample"] = i
	if id != "" {
		x["id"] = id
	}
	x["severity"] = severity
	x["confidence"] = confidence
	x["position_ms"] = milliseconds(r.d, s)
	if s.Variant != "" {
		x["variant"] = s.Variant
	}
	if s.Position != nil {
		x["transition"] = true
	}
	if si := s.Index; si >= 0 && si < len(r.d.Plan.Stops) && !s.Subplan {
		stop := r.d.Plan.Stops[si]
		x["stepId"] = stop.StepID
		x["slideId"] = stop.SlideID
	}
	if r.d.Options.Visual {
		x["version"] = Version
		x["revision"] = r.revision
		x["renderer"] = r.d.Renderer
		x["viewport"] = []int{r.d.Width, r.d.Height}
		x["suggestion"] = advice[code]
		if advice[code] == "" {
			x["suggestion"] = "Review the affected object in the sampled frame."
		}
		x["evidence"] = store.Copy(evidence)
		x["status"] = "checked"
		if s.Position == nil && s.Variant == "" && !s.Subplan && scene == s.Scene && id != "" {
			if command := repair(r.plan, s, code, id, evidence, r.samples[i]); command != nil {
				x["suggested_operations"] = []any{command}
			}
		}
		if severity != "block" {
			x["status"] = "review"
		}
		for _, ob := range r.samples[i] {
			if ob.Scene != scene || store.Str(x["view_id"]) != "" && ob.View != store.Str(x["view_id"]) {
				continue
			}
			for _, el := range ob.Items {
				if el.ID == id {
					if el.Family != "" {
						x["family"] = el.Family
					}
					x["bounds"] = el.Box
					break
				}
			}
		}
	}
	if id != "" && store.VisualIntent(code) && scene == s.Scene {
		k := fmt.Sprintf("%s/%s/%d/%s", scene, id, s.Step, store.Str(x["other"]))
		sig, ok := r.signatures[k]
		if !ok {
			sig = store.IntentSignature(r.plan, scene, id, store.Str(x["other"]), s.Step)
			r.signatures[k] = sig
		}
		if sig != "" {
			x["signature"] = sig
			for _, v := range store.List(r.plan.Doc["x-visualIntent"]) {
				if rule := store.Obj(v); rule["signature"] == sig && rule["code"] == code && rule["sceneId"] == scene && rule["elementId"] == id {
					x["status"] = "ignored"
					r.ignored = append(r.ignored, x)
					return
				}
			}
		}
	}
	r.counts[severity]++
	r.findings = append(r.findings, x)
}

// Expressions on a diagram or binding can animate a complete step without
// emitting any imperative operation, keyframe or transition.
func readsClock(value any) bool {
	switch x := value.(type) {
	case O:
		switch x["time"] {
		case "stepMs", "localMs", "sceneMs", "stepProgress", "progress":
			return true
		}
		for _, field := range x {
			if readsClock(field) {
				return true
			}
		}
	case []any:
		return slices.ContainsFunc(x, readsClock)
	}
	return false
}

func (r *report) structure() {
	book := r.plan.Book
	checked := map[string]bool{}
	animated := map[string]bool{}
	for i, s := range r.d.States {
		if s.Subplan || s.Position != nil || s.Variant != "" {
			continue
		}
		step := r.d.StepAt(s)
		if book != nil && !checked[s.Scene] {
			scene := book.Get("scenes", s.Scene)
			animated[s.Scene] = len(store.List(scene["simulations"])) > 0 || readsClock(scene["diagrams"]) || readsClock(scene["bindings"])
		}
		if s.Step != 0 && (step.Duration == 0 || !animated[s.Scene]) && len(step.Tracks) == 0 && len(step.Motion) == 0 && len(step.Span) == 0 && step.Transition == nil {
			r.add(i, "EMPTY_STOP", "", "advice", .66, O{"duration_ms": step.Duration})
		}
		if step.Duration > 0 && step.Duration < 90 {
			r.add(i, "SHORT_STOP", "", "advice", .67, O{"duration_ms": step.Duration})
		}
		if s.Index >= 2 {
			older := r.d.Plan.At(s.Index - 1)
			for _, t := range step.Tracks {
				if t.Anim["type"] == "fade" && slices.ContainsFunc(older.Tracks, func(a *store.Track) bool { return a.ID == t.ID && a.Anim["type"] == "fade" }) {
					r.add(i, "REPEATED_FADE", t.ID, "advice", .75, O{"previous_index": s.Index - 1})
				}
			}
		}
		if book == nil || checked[s.Scene] {
			continue
		}
		checked[s.Scene] = true
		if slide := book.Roots[s.Scene]; slide != nil && strings.TrimSpace(store.Str(slide["title"])) == "" {
			r.add(i, "EMPTY_TITLE", "", "advice", .99, O{})
		}
		sc := book.Get("scenes", s.Scene)
		for _, v := range store.List(sc["occurrences"]) {
			occ := store.Obj(v)
			entity := book.Get("entities", store.Str(occ["entityId"]))
			if entity["role"] == "evidence" && entity["source"] == nil && len(store.List(entity["citationIds"])) == 0 {
				r.add(i, "MISSING_SOURCE", store.Str(occ["elementId"]), "review", .72, O{"entityId": occ["entityId"]})
			}
		}
		for _, v := range store.List(sc["beats"]) {
			b := store.Obj(v)
			if b["requiresSource"] == true && b["source"] == nil && len(store.List(b["citationIds"])) == 0 {
				r.add(i, "MISSING_SOURCE", "", "review", .83, O{"beatId": b["id"]})
			}
		}
	}
}
func round(n float64) float64 { return math.Round(n*100) / 100 }
