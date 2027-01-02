package store

import (
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/lessonpacks"
)

var Lessons = strings.Fields("sine waves sort sortCompare linear tangent rearrange contours gridRule spring vortex layers")
var Examples = append(strings.Fields("flow comparison curve matrix camera summary"), Lessons...)

// The previous names are retained as aliases only. No examples are loaded
// during startup, playback, document inspection or thumbnail generation.
func NewExample(kind, lang, prefix string) (O, error) {
	if lang != "" && lang != "en" && lang != "zh" {
		return nil, issue("INVALID_ARGUMENT", "/language", lang)
	}
	if lang == "" {
		lang = "zh"
	}
	if prefix == "" && slices.Contains([]string{"geometry", "explore", "traversal", "typst", "route"}, kind) {
		v, err := lessonpacks.Localized(lessonpacks.Slug(kind), kind, lang, "dzs.document.v1")
		if err != nil {
			return nil, err
		}
		d, err := Migrate(Obj(v))
		if err != nil {
			return nil, err
		}
		if err := ValidateMedia(d); err != nil {
			return nil, err
		}
		plan, err := Compile(d)
		if err != nil {
			return nil, err
		}
		if err := ValidateReferences(plan); err != nil {
			return nil, err
		}
		return d, nil
	}
	if !slices.Contains(Examples, kind) {
		return nil, issue("NOT_FOUND", "/example", kind)
	}
	v, err := lessonpacks.Localized(lessonpacks.Slug(kind), kind, lang, "dzs.example.v1")
	if err != nil {
		return nil, err
	}
	return instantiateExample(v, prefix)
}

func instantiateExample(v any, prefix string) (O, error) {
	d := Obj(v)
	if len(List(d["slides"])) != 1 || len(List(d["scenes"])) == 0 {
		return nil, issue("INVALID_ARGUMENT", "/example")
	}
	exampleNamespace(d, prefix)
	if err := ValidateMedia(d); err != nil {
		return nil, err
	}
	p, err := Compile(d)
	if err != nil {
		return nil, err
	}
	// Intent signatures include resolved identities and are therefore
	// refreshed only for a newly instantiated, fully validated document.
	for _, raw := range List(d["x-visualIntent"]) {
		mark := Obj(raw)
		if mark["signature"] != nil {
			mark["signature"] = IntentSignature(p, Str(mark["sceneId"]), Str(mark["elementId"]), Str(mark["viewId"]), int(Num(mark["step"], 0)))
		}
	}
	return d, nil
}

func exampleNamespace(v any, prefix string) any {
	switch x := v.(type) {
	case string:
		if suffix, ok := strings.CutPrefix(x, "aliasSlot_"); ok {
			return prefix + suffix
		}
	case O:
		for k, r := range x {
			x[k] = exampleNamespace(r, prefix)
		}
	case []any:
		for i, r := range x {
			x[i] = exampleNamespace(r, prefix)
		}
	}
	return v
}
