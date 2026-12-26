package exporter

import (
	"fmt"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (s *officeSlide) matchPrior(prev *officeSlide) {
	d := s.writer.delivery
	if d.Options.PPTXMorph != "auto" || s.page.Fallback != "" || prev.page.Fallback != "" || d.Options.Position != nil {
		return
	}
	a, b := d.States[s.n-2], d.States[s.n-1]
	if a.Subplan || b.Subplan || b.Index != a.Index+1 {
		return
	}
	same := a.Page == b.Page && a.Scene == b.Scene
	if same && b.Step != a.Step+1 {
		return
	}
	if !same && (b.Step != 0 || a.Route+1 != b.Route || b.Page != a.Page+1) {
		return
	}
	st := d.StepAt(b)
	if len(st.Span) > 0 || !same && (st.Transition == nil || st.Transition.Type == "cut") {
		return
	}
	matches := map[string]string{}
	reverse := map[string]string{}
	forbiddenFrom, forbiddenTo := map[string]bool{}, map[string]bool{}
	if !same {
		for _, v := range st.Transition.Matches {
			pair := store.Obj(v)
			from, to := store.Str(pair["from"]), store.Str(pair["to"])
			if pair["disabled"] == true {
				forbiddenFrom[from] = true
				forbiddenTo[to] = true
				continue
			}
			if _, ok := matches[from]; ok {
				return
			}
			if _, ok := reverse[to]; ok {
				return
			}
			matches[from] = to
			reverse[to] = from
		}
	}
	identities := func(sl *officeSlide, x Still) map[string][]string {
		out := map[string][]string{}
		if d.SourceBook == nil {
			return out
		}
		def := d.SourceBook.Get("scenes", x.Scene)
		for _, row := range store.List(def["occurrences"]) {
			o := store.Obj(row)
			key, id := "entity:"+store.Str(o["entityId"]), store.Str(o["elementId"])
			if key != "entity:" && sl.nodes[id] != nil {
				out[key] = append(out[key], id)
			}
		}
		for id, node := range d.StepAt(x).S.Elements {
			if link := store.Str(node["x-continuityId"]); link != "" && sl.nodes[id] != nil {
				out["link:"+link] = append(out["link:"+link], id)
			}
		}
		return out
	}
	if !same {
		prior, next := identities(prev, a), identities(s, b)
		inferred := map[string]string{}
		for key, x := range prior {
			y := next[key]
			if len(x) != 1 || len(y) != 1 {
				continue
			}
			if matches[x[0]] != "" || reverse[y[0]] != "" {
				continue
			}
			if to, ok := inferred[x[0]]; ok && to != y[0] {
				return
			}
			inferred[x[0]] = y[0]
		}
		for from, to := range inferred {
			if reverse[to] != "" {
				return
			}
			matches[from] = to
			reverse[to] = from
		}
	}
	used := map[string]bool{}
	for _, old := range prev.page.Objects {
		from := old.Node.ID
		to := matches[from]
		if same {
			to = from
		}
		now := s.nodes[to]
		if now == nil || forbiddenFrom[from] || forbiddenTo[to] || old.MapKind != now.MapKind || old.Node.Kind != now.Node.Kind || !slices.Equal(old.Parents, now.Parents) || old.Mask != now.Mask || old.Crop != now.Crop {
			continue
		}
		if !slices.Contains([]string{"text", "shape", "image", "path", "projected"}, old.MapKind) {
			continue
		}
		if old.MapKind == "path" && (len(old.Paths) != 1 || len(now.Paths) != 1) {
			continue
		}
		if !same && len(now.Parents) > 0 {
			continue
		}
		label := old.Match
		if label == "" {
			label = "!!" + readable(old)
		}
		if used[label] {
			continue
		}
		used[label] = true
		old.Match = label
		now.Match = label
		s.matched++
	}
	if s.matched > 0 {
		s.morph = max(150, min(st.Duration, 8000))
	}
}
func (s *officeSlide) transition() string {
	if s.morph == 0 {
		return ""
	}
	return fmt.Sprintf(`<mc:AlternateContent xmlns:mc="http://schemas.openxmlformats.org/markup-compatibility/2006" xmlns:p159="http://schemas.microsoft.com/office/powerpoint/2015/09/main" xmlns:p14="http://schemas.microsoft.com/office/powerpoint/2010/main"><mc:Choice Requires="p159"><p:transition p14:dur="%d"><p159:morph option="byObject"/></p:transition></mc:Choice><mc:Fallback><p:transition spd="fast"><p:fade/></p:transition></mc:Fallback></mc:AlternateContent>`, s.morph)
}
