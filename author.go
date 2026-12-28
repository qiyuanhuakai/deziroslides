package main

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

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
		if e := h.editor; e.inTime() {
			if e.clock.playing {
				e.freezeDrawn()
			}
			if e.cv.Revision != r.Revision || e.cv.Navigator.Scene != h.sceneID || e.cv.Index != h.index {
				return outputProblem("CONFLICT")
			}
			obj = e.stateAt().Elements[id]
		}
		if store.Str(obj["x-kind"]) == "" || obj["x-locked"] == true {
			return outputProblem("NO_VISIBLE_SELECTION")
		}
		request["target"], request["kind"] = id, obj["x-kind"]
	}
	if h.editor != nil {
		return h.editor.openAuthor(request)
	}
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
