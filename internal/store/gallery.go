package store

import (
	"fmt"
	"math"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/lessonpacks"
)

// The host builds ordinary editing commands from data records. Package
// data cannot supply commands or select existing objects to modify.
type Example struct {
	Kind     string `json:"kind"`
	Title    string `json:"title"`
	Use      string `json:"use"`
	Style    string `json:"style"`
	Page     string `json:"page"`
	Scene    string `json:"scene"`
	Commands []any  `json:"commands"`
	Cover    *Plan  `json:"cover"`
	Features []any  `json:"features"`
}

func MotionExamples(lang string, width, height float64) ([]Example, error) {
	if width < 1 || height < 1 || math.IsNaN(width+height) || math.IsInf(width+height, 0) {
		return nil, issue("INVALID_VALUE", "/viewport")
	}
	if strings.HasPrefix(lang, "zh") {
		lang = "zh"
	} else {
		lang = "en"
	}
	v, err := lessonpacks.Localized("motion", "gallery", lang, "dzs.gallery.v1")
	if err != nil {
		return nil, err
	}
	seed := NewPresentation()
	Obj(seed["meta"])["viewport"] = O{"width": width, "height": height}
	blank, err := Compile(seed)
	if err != nil {
		return nil, err
	}
	samples := []Example{}
	for _, entry := range List(v) {
		prefix := Unique("example") + "_"
		e := Obj(exampleNamespace(entry, prefix))
		page, sc := Obj(e["page"]), Obj(e["scene"])
		pid, sid := Str(page["id"]), Str(sc["id"])
		if !strings.HasPrefix(pid, prefix) || !strings.HasPrefix(sid, prefix) || page["sceneId"] != sid {
			return nil, issue("INVALID_ID", "/example")
		}
		d := NewPresentation()
		d["slides"] = []any{page}
		Obj(List(d["sections"])[0])["slideIds"] = []any{pid}
		d["scenes"] = append([]any{sc}, List(e["scenes"])...)
		d["datasets"], d["assets"] = List(e["datasets"]), List(e["assets"])
		if err := ValidateMedia(d); err != nil {
			return nil, err
		}
		if width != 1280 || height != 720 {
			if err := Resize(d, width, height, "fit"); err != nil {
				return nil, err
			}
		}
		var cmd []any
		for _, kind := range []string{"assets", "datasets", "scenes"} {
			for i, item := range List(d[kind]) {
				if kind == "scenes" && i == 0 {
					continue
				}
				r := Obj(item)
				if kind != "assets" && !strings.HasPrefix(Str(r["id"]), prefix) {
					return nil, issue("INVALID_ID", "/example/"+kind)
				}
				cmd = append(cmd, O{"type": "upsert_record", "collection": kind, "record": r})
			}
		}
		cmd = append(cmd, O{"type": "insert_slide", "scene": sc, "slide": page})
		preview, err := PreviewCommands(blank, sid, cmd)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", Str(e["kind"]), err)
		}
		req, opt := dzs.Features(d)
		samples = append(samples, Example{Str(e["kind"]), Str(page["title"]), Str(e["use"]), Str(e["style"]), pid, sid, cmd, preview, append(req, opt...)})
	}
	return samples, nil
}
