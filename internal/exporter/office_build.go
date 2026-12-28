package exporter

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Office stores a click group as one indefinite parallel time node. Other
// objects in the group start relative to that click, including delayed ones.
type officeBuild struct {
	auto    bool
	effects []officeEffect
}

type officeEffect struct {
	kind             string
	shape, paragraph int
	start, duration  int
	spec             O
	path             string
	axes             []officeAxis
}

type officeAnimationReport struct {
	Effects     int  `json:"effects"`
	Clicks      int  `json:"clicks"`
	Automatic   bool `json:"automatic"`
	Approximate int  `json:"approximate"`
	Skipped     int  `json:"skipped"`
	Details     []O  `json:"details,omitempty"`
}

// Mirror staggered() in the player. The cue duration includes the full
// stagger, and the last item must still finish inside that interval.
func officeInterval(start, duration, i, count int, stagger float64) (int, int) {
	if count <= 1 || duration <= 0 || stagger <= 0 {
		return start, max(1, duration)
	}
	gap := min(float64(duration)*.88/float64(count-1), stagger)
	delta := int(math.Round(gap * float64(i)))
	end := duration - int(math.Round(gap*float64(count-1-i)))
	return start + delta, max(1, end-delta)
}

func (s *officeSlide) buildSteps() []store.Step {
	d := s.writer.delivery
	state := d.States[s.n-1]
	if !state.Build {
		return nil
	}
	// Use the selected route's steps, not the entire source scene. A short
	// route can merge several intervals into a single speaker stop.
	first := state.Index
	for first > 0 && d.Plan.Stops[first].Index > 0 {
		first--
	}
	return d.Plan.Steps[first:state.Index]
}

func buildSpan(step store.Step) []store.Step {
	if len(step.Span) > 0 {
		return step.Span
	}
	return []store.Step{step}
}

func officeTargets(spec O) []any {
	if id := store.Str(spec["targets"]); id != "" {
		return []any{id}
	}
	return store.List(spec["targets"])
}

func (s *officeSlide) builds() []officeBuild {
	var result []officeBuild
	for _, step := range s.buildSteps() {
		span := buildSpan(step)
		group := officeBuild{auto: span[0].Enter}
		offset := 0
		for _, part := range span {
			for _, cue := range part.Motion {
				s.appendEffects(&group, cue, offset)
			}
			offset += part.Duration
		}
		if len(group.effects) == 0 {
			continue
		}
		slices.SortStableFunc(group.effects, func(a, b officeEffect) int { return cmp.Compare(a.start, b.start) })
		s.build.Effects += len(group.effects)
		if group.auto {
			s.build.Automatic = true
		} else {
			s.build.Clicks++
		}
		result = append(result, group)
	}
	if s.build.Skipped > 0 {
		s.page.Warnings = append(s.page.Warnings, "PPTX_MOTION_SKIPPED")
	}
	if s.build.Approximate > 0 {
		s.page.Warnings = append(s.page.Warnings, "PPTX_MOTION_APPROXIMATED")
	}
	return result
}

