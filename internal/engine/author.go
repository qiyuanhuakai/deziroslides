package engine

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/schema"
)

type actionMenu struct {
	order   []string
	actions Object
}

// Preserve the order and translations of the embedded motion catalog.
var actionCatalog = sync.OnceValue(func() actionMenu {
	var spec struct {
		Catalog json.RawMessage `json:"x-catalog"`
	}
	if err := json.Unmarshal(schema.Motion, &spec); err != nil {
		panic(err)
	}
	dec := json.NewDecoder(bytes.NewReader(spec.Catalog))
	_, _ = dec.Token()
	c := actionMenu{actions: Object{}}
	for dec.More() {
		k, err := dec.Token()
		if err != nil {
			panic(err)
		}
		var entry Object
		if err := dec.Decode(&entry); err != nil {
			panic(err)
		}
		c.order = append(c.order, str(k))
		c.actions[str(k)] = entry
	}
	return c
})

func suitable(o Object, k string) bool {
	if strings.HasPrefix(k, "camera.") || k == "layout" || k == "keyframes" {
		return true
	}
	if o == nil {
		return false
	}
	t := str(o["type"])
	switch k {
	case "rows", "columns", "rowHighlight":
		return oneOf(t, "table", "chart")
	case "grow", "line", "max", "dataMorph":
		return t == "chart" || t == "table" && k == "dataMorph"
	case "levels", "paragraphs", "dim", "count", "underline":
		return oneOf(t, "text", "markdown", "shape", "equation", "code")
	case "magnify", "compare":
		return oneOf(t, "image", "svg", "figure")
	case "shapePath":
		return t == "shape" && oneOf(o["shape"], "freeform", "polyline")
	case "flow":
		return t == "edge"
	}
	switch t {
	case "edge":
		return oneOf(k, "trace", "fade", "fadeOut", "particles", "glow", "color")
	case "group":
		return oneOf(k, "unfold", "reflow", "float", "fade", "fadeOut", "pulse", "collapse", "path", "follow")
	}
	return true
}
func motionRows(scene Object) []any {
	out := []any{}
	linked := map[string]bool{}
	for _, s := range list(scene["stages"]) {
		linked[str(obj(s)["stepId"])] = true
	}
	for _, s := range list(scene["events"]) {
		linked[str(obj(obj(s)["on"])["stepId"])] = true
	}
	for _, step := range list(scene["steps"]) {
		s := obj(step)
		id := str(s["id"])
		name := str(s["title"])
		if name == "" {
			name = id
		}
		fixed := !truth(s["autoMotion"]) || len(list(s["ops"])) > 0 || truth(s["note"]) || s["advanceMs"] != nil || s["minDurationMs"] != nil || linked[id]
		for k := range s {
			if strings.HasPrefix(k, "x-") {
				fixed = true
				break
			}
		}
		for i, v := range list(s["motion"]) {
			a := merge(obj(v), nil)
			if a["trigger"] == nil {
				switch {
				case i != 0 && a["at"] == "<<":
					a["trigger"] = "with"
				case i != 0:
					a["trigger"] = "after"
				case truth(s["enter"]):
					a["trigger"] = "enter"
				default:
					a["trigger"] = "click"
				}
			}
			out = append(out, Object{"step": id, "name": name, "fixed": fixed, "action": a})
		}
	}
	return out
}
func planSteps(rows []any) []any {
	groups := []any{}
	var last, enterGroup Object
	fixed := map[string]bool{}
	seen := map[string]Object{}
	for _, row := range rows {
		r := obj(row)
		if truth(r["fixed"]) {
			fixed[str(r["step"])] = true
		}
	}
	for _, row := range rows {
		r := obj(row)
		a := merge(obj(r["action"]), nil)
		id, enter := str(r["step"]), a["trigger"] == "enter"
		var g Object
		if truth(r["fixed"]) {
			g = seen[id]
		} else if last != nil && oneOf(a["trigger"], "with", "after") && (id == "" || !fixed[str(last["id"])]) {
			g = last
		}
		if g == nil && enter {
			g = enterGroup
		}
		if g == nil {
			if id == "" || seen[id] != nil {
				id = "stop_" + str(a["id"])
			}
			if !truth(r["fixed"]) && !enter {
				a["trigger"] = "click"
			}
			if oneOf(a["at"], "<", "<<") {
				delete(a, "at")
			}
			g = Object{"id": id, "title": r["name"], "actions": []any{}, "enter": enter}
			seen[id] = g
			if enter {
				enterGroup = g
				groups = slices.Insert(groups, 0, any(g))
			} else {
				groups = append(groups, g)
			}
		} else if enter {
			a["trigger"] = "with"
		}
		g["actions"] = append(list(g["actions"]), a)
		last = g
	}
	return groups
}

