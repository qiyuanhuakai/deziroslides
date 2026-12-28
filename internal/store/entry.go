package store

import "slices"

// An entry override belongs to one action and one of its targets. Keep
// the target in its original slot for stagger, timing and later effects.
const EntryVisible = "x-entryVisible"

func EntryEffect(spec O) bool {
	switch Str(spec["kind"]) {
	case "fade", "float", "wipe", "reveal":
		return true
	case "paragraphs", "levels", "rows", "columns", "grow", "line", "trace", "write", "mask":
		return spec["reverse"] != true
	}
	return false
}
func ShownAtEntry(spec O, id string) bool {
	return id != "" && EntryEffect(spec) && slices.Contains(List(spec[EntryVisible]), any(id))
}