func (s *officeSlide) appendEffects(group *officeBuild, cue store.MotionTrack, offset int) {
	spec := cue.Spec
	kind := store.Str(spec["kind"])
	ids := officeTargets(spec)
	var samples []any
	if kind == "keyframes" {
		samples = officeKeySamples(spec)
	}
	if len(ids) == 0 {
		ids = []any{""}
	}
	for i, raw := range ids {
		id := store.Str(raw)
		if store.ShownAtEntry(spec, id) {
			continue
		}
		warn := func(output string) {
			if output == "" {
				s.build.Skipped++
			} else {
				s.build.Approximate++
			}
			s.build.Details = append(s.build.Details, O{"cue": spec["id"], "target": id, "kind": kind, "output": output})
		}
		// A group split for an independently animated child still builds
		// as a unit. Give each part its parent's interval, including stagger.
		targets := s.splitGroups[id]
		if len(targets) == 0 {
			targets = []string{id}
		}
		for _, target := range targets {
			obj := s.nodes[target]
			if obj == nil || obj.ShapeID <= 1 || s.page.Fallback != "" || obj.MapKind == "video" {
				warn("")
				continue
			}
			start, duration := officeInterval(offset+cue.Start, cue.End-cue.Start, i, len(ids), store.Num(spec["staggerMs"], 0))
			e := officeEffect{kind: kind, shape: obj.ShapeID, start: start, duration: duration, spec: spec}
			switch kind {
			case "fade", "fadeOut", "wipe", "reveal", "pulse":
			case "float":
				e.path = s.floatPath(spec)
			case "collapse":
				e.kind = "fadeOut"
				warn(e.kind)
			case "paragraphs", "levels":
				e.kind = "fade"
				if obj.MapKind != "text" || obj.Text == nil || len(obj.Text.Paragraphs) == 0 || store.Has(spec, "partKey") {
					if store.Has(spec, "index") || store.Has(spec, "partKey") {
						warn("")
						continue
					}
					warn(e.kind)
					break
				}
				n := len(obj.Text.Paragraphs)
				index := int(store.Num(spec["index"], -1))
				if index >= n {
					warn("")
					continue
				}
				for j := range n {
					if index >= 0 && j != index {
						continue
					}
					part := e
					part.paragraph = j + 1
					if index < 0 {
						part.start, part.duration = officeInterval(start, duration, j, n, store.Num(spec["staggerMs"], 0))
					}
					group.effects = append(group.effects, part)
				}
				continue
			case "trace", "write", "mask", "rows", "columns", "grow", "line":
				if store.Has(spec, "index") || store.Has(spec, "partKey") || store.Has(spec, "rowId") || store.Has(spec, "columnId") || spec["reverse"] == true {
					warn("")
					continue
				}
				e.kind = "wipe"
				warn(e.kind)
			case "glow", "indicate", "surround", "underline", "spotlight", "magnify", "max", "rowHighlight", "shadow", "particles", "flow", "blur":
				e.kind = "pulse"
				warn(e.kind)
			case "color":
				if obj.MapKind != "text" && obj.MapKind != "shape" {
					warn("")
					continue
				}
				if obj.MapKind == "text" {
					e.kind = "fontColor"
				}
			case "keyframes":
				mapped := s.propertyEffect(obj, spec, samples, &e)
				warn(mapped)
				if mapped == "" {
					continue
				}
			case "path":
				e.path = s.motionPath(obj, spec)
				if e.path == "" {
					warn("")
					continue
				}
				if store.Str(spec["curve"]) != "" && spec["curve"] != "linear" {
					warn("path")
				}
			default:
				// A static authored object is preferable to an unrelated animation.
				warn("")
				continue
			}
			group.effects = append(group.effects, e)
		}
	}
}

// Motion paths are normalized to the physical slide, including letterboxing.
// A DZS path uses absolute canvas coordinates. An Office path is relative to
// the shape as drawn in the authored slide.
func (s *officeSlide) motionPath(o *OfficeObject, spec O) string {
	points := store.List(spec["path"])
	if len(points) < 2 || len(o.Parents) > 0 || o.Rotation != 0 || o.Scale <= 0 {
		return ""
	}
	state := s.writer.delivery.StepAt(s.writer.delivery.States[s.n-1]).S
	base := state.Elements[o.Node.ID]
	if base == nil {
		return ""
	}
	var path strings.Builder
	x, y := store.Num(base["x"], 0), store.Num(base["y"], 0)
	for i, item := range points {
		p := store.Obj(item)
		if p == nil || store.Has(p, "w") || store.Has(p, "h") || store.Num(p["z"], 0) != 0 {
			return ""
		}
		verb := "L"
		if i == 0 {
			verb = "M"
		}
		fmt.Fprintf(&path, "%s %.7f %.7f ", verb, (store.Num(p["x"], x)-x)*o.Scale/(s.page.Width+2*s.dx), (store.Num(p["y"], y)-y)*o.Scale/(s.page.Height+2*s.dy))
	}
	return path.String() + "E"
}
func (s *officeSlide) floatPath(spec O) string {
	d := store.Num(spec["amount"], s.page.Height*.02)
	x, y := 0., 0.
	switch spec["direction"] {
	case "left":
		x = d
	case "right":
		x = -d
	case "down":
		y = -d
	default:
		y = d
	}
	return fmt.Sprintf("M %.7f %.7f L 0 0 E", x/(s.page.Width+2*s.dx), y/(s.page.Height+2*s.dy))
}
