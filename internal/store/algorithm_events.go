package store

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Computation emits a bounded trace of stable identities. Narrative grouping
// is a separate projection, so changing pace does not change the comparisons.
const maxAlgorithmItems = 16
const maxAlgorithmEvents = 512

var algorithmKey = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

// An insertion alone can leave the identity of repeated values unambiguous.
// Match the entire shorter sequence in both directions. Only pairs present
// in every embedding are safe to reuse. A replacement or reorder falls back
// to explicit keys and unique values.
func unchangedItems(values []float64, raw, old []any, reserved map[string]bool) map[int]string {
	if len(old) == 0 {
		return nil
	}
	inserting := len(values) >= len(old)
	short, long := min(len(values), len(old)), max(len(values), len(old))
	indices := func(i, j int) (int, int) {
		if inserting {
			return j, i
		}
		return i, j
	}
	match := func(i, j int) bool {
		row, prior := indices(i, j)
		o := Obj(old[prior])
		if id := Str(Obj(raw[row])["id"]); id != "" {
			return id == Str(o["id"])
		}
		return !reserved[Str(o["id"])] && Num(o["value"], 0) == values[row]
	}
	earliest := make([]int, short)
	for i, j := 0, 0; i < short; i, j = i+1, j+1 {
		for j < long && !match(i, j) {
			j++
		}
		if j == long {
			return nil
		}
		earliest[i] = j
	}
	keep := map[int]string{}
	for i, j := short-1, long-1; i >= 0; i, j = i-1, j-1 {
		for j > earliest[i] && !match(i, j) {
			j--
		}
		if j == earliest[i] {
			row, prior := indices(i, j)
			keep[row] = Str(Obj(old[prior])["id"])
		}
	}
	return keep
}

func algorithmInput(raw, old []any) ([]any, []string, error) {
	if len(raw) < 1 || len(raw) > maxAlgorithmItems {
		return nil, nil, issue("ALGORITHM_LIMIT", "/input")
	}
	seen, used := map[string]bool{}, map[string]bool{}
	before := map[float64][]string{}
	counts := map[float64]int{}
	values := make([]float64, len(raw))
	for _, v := range old {
		row := Obj(v)
		id := Str(row["id"])
		n := Num(row["value"], 0)
		used[id] = true
		before[n] = append(before[n], id)
	}
	for i, v := range raw {
		row := Obj(v)
		x := v
		if row != nil {
			x = row["value"]
			if Has(row, "id") {
				id := Str(row["id"])
				if !algorithmKey.MatchString(id) || seen[id] {
					return nil, nil, issue("INVALID_ID", fmt.Sprintf("/input/%d/id", i), id)
				}
				used[id] = true
				seen[id] = true
			}
		}
		n := Num(x, math.NaN())
		if !finiteParam(n) || math.Trunc(n) != n || n < -999 || n > 999 {
			return nil, nil, issue("INVALID_RANGE", fmt.Sprintf("/input/%d/value", i))
		}
		values[i] = n
		counts[n]++
	}
	keep := unchangedItems(values, raw, old, seen)
	var ambiguous []string
	out := []any{}
	serial := 0
	for i, v := range raw {
		key := Str(Obj(v)["id"])
		n := values[i]
		if key == "" {
			key = keep[i]
		}
		if key == "" {
			prior := before[n]
			if len(prior) == 1 && counts[n] == 1 && !seen[prior[0]] {
				key = prior[0]
			} else if len(prior) > 0 {
				label := strconv.Itoa(int(n))
				if !slices.Contains(ambiguous, label) {
					ambiguous = append(ambiguous, label)
				}
			}
		}
		if key == "" {
			if len(old) == 0 && !used[string(rune('A'+i))] {
				key = string(rune('A' + i))
			} else {
				for key == "" {
					serial++
					candidate := fmt.Sprintf("r%d", serial)
					if !used[candidate] {
						key = candidate
					}
				}
			}
		}
		seen[key], used[key] = true, true
		out = append(out, O{"id": key, "value": n})
	}
	return out, ambiguous, nil
}
func algorithmOrder(input []any) []any {
	ids := make([]any, len(input))
	for i, row := range input {
		ids[i] = Obj(row)["id"]
	}
	return ids
}

// Legacy event IDs are also object/step references. Preserve their spelling
// independently from how the events were generated.
func traceKey(row O, seen map[string]int) string {
	k, a, b := Str(row["kind"]), row["a"], row["b"]
	key := k
	if a != nil {
		key += "_" + Str(a)
	}
	if b != nil {
		key += "_" + Str(b)
	}
	if len(key) > 58 || a != nil && strings.Contains(Str(a), "_") || b != nil && strings.Contains(Str(b), "_") {
		key = k + "_" + Digest([]any{a, b})[:20]
	}
	seen[key]++
	if seen[key] > 1 {
		key += fmt.Sprintf("_%d", seen[key])
	}
	return key
}

