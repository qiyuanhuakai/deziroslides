package engine

import (
	"cmp"
	"math"
	"slices"
)

type Cell struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	W        float64 `json:"w"`
	H        float64 `json:"h"`
	Opacity  float64 `json:"opacity"`
	Summary  float64 `json:"summary"`
	Priority float64 `json:"priority"`
}

type Layout map[string]Cell

func LayoutFrom(o Object) Layout {
	out := Layout{}
	for id, v := range o {
		c := obj(v)
		out[id] = Cell{num(c["x"], 0), num(c["y"], 0), num(c["w"], 0), num(c["h"], 0), num(c["opacity"], 1), num(c["summary"], 0), num(c["priority"], 1)}
	}
	return out
}
func viewOrder(def Object, order []any) []string {
	var out []string
	for _, v := range order {
		if !slices.Contains(out, str(v)) {
			out = append(out, str(v))
		}
	}
	for _, v := range list(def["views"]) {
		id := str(obj(v)["id"])
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}
func places(def Object, width, height float64, layout string, ids []string, region Object) Layout {
	n := len(ids)
	size := min(width/1280, height/720)
	cfg := obj(def["viewLayout"])
	pad := size * 22
	if region == nil {
		region = obj(cfg["region"])
	}
	x, y := num(region["x"], pad), num(region["y"], pad)
	w, h := num(region["w"], width-2*pad), num(region["h"], height-2*pad)
	gap := min(num(cfg["gap"], size*14), w/float64(n+1), h/float64(n+1))
	out := Layout{}
	for i, id := range ids {
		switch {
		case layout == "shared" || layout == "pair" && i > 1 || layout == "single" && i > 0:
			dw, dh, cx, cy := w*.23, h*.24, .27+float64(i%2)*.46, .87
			if layout == "shared" {
				dw, dh, cx, cy = w*.38, h*.38, .5, .5
			}
			out[id] = Cell{X: x + w*cx - dw/2, Y: y + h*cy - dh/2, W: dw, H: dh}
		case layout == "focus" && n > 1:
			side := (w - gap) * .247
			hh := (h - gap*float64(n-2)) / float64(n-1)
			if i == 0 {
				out[id] = Cell{x, y, w - gap - side, h, 1, 0, 3}
			} else {
				out[id] = Cell{x + w - side, y + (hh+gap)*float64(i-1), side, hh, 1, 0, 1}
			}
		default:
			cols, summary := min(2, n), 0.
			switch {
			case layout == "row":
				cols = n
			case layout == "summary":
				summary = 1
				cols = 1
			case layout == "single":
				cols = 1
			case layout != "pair" && n > 4:
				cols = int(math.Ceil(math.Sqrt(float64(n))))
			}
			rows := (n + cols - 1) / cols
			if layout == "single" || layout == "pair" {
				rows = 1
			}
			cw := max(1, (w-float64(cols-1)*gap)/float64(cols))
			ch := max(1, (h-float64(rows-1)*gap)/float64(rows))
			j := float64(i % cols)
			if i >= n-n%cols {
				j += float64(cols-n%cols) / 2
			}
			out[id] = Cell{x + j*(cw+gap), y + float64(i/cols)*(ch+gap), cw, ch, 1, summary, 1}
		}
	}
	return out
}
func fixedLayout(def, loc Object, width, height float64) Layout {
	active := list(loc["active"])
	n := len(active)
	if n == 0 {
		return Layout{}
	}
	cols := n
	if (loc["mode"] == "overview" || def["arrangement"] == "grid") && n > 2 {
		cols = int(math.Ceil(math.Sqrt(float64(n))))
	}
	rows := (n + cols - 1) / cols
	size := min(width/1280, height/720)
	gap, pad := size*14, size*22
	w := (width - 2*pad - gap*float64(cols-1)) / float64(cols)
	h := (height - 2*pad - gap*float64(rows-1)) / float64(rows)
	out := Layout{}
	for i, v := range active {
		row := i / cols
		count := min(cols, n-row*cols)
		out[str(v)] = Cell{pad + (float64(i%cols)+float64(cols-count)/2)*(w+gap), pad + float64(row)*(h+gap), w, h, 1, 0, 1}
	}
	return out
}

// Only the clip and view rectangle are interpolated. A column's own clock,
// live inputs and scene identity survive layout transitions.
func InterpolateLayout(start, end Layout, order []string, value float64, m Object) Layout {
	if value <= 0 {
		return start
	}
	if value >= 1 {
		return end
	}
	result := Layout{}
	positions := map[string]int{}
	if m != nil {
		for i, id := range order {
			positions[id] = i
		}
	}
	for id, b := range end {
		a, ok := start[id]
		if !ok {
			a = b
		}
		r := ease5(value)
		if m != nil {
			spec := obj(m["a"])
			r = Curve(spec, Stagger(value, num(m["duration"], 0), positions[id], len(end), num(spec["staggerMs"], 0)), true)
		}
		dx, dy := b.X+b.W*.5-a.X-a.W*.5, b.Y+b.H*.5-a.Y-a.H*.5
		retreat := 0.
		if math.Hypot(dx, dy) > min(a.W, b.W)*.65 && a.Opacity > 0 && b.Opacity > 0 && b.Priority <= 1 && a.Priority <= 1 {
			retreat = math.Sin(math.Pi * r)
		}
		w, h := mix(a.W, b.W, r), mix(a.H, b.H, r)
		k := 1 - .24*retreat
		if a.Opacity == 0 && b.Opacity > 0 {
			k = min(1, r*min(b.W/w, b.H/h))
		}
		alpha := r
		if b.Opacity == 0 {
			alpha = unit(r * 2.5)
		} else if a.Opacity == 0 {
			alpha = ease5(unit((r - .23) / .66))
		}
		result[id] = Cell{mix(a.X, b.X, r) + w*(1-k)*.5, mix(a.Y, b.Y, r) + h*(1-k)*.5, w * k, h * k, mix(a.Opacity, b.Opacity, alpha) * (1 - .8*retreat), mix(a.Summary, b.Summary, r), max(a.Priority, b.Priority)}
	}
	return result
}
func ResolveLayout(def, loc, m Object, w, h float64) Layout {
	cfg := obj(def["viewLayout"])
	if cfg == nil && !truth(loc["override"]) {
		return fixedLayout(def, loc, w, h)
	}
	base := str(cfg["layout"])
	if base == "" {
		base = "grid"
		if def["arrangement"] == "row" {
			base = "row"
		}
	}
	a := obj(m["a"])
	if truth(loc["override"]) || a == nil {
		layout := base
		mode := str(loc["mode"])
		if truth(loc["override"]) {
			layout = mode
			if mode == "four" {
				layout = str(or(def["arrangement"], "grid"))
			}
		} else if mode == "focus" || len(list(def["initialViewIds"])) > 0 && (mode == "single" || mode == "pair") {
			layout = mode
		}
		return places(def, w, h, layout, viewOrder(def, list(loc["active"])), nil)
	}
	order := viewOrder(def, list(a["viewIds"]))
	from := places(def, w, h, str(or(a["fromLayout"], base)), viewOrder(def, list(a["fromViewIds"])), obj(a["fromRegion"]))
	to := places(def, w, h, str(or(a["layout"], base)), order, obj(a["region"]))
	return InterpolateLayout(from, to, order, num(m["raw"], 0), m)
}

type Pane struct {
	ID          string      `json:"id"`
	SceneID     string      `json:"sceneId"`
	Title       string      `json:"title"`
	Caption     string      `json:"caption"`
	Description string      `json:"description"`
	Accent      string      `json:"accent"`
	Box         Box         `json:"box"`
	Clip        Box         `json:"clip"`
	Pose        [3]float64  `json:"pose"`
	Head        float64     `json:"head"`
	FontSize    float64     `json:"fontSize"`
	Opacity     float64     `json:"opacity"`
	Priority    float64     `json:"priority"`
	Summary     float64     `json:"summary"`
	Missing     bool        `json:"missing"`
	Narrow      bool        `json:"narrow,omitempty"`
	Roles       [][2]string `json:"roles,omitempty"`
	Frame       *Surface    `json:"frame,omitempty"`
}

func (d *Deck) layoutPanes(info, loc, m, opts Object) (Layout, []Pane) {
	width, height := d.Width, d.Height
	size := min(width/1280, height/720)
	cfg := obj(info["viewLayout"])
	dynamic := cfg != nil || truth(loc["override"])
	layout := ResolveLayout(info, loc, m, width, height)
	if v := obj(opts["previousLayout"]); v != nil && num(opts["layoutProgress"], 1) < 1 {
		layout = InterpolateLayout(LayoutFrom(v), layout, nil, num(opts["layoutProgress"], 1), nil)
	}
	stage := find(info, "stages", str(loc["stageId"]))
	var panes []Pane
	for _, raw := range list(info["views"]) {
		v := obj(raw)
		id, sid := str(v["id"]), str(v["sceneId"])
		cell, ok := layout[id]
		if !ok || cell.Opacity <= 0 || cell.W < 1 || cell.H < 1 {
			continue
		}
		c := obj(obj(loc["columns"])[id])
		if c == nil {
			continue
		}
		x, y, w, h, summary := cell.X, cell.Y, cell.W, cell.H, cell.Summary
		sub := d.Child(sid)
		head := 44 * size
		if dynamic {
			head = clamp(num(cfg["head"], 42*size), 0, h*.27)
		}
		font := max(11*size, min(20*size, head*.48, w/14))
		adaptive := truth(v["adaptive"])
		region := obj(v["region"])
		narrow := !dynamic && adaptive && region != nil && h > w*.9
		wide := 0.
		if dynamic && adaptive && summary == 0 {
			wide = ease5(unit((min(w/width, h/height) - .52) / .23))
		} else if adaptive && !narrow && !dynamic {
			wide = 1
		}
		rw, rh := mix(num(region["w"], sub.Width), sub.Width, wide), mix(num(region["h"], sub.Height), sub.Height, wide)
		if rw <= 0 || rh <= 0 {
			continue
		}
		rx, ry := num(region["x"], 0)*(1-wide), num(region["y"], 0)*(1-wide)
		roomH, roomW := h-head*(1-summary), w*(1-.69*summary)
		scale, center := 1., .5
		if narrow {
			scale, center = .295, .345
			if h <= w*1.25 {
				scale, center = .49, .403
			}
		}
		k := min(roomW/rw, roomH*scale/rh)
		left, top := x+w*.24*summary+(roomW-rw*k)/2, y+head*(1-summary)+roomH*center-rh*k/2
		viewport := obj(c["viewport"])
		z := num(viewport["zoom"], 1)
		ct := list(viewport["center"])
		dx := ((.5-num(entry(ct, 0), .5)*z)*rw - rx*z) * k
		dy := ((.5-num(entry(ct, 1), .5)*z)*rh - ry*z) * k
		scene := Scene(d.Plan, sid)
		p := Pane{ID: id, SceneID: sid, Title: str(v["title"]), Description: str(v["summary"]), Accent: str(v["accent"]), Box: Box{x, y, w, h}, Clip: Box{left, top, rw * k, rh * k}, Pose: [3]float64{left + dx, top + dy, k * z}, Head: head, FontSize: font, Opacity: cell.Opacity, Priority: cell.Priority, Summary: summary, Missing: truth(c["missing"]), Narrow: narrow}
		if p.Title == "" {
			p.Title = str(scene["title"])
			if p.Title == "" {
				p.Title = id
			}
		}
		if p.Description == "" {
			p.Description = str(scene["description"])
		}
		if cfg["showStage"] != false && summary < .15 && (!dynamic || w > 342*size && h > 193*size && w/font > 25) {
			p.Caption = str(stage["title"])
			if !p.Missing {
				title := ""
				if dynamic && adaptive {
					title = str(obj(entry(list(sub.Plan.Doc["steps"]), int(num(c["step"], 0))-1))["title"])
					if title == "" {
						for _, objectID := range sub.Plan.Base.Order {
							if o := sub.Plan.Base.Elements[objectID]; o["x-role"] == "Title" {
								title = str(o["content"])
								break
							}
						}
					}
				}
				if title != "" {
					p.Caption = title
				} else {
					if p.Caption != "" {
						p.Caption += " · "
					}
					p.Caption += text(c["step"]) + " / " + text(len(sub.Plan.Steps))
				}
			}
		}
		panes = append(panes, p)
	}
	slices.SortStableFunc(panes, func(a, b Pane) int { return cmp.Compare(a.Priority, b.Priority) })
	return layout, panes
}
