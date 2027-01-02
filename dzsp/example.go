package dzsp

import (
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"strings"
)

// Example is a localized data payload for optional presentation hosts.
// It contains documents or slide fragments, never a list of patch commands.
// Core can catalogue them without depending on a document implementation.
type Example struct {
	Format  string         `json:"format"`
	Locales map[string]any `json:"locales"`
}

func (a Example) Valid() bool {
	if len(a.Locales) == 0 || len(a.Locales) > 64 {
		return false
	}
	for k, v := range a.Locales {
		if !contract.Key(k) {
			return false
		}
		switch a.Format {
		case "dzs.example.v1":
			doc, ok := v.(contract.Object)
			if !ok {
				return false
			}
			slides, _ := doc["slides"].([]any)
			scenes, _ := doc["scenes"].([]any)
			if len(slides) != 1 || len(scenes) == 0 {
				return false
			}
		case "dzs.gallery.v1":
			list, ok := v.([]any)
			if !ok || len(list) == 0 || len(list) > 64 {
				return false
			}
			for _, row := range list {
				obj, _ := row.(contract.Object)
				key, _ := obj["kind"].(string)
				if !contract.Key(key) || obj["page"] == nil || obj["scene"] == nil {
					return false
				}
				for k := range obj {
					switch k {
					case "page", "scene", "scenes", "assets", "datasets", "use", "kind", "style":
					default:
						return false
					}
				}
			}
		default:
			return false
		}
	}
	return true
}

func (p *Package) Localized(id, lang string) (Example, error) {
	s := p.current.Load()
	if s == nil {
		return Example{}, closed()
	}
	var a Example
	for _, it := range s.manifest.Exports {
		if it.ID == id && it.Kind == "example" && strings.HasSuffix(it.Path, ".json") {
			if it.Output == "dzs.document.v1" {
				var doc contract.Object
				if err := contract.Decode(s.files[it.Path], &doc, 16<<20); err != nil {
					return Example{}, err
				}
				return Example{Format: it.Output, Locales: map[string]any{lang: doc}}, nil
			}
			if err := contract.Decode(s.files[it.Path], &a, 16<<20); err != nil {
				return Example{}, err
			}
			if a.Locales[lang] == nil {
				return Example{}, contract.Error("missing_translation", id, lang)
			}
			return a, nil
		}
	}
	return Example{}, contract.Error("missing_export", id, "expected a localized presentation")
}
