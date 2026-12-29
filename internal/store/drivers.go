package store

import "slices"

// FieldDriver points back to the editing form for an active binding or a
// compiled layout rule. Soft conflicts and step ranges have already been
// resolved by compileRelations. Never infer a driver from raw row order.
type FieldDriver struct {
	Kind, Target, Relation string
	Fields                 []string
	Binding                O
	First, Last            int
	Offset                 bool
}

func (p *Plan) FieldDrivers(i int) map[string][]FieldDriver {
	meta := Obj(p.Doc["meta"])
	sc := Obj(Obj(meta["x-scenes"])[Str(meta["x-sceneId"])])
	rows := List(sc["bindings"])
	program := List(p.At(i).S.Camera["x-constraints"])
	out := map[string][]FieldDriver{}
	if len(rows)+len(program)+len(List(sc["diagrams"]))+len(List(sc["simulations"])) == 0 {
		return out
	}
	appendRow := func(d FieldDriver) {
		if d.Target == "camera" {
			d.Target = ""
		}
		out[d.Target] = append(out[d.Target], d)
	}
	for _, raw := range rows {
		b := Obj(raw)
		id, property := Str(b["targetId"]), Str(b["property"])
		fields := []string{property}
		if property == "target" && id == "camera" {
			fields = []string{"x", "y", "zoom"}
		}
		if property == "text" || property == "content" || property == "value" {
			fields = []string{"content", "text", "source"}
		}
		appendRow(FieldDriver{Kind: "binding", Target: id, Fields: fields, Binding: b, Last: len(p.Steps)})
	}
	for _, raw := range List(sc["diagrams"]) {
		graph := Obj(raw)
		for _, v := range List(graph["items"]) {
			item := Obj(v)
			fields := []string{"x", "y", "w", "h"}
			switch item["kind"] {
			case "point", "intersection":
				fields = []string{"x", "y"}
			case "readout":
				fields = []string{"source", "text", "content", "value", "x-source"}
				if Has(item, "anchorId") {
					fields = append(fields, "x", "y")
				}
			}
			appendRow(FieldDriver{Kind: "diagram", Target: Str(item["targetId"]), Relation: Str(graph["id"]), Fields: fields, Last: len(p.Steps)})
		}
	}
	for _, raw := range List(sc["simulations"]) {
		m := Obj(raw)
		for _, slot := range simulationSlots {
			if !Has(m, slot) {
				continue
			}
			fields := []string{"x", "y", "w", "h"}
			switch slot {
			case "plotId":
				fields = []string{"geometry"}
			case "targetId":
				fields = []string{"x", "y"}
			case "readoutId":
				fields = []string{"text", "content", "source", "value"}
			}
			appendRow(FieldDriver{Kind: "simulation", Target: Str(m[slot]), Relation: Str(m["id"]), Fields: fields, Last: len(p.Steps)})
		}
	}
	for _, raw := range program {
		r := Obj(raw)
		first, last := int(Num(r["first"], 0)), int(Num(r["last"], 0))
		if i < first || i > last {
			continue
		}
		kind := Str(r["type"])
		appendRow(FieldDriver{Kind: kind, Target: Str(r["targetId"]), Relation: Str(r["id"]), Fields: relationFields(r), First: first, Last: last, Offset: slices.Contains([]string{"follow", "align", "arrange", "distribute", "anchor"}, kind)})
	}
	return out
}
