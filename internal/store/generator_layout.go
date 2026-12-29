package store

import (
	"cmp"
	"fmt"
	"go/token"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

const (
	maxRuleNodes    = 2048
	maxSceneMembers = 4096
	maxRuleWork     = 1 << 20
)

var generatorName = regexp.MustCompile("^[a-zA-Z][a-zA-Z0-9_-]{0,39}$")
var ruleInk = regexp.MustCompile("^#[0-9A-Fa-f]{6}$")

type ruleRow struct {
	key, input, parent, group, label string
	raw, value, u, v, x, y           float64
	depth                            int
}
type ruleOutput struct {
	elements, ports []any
}

func generatorID(name, key string) string { return fmt.Sprintf("gen%d_%s_%s", len(name), name, key) }
func generatorBudget() time.Time          { return time.Now().Add(2 * time.Second) }
func checkRuleBudget(deadline time.Time) error {
	if !deadline.IsZero() && time.Now().After(deadline) {
		return issue("GENERATOR_LIMIT", "/rule", "time")
	}
	return nil
}

func ruleInput(rule O, deadline time.Time) ([]ruleRow, error) {
	data := List(rule["input"])
	series := Obj(rule["series"])
	if Has(rule, "input") == Has(rule, "series") || (data == nil) == (series == nil) {
		return nil, issue("INVALID_ARGUMENT", "/rule/input")
	}
	n := len(data)
	if series != nil {
		if !Has(series, "count") || !diagramBound(series, "count", 1, maxRuleNodes, true) || !diagramBound(series, "start", -1e6, 1e6, false) || !diagramBound(series, "step", -1e6, 1e6, false) {
			return nil, issue("GENERATOR_LIMIT", "/rule/series")
		}
		n = int(Num(series["count"], 0))
	}
	if !diagramBound(rule, "copies", 1, 64, true) || !diagramBound(rule, "columns", 1, maxRuleNodes, true) {
		return nil, issue("GENERATOR_LIMIT", "/rule")
	}
	copies := int(Num(rule["copies"], 1))
	if n == 0 || n*copies > maxRuleNodes {
		return nil, issue("GENERATOR_LIMIT", "/rule/input")
	}
	columns := int(Num(rule["columns"], math.Ceil(math.Sqrt(float64(n*copies)))))
	rows := (n*copies + columns - 1) / columns
	vars := map[string]float64{"i": 0, "t": 0, "x": 0, "u": 0, "v": 0, "copy": 0, "n": float64(n)}
	p := Obj(rule["params"])
	if len(p) > 24 || Has(rule, "params") && p == nil {
		return nil, issue("GENERATOR_LIMIT", "/rule/params")
	}
	for k := range p {
		_, used := vars[k]
		if used || k == "y" || k == "pi" || k == "π" || k == "memberIndex" || k == "true" || k == "false" || slices.Contains(clockNames, k) || !token.IsIdentifier(k) || len(k) > 48 || !diagramBound(p, k, -1e6, 1e6, false) {
			return nil, issue("INVALID_ARGUMENT", "/rule/params", k)
		}
		vars[k] = Num(p[k], 0)
	}
	budget := 256
	fns := map[string]ruleFn{}
	for _, spec := range []struct{ field, def string }{
		{"map", "x"}, {"filter", "1"}, {"groupBy", ""}, {"exprX", map[string]string{"curve": "t", "field": "-v"}[Str(rule["kind"])]}, {"exprY", map[string]string{"curve": "y", "field": "u"}[Str(rule["kind"])]},
	} {
		name := spec.field
		if name == "filter" {
			vars["y"] = 0
		}
		text := spec.def
		if Has(rule, name) {
			var ok bool
			text, ok = rule[name].(string)
			if !ok {
				return nil, issue("INVALID_EXPRESSION", "/rule/"+name)
			}
			if strings.TrimSpace(text) == "" {
				text = spec.def
			}
		}
		if text != "" {
			fn, err := ruleFormula(text, vars, &budget)
			if err != nil {
				return nil, issue("INVALID_EXPRESSION", "/rule/"+name)
			}
			fns[name] = fn
		}
	}
	if n*copies*(256-budget) > maxRuleWork {
		return nil, issue("GENERATOR_LIMIT", "/rule")
	}
	seen := map[string]bool{}
	items := make([]ruleRow, 0, n*copies)
	for i := range n {
		if i%64 == 0 {
			if err := checkRuleBudget(deadline); err != nil {
				return nil, err
			}
		}
		a := ruleRow{}
		if series != nil {
			a.input = "n" + strconv.Itoa(i)
			a.raw = Num(series["start"], 0) + float64(i)*Num(series["step"], 1)
		} else {
			r := Obj(data[i])
			a.input, a.raw = Str(r["id"]), Num(r["value"], math.NaN())
			a.label, a.parent, a.group = Str(r["label"]), Str(r["parent"]), Str(r["group"])
			if !algorithmKey.MatchString(a.input) || len(a.label) > 128 || len(a.group) > 64 || len(a.parent) > 64 {
				return nil, issue("INVALID_ARGUMENT", fmt.Sprintf("/rule/input/%d", i))
			}
			for _, k := range []string{"label", "parent", "group"} {
				if Has(r, k) {
					if _, ok := r[k].(string); !ok {
						return nil, issue("INVALID_ARGUMENT", "/rule/input/"+k)
					}
				}
			}
		}
		if seen[a.input] {
			return nil, issue("DUPLICATE_ID", "/rule/input", a.input)
		}
		if !finiteParam(a.raw) || math.Abs(a.raw) > 1e9 {
			return nil, issue("INVALID_RANGE", "/rule/input", a.input)
		}
		seen[a.input] = true
		for c := range copies {
			r := a
			r.key = r.input
			if c > 0 {
				suffix := "." + strconv.Itoa(c+1)
				r.key += suffix
				if r.parent != "" {
					r.parent += suffix
				}
			}
			index := i*copies + c
			r.u = 2*(float64(index%columns)+.5)/float64(columns) - 1
			r.v = 1 - 2*(float64(index/columns)+.5)/float64(rows)
			vars["x"], vars["t"], vars["i"], vars["copy"], vars["u"], vars["v"] = r.raw, r.raw, float64(i), float64(c), r.u, r.v
			r.value = fns["map"](vars)
			vars["y"] = r.value
			include := fns["filter"](vars)
			if !finiteParam(include) {
				return nil, issue("INVALID_RANGE", "/rule/filter", r.input)
			}
			if include == 0 {
				continue
			}
			if !finiteParam(r.value) || math.Abs(r.value) > 1e9 {
				return nil, issue("INVALID_RANGE", "/rule/map", r.input)
			}
			if fn := fns["groupBy"]; fn != nil {
				g := fn(vars)
				if !finiteParam(g) {
					return nil, issue("INVALID_RANGE", "/rule/groupBy", r.input)
				}
				r.group = strconv.FormatFloat(g, 'g', 10, 64)
			}
			if fn := fns["exprX"]; fn != nil {
				r.x = fn(vars)
			}
			if fn := fns["exprY"]; fn != nil {
				r.y = fn(vars)
			}
			if !finiteParam(r.x) || !finiteParam(r.y) || math.Abs(r.x) > 1e9 || math.Abs(r.y) > 1e9 {
				return nil, issue("INVALID_RANGE", "/rule/curve", r.input)
			}
			items = append(items, r)
		}
	}
	if rule["kind"] == "graph" {
		byKey := map[string]int{}
		for i, r := range items {
			byKey[r.key] = i
		}
		// A parent must be present. An iterative topological walk also rejects
		// cycles and caps depth before laying out any children.
		children := make([][]int, len(items))
		q := []int{}
		for i, r := range items {
			if r.parent == "" {
				q = append(q, i)
				continue
			}
			parent, ok := byKey[r.parent]
			if !ok {
				return nil, issue("DANGLING_REFERENCE", "/rule/parent", r.input, r.parent)
			}
			children[parent] = append(children[parent], i)
		}
		for j := 0; j < len(q); j++ {
			for _, child := range children[q[j]] {
				items[child].depth = items[q[j]].depth + 1
				if items[child].depth > 32 {
					return nil, issue("GENERATOR_LIMIT", "/rule/parent")
				}
				q = append(q, child)
			}
		}
		if len(q) != len(items) {
			return nil, issue("BINDING_CYCLE", "/rule/parent")
		}
	}
	if rule["kind"] != "field" && rule["kind"] != "curve" {
		// Keep graph levels together. Numeric groups sort numerically.
		slices.SortStableFunc(items, func(a, b ruleRow) int {
			if a.depth != b.depth {
				return cmp.Compare(a.depth, b.depth)
			}
			if Has(rule, "groupBy") {
				x, _ := strconv.ParseFloat(a.group, 64)
				y, _ := strconv.ParseFloat(b.group, 64)
				return cmp.Compare(x, y)
			}
			return cmp.Compare(a.group, b.group)
		})
	}
	return items, nil
}

func generate(name string, rule O, deadline time.Time) (ruleOutput, error) {
	var out ruleOutput
	if rule == nil {
		return out, issue("INVALID_ARGUMENT", "/rule")
	}
	if !generatorName.MatchString(name) {
		return out, issue("INVALID_ID", "/generator_id")
	}
	kind := Str(rule["kind"])
	if !slices.Contains([]string{"repeat", "grid", "graph", "curve", "bars", "field"}, kind) {
		return out, issue("INVALID_ARGUMENT", "/rule/kind")
	}
	frame, tpl := Obj(rule["frame"]), Obj(rule["template"])
	if _, ok := tpl["text"].(string); Has(tpl, "text") && !ok {
		return out, issue("INVALID_ARGUMENT", "/rule/template/text")
	}
	if Has(rule, "frame") && frame == nil || Has(rule, "template") && tpl == nil ||
		!diagramBound(frame, "x", -1e5, 1e5, false) || !diagramBound(frame, "y", -1e5, 1e5, false) ||
		!diagramBound(frame, "w", 1, 1e5, false) || !diagramBound(frame, "h", 1, 1e5, false) ||
		!diagramBound(tpl, "size", .1, 4096, false) || !diagramBound(tpl, "fontSize", 4, 512, false) ||
		!diagramBound(tpl, "radius", 0, 2048, false) || len(Str(tpl["text"])) > 96 ||
		Has(tpl, "shape") && !slices.Contains([]string{"rect", "ellipse", "diamond", "hexagon", "blockArrow"}, Str(tpl["shape"])) {
		return out, issue("INVALID_ARGUMENT", "/rule/template")
	}
	for _, k := range []string{"fill", "accent", "color"} {
		if Has(tpl, k) && !ruleInk.MatchString(Str(tpl[k])) {
			return out, issue("INVALID_ARGUMENT", "/rule/template/"+k)
		}
	}
	rows, err := ruleInput(rule, deadline)
	if err != nil {
		return out, err
	}
	n := len(rows)
	x, y := Num(frame["x"], 90), Num(frame["y"], 210)
	w, h := Num(frame["w"], 1100), Num(frame["h"], 370)
	cols := int(Num(rule["columns"], math.Ceil(math.Sqrt(float64(max(n, 1))*w/h))))
	if kind == "repeat" || kind == "bars" {
		cols = max(1, n)
	}
	if kind == "field" {
		count := len(List(rule["input"]))
		if series := Obj(rule["series"]); series != nil {
			count = int(Num(series["count"], 0))
		}
		count *= int(Num(rule["copies"], 1))
		cols = int(Num(rule["columns"], math.Ceil(math.Sqrt(float64(count)))))
		n = count
	}
	cellW, cellH := w/float64(cols), h/float64(max(1, (n+cols-1)/cols))
	minX, maxX, minY, maxY := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	maxV := 0.
	levels := [33]int{}
	layers := 1
	groups := map[string]int{}
	for _, r := range rows {
		minX, maxX = min(minX, r.x), max(maxX, r.x)
		minY, maxY = min(minY, r.y), max(maxY, r.y)
		if kind == "bars" {
			minY, maxY = min(0, minY, r.value), max(0, maxY, r.value)
		}
		maxV = max(maxV, math.Hypot(r.x, r.y))
		levels[r.depth]++
		layers = max(layers, r.depth+1)
		if _, ok := groups[r.group]; !ok {
			groups[r.group] = len(groups)
		}
	}
	if minX == maxX {
		minX--
		maxX++
	}
	if minY == maxY {
		minY--
		maxY++
	}
	cursor := [33]int{}
	var edges []any
	for i, r := range rows {
		if i%64 == 0 {
			if err := checkRuleBudget(deadline); err != nil {
				return out, err
			}
		}
		id := generatorID(name, r.key)
		shape := cmp.Or(Str(tpl["shape"]), "rect")
		cx := x + (float64(i%cols)+.5)*cellW
		cy := y + (float64(i/cols)+.5)*cellH
		width := min(Num(tpl["size"], 132), cellW*.81)
		height := min(width, cellH*.78)
		rotation := 0.
		switch kind {
		case "field":
			cx, cy = x+(1+r.u)*w*.5, y+(1-r.v)*h*.5
			mag := math.Hypot(r.x, r.y)
			width = min(Num(tpl["size"], 1e5), min(cellW, cellH)*.92) * mag / max(1e-30, maxV)
			height = min(width*.45, min(cellW, cellH)*.28)
			rotation = math.Atan2(-r.y, r.x) * 180 / math.Pi
			shape = "blockArrow"
			if mag == 0 {
				shape = "ellipse"
				width = min(3, min(cellW, cellH)*.2)
				height = width
			}
		case "grid", "repeat":
			if shape != "rect" {
				width = height
			}
		case "bars":
			a, b := y+h*maxY/(maxY-minY), y+h*(maxY-r.value)/(maxY-minY)
			cy, height = (a+b)*.5, max(.5, math.Abs(a-b))
		case "graph":
			stepW, stepH := w/float64(levels[r.depth]), h/float64(layers)
			cx, cy = x+stepW*(float64(cursor[r.depth])+.5), y+stepH*(float64(r.depth)+.5)
			cursor[r.depth]++
			width = min(Num(tpl["size"], 82), min(stepW, stepH)*.68)
			height = width
			if r.parent != "" {
				edges = append(edges, O{"id": "link_" + id + "." + r.parent, "type": "edge", "from": generatorID(name, r.parent), "to": id, "style": O{"stroke": "#6994BE", "strokeWidth": 2.5}, "anchor": O{"behind": true, "arrow": true}})
			}
		case "curve":
			width = min(Num(tpl["size"], 9), w/2, h/2)
			height = width
			shape = cmp.Or(Str(tpl["shape"]), "ellipse")
			cx = x + width*.5 + (w-width)*(r.x-minX)/(maxX-minX)
			cy = y + height*.5 + (h-height)*(maxY-r.y)/(maxY-minY)
		}
		width, height = max(.05, width), max(.05, height)
		fill := cmp.Or(Str(tpl["fill"]), "#42D4BF")
		if groups[r.group]%2 != 0 {
			fill = cmp.Or(Str(tpl["accent"]), "#FFBF67")
		}
		val := strconv.FormatFloat(r.value, 'g', 7, 64)
		label := strings.NewReplacer("{{id}}", r.key, "{{value}}", val, "{{group}}", r.group, "{{label}}", r.label).Replace(Str(tpl["text"]))
		if len(label) > 512 {
			return out, issue("GENERATOR_LIMIT", "/rule/template/text")
		}
		style := O{"bg": fill, "borderWidth": 0.}
		if rad := Num(tpl["radius"], 0); rad > 0 && shape == "rect" {
			style["radius"] = min(rad, width/2, height/2)
		}
		if label != "" {
			for k, z := range (O{"fontSize": Num(tpl["fontSize"], max(6, min(32, height*.4, width/(1+.62*float64(len([]rune(label))))))), "textAlign": "center", "verticalAlign": "middle", "fontWeight": 660., "color": cmp.Or(Str(tpl["color"]), "#0B1525"), "padding": 0.}) {
				style[k] = z
			}
		}
		el := O{"type": "shape", "id": id, "name": r.key + " · " + val, "shape": shape, "text": label, "style": style, "x": cx - width/2, "y": cy - height/2, "w": width, "h": height}
		if rotation != 0 {
			el["rotateZ"] = rotation
		}
		out.elements = append(out.elements, el)
		port := O{"key": r.key, "targetId": id, "inputId": r.input, "input": r.raw, "value": r.value, "group": r.group, "x": cx, "y": cy}
		if kind == "field" || kind == "curve" {
			port["coordinates"] = []any{r.x, r.y}
		}
		if kind == "graph" && r.parent != "" {
			port["parent"] = r.parent
		}
		out.ports = append(out.ports, port)
	}
	if len(out.elements)+len(edges) > maxRuleNodes {
		return ruleOutput{}, issue("GENERATOR_LIMIT", "/rule")
	}
	out.elements = append(out.elements, edges...)
	return out, checkRuleBudget(deadline)
}
