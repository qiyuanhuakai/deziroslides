package stage

import (
	"encoding/json"
	"math"
	"slices"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/trajectory"
)

// Compile only independent, numeric layers. Use the same resolved timeline
// as Deck, including absolute track ranges and all cues in the scene. The
// interactions, view layouts, transitions and unsupported properties
// continue through the ordinary frame stream. No approximated poses.
type poseProgram struct {
	schedule                                   poseSchedule
	camera                                     []viewCue
	view                                       viewPose
	entryEvents                                []store.O
	identity                                   *streamRevision
	template                                   Frame
	slots                                      map[string]int
	space                                      map[string][4]float64
	pivots                                     map[string][2]float32
	items                                      []poseItem
	order                                      []int
	width, height, distance, elapsed, duration float64
	world                                      []poseSample
}

type poseItem struct {
	billboard        bool
	base             Node
	local            poseValues
	pivotX, pivotY   float64
	anchorX, anchorY bool
	pulses           []poseCue
	channels         []poseChannel
	parent           int
	fixed            bool
	edits            []poseEdit
	paths            []poseCue
	effect           *poseCue
}

type poseValues struct{ x, y, z, angle, scale, alpha, w, h float64 }
type poseEdit struct {
	colors     *poseColors
	start, end float64
	ease       string
	keys       uint16
	to         poseValues
	text       string
}

const (
	poseX = 1 << iota
	poseY
	poseZ
	poseAngle
	poseScale
	poseAlpha
	poseText
	poseW
	poseH
)

type poseCue struct {
	start, duration float64
	offset          int
	ease            string
	relative, hold  bool
	path            *trajectory.Path
	spec            store.O
	future, past    []store.O
}

func poseEditFor(track *store.Track) (poseEdit, bool) {
	e := poseEdit{start: float64(track.Start), end: float64(track.End), ease: store.Str(track.Anim["ease"])}
	if track.Action != "update" || track.Temp || track.End < track.Start {
		return e, false
	}
	switch store.Str(track.Anim["type"]) {
	case "", "morph", "none":
	default:
		return e, false
	}
	switch e.ease {
	case "outBack":
		if _, ok := track.Patch["scale"]; !ok || len(track.Patch) != 1 {
			return e, false
		}
	case "", "linear", "inQuad", "outQuad", "inOutQuad", "inCubic", "outCubic", "inOutCubic":
	default:
		return e, false
	}
	for key, v := range track.Patch {
		if key == "content" {
			s, ok := v.(string)
			if !ok {
				return e, false
			}
			e.text = s
			e.keys |= poseText
			continue
		}
		n := store.Num(v, math.NaN())
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return e, false
		}
		switch key {
		case "w", "h":
			if n <= 0 || n > 1e6 {
				return e, false
			}
			if key == "w" {
				e.to.w = n
				e.keys |= poseW
			} else {
				e.to.h = n
				e.keys |= poseH
			}
		case "x":
			e.to.x = n
			e.keys |= poseX
		case "y":
			e.to.y = n
			e.keys |= poseY
		case "z":
			e.to.z = n
			e.keys |= poseZ
		case "rotateZ":
			e.to.angle = n
			e.keys |= poseAngle
		case "scale":
			e.to.scale = n
			e.keys |= poseScale
		case "opacity":
			e.to.alpha = n
			e.keys |= poseAlpha
		default:
			return e, false
		}
	}
	return e, true
}

func (it *poseItem) bindCue(m store.MotionTrack, spec store.O, offset int) bool {
	a := m.Spec
	if len(store.List(a["targets"])) != 1 || m.End < m.Start || a["x-entryVisible"] != nil {
		return false
	}
	q := poseCue{offset: offset, start: float64(m.Start), duration: float64(m.End - m.Start), ease: store.Str(a["ease"]), hold: a["hold"] == true, relative: a["relativePath"] == true}
	switch q.ease {
	case "", "linear", "in", "out", "smooth", "classic":
	default:
		return false
	}
	switch a["kind"] {
	case "keyframes", "shapePath":
		return it.bindChannel(q, a)
	case "path":
		if len(it.channels) > 0 {
			return false
		}
		if offset > 0 {
			return true
		}
		q.path, _ = a["path"].(*trajectory.Path)
		if q.path == nil || q.path.Len() < 2 || q.path.Fields() != "txy" && q.path.Fields() != "txyz" && q.path.Fields() != "htwxy" || q.path.InvalidTimeIndex() >= 0 {
			return false
		}
		it.paths = append(it.paths, q)
	case "pulse":
		if offset == 0 {
			q.spec = spec
			it.pulses = append(it.pulses, q)
		}
	case "trace", "write", "particles", "underline", "surround":
		if offset != 0 && a["kind"] != "trace" && a["kind"] != "write" {
			return true
		}
		if it.effect != nil || it.base.Type == "group" {
			return false
		}
		q.spec = spec
		if a["kind"] == "trace" || a["kind"] == "write" {
			q.future = q.action(0, -1)
			q.past = q.action(q.duration, 1)
		} else if q.hold && offset == 0 {
			q.past = q.action(q.duration, 1)
		}
		it.effect = &q
	default:
		return false
	}
	return true
}

