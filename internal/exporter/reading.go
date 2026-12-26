package exporter

import (
	"cmp"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Reading order is the chosen route, never the author's unfiltered outline.
// Only explicit public narration and public citations are projected. This
// function never consults speaker notes, even in a notes-included copy.
func readingUnits(p *store.Plan, route string) []store.O {
	var units []store.O
	if p.Book == nil {
		for i := 0; i <= len(p.Steps); i++ {
			title := store.Str(store.Obj(p.Doc["meta"])["title"])
			if i > 0 {
				title = store.Str(store.Obj(store.List(p.Doc["steps"])[i-1])["title"])
			}
			units = append(units, store.O{"first": i, "last": i, "title": title, "page": 1})
		}
		return units
	}
	b := p.Book
	for i, s := range p.Stops {
		sc := b.Get("scenes", s.SceneID)
		if s.Index == 0 && i < len(p.Steps) && p.Steps[i].Enter {
			continue
		}
		var beat store.O
		for _, row := range store.List(sc["beats"]) {
			candidate := store.Obj(row)
			if store.IsPrivate(candidate) || !slices.Contains(store.List(candidate["stepIds"]), any(s.StepID)) {
				continue
			}
			if key := store.Str(candidate["routeId"]); key != "" && key != route {
				continue
			}
			beat = candidate
			break
		}
		key := store.Str(beat["id"])
		step := b.Roots[s.SceneID]
		if s.Index > 0 {
			step = store.Obj(store.List(sc["steps"])[s.Index-1])
		}
		text := cmp.Or(store.Str(beat["publicText"]), store.Str(step["publicText"]))
		title := cmp.Or(store.Str(beat["title"]), store.Str(step["title"]), s.Title)
		if i == 0 || p.Stops[i-1].SceneID != s.SceneID || s.Index == 1 && p.Steps[i-1].Enter {
			text = cmp.Or(text, store.Str(sc["publicText"]), store.Str(sc["description"]))
		}
		sources := []string{}
		add := func(value string) {
			value = strings.TrimSpace(value)
			if value != "" && !slices.Contains(sources, value) {
				sources = append(sources, value)
			}
		}
		add(store.Str(beat["source"]))
		for _, ref := range store.List(beat["citationIds"]) {
			citation := b.Get("references", store.Str(ref))
			if citation != nil && !store.IsPrivate(citation) {
				add(store.FormatReference(citation))
			}
		}
		captions := []string{}
		frame := p.At(i).S
		for _, id := range frame.Order {
			if !frame.Shown(id) {
				continue
			}
			el := frame.Elements[id]
			if v := store.Str(el["x-caption"]); v != "" && !slices.Contains(captions, v) {
				captions = append(captions, v)
			}
		}
		first := i
		if len(units) > 0 {
			prev := units[len(units)-1]
			if prev["page"] == s.Number {
				if key != "" && prev["unit"] == key {
					prev["last"] = i
					earlier := prev["captions"].([]string)
					for _, cap := range captions {
						if !slices.Contains(earlier, cap) {
							earlier = append(earlier, cap)
						}
					}
					prev["captions"] = earlier
					continue
				}
				if prev["unit"] == "" && prev["text"] == "" && prev["first"] == i-1 && p.Stops[i-1].Index == 0 && len(prev["captions"].([]string)) == 0 {
					// An empty arrival pose is the start of the first explanation,
					// not a second article heading.
					first = i - 1
					units = units[:len(units)-1]
				}
			}
		}
		units = append(units, store.O{"first": first, "last": i, "title": title, "page": s.Number, "unit": key, "section": s.Section, "slide": s.Title, "text": text, "sources": sources, "captions": captions})
	}
	return units
}