type builder struct {
	ns, lang   string
	counter    int
	doc, scene Object
	objects    []Object
	byID       map[string]Object
	auto       bool
}

func (b *builder) uid(prefix string) string {
	b.counter++
	return prefix + "_" + b.ns + "_" + strconv.Itoa(b.counter)
}

var numberInText = regexp.MustCompile(`-?[0-9]+(?:\.[0-9]+)?`)
var inlineTags = regexp.MustCompile(`<[^>]*>`)

func (b *builder) makeRows(kind string, ids, previous []any) []any {
	targets := []any{}
	for _, v := range ids {
		if b.byID[str(v)] != nil {
			targets = append(targets, v)
		}
	}
	first := entry(targets, 0)
	o := b.byID[str(first)]
	candidates := func(count int) []any {
		dest := []any{}
		for _, v := range b.objects {
			if v["type"] != "edge" && !slices.Contains(targets, v["id"]) {
				dest = append(dest, v["id"])
				if len(dest) == count {
					break
				}
			}
		}
		return dest
	}
	last := func(checkID bool) Object {
		for i := len(previous) - 1; i >= 0; i-- {
			a := obj(obj(previous[i])["action"])
			if a["kind"] == kind && (!checkID || slices.Contains(list(a["targets"]), first)) {
				return a
			}
		}
		return nil
	}
	name := str(or(obj(actionCatalog().actions[kind])[b.lang], kind))
	result := []any{}
	add := func(extra Object) {
		step := b.uid("anim")
		a := Object{"kind": kind, "version": 1., "targets": slices.Clone(targets), "trigger": "click", "id": b.uid("fx")}
		maps.Copy(a, extra)
		result = append(result, Object{"step": step, "name": name, "action": a})
	}
	if o != nil && !b.auto {
		switch kind {
		case "levels", "paragraphs":
			key := "nativeLevels"
			if kind == "paragraphs" {
				key = "nativeParagraphs"
			}
			for _, p := range list(o[key]) {
				add(Object{"partKey": p})
			}
			return result
		case "rows", "columns":
			records := list(find(b.doc, "datasets", str(o["datasetId"]))[kind])
			key := "rowId"
			if kind == "columns" {
				key = "columnId"
			}
			if len(records) > 0 {
				for _, v := range records {
					add(Object{key: obj(v)["id"]})
				}
				return result
			}
		}
	}
	x, y, w, h := num(o["x"], 0), num(o["y"], 0), num(o["w"], 1), num(o["h"], 1)
	a := Object{}
	if oneOf(kind, "magnify", "compare", "spotlight", "pulse", "glow", "indicate", "surround", "rowHighlight", "underline", "color", "dim") {
		a["durationMs"] = 580.
	}
	switch kind {
	case "levels", "paragraphs", "rows", "columns":
		a["durationMs"], a["staggerMs"] = 1000., 130.
	case "compare":
		if len(ids) > 1 {
			a["to"], a["targets"] = ids[1], []any{ids[0]}
		}
	case "spotlight", "magnify":
		if kind == "magnify" || o["type"] == "image" {
			a["rect"] = Object{"x": w * .25, "y": h * .25, "w": w * .5, "h": h * .5}
			a["durationMs"] = 1400.
		}
	case "count":
		for _, field := range []string{"title", "content", "text", "label", "alt", "caption", "id"} {
			if s := str(o[field]); s != "" {
				content := []rune(strings.TrimSpace(inlineTags.ReplaceAllString(s, " ")))
				if digits := numberInText.FindString(string(content[:min(len(content), 52)])); digits != "" {
					val, _ := strconv.ParseFloat(digits, 64)
					_, frac, _ := strings.Cut(digits, ".")
					a["value"], a["precision"] = val, float64(len(frac))
				}
				break
			}
		}
	case "dataMorph":
		start := str(last(true)["form"])
		if start == "" {
			start = "cards"
			if o["type"] == "table" {
				start = "table"
			}
		}
		end := "bars"
		if start == "bars" {
			end = "radial"
		}
		a["fromForm"], a["form"], a["durationMs"], a["ease"] = start, end, 1000., "smoother"
	case "transform", "match", "split", "merge", "copyTransform":
		var dest []any
		if len(targets) > 1 && kind != "merge" {
			dest = targets[1:]
		} else if kind == "split" {
			dest = candidates(2)
		} else {
			dest = candidates(1)
		}
		if kind == "merge" && len(targets) > 2 {
			a["to"], a["targets"] = targets[len(targets)-1], targets[:len(targets)-1]
		} else if len(dest) > 0 {
			if kind != "merge" {
				a["targets"] = []any{first}
			}
			if kind == "split" {
				a["to"] = dest
			} else {
				a["to"] = dest[0]
			}
		} else {
			a["rect"] = Object{"x": x + 80, "y": y + 40, "w": w, "h": h}
		}
		a["match"], a["durationMs"] = "identity", 700.
		if kind == "match" && o["type"] == "text" {
			a["match"] = "word"
		}
	case "follow":
		target := entry(targets, 1)
		if target == nil {
			target = entry(candidates(1), 0)
		}
		if target != nil {
			a["followId"] = target
		}
		dest := b.byID[str(target)]
		a["targets"] = []any{first}
		a["origin"] = Object{"x": x - num(dest["x"], 0), "y": y - num(dest["y"], 0)}
	case "keyframes":
		prop, start, peak := "opacity", num(o["opacity"], 1), 1.
		if len(targets) == 0 {
			prop = "camera.zoom"
			start = num(obj(obj(b.scene["base"])["camera"])["zoom"], 1)
			peak = min(128, start*1.4)
		} else if start > .5 {
			peak = .25
		}
		a["property"], a["ease"], a["durationMs"] = prop, "linear", 800.
		a["keys"] = []any{Object{"t": 0., "value": start, "ease": "smooth"}, Object{"t": .5, "value": peak, "ease": "smooth"}, Object{"t": 1., "value": start}}
	case "shapePath":
		a["shapeKeys"], a["targets"], a["ease"], a["durationMs"] = initialShapeKeys(o), []any{first}, "linear", 1200.
	case "path":
		a["path"] = []any{Object{"x": x, "y": y}, Object{"x": x + 80, "y": y - 52}, Object{"x": x + 160, "y": y + 52}, Object{"x": x + 240, "y": y}}
		a["durationMs"] = 800.
	case "unfold", "reflow":
		if o["type"] == "group" && len(targets) == 1 {
			children := []any{}
			for _, v := range b.objects {
				if v["parentId"] == first {
					children = append(children, v["id"])
				}
			}
			a["targets"] = children
		}
		a["axis"], a["spacing"] = "z", 96.
		if kind == "reflow" {
			a["axis"] = "x"
		}
	case "mask":
		a["effect"] = "ellipse"
	case "layout":
		v := []any{}
		for _, item := range list(b.scene["views"]) {
			v = append(v, obj(item)["id"])
		}
		a = Object{"targets": []any{}, "fromLayout": or(last(false)["layout"], or(obj(b.scene["viewLayout"])["layout"], "grid")), "layout": "focus", "durationMs": 740., "ease": "smoother"}
		if b.scene["views"] != nil {
			a["viewIds"] = v
		}
	case "particles":
		a = Object{"seed": 1., "count": 48., "trail": .06, "rate": 1., "durationMs": 1600.}
	case "flow":
		a = Object{"dash": 8., "rate": 1., "durationMs": 1300.}
	default:
		if strings.HasPrefix(kind, "camera.") {
			if !oneOf(kind, "camera.focus", "camera.track", "camera.orbit", "camera.depth") {
				a["targets"] = []any{}
			}
			if kind == "camera.move" || len(targets) == 0 && oneOf(kind, "camera.focus", "camera.track") {
				v := obj(obj(b.doc["meta"])["viewport"])
				a["camera"] = Object{"x": num(v["width"], 1280) / 2, "y": num(v["height"], 720) / 2, "zoom": 1.32}
			}
			a["durationMs"], a["ease"] = 760., "smoother"
		}
	}
	add(a)
	return result
}
func initialShapeKeys(o Object) []any {
	raw := obj(or(obj(o["appearance"])["geometry"], obj(o["x-appearance"])["geometry"]))
	points := list(raw["points"])
	if points == nil {
		if o["shape"] == "polyline" {
			points = []any{Object{"x": 0., "y": .85}, Object{"x": .26, "y": .19}, Object{"x": .65, "y": .78}, Object{"x": 1., "y": .15}}
		} else {
			points = []any{Object{"x": 0., "y": .85, "outX": .07, "outY": .15}, Object{"x": .48, "y": .5, "inX": .32, "inY": 0., "outX": .65, "outY": 1.}, Object{"x": 1., "y": .15, "inX": .9, "inY": .8}}
		}
	}
	next := make([]any, len(points))
	for i, v := range points {
		q := merge(obj(v), nil)
		for _, k := range []string{"x", "inX", "outX"} {
			if number(q[k]) {
				q[k] = .5 + (num(q[k], 0)-.5)*.72
			}
		}
		next[i] = q
	}
	closed := truth(raw["closed"])
	return []any{Object{"t": 0., "points": points, "closed": closed}, Object{"t": 1., "points": next, "closed": closed}}
}

