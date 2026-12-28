package stage

import (
	"encoding/json"
	"maps"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Color tracks commit the exact authored tokens at their end. During the
// track, use the same premultiplied interpolation as a page transition.
type poseColors struct {
	from, to store.O
	changes  []transitionColor
}

func (it *poseItem) compileEdit(t *store.Track) (poseEdit, bool) {
	raw, exists := t.Patch["style"]
	if !exists {
		return poseEditFor(t)
	}
	patch := store.Obj(raw)
	if len(patch) == 0 {
		return poseEdit{}, false
	}
	numeric := *t
	numeric.Patch = maps.Clone(t.Patch)
	delete(numeric.Patch, "style")
	e, ok := poseEditFor(&numeric)
	if !ok || e.ease == "outBack" {
		return poseEdit{}, false
	}
	from := it.base.Style
	for i := len(it.edits) - 1; i >= 0; i-- {
		prior := &it.edits[i]
		if prior.colors == nil {
			continue
		}
		if prior.end > e.start {
			return poseEdit{}, false
		}
		from = prior.colors.to
		break
	}
	if len(from) == 0 {
		return poseEdit{}, false
	}
	colors := &poseColors{from: from, to: maps.Clone(from)}
	for key, value := range patch {
		c := transitionColor{Key: key, From: store.Str(from[key]), To: store.Str(value)}
		if !c.prepare() {
			return poseEdit{}, false
		}
		colors.to[key] = c.To
		colors.changes = append(colors.changes, c)
	}
	e.colors = colors
	return e, true
}

func (c *poseColors) at(r float64) store.O {
	if r >= 1 {
		return c.to
	}
	if r <= 0 {
		return c.from
	}
	result := maps.Clone(c.from)
	for i := range c.changes {
		v := &c.changes[i]
		result[v.Key] = v.at(r)
	}
	return result
}

// Only the trigger is visible to the renderer. The presenter still owns
// dispatch, action payloads, conditions and changes to the exploration.
func poseEvents(p *store.Plan, scene string, index int) ([]store.O, bool) {
	def := store.Obj(store.Obj(store.Obj(p.Doc["meta"])["x-scenes"])[scene])
	events := []store.O{}
	if def["events"] == nil {
		return events, true
	}
	step := ""
	if index >= 0 && index < len(p.Stops) {
		step = p.Stops[index].StepID
	} else if steps := store.List(p.Doc["steps"]); index > 0 && index <= len(steps) {
		step = store.Str(store.Obj(steps[index-1])["id"])
	}
	for _, item := range store.List(def["events"]) {
		on := store.Obj(store.Obj(item)["on"])
		if on == nil {
			return nil, false
		}
		if id, specific := on["stepId"]; !specific || id == step {
			events = append(events, on)
		}
	}
	if len(events) > 0 {
		raw, err := json.Marshal(events)
		if err != nil {
			return nil, false
		}
		events = nil
		if json.Unmarshal(raw, &events) != nil {
			return nil, false
		}
	}
	return events, true
}
