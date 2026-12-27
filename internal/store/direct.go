package store

// DirectEditable checks the projected type. Edit.Patch stores the native
// object field names, and LowerObject exposes them to the shared player.
func DirectEditable(o O, key string) bool {
	if Editable(Str(o["type"]), key) {
		return true
	}
	k := Str(o["x-kind"])
	switch key {
	case "appearance":
		return o["type"] != "group"
	case "anchor":
		return o["type"] == "edge"
	case "lockAspect":
		return o["type"] != "group" && o["type"] != "edge"
	case "assetId", "alt", "fit", "mask", "crop":
		return k == "image" || k == "svg"
	case "caption":
		return k != ""

	case "source":
		return k == "equation" || k == "code" || k == "markdown"
	case "data":
		return k != ""
	case "language", "codeLines":
		return k == "code"
	case "datasetId":
		return k == "chart" || k == "table"
	}
	return false
}
