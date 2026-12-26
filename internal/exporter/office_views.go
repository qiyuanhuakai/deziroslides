package exporter

import (
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Read only public scene definitions compiled for the chosen route.
func (d *Delivery) officeViews(scene string) []any {
	info := store.Obj(store.Obj(store.Obj(d.Plan.Doc["meta"])["x-scenes"])[scene])
	return store.List(info["views"])
}

func (d *Delivery) officeChild(id string) *store.Plan {
	p, _ := store.Obj(store.Obj(d.Plan.Doc["meta"])["x-subplans"])[id].(*store.Plan)
	return p
}

// Map a child stop to the host stage providing its shared headings and
// speaker context. An interval includes every stop between its endpoints.
func (d *Delivery) officeHosts(hosts []Still, view O, child *store.Plan) []int {
	def := store.Obj(store.Obj(store.Obj(d.Plan.Doc["meta"])["x-scenes"])[hosts[0].Scene])
	where := map[string]int{}
	for i, s := range hosts {
		where[d.Plan.Stops[s.Index].StepID] = i
	}
	stops := map[string]int{"": 0}
	for j, raw := range store.List(child.Doc["steps"]) {
		stops[store.Str(store.Obj(raw)["id"])] = j + 1
	}
	number := func(a any) int {
		if id, ok := a.(string); ok {
			if i, exists := stops[id]; exists {
				return i
			}
			return -1
		}
		return int(store.Num(a, -1))
	}
	result := make([]int, len(child.Steps)+1)
	for i := range result {
		result[i] = min(i, len(hosts)-1)
	}
	for _, raw := range store.List(def["stages"]) {
		stage := store.Obj(raw)
		position, ok := where[store.Str(stage["stepId"])]
		if !ok {
			continue
		}
		m := store.Obj(view["stages"])[store.Str(stage["id"])]
		lo, hi := number(m), number(m)
		if pair := store.List(m); len(pair) > 0 {
			lo, hi = number(pair[0]), number(pair[len(pair)-1])
		}
		if lo >= 0 && hi < len(result) {
			for j := lo; j <= hi; j++ {
				result[j] = position
			}
		}
	}
	return result
}

// Each column plays through before the next one starts. A range of parent
// steps is an explicit snapshot request and must not reveal other steps.
func (d *Delivery) sequenceOfficeViews() error {
	var out []Still
	for i := 0; i < len(d.States); {
		host := d.States[i]
		views := d.officeViews(host.Scene)
		if len(views) == 0 || host.Subplan {
			out = append(out, host)
			i++
			continue
		}
		j := i + 1
		for j < len(d.States) && d.States[j].Route == host.Route && d.States[j].Scene == host.Scene && !d.States[j].Subplan {
			j++
		}
		for _, raw := range views {
			v := store.Obj(raw)
			id, scene := store.Str(v["id"]), store.Str(v["sceneId"])
			sub := d.officeChild(scene)
			if id == "" || sub == nil {
				return fail("DANGLING_VIEW", "pptx_views", id)
			}
			emit := func(s Still, step *int) {
				s.Variant, s.ViewIDs = "single", []string{id}
				s.ViewScene, s.ViewStep = scene, step
				out = append(out, s)
			}
			if slices.Contains([]string{"", "all"}, d.Options.States) {
				parents := d.officeHosts(d.States[i:j], v, sub)
				for step, row := range parents {
					if step == 0 && len(sub.Steps) > 0 && sub.Steps[0].Enter {
						continue
					}
					emit(d.States[i+row], &step)
				}
			} else if d.Options.States == "base" || d.Options.States == "final" {
				// An untimed host can still have a local timeline in each view.
				step := 0
				if d.Options.States == "final" {
					step = len(sub.Steps)
				}
				emit(d.States[j-1], &step)
			} else {
				for _, s := range d.States[i:j] {
					emit(s, nil)
				}
			}
		}
		i = j
	}
	d.States = out
	return nil
}