func posePrototype(o store.O, scene string) (poseItem, bool) {
	for k := range o {
		switch k {
		case "x-data", "x-source", "x-caption", "x-language", "x-codeLines", "x-crop", "x-mask", "x-appearance", "x-billboard", "x-kind", "type", "id", "style", "text", "content", "shape", "w", "h", "x", "y", "z", "pivotX", "pivotY", "opacity", "rotateZ", "scale", "parentId", "x-continuityId", "x-screenFixed", "x-master", "x-name", "x-role", "x-alt", "x-autoFit", "x-timeFields", "x-layerId", "x-assetId", "x-fit", "x-number":
		default:
			return poseItem{}, false
		}
	}
	id, typ, shape := store.Str(o["id"]), store.Str(o["type"]), store.Str(o["shape"])
	switch typ {
	case "shape":
		switch shape {
		case "rect", "ellipse", "circle", "hexagon", "diamond", "pill", "polyline", "freeform":
		default:
			return poseItem{}, false
		}
	case "group", "text":
	default:
		return poseItem{}, false
	}
	w, h := store.Num(o["w"], 0), store.Num(o["h"], 0)
	if typ != "group" && (w <= 0 || h <= 0 || w > 1e6 || h > 1e6) {
		return poseItem{}, false
	}
	content := o["content"]
	if content == nil {
		content = o["text"]
	}
	text, ok := content.(string)
	if !ok && content != nil {
		return poseItem{}, false
	}
	role, name := store.Str(o["x-role"]), store.Str(o["x-name"])
	if name == "" {
		name = role
	}
	kind := typ
	if k := store.Str(o["x-kind"]); k != "" {
		if typ != "text" {
			return poseItem{}, false
		}
		kind = k
	}
	item := poseItem{billboard: o["x-billboard"] == true, parent: -1, anchorX: o["pivotX"] != nil, anchorY: o["pivotY"] != nil, fixed: o["x-screenFixed"] == true, pivotX: store.Num(o["pivotX"], w/2), pivotY: store.Num(o["pivotY"], h/2),
		local: poseValues{w: w, h: h, x: store.Num(o["x"], 0), y: store.Num(o["y"], 0), z: store.Num(o["z"], 0), angle: store.Num(o["rotateZ"], 0), scale: store.Num(o["scale"], 1), alpha: store.Num(o["opacity"], 1)},
		base: Node{ID: id, Source: scene + "/" + id, Type: typ, Kind: kind, Shape: shape, Width: float32(w), Height: float32(h), Text: text, Master: o["x-master"] == true || store.Str(o["x-master"]) != "",
			Name: name, Role: role, Alt: store.Str(o["x-alt"]), AutoFit: o["x-autoFit"] == true, TimeFields: o["x-timeFields"] == true}}
	item.base.bindContent(o)
	if !item.bindGeometry(o) {
		return poseItem{}, false
	}
	if st := store.Obj(o["style"]); st != nil {
		// The public frame contract uses JSON numbers, even for integer input.
		raw, err := json.Marshal(st)
		if err != nil || json.Unmarshal(raw, &item.base.Style) != nil {
			return poseItem{}, false
		}
	}
	return item, true
}

const minPoseTracks = 96

// Even one morph can touch thousands of vertices. Make the same
// decision for standalone slides, editor previews and a full route.
func preparePoseStep(step *store.Step) bool {
	return len(step.Tracks)+len(step.Motion) >= minPoseTracks ||
		slices.ContainsFunc(step.Motion, func(m store.MotionTrack) bool { return m.Spec["kind"] == "shapePath" })
}