func (b *builder) arrange(scheme string) []any {
	items := make([]Object, 0, len(b.objects))
	for _, o := range b.objects {
		if !truth(o["parentId"]) && o["visible"] != false && !truth(o["locked"]) && !truth(obj(o["meta"])["lockedLayout"]) {
			items = append(items, o)
		}
	}
	slices.SortStableFunc(items, func(a, b Object) int {
		if order := cmp.Compare(num(a["readingOrder"], math.Inf(1)), num(b["readingOrder"], math.Inf(1))); order != 0 {
			return order
		}
		if edge := cmp.Compare(boolValue(a["type"] == "edge"), boolValue(b["type"] == "edge")); edge != 0 {
			return edge
		}
		ay, by := num(a["y"], 0), num(b["y"], 0)
		if math.Abs(ay-by) < 16 {
			return cmp.Compare(num(a["x"], 0), num(b["x"], 0))
		}
		return cmp.Compare(ay, by)
	})
	out := []any{}
	for _, o := range items {
		k := "fade"
		switch o["type"] {
		case "edge":
			k = "trace"
		case "chart":
			k = "grow"
			if obj(o["data"])["chartType"] == "line" {
				k = "line"
			}
		case "table":
			k = "rows"
		case "image", "svg", "figure":
			if scheme == "visual" {
				k = "reveal"
			}
		case "text", "markdown":
			if o["role"] == "title" || len(out) == 0 {
				k = "float"
			} else if scheme == "points" {
				k = "paragraphs"
			}
		default:
			if scheme == "flow" {
				k = "wipe"
			}
		}
		out = append(out, b.makeRows(k, []any{o["id"]}, nil)...)
		if scheme == "data" && oneOf(o["type"], "text", "markdown") && o["role"] != "title" && truth(o["content"]) {
			out = append(out, b.makeRows("underline", []any{o["id"]}, nil)...)
		}
	}
	return out
}
func suggestions(source, dest []Object) []any {
	key := func(o Object) string { return str(or(o["continuityId"], o["x-continuityId"])) }
	left, right := map[string]int{}, map[string]int{}
	for _, o := range source {
		left[key(o)]++
	}
	for _, o := range dest {
		right[key(o)]++
	}
	content := func(o Object) string { return strings.Join(strings.Fields(str(or(o["text"], o["content"]))), " ") }
	out := []any{}
	for _, a := range source {
		if a["type"] == "edge" {
			continue
		}
		id, token := key(a), content(a)
		best, runner := -1., -1.
		var chosen Object
		for _, b := range dest {
			if a["type"] != b["type"] || a["shape"] != b["shape"] || a["type"] == "image" && a["assetId"] != b["assetId"] {
				continue
			}
			if id != "" && id == key(b) && left[id] == 1 && right[id] == 1 {
				best, chosen = 100, b
				break
			}
			same := token != "" && token == content(b) || truth(a["assetId"]) && a["assetId"] == b["assetId"]
			aw, ah, bw, bh := num(a["w"], 0), num(a["h"], 0), num(b["w"], 0), num(b["h"], 0)
			distance := math.Hypot((num(a["x"], 0)-num(b["x"], 0))/1280, (num(a["y"], 0)-num(b["y"], 0))/720)
			size := min(1, math.Abs(aw-bw)/max(1, aw, bw)+math.Abs(ah-bh)/max(1, ah, bh))
			score := math.Round(100 * (.18 + .43*boolValue(same) + .2*(1-size) + .18*(1-min(1, distance))))
			if score > best {
				runner, best, chosen = best, score, b
			} else if score > runner {
				runner = score
			}
		}
		if chosen != nil {
			out = append(out, Object{"from": a["id"], "to": chosen["id"], "score": best, "stable": best == 100, "ambiguous": best != 100 && runner >= 0 && best-runner < 8})
		}
	}
	return out
}

