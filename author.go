package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var authorEvent = mygo.NewEvent[O]("author")

func (h *host) author(kind string, extra O) error {
	if h.readonly && kind != "inspect" && kind != "deliver" && kind != "pagePreview" && kind != "simulateEvents" {
		return errors.New(h.prefs.T("readonly"))
	}
	if err := h.flushNote(); err != nil {
		return err
	}
	r := h.doc.Read()
	request := O{"kind": kind, "ids": h.selection, "scene": h.sceneID, "revision": r.Revision, "extra": extra}
	if kind == "editContent" {
		if len(h.selection) != 1 || r.Book == nil {
			return outputProblem("NO_VISIBLE_SELECTION")
		}
		id := h.selection[0]
		scene := r.Book.Scenes[h.sceneID]
		if scene == nil || h.index < 0 || h.index > len(scene.Steps) {
			return outputProblem("CONFLICT")
		}
		obj := scene.At(h.index).S.Elements[id]
		if store.Str(obj["x-kind"]) == "" || obj["x-locked"] == true {
			return outputProblem("NO_VISIBLE_SELECTION")
		}
		request["target"], request["kind"] = id, obj["x-kind"]
	}
	authorEvent.Emit(h.win, request)
	return nil
}
func shortLabel(e O) string {
	for _, key := range []string{"content", "text", "source", "alt", "label"} {
		if value := store.Str(e[key]); value != "" {
			s := []rune(value)
			return string(s[:min(len(s), 128)])
		}
	}
	return ""
}

func (b *Bridge) Authoring(scene string, revision uint64) (O, error) {
	r := b.h.doc.Read()
	if revision != r.Revision {
		return nil, fmt.Errorf("CONFLICT")
	}
	if r.Book == nil || r.Book.Scenes[scene] == nil {
		return nil, fmt.Errorf("NOT_FOUND")
	}
	data := maps.Clone(r.Doc)
	data["documentId"] = r.DocumentID()
	mygo.RunOnMain(func() { data["connected"] = b.h.mcpCancel != nil; data["activeTask"] = b.h.authorPolicy })
	delete(data, "scenes")
	delete(data, "recordings")
	data["takes"] = store.RecordingSummaries(r.Doc)
	data["scene"] = r.Book.Get("scenes", scene)
	data["assets"] = []any{}
	summaries := []O{}
	for _, v := range store.List(r.Doc["assets"]) {
		if store.RecordingMedia(store.Obj(v)) {
			continue
		}
		o := maps.Clone(store.Obj(v))
		delete(o, "data")
		data["assets"] = append(store.List(data["assets"]), o)
	}
	for _, v := range store.List(r.Doc["scenes"]) {
		sc := store.Obj(v)
		ids := []O{}
		sid := store.Str(sc["id"])
		steps := []O{}
		for i, item := range store.List(sc["steps"]) {
			s := store.Obj(item)
			steps = append(steps, O{"id": s["id"], "title": s["title"], "advanceMs": s["advanceMs"], "durationMs": r.Book.Scenes[sid].At(i + 1).Duration})
		}
		for _, e := range store.Definitions(sc) {
			panels := []O{}
			if e["type"] == "figure" {
				for _, v := range store.List(store.Obj(e["data"])["items"]) {
					it := store.Obj(v)
					panels = append(panels, O{"id": it["id"], "name": it["caption"]})
				}
			}
			ids = append(ids, O{"continuityId": e["continuityId"], "x": e["x"], "y": e["y"], "w": e["w"], "h": e["h"], "shape": e["shape"], "assetId": e["assetId"], "text": shortLabel(e), "id": e["id"], "name": e["name"], "type": e["type"], "kind": e["type"], "caption": e["caption"], "items": panels, "layerId": e["layerId"]})
		}
		opens := []string{}
		for _, event := range store.List(sc["events"]) {
			for _, action := range store.List(store.Obj(event)["actions"]) {
				if a := store.Obj(action); a["type"] == "openScene" {
					opens = append(opens, store.Str(a["sceneId"]))
				}
			}
		}
		summaries = append(summaries, O{"id": sc["id"], "frame": sc["frame"], "namedViews": sc["namedViews"], "title": sc["title"], "steps": steps, "elements": ids, "slideId": r.Book.Roots[sid]["id"], "layers": sc["layers"], "stages": sc["stages"], "views": sc["views"], "instances": sc["instances"], "occurrences": sc["occurrences"], "relations": sc["relations"], "beats": sc["beats"], "opens": opens, "supplement": sc["supplement"]})
	}
	data["scenes"] = summaries
	data["cited"] = r.Book.Cited()
	mygo.RunOnMain(func() { data["fonts"] = b.h.fonts; data["activeRoute"] = b.h.routeID })
	data["themeFallback"] = store.Theme("academic")
	themes := append([]any{}, store.List(r.Doc["themes"])...)
	for _, id := range []string{"academic", "jade", "night", "print"} {
		if r.Book.Get("themes", id) == nil {
			themes = append(themes, store.Theme(id))
		}
	}
	data["themesAll"] = themes
	data["layoutsBuiltin"] = store.Layouts
	data["warnings"] = r.Book.Warnings
	data["assetUses"] = store.AssetUses(r.Doc)
	return data, nil
}