// Retain one mutable scratch array. A speaker preview never changes the
// active timeline, and an unsupported step is checked only once per visit.
func (l *playbackPlan) program(index int) *poseProgram {
	if l.attempted == index {
		return l.poses
	}
	l.poses = nil
	l.attempted = index
	p := l.source
	if index <= 0 || index > len(p.Steps) {
		return nil
	}
	pos := index - 1
	st := &p.Steps[pos]
	// A single moving object can share a canvas with thousands of static
	// ones. The same schedule applies in the editor and on a standalone slide.
	sparse := !preparePoseStep(st)
	if st.Transition != nil {
		return nil
	}
	meta := store.Obj(p.Doc["meta"])
	if meta["x-spatial"] != nil || meta["x-layers"] != nil || meta["x-previewTargets"] != nil {
		return nil
	}
	start, end := pos, pos+1
	for start > 0 && p.Steps[start].Transition == nil {
		start--
	}
	for end < len(p.Steps) && p.Steps[end].Transition == nil {
		end++
	}
	var elapsed int
	for i := start; i < pos; i++ {
		if p.Steps[i].Transition == nil {
			elapsed += p.Steps[i].Duration
		}
	}
	var state store.State
	if l.author {
		state = p.At(pos).S
	} else {
		state = p.PlaybackStart(pos)
	}
	if sparse && len(state.Order) < minPoseTracks {
		return nil
	}
	l.poses = compilePose(p, state, pos, start, end, elapsed)
	if l.author && l.poses != nil && len(l.poses.camera) != 0 {
		l.poses = nil
	}
	if l.poses != nil && !l.author {
		for i := range l.poses.items {
			l.poses.items[i].bindFace()
		}
		l.poses.slots = nil
	}
	return l.poses
}