// Verify recorded facts without running an algorithm or requiring an
// installation. Identity, adjacent transitions and stability are observable.
func recordedOrder(input, events []any) bool {
	prior := algorithmOrder(input)
	values := map[any]float64{}
	for _, r := range input {
		e := Obj(r)
		values[e["id"]] = Num(e["value"], 0)
	}
	seen := map[string]int{}
	var pending O
	for _, v := range events {
		e := Obj(v)
		order := List(e["order"])
		a, b := e["a"], e["b"]
		if e["id"] != traceKey(e, seen) {
			return false
		}
		if pending != nil && e["kind"] != "move" {
			return false
		}
		if e["kind"] != "move" && !slices.Equal(order, prior) {
			return false
		}
		switch e["kind"] {
		case "move":
			if pending == nil || pending["a"] != a || pending["b"] != b {
				return false
			}
			for i, key := range prior {
				expected := key
				if key == a {
					expected = b
				} else if key == b {
					expected = a
				}
				if order[i] != expected {
					return false
				}
			}
			pending = nil
		case "compare":
			j := slices.Index(prior, a)
			if j < 0 || j+1 >= len(prior) || prior[j+1] != b {
				return false
			}
			if values[a] > values[b] {
				pending = e
			}
		case "done":
			if a != nil || b != nil {
				return false
			}
			for i := 1; i < len(order); i++ {
				if values[order[i-1]] > values[order[i]] {
					return false
				}
			}
		}
		prior = order
	}
	return pending == nil
}

// External programs supply facts, never executable code. Each state is a
// permutation of the same records. Counters are derived from the trace.
func validateTrace(input, events []any) error {
	if len(events) == 0 || len(events) > maxAlgorithmEvents {
		return issue("ALGORITHM_LIMIT", "/events")
	}
	ids := algorithmOrder(input)
	prior := ids
	seen := map[string]bool{}
	for i, v := range events {
		row := Obj(v)
		key := Str(row["id"])
		where := fmt.Sprintf("/events/%d", i)
		if !algorithmKey.MatchString(key) || seen[key] {
			return issue("INVALID_ID", where+"/id", key)
		}
		seen[key] = true
		if val, ok := row["caption"]; ok {
			caption, ok := val.(string)
			if !ok || utf8.RuneCountInString(caption) > 256 || strings.ContainsAny(caption, "<>\x00") {
				return issue("INVALID_ARGUMENT", where+"/caption", key)
			}
		}
		order := List(row["order"])
		if len(order) != len(ids) {
			return issue("ALGORITHM_ORDER", where, key)
		}
		for _, id := range ids {
			if !slices.Contains(order, id) {
				return issue("ALGORITHM_ORDER", where, key, Str(id))
			}
		}
		k := Str(row["kind"])
		switch k {
		case "compare", "move", "insert", "done":
		default:
			return issue("INVALID_ACTION", where+"/kind", k)
		}
		for _, field := range []string{"a", "b"} {
			if Has(row, field) || k == "compare" || k == "insert" && field == "a" {
				id := Str(row[field])
				if id == "" || !slices.Contains(ids, any(id)) {
					return issue("ALGORITHM_ORDER", where+"/"+field, key)
				}
			}
		}
		if (k == "compare" || k == "done") && !slices.Equal(prior, order) || k == "compare" && row["a"] == row["b"] || (k == "done") != (i == len(events)-1) {
			return issue("ALGORITHM_ORDER", where, key)
		}
		prior = order
	}
	return nil
}
func checkTrace(model O) error {
	if model == nil {
		return nil
	}
	if Num(model["version"], 0) != 1 || model["language"] != "en" && model["language"] != "zh" || Has(model, "stops") && (List(model["stops"]) == nil || len(List(model["stops"])) > maxAlgorithmEvents) {
		return issue("INVALID_ARGUMENT", "/algorithm")
	}
	input := List(model["input"])
	ev := List(model["events"])
	if _, _, err := algorithmInput(input, nil); err != nil {
		return err
	}
	for _, v := range input {
		if Str(Obj(v)["id"]) == "" {
			return issue("INVALID_ID", "/algorithm/input")
		}
	}
	if model["kind"] != "insertion" && model["kind"] != "bubble" && model["kind"] != "trace" || model["route"] != "full" && model["route"] != "brief" {
		return issue("INVALID_ARGUMENT", "/algorithm")
	}
	if model["inputDigest"] != Digest(input) {
		return issue("ALGORITHM_STALE", "/algorithm/input")
	}
	if err := validateTrace(input, ev); err != nil {
		return err
	}
	if model["kind"] != "trace" && !recordedOrder(input, ev) {
		return issue("ALGORITHM_STALE", "/algorithm/events")
	}
	_, err := narrativeEvents(model)
	return err
}

type narrativeEvent struct {
	fact        O
	comparisons int
}

func narrativeEvents(model O) ([]narrativeEvent, error) {
	events, selected := List(model["events"]), List(model["stops"])
	out := []narrativeEvent{}
	count, at := 0, 0
	for i, v := range events {
		ev := Obj(v)
		if ev["kind"] == "compare" {
			count++
		}
		if len(selected) > 0 {
			if at >= len(selected) || ev["id"] != selected[at] {
				if i == len(events)-1 {
					return nil, issue("DANGLING_STEP", "/algorithm/stops", Str(ev["id"]))
				}
				continue
			}
			at++
		} else if model["route"] == "brief" && ev["kind"] != "insert" && ev["kind"] != "done" {
			continue
		}
		out = append(out, narrativeEvent{ev, count})
	}
	if at != len(selected) {
		return nil, issue("DANGLING_STEP", "/algorithm/stops")
	}
	return out, nil
}