// Only a data payload supplied by the picker, drop or clipboard is accepted.
// The web surface cannot tell this bridge to read arbitrary files by path.
func (b *Bridge) ImportAsset(name, media, alt, encoded string) (O, error) {
	raw, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil {
		return nil, fmt.Errorf("CORRUPT_ASSET")
	}
	if media == "" {
		media = imageType(name)
	}
	return store.Resource(name, media, alt, raw)
}
func (b *Bridge) FontReport(revision uint64) ([]store.FontUse, error) {
	r := b.h.doc.Read()
	if r.Revision != revision {
		return nil, fmt.Errorf("CONFLICT")
	}
	return r.Plan.FontReport(), nil
}
func (b *Bridge) FontFile(name, encoded string, confirmed bool) (O, error) {
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return nil, fmt.Errorf("INVALID_FONT")
	}
	return store.EmbeddedFont(name, raw, confirmed)
}
func imageType(path string) string {
	return map[string]string{".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg", ".webp": "image/webp", ".svg": "image/svg+xml", ".gif": "image/gif"}[strings.ToLower(filepath.Ext(path))]
}
func (h *host) dropImages(paths []string) error {
	assets := []O{}
	for _, path := range paths {
		typ := imageType(path)
		if typ == "" {
			continue
		}
		a, e := store.ResourceFile(path, typ)
		if e != nil {
			return e
		}
		assets = append(assets, a)
	}
	return h.author("image", O{"assets": assets})
}
func (b *Bridge) MotionExamples(language string, revision uint64) ([]store.Example, error) {
	r := b.h.doc.Read()
	if r.Revision != revision {
		return nil, fmt.Errorf("CONFLICT")
	}
	vp := store.Obj(store.Obj(r.Doc["meta"])["viewport"])
	return store.MotionExamples(language, store.Num(vp["width"], 1280), store.Num(vp["height"], 720))
}

func (b *Bridge) InspectScene(scene string, revision uint64) (*store.Plan, error) {
	r := b.h.doc.Read()
	if r.Revision != revision {
		return nil, fmt.Errorf("CONFLICT")
	}
	return r.Plan.Local("", scene)
}
func (b *Bridge) PreviewChanges(raw string) (*store.Plan, error) {
	var args struct {
		Revision uint64
		Scene    string
		Commands []any
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return nil, err
	}
	r := b.h.doc.Read()
	if r.Revision != args.Revision {
		return nil, errors.New("CONFLICT")
	}
	if len(args.Commands) == 0 {
		return r.Plan.InspectScene(args.Scene)
	}
	return store.PreviewCommands(r.Plan, args.Scene, args.Commands)
}