func compilePose(p *store.Plan, state store.State, pos, start, end, elapsed int) *poseProgram {
	st := p.Steps[pos]
	if st.Duration <= 0 || st.Hold != 0 || st.Window != nil {
		return nil
	}
	meta := store.Obj(p.Doc["meta"])
	scene, bg := store.Str(meta["x-sceneId"]), store.Str(meta["x-background"])
	if pos+1 < len(p.Stops) {
		scene = p.Stops[pos+1].SceneID
		if p.Stops[pos+1].Background != "" {
			bg = p.Stops[pos+1].Background
		}
	}
	if bg == "" {
		bg = "#fff"
	}
	for k := range store.Obj(store.Obj(meta["x-scenes"])[scene]) {
		switch k {
		case "id", "title", "events":
		default:
			return nil
		}
	}

	n := len(state.Order)
	if n == 0 || n > 16384 || n != len(state.Elements) {
		return nil
	}
	w, h := store.Viewport(p.Doc)
	cam := state.Camera
	for key := range cam {
		switch key {
		case "x", "y", "zoom", "tiltX", "tiltY", "roll", "perspective":
		default:
			return nil
		}
	}
	if w <= 0 || h <= 0 || w > 1e5 || h > 1e5 || store.Num(cam["tiltX"], 0) != 0 || store.Num(cam["tiltY"], 0) != 0 || store.Num(cam["roll"], 0) != 0 ||
		store.Num(cam["x"], 0) != w/2 || store.Num(cam["y"], 0) != h/2 || store.Num(cam["zoom"], 0) != 1 || store.Num(cam["perspective"], 0) < 100 {
		return nil
	}
	q := &poseProgram{identity: new(streamRevision), items: make([]poseItem, n), world: make([]poseSample, n), width: w, height: h, elapsed: float64(elapsed), duration: float64(st.Duration), distance: store.Num(cam["perspective"], 0),
		template: Frame{Version: Version, Scene: scene, Step: pos + 1, Width: float32(w), Height: float32(h), Background: bg, Events: []store.O{}, Issues: []string{}}}
	raw, err := json.Marshal(cam)
	if err != nil || json.Unmarshal(raw, &q.template.CameraState) != nil {
		return nil
	}
	var ok bool
	if q.template.Events, ok = poseEvents(p, scene, pos+1); !ok {
		return nil
	}
	if q.entryEvents, ok = poseEvents(p, scene, pos); !ok {
		return nil
	}
	slots := make(map[string]int, n)
	q.slots = slots
	for i, id := range state.Order {
		if _, dupe := slots[id]; dupe || id == "" {
			return nil
		}
		item, ok := posePrototype(state.Elements[id], scene)
		if !ok || item.base.ID != id {
			return nil
		}
		slots[id] = i
		q.items[i] = item
	}
	// Evaluate parents first, but composite in original order at equal Z.
	visited := make([]uint8, n)
	var add func(int, int) bool
	add = func(i, depth int) bool {
		if depth > 100 || visited[i] == 1 {
			return false
		}
		if visited[i] == 2 {
			return true
		}
		visited[i] = 1
		item := &q.items[i]
		if parent := store.Str(state.Elements[item.base.ID]["parentId"]); parent != "" {
			at, ok := slots[parent]
			if !ok || q.items[at].base.Type != "group" || !add(at, depth+1) {
				return false
			}
			item.parent = at
			item.base.Parents = append(slices.Clone(q.items[at].base.Parents), parent)
		}
		visited[i] = 2
		q.order = append(q.order, i)
		return true
	}
	for i := range q.items {
		if !add(i, 0) {
			return nil
		}
	}
	for _, v := range st.Tracks {
		j, ok := slots[v.ID]
		if !ok {
			return nil
		}
		e, ok := q.items[j].compileEdit(v)
		if !ok {
			return nil
		}
		it := &q.items[j]
		// Missing x/y have no numeric interpolation default in plan.ts.
		// Such a track applies its target only upon completion.
		elem := state.Elements[v.ID]
		if e.keys&poseX != 0 && elem["x"] == nil || e.keys&poseY != 0 && elem["y"] == nil ||
			e.keys&poseW != 0 && it.local.w <= 0 || e.keys&poseH != 0 && it.local.h <= 0 {
			return nil
		}
		if n := len(it.edits); n > 0 && it.edits[n-1].start > e.start {
			return nil
		}
		it.edits = append(it.edits, e)
		q.schedule.add(j, e.start, e.end)
	}
	catalog := motionCatalog{paths: map[string]*motionPoints{}, geometry: map[uint64][][]ui.Point{}}
	for i := start; i < end; i++ {
		for _, m := range p.Steps[i].Motion {
			if m.Spec["kind"] == "camera.move" {
				if !q.addCamera(m, i-pos) {
					return nil
				}
				continue
			}
			ids := store.List(m.Spec["targets"])
			if len(ids) != 1 {
				return nil
			}
			j, ok := slots[store.Str(ids[0])]
			// Timed paths are read directly and never leave this program.
			// Other effects expose their data through the public frame.
			spec := m.Spec
			var err error
			if spec["kind"] != "path" && spec["kind"] != "pulse" && spec["kind"] != "shapePath" && spec["kind"] != "keyframes" {
				spec, err = catalog.freeze(m.Spec)
			}
			if err != nil || !ok || !q.items[j].bindCue(m, spec, i-pos) {
				return nil
			}
			if i == pos {
				q.schedule.add(j, float64(m.Start), float64(m.End))
			}
		}
	}
	for i := range q.items {
		item := &q.items[i]
		if item.billboard && (len(q.camera) == 0 || item.fixed) {
			return nil
		}
	}
	q.schedule.prepare(len(q.items))
	return q
}

func (q *poseProgram) compatibleAt(index int, opts store.O) bool {
	return compatibleScene(q.template.Scene, index, opts)
}
func compatibleScene(scene string, index int, opts store.O) bool {
	if len(opts) == 0 {
		return true
	}
	if len(opts) != 1 {
		return false
	}
	x := store.Obj(opts["explore"])
	local := store.Obj(x["local"])
	if store.Num(x["index"], -1) != float64(index) || store.Str(local["sceneId"]) != scene || len(store.List(x["stack"])) != 0 {
		return false
	}
	for _, k := range []string{"effects", "active", "highlights", "selected"} {
		if len(store.List(local[k])) > 0 {
			return false
		}
	}
	for _, key := range []string{"columns", "layers", "vars"} {
		if len(store.Obj(local[key])) != 0 {
			return false
		}
	}
	return local["camera"] == nil && local["viewport"] == nil && local["fan"] == nil && local["soloClock"] == nil && local["followMs"] == nil && local["beforeSolo"] == nil
}
