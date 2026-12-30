package engine

import (
	"errors"
	"maps"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func Meta(p *Plan) Object             { return obj(p.Doc["meta"]) }
func Scene(p *Plan, id string) Object { return obj(obj(Meta(p)["x-scenes"])[id]) }
func Subplan(p *Plan, id string) *Plan {
	if q, ok := obj(Meta(p)["x-subplans"])[id].(*Plan); ok && q != nil {
		return q
	}
	return p
}
func LocalTimeline(p *Plan, x Object) bool {
	if x == nil {
		return false
	}
	s := list(x["stack"])
	return len(s) > 0 && !truth(obj(s[len(s)-1])["route"]) || truth(Meta(p)["x-previewTargets"]) && obj(x["local"])["sceneId"] != Meta(p)["x-sceneId"]
}
func Duration(p *Plan, step int) float64 {
	if step <= 0 || step > len(p.Steps) {
		return 0
	}
	return float64(p.Steps[step-1].Duration)
}
func ScenePosition(p *Plan, index int, ms float64) float64 {
	if index <= 0 || index > len(p.Steps) || p.Steps[index-1].Transition != nil {
		return 0
	}
	s := &p.Steps[index-1]
	total := clamp(ms, 0, float64(s.Duration-s.Hold))
	for i := index - 2; i >= 0 && p.Steps[i].Transition == nil; i-- {
		total += float64(p.Steps[i].Duration)
	}
	return total
}
func SharedDef(d Object) bool { return d["scope"] == "session" || d["shared"] == true }
func Variables(p *Plan, scene Object) []any {
	return slices.Concat(list(Meta(p)["x-variables"]), list(scene["variables"]))
}
func Defaults(p *Plan, scene, shared Object) (Object, Object) {
	vars, layers := Object{}, Object{}
	for _, raw := range Variables(p, scene) {
		d := obj(raw)
		id := str(d["id"])
		dest := vars
		if SharedDef(d) {
			dest = shared
		}
		if !has(dest, id) {
			dest[id], _ = Initial(d)
		}
	}
	for _, raw := range list(scene["layers"]) {
		d := obj(raw)
		layers[str(d["id"])] = d["visible"] != false
	}
	return vars, layers
}
func Modes(scene Object, mode string, choice []any) ([]any, error) {
	views := list(scene["views"])
	ids := make([]any, 0, len(views))
	for _, v := range views {
		ids = append(ids, obj(v)["id"])
	}
	if len(ids) == 0 {
		return ids, nil
	}
	size := len(ids)
	switch mode {
	case "overview", "four", "row", "summary":
		return ids, nil
	case "focus":
	case "single":
		size = 1
	case "pair":
		size = min(size, 2)
	default:
		return nil, errors.New("DANGLING_VIEW")
	}
	result := make([]any, 0, len(ids))
	for _, id := range choice {
		if !slices.Contains(ids, id) {
			return nil, errors.New("DANGLING_VIEW")
		}
		if !slices.Contains(result, id) {
			result = append(result, id)
		}
	}
	for _, id := range ids {
		if !slices.Contains(result, id) {
			result = append(result, id)
		}
	}
	return result[:size], nil
}
func Location(p *Plan, id string, shared Object) Object {
	scene := Scene(p, id)
	vars, layers := Defaults(p, scene, shared)
	views := list(scene["views"])
	mode := str(scene["mode"])
	if mode == "" {
		switch len(views) {
		case 0, 1:
			mode = "single"
		case 2:
			mode = "pair"
		default:
			mode = "four"
		}
	}
	sync := obj(scene["sync"])
	columns := Object{}
	active, _ := Modes(scene, mode, list(scene["initialViewIds"]))
	for _, row := range views {
		view := obj(row)
		sid := str(view["sceneId"])
		v, l := Defaults(p, Scene(p, sid), shared)
		columns[str(view["id"])] = Object{"sceneId": sid, "step": 0., "ms": 0., "vars": v, "layers": l}
	}
	return Object{"sceneId": id, "step": 0., "vars": vars, "layers": layers, "mode": mode, "stageId": "", "progress": 1.,
		"linked": truth(or(sync["view"], scene["linked"])), "sync": Object{"stage": sync["stage"] != false, "time": sync["time"] != false, "highlight": sync["highlight"] != false},
		"active": active, "columns": columns, "selected": []any{}, "highlights": []any{}, "tracking": false}
}
func Address(p *Plan, index int) (string, int) {
	if index >= 0 && index < len(p.Stops) {
		s := p.Stops[index]
		return s.SceneID, s.Index
	}
	return str(Meta(p)["x-sceneId"]), index
}
func InitExplore(p *Plan, index int) Object {
	shared := Object{}
	id, at := Address(p, index)
	local := Location(p, id, shared)
	local["step"] = float64(at)
	return Object{"serial": 0., "index": float64(index), "local": local, "shared": shared, "stack": []any{}, "undoDepth": 0.}
}

type Position struct {
	Step    int
	MS      float64
	Missing bool
}

func stepIndex(p *Plan, key any) int {
	if n := num(key, -1); n >= 0 && float64(int(n)) == n {
		return int(n)
	}
	if key == "" {
		return 0
	}
	if id, ok := key.(string); ok {
		for i, v := range list(p.Doc["steps"]) {
			if obj(v)["id"] == id {
				return i + 1
			}
		}
	}
	return -1
}
func StagePosition(p *Plan, mapping any, progress float64) (Position, error) {
	if mapping == nil {
		return Position{Missing: true}, nil
	}
	order := list(mapping)
	if order == nil {
		order = []any{mapping}
	}
	start, end := stepIndex(p, entry(order, 0)), stepIndex(p, entry(order, len(order)-1))
	if start < 0 || end < start || end > len(p.Steps) || !finite(progress) {
		return Position{}, errors.New("STAGE_CONFLICT")
	}
	if len(order) > 1 && progress < 1 {
		total := 0.
		for i := start; i <= end; i++ {
			total += Duration(p, i)
		}
		ms := total * clamp(progress, 0, 1)
		for i := start; i <= end; i++ {
			d := Duration(p, i)
			if d > 0 && ms <= d {
				return Position{Step: i, MS: ms}, nil
			}
			ms -= d
		}
	}
	return Position{Step: end, MS: Duration(p, end)}, nil
}

func positionColumns(p *Plan, scene, where Object, progress float64, preview bool) (Object, error) {
	cols := maps.Clone(obj(where["columns"]))
	sync := obj(where["sync"])
	lead := entry(list(where["active"]), 0)
	for _, raw := range list(scene["views"]) {
		v := obj(raw)
		id := str(v["id"])
		if id != lead && (sync["stage"] == false || preview && sync["time"] == false) {
			continue
		}
		f := progress
		if id != lead && sync["time"] == false {
			f = 1
		}
		pos, err := StagePosition(Subplan(p, str(v["sceneId"])), obj(v["stages"])[str(where["stageId"])], f)
		if err != nil {
			return nil, err
		}
		c := maps.Clone(obj(cols[id]))
		if c == nil {
			return nil, errors.New("DANGLING_VIEW")
		}
		c["step"], c["ms"], c["missing"] = float64(pos.Step), pos.MS, pos.Missing
		cols[id] = c
	}
	return cols, nil
}

func SetStage(p *Plan, scene, target Object, id string, progress float64) error {
	if find(scene, "stages", id) == nil || !finite(progress) {
		return errors.New("STAGE_CONFLICT")
	}
	target["stageId"] = id
	delete(target, "followMs")
	if before := obj(target["beforeSolo"]); before != nil && truth(target["override"]) && target["mode"] != "single" {
		before["columns"] = store.Copy(obj(target["columns"]))
	} else {
		delete(target, "beforeSolo")
	}
	f := clamp(progress, 0, 1)
	target["progress"] = f
	columns, err := positionColumns(p, scene, target, f, false)
	if err == nil {
		target["columns"] = columns
	}
	return err
}

// AtStageTime derives a sample without committing a clock change. A speaker
// preview can sample the same location without disturbing the audience.
func AtStageTime(p *Plan, scene, where Object, ms float64) (Object, error) {
	follow := num(where["followMs"], 0)
	if follow == 0 {
		return where, nil
	}
	progress := clamp(ms/follow, 0, 1)
	if progress == num(where["progress"], -1) {
		return where, nil
	}
	cols, err := positionColumns(p, scene, where, progress, true)
	if err != nil {
		return nil, err
	}
	out := maps.Clone(where)
	out["progress"], out["columns"] = progress, cols
	return out, nil
}

func Related(links []any, sceneID, elementID string) []any {
	type key struct{ scene, element string }
	anchor := key{sceneID, elementID}
	result := []any{Object{"sceneId": sceneID, "elementId": elementID}}
	seen := map[key]bool{anchor: true}
	for _, raw := range links {
		link := obj(raw)
		var group []key
		for _, side := range []string{"members", "from", "to"} {
			rows := list(link[side])
			if obj(link[side]) != nil {
				rows = []any{link[side]}
			}
			for _, v := range rows {
				group = append(group, key{str(obj(v)["sceneId"]), str(obj(v)["elementId"])})
			}
		}
		if !slices.Contains(group, anchor) {
			continue
		}
		for _, k := range group {
			if !seen[k] {
				seen[k] = true
				result = append(result, Object{"sceneId": k.scene, "elementId": k.element})
			}
		}
	}
	return result
}
