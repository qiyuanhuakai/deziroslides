package engine

import "math"

// PartRequest supplies the logical order after the host has shaped rich
// text or laid out a table. The same easing, key filter and stagger rule
// apply regardless of how the host measured the content.
type PartRequest struct {
	A                Object
	Keys             []string
	Raw, R, Duration float64
}

func MatchesPart(a Object, i int, id string) bool {
	if a["index"] != nil && num(a["index"], -1) != float64(i) {
		return false
	}
	for _, k := range []string{"rowId", "columnId", "partKey"} {
		if a[k] != nil && str(a[k]) != id {
			return false
		}
	}
	return a["kind"] != "rowHighlight" || a["rowId"] != nil || a["index"] != nil || i == 0
}
func partProgress(a Object, raw, r, duration float64, i, n int, id string, order dataOrder) float64 {
	if len(order) != 0 {
		idx, ok := order[id]
		if !ok {
			return 1
		}
		u := Stagger(raw, duration, idx, len(order), num(a["staggerMs"], 0))
		return u * u * (3 - 2*u)
	}
	if n < 2 || a["index"] != nil || a["rowId"] != nil || a["columnId"] != nil || a["partKey"] != nil {
		return unit(r)
	}
	gap := num(a["staggerMs"], 0)
	if gap == 0 {
		gap = math.Round(duration / float64(n) * .68)
	}
	return Curve(a, Stagger(raw, duration, i, n, gap), true)
}

// PartProgress accepts the flattened form of a native paint command.
func PartProgress(m Object, i, n int, id string) float64 {
	return partProgress(m, num(m["raw"], 0), num(m["r"], 1), num(m["duration"], 1), i, n, id, ranks(m))
}

// Mask returns opacity (or highlight strength), with -1 for unaddressed
// parts. The web host requests all masks for a pane in a single call.
func (p PartRequest) Mask() []float64 {
	out := make([]float64, len(p.Keys))
	a := p.A
	order := ranks(a)
	for i, id := range p.Keys {
		if !MatchesPart(a, i, id) {
			out[i] = -1
			continue
		}
		if a["kind"] == "rowHighlight" {
			out[i] = unit(p.R)
			if a["hold"] != true {
				out[i] = math.Sin(math.Pi * out[i])
			}
			continue
		}
		u := partProgress(a, p.Raw, p.R, p.Duration, i, len(out), id, order)
		if a["kind"] == "dim" {
			u = 1 - u*(1-num(a["intensity"], .4))
		}
		out[i] = u
	}
	return out
}
