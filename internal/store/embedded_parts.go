package store

// PartDomain names embedded chart members. No synthetic dataset or cell
// table is needed to validate edits or carry them across a rebuild.
type PartDomain struct{ rows, columns map[string]bool }

func EmbeddedParts(cfg O) *PartDomain {
	index := func(v any) map[string]bool {
		keys := make(map[string]bool, len(List(v)))
		for _, raw := range List(v) {
			keys[Str(raw)] = true
		}
		return keys
	}
	switch cfg["chartType"] {
	case "matrix":
		grid := Obj(Obj(cfg["matrix"])["data"])
		return &PartDomain{index(grid["rows"]), index(grid["columns"])}
	case "marks":
		marks := Obj(cfg["marks"])
		return &PartDomain{index(marks["keys"]), map[string]bool{Str(marks["id"]): true}}
	}
	return nil
}
func (d *PartDomain) Contains(column, row string) bool {
	return d != nil && column != "" && row != "" && d.columns[column] && d.rows[row]
}
