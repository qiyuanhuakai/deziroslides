package stage

import (
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/fontlist"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type Reason struct {
	Code   string `json:"code"`
	Scene  string `json:"scene,omitempty"`
	ID     string `json:"id,omitempty"`
	Detail string `json:"detail,omitempty"`
}
type Selection struct {
	Preference string   `json:"preference"`
	Backend    string   `json:"backend"`
	Version    int      `json:"version"`
	Reasons    []Reason `json:"reasons"`
}

func (s *Selection) Report(code, scene, id, detail string) {
	if code != "stageRemoveShadow" {
		s.Backend = "web"
	}
	reason := Reason{code, scene, id, detail}
	if len(s.Reasons) < 32 && !slices.Contains(s.Reasons, reason) {
		s.Reasons = append(s.Reasons, reason)
	}
}

// Select considers the public route and all reachable supplementary scenes,
// including objects only introduced by an operation and temporary tracks.
// Prefer only relaxes purely decorative choices; meaning and hit areas win.
func Select(p *store.Plan, preference string) (Selection, *Renderer) {
	if preference == "" {
		preference = "stageAuto"
	}
	selected := Selection{preference, "mygo", Version, []Reason{}}
	if preference == "stageWeb" {
		selected.Backend = "web"
		return selected, nil
	}
	r := NewRenderer()
	meta := store.Obj(p.Doc["meta"])
	assets := store.Obj(meta["x-assets"])
	for id, v := range assets {
		media := store.Str(store.Obj(v)["mediaType"])
		if strings.HasPrefix(media, "font/") {
			selected.Report("stageEmbeddedFont", "", id, media)
		}
	}
	var fonts fontlist.Inspector
	seen := map[string]bool{}
	var scene string
	color := func(id string, raw any) {
		if v := store.Str(raw); v != "" {
			if _, ok := paintColor(v); !ok {
				selected.Report("stageColor", scene, id, v)
			}
		}
	}
	inspect := func(id string, o store.O) {
		kind := store.Str(o["x-kind"])
		style := store.Obj(o["style"])
		if kind != "" && kind != "image" {
			selected.Report("stageRich", scene, id, kind)
			return
		}
		for _, key := range []string{"x-semanticZoom", "x-mask", "x-autoFit", "x-slice", "x-crop"} {
			if v := o[key]; v != nil && v != false && v != "" && v != "none" {
				selected.Report("stageRich", scene, id, strings.TrimPrefix(key, "x-"))
			}
		}
		if store.Str(store.Obj(o["x-data"])["videoAssetId"]) != "" {
			selected.Report("stageMedia", scene, id, "video")
		}
		if a := store.Str(o["x-assetId"]); a != "" && !seen[a] {
			seen[a] = true
			asset := store.Obj(assets[a])
			media := store.Str(asset["mediaType"])
			if !slices.Contains([]string{"image/jpeg", "image/png", "image/webp"}, media) || r.Load(a, asset) != nil {
				selected.Report("stageMedia", scene, id, media)
			}
		}
		for _, k := range []string{"bg", "color", "fill", "stroke", "border"} {
			color(id, style[k])
		}
		if sh := style["shadow"]; sh != nil && sh != false && sh != "" && sh != "none" {
			code := "stageEffect"
			if preference == "stageNative" {
				code = "stageRemoveShadow"
			}
			selected.Report(code, scene, id, "shadow")
		}
		family := store.Str(style["fontFamily"])
		if family != "" && family != "system-ui" && family != "sans-serif" {
			if strings.Contains(family, ",") || strings.ContainsAny(family, "\"'") {
				selected.Report("stageFont", scene, id, family)
			} else if missing, _ := fonts.Missing(family, "", int(value(style, "fontWeight", 400)), style["italic"] == true); missing {
				selected.Report("stageFont", scene, id, family)
			}
		}
		for _, key := range []string{"text", "content", "backContent"} {
			if text := store.Str(o[key]); strings.Contains(text, "<") || strings.Contains(text, "$") && strings.Count(text, "$") >= 2 || len(text) > 32768 {
				selected.Report("stageRich", scene, id, key)
			}
		}
		if value(style, "fontSize", 26) > 1024 {
			selected.Report("stageFont", scene, id, family)
		}
	}
	var scanSteps func([]store.Step, []store.Stop)
	scanSteps = func(steps []store.Step, stops []store.Stop) {
		for i, step := range steps {
			if i+1 < len(stops) {
				scene = stops[i+1].SceneID
				color("", stops[i+1].Background)
			}
			if t := step.Transition; t != nil {
				for _, id := range t.Base.Order {
					inspect(id, t.Base.Elements[id])
				}
			}
			for _, track := range step.Tracks {
				if track.Anim["type"] == "spawnFrom" {
					selected.Report("stageEffect", scene, track.ID, "spawnFrom")
				}
				if track.ID != "" {
					inspect(track.ID, track.Patch)
				}
			}
			for _, m := range step.Motion {
				kind := store.Str(m.Spec["kind"])
				switch kind {
				case "fade", "fadeOut", "collapse", "float", "path", "pulse", "color", "unfold", "reflow", "follow", "camera.restore", "camera.front", "camera.orbit", "camera.focus", "camera.track", "camera.path":
					color("", m.Spec["color"])
				default:
					selected.Report("stageEffect", scene, store.Str(m.Spec["id"]), kind)
				}
			}
			scanSteps(step.Span, nil)
		}
	}
	scan := func(id string, plan *store.Plan) {
		scene = id
		if len(plan.Stops) > 0 {
			scene = plan.Stops[0].SceneID
			color("", plan.Stops[0].Background)
		}
		color("", store.Obj(plan.Doc["meta"])["x-background"])
		for _, id := range plan.Base.Order {
			inspect(id, plan.Base.Elements[id])
		}
		scanSteps(plan.Steps, plan.Stops)
	}
	scan(store.Str(meta["x-sceneId"]), p)
	for id, v := range store.Obj(meta["x-scenes"]) {
		info := store.Obj(v)
		if len(store.List(info["views"])) > 0 {
			selected.Report("stageComparison", id, "", "")
		}
		if x := store.Obj(info["spatial"]); x["depthOfField"] == true {
			selected.Report("stageEffect", id, "", "depthOfField")
		}
	}
	for id, v := range store.Obj(meta["x-subplans"]) {
		if plan, ok := v.(*store.Plan); ok {
			scan(id, plan)
		}
	}
	if selected.Backend == "web" {
		return selected, nil
	}
	return selected, r
}

func (r *Renderer) Check(f *Frame) *Reason {
	if len(f.Issues) > 0 {
		return &Reason{"stageRuntime", f.Scene, "", f.Issues[0]}
	}
	if _, ok := paintColor(f.Background); !ok {
		return &Reason{"stageColor", f.Scene, "", f.Background}
	}
	for _, n := range f.Nodes {
		if n.Kind == "image" && r.assets[n.Asset] == nil {
			return &Reason{"stageMedia", f.Scene, n.ID, "image"}
		}
		for _, key := range []string{"color", "bg", "border", "fill", "stroke"} {
			if val := store.Str(n.Style[key]); val != "" {
				if _, ok := paintColor(val); !ok {
					return &Reason{"stageColor", f.Scene, n.ID, val}
				}
			}
		}
		if n.Text != "" && n.Kind != "edge" && n.Kind != "image" {
			if len(n.Text) > 32768 || strings.Contains(n.Text, "<") || value(n.Style, "fontSize", 26) > 1024 {
				return &Reason{"stageRich", f.Scene, n.ID, "text"}
			}
			a := r.Metrics(n)
			if a.Missing || a.Truncated {
				return &Reason{"stageFont", f.Scene, n.ID, a.Family}
			}
		}
	}
	return nil
}