// AuthorMotion generates ordinary editable document operations. Every
// request owns its namespace, counters and defaults. No global selection.
func AuthorMotion(action string, req Object) (Object, error) {
	req = Options(req)
	doc := obj(req["doc"])
	scene := obj(doc["scene"])
	a := obj(req["action"])
	entries := list(req["list"])
	keys := list(req["keys"])
	property := str(req["property"])
	t := num(req["t"], 0)
	switch action {
	case "expandPath":
		if next := expandPath(a); next != nil {
			return Object{"action": next}, nil
		}
		return Object{}, nil
	case "officeKeys":
		return Object{"points": officeKeys(a)}, nil
	case "splitKey":
		return splitKey(property, keys, t, a)
	case "keyClock":
		var times []any
		for _, k := range list(a["keys"]) {
			times = append(times, keyTime(a, num(obj(k)["t"], 0)))
		}
		return Object{"times": times, "t": Curve(a, t, true)}, nil
	case "clockPositions":
		times := []any{}
		for _, v := range list(req["times"]) {
			times = append(times, Curve(a, num(v, 0), true))
		}
		return Object{"keys": times}, nil
	case "keyTime":
		return Object{"value": keyTime(a, t)}, nil
	case "sampleKeys":
		return Object{"value": SampleKeys(property, keys, t)}, nil
	case "read":
		return Object{"rows": motionRows(scene)}, nil
	case "write":
		return Object{"type": "set_motion", "scene_id": req["scene"], "replace": true, "steps": planSteps(entries)}, nil
	case "matches":
		return Object{"offers": suggestions(rows(req["from"]), rows(req["to"]))}, nil
	case "suitable":
		target := obj(entry(list(req["objects"]), 0))
		ids := []any{}
		for _, k := range actionCatalog().order {
			if suitable(target, k) {
				ids = append(ids, k)
			}
		}
		return Object{"ids": ids}, nil
	case "new", "arrange":
		b := builder{ns: str(req["namespace"]), doc: doc, scene: scene, lang: "zh", auto: truth(req["auto"]), objects: rows(req["objects"]), byID: map[string]Object{}}
		if req["lang"] == "en" {
			b.lang = "en"
		}
		for _, o := range b.objects {
			b.byID[str(o["id"])] = o
		}
		if action == "new" {
			return Object{"rows": b.makeRows(str(req["kind"]), list(req["ids"]), entries)}, nil
		}
		return Object{"rows": b.arrange(str(req["scheme"]))}, nil
	}
	return nil, errors.New("INVALID_ACTION")
}
