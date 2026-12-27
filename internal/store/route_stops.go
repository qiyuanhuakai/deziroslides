package store

import (
	"slices"
)

// A condensed route holds the same source tracks in a smaller number of
// intervals. Only the endpoints are navigation addresses: seeking never
// dispatches the enter/click handlers of skipped stops.
func (b *Book) validateStops(route O) error {
	for sid, raw := range Obj(route["stops"]) {
		scene := b.Scenes[sid]
		if scene == nil || !slices.Contains(List(route["slideIds"]), b.Roots[sid]["id"]) {
			return issue("DANGLING_SCENE", "/routes/stops", Str(route["id"]), sid)
		}
		prior := 0
		steps := List(raw)
		if len(steps) == 0 {
			return issue("EMPTY_ROUTE", "/routes/stops", sid)
		}
		for _, k := range steps {
			i := scene.Index(Str(k))
			if i <= prior {
				return issue("INVALID_STOP_ORDER", "/routes/stops", sid, Str(k))
			}
			prior = i
		}
		for _, v := range List(b.Get("scenes", sid)["events"]) {
			event := Obj(v)
			on := Obj(event["on"])
			step := Str(on["stepId"])
			if step == "" || slices.Contains(steps, any(step)) {
				continue
			}
			if slices.Contains([]string{"activate", "click", "key", "drag", "control", "selection", "select"}, Str(on["type"])) || event["required"] == true {
				return issue("UNRESOLVED_BRANCH", "/routes/stops", sid, step, Str(event["id"]))
			}
		}
	}
	return nil
}

func (p *Plan) condensed(stops O) *Plan {
	if len(stops) == 0 && !slices.ContainsFunc(p.Steps, func(s Step) bool { return s.Join != nil }) {
		return p
	}
	out := *p
	out.Stops = make([]Stop, 0, len(p.Stops))
	out.Steps = make([]Step, 0, len(p.Steps))
	last := 0
	for i, s := range p.Stops {
		if s.Index != 0 && (Has(stops, s.SceneID) && !slices.Contains(List(stops[s.SceneID]), any(s.StepID)) || !Has(stops, s.SceneID) && p.Steps[i-1].Join != nil) {
			continue
		}
		out.Stops = append(out.Stops, s)
		if i != 0 {
			st := p.Steps[i-1]
			if i > last+1 && s.Index != 0 {
				st = Step{S: st.S, P: st.P, Enter: p.Steps[last].Enter, Tracks: []*Track{}, Span: slices.Clone(p.Steps[last:i])}
				for j := range st.Span {
					part := &st.Span[j]
					if part.Join != nil && j < len(st.Span)-1 && !Has(stops, s.SceneID) {
						part.Hold = *part.Join
						part.Duration += part.Hold
					}
					st.Duration += part.Duration
				}
			}
			out.Steps = append(out.Steps, st)
		}
		last = i
	}
	return &out
}

func deriveRoute(d, c O) error {
	from, to, sid := Str(c["source_route"]), Str(c["target_route"]), Str(c["scene_id"])
	if to == "" || Find(d, "routes", to) != nil || len(List(c["stops"])) == 0 || sid == "" {
		return issue("INVALID_ROUTE", "/target_route", to)
	}
	source := Find(d, "routes", from)
	route := O{"title": to, "slideIds": []any{}}
	if source != nil {
		route = Copy(source)
	} else if from != "" {
		return issue("DANGLING_ROUTE", "/source_route", from)
	} else {
		for _, sec := range List(d["sections"]) {
			if IsPrivate(Obj(sec)) || Obj(sec)["hidden"] == true {
				continue
			}
			for _, v := range List(Obj(sec)["slideIds"]) {
				slide := Find(d, "slides", Str(v))
				if slide["hidden"] != true && !IsPrivate(slide) && !IsPrivate(Find(d, "scenes", Str(slide["sceneId"]))) {
					route["slideIds"] = append(List(route["slideIds"]), v)
				}
			}
		}
	}
	route["id"], route["title"] = to, to
	if title := Str(c["title"]); title != "" {
		route["title"] = title
	}
	Ensure(route, "stops")[sid] = clone(c["stops"])
	return putRecord(d, "routes", route)
}

// ForRoutePages rebuilds page transitions for a filtered delivery and
// preserves any explicit stop list, including merged animation intervals.
func (p *Plan) ForRoutePages(pages []Page, route string) *Plan {
	return p.ForPages(pages).condensed(Obj(p.Book.Get("routes", route)["stops"]))
}
