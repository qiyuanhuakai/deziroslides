package engine

// TraceStroke is the platform-independent brush for a motion trace. Points
// are local slide units, including coordinates outside the object box.
// The canvas / SVG viewport is never a clip or a scaling instruction.
type TraceStroke struct {
	Progress float64 `json:"progress"`
	Width    float64 `json:"width"`
	Color    string  `json:"color"`
	Cap      string  `json:"cap"`
	Join     string  `json:"join"`
}

func TraceProgress(spec Object, fraction float64) float64 {
	fraction = max(0, min(1, fraction))
	if spec["reverse"] == true {
		return 1 - fraction
	}
	return fraction
}

func TraceWidth(spec Object) float64 { return num(spec["amount"], 3) }
func TraceColor(spec, style Object) string {
	for _, v := range [...]any{spec["color"], style["border"], style["color"]} {
		if c := str(v); c != "" {
			return c
		}
	}
	return "#529cef"
}

func ResolveTrace(spec, style Object, fraction float64) TraceStroke {
	return TraceStroke{TraceProgress(spec, fraction), TraceWidth(spec), TraceColor(spec, style), "round", "round"}
}

// Contour belongs to the authored geometry. An explicit guide keeps its
// separate painter. Never stroke both the entire path and a bounding box.
type TracePaint struct {
	TraceStroke
	Contour bool `json:"contour,omitempty"`
}

func TraceOnContour(shape string, spec Object) bool {
	return (shape == "freeform" || shape == "polyline") && spec["kind"] == "trace" && spec["controlPoints"] == nil && spec["destination"] == nil
}
func ResolveShapeTrace(shape string, spec, style Object, fraction float64) TracePaint {
	p := TracePaint{TraceStroke: ResolveTrace(spec, style, fraction), Contour: TraceOnContour(shape, spec)}
	if p.Contour && spec["amount"] == nil {
		p.Width = num(style["borderWidth"], p.Width)
	}
	return p
}
