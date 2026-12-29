package store

import (
	"fmt"
	"math"
	"slices"
	"strings"
)

// Terms are ordinary equations. Their editable LaTeX/Typst source, syntax,
// layout box and baseline remain on the original node. Pairing never infers
// algebraic equivalence, reorders glyphs, or evaluates the author's proof.
func termSignature(el O) (string, string) {
	data := Obj(el["data"])
	if key := Str(data["termKey"]); key != "" {
		return "key", key
	}
	source := strings.TrimSpace(Str(el["source"]))
	if source == "" {
		return "", ""
	}
	// Keep syntax and parent structure in the signature. In particular,
	// matching a numerator to a denominator by glyph would be misleading.
	return "structure", Digest([]any{data["syntax"], data["termPath"], source})
}

type termSet struct {
	ids        []string
	free       map[string]bool
	signatures map[string]string
}

func formulaTerms(sc O, raw any, field string) (*termSet, error) {
	if len(List(raw)) > 128 {
		return nil, issue("TERM_LIMIT", "/"+field)
	}
	s := &termSet{free: map[string]bool{}, signatures: map[string]string{}}
	for i, v := range List(raw) {
		id := Str(v)
		node := Definition(sc, id)
		if id == "" || s.free[id] || node["type"] != "equation" {
			return nil, issue("INVALID_TERM", fmt.Sprintf("/%s/%d", field, i), id)
		}
		s.free[id] = true
		s.ids = append(s.ids, id)
		reason, key := termSignature(node)
		if key != "" {
			s.signatures[id] = reason + ":" + key
		}
	}
	return s, nil
}
func (s *termSet) take(ids []any) bool {
	for _, id := range ids {
		if !s.free[Str(id)] {
			return false
		}
		delete(s.free, Str(id))
	}
	return true
}
func (s *termSet) matches(sig string) []string {
	found := []string{}
	for _, id := range s.ids {
		if s.free[id] && s.signatures[id] == sig && sig != "" {
			found = append(found, id)
		}
	}
	return found
}

// PairTerms returns regular motion actions. Explicit assignments reserve
// their nodes first. Ambiguous leftovers fade independently. An author may
// still change each duration, easing or emphasis using the animation pane.
func PairTerms(sc, cmd O) ([]any, error) {
	sid := Str(cmd["step_id"])
	if Find(sc, "steps", sid) == nil {
		return nil, issue("DANGLING_STEP", "/step_id", sid)
	}
	from, err := formulaTerms(sc, cmd["from"], "from")
	if err != nil {
		return nil, err
	}
	to, err := formulaTerms(sc, cmd["to"], "to")
	if err != nil {
		return nil, err
	}
	for _, id := range from.ids {
		if to.free[id] {
			return nil, issue("INVALID_TERM", "/to", id)
		}
	}
	if len(from.ids) == 0 && len(to.ids) == 0 || len(List(cmd["pairs"])) > 128 || len(List(cmd["emphasis"])) > 128 {
		return nil, issue("TERM_LIMIT", "/from")
	}
	for _, k := range []string{"from", "to", "pairs", "emphasis"} {
		if Has(cmd, k) && List(cmd[k]) == nil {
			return nil, issue("INVALID_ARGUMENT", "/"+k)
		}
	}
	ms, at := Num(cmd["duration_ms"], 750), Num(cmd["at"], 0)
	if ms < 1 || ms > 600000 || at < 0 || at+ms > 600000 || math.Trunc(ms) != ms || math.Trunc(at) != at {
		return nil, issue("INVALID_RANGE", "/duration_ms")
	}
	actions := []any{}
	add := func(kind, reason string, a, b []any) {
		id := "term_" + Digest([]any{sid, kind, a, b})[:20]
		action := O{"id": id, "version": 1., "at": at, "durationMs": ms, "kind": kind, "targets": a, "x-formula": reason}
		if len(b) > 0 {
			action["to"] = b
		}
		actions = append(actions, action)
	}
	for i, raw := range List(cmd["pairs"]) {
		p := Obj(raw)
		a, b := List(p["from"]), List(p["to"])
		kind := Str(p["kind"])
		valid := false
		switch kind {
		case "match", "copyTransform":
			valid = len(a) == 1 && len(b) == 1
		case "merge":
			valid = len(a) > 1 && len(b) == 1
		case "split":
			valid = len(a) == 1 && len(b) > 1
		case "fadeOut":
			valid = len(a) == 1 && len(b) == 0
		case "fade":
			valid = len(a) == 0 && len(b) == 1
		}
		if !valid || !from.take(a) || !to.take(b) {
			return nil, issue("MOTION_PAIR", fmt.Sprintf("/pairs/%d", i))
		}
		if kind == "fade" {
			add(kind, "manual", b, nil)
		} else {
			add(kind, "manual", a, b)
		}
	}
	mode := "match"
	if cmd["copy"] == true {
		mode = "copyTransform"
	}
	for _, id := range from.ids {
		sig := from.signatures[id]
		if !from.free[id] || len(from.matches(sig)) != 1 {
			continue
		}
		candidates := to.matches(sig)
		if len(candidates) != 1 {
			continue
		}
		target := candidates[0]
		reason, _, _ := strings.Cut(sig, ":")
		add(mode, reason, []any{id}, []any{target})
		delete(from.free, id)
		delete(to.free, target)
	}
	for _, id := range from.ids {
		if from.free[id] {
			add("fadeOut", "unpaired", []any{id}, nil)
		}
	}
	for _, id := range to.ids {
		if to.free[id] {
			add("fade", "unpaired", []any{id}, nil)
		}
	}
	seen := map[string]bool{}
	for _, v := range List(cmd["emphasis"]) {
		id := Str(v)
		if seen[id] || !slices.Contains(from.ids, id) && !slices.Contains(to.ids, id) {
			return nil, issue("INVALID_TERM", "/emphasis", id)
		}
		seen[id] = true
		add("surround", "emphasis", []any{id}, nil)
		a := Obj(actions[len(actions)-1])
		a["color"] = "#FFBD75"
		a["durationMs"] = min(ms, 420.)
		if slices.Contains(to.ids, id) {
			a["at"] = at + ms
		}
	}
	return actions, nil
}

func pairTerms(sc, cmd O) error {
	list, err := PairTerms(sc, cmd)
	if err != nil {
		return err
	}
	step := Find(sc, "steps", Str(cmd["step_id"]))
	var actions []any
	old := map[string]O{}
	for _, v := range List(step["motion"]) {
		a := Obj(v)
		if Str(a["x-formula"]) != "" {
			old[Str(a["id"])] = a
			continue
		}
		actions = append(actions, v)
	}
	for _, v := range list {
		a := Obj(v)
		if prior := old[Str(a["id"])]; prior != nil {
			// Re-pairing a repeated symbol preserves other terms' custom
			// timings and appearance unless explicitly changed.
			if !Has(cmd, "duration_ms") {
				delete(a, "durationMs")
			}
			if !Has(cmd, "at") {
				delete(a, "at")
			}
			a = With(prior, a)
		}
		actions = append(actions, a)
	}
	step["motion"] = actions
	return nil
}
