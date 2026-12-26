package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const objectClip = "DeziroSlides:"

func (h *host) canvasClipboard(r store.Snapshot) (O, error) {
	clip, err := store.CopyObjects(r.Plan, h.sceneID, h.index, h.selection)
	if err != nil {
		return nil, err
	}
	clip["workspace"] = h.token
	return clip, nil
}

func (h *host) copyObjects(r store.Snapshot) error {
	if len(h.selection) == 0 {
		return nil
	}
	clip, err := h.canvasClipboard(r)
	if err != nil {
		return err
	}
	data, err := json.Marshal(clip)
	if err != nil {
		return err
	}
	return writeSlideClip(objectClip + string(data))
}

// Apply a local duplicate directly, without changing the clipboard. An
// explicit paste may need confirmation if it crosses document boundaries.
func (h *host) pasteObjects(r store.Snapshot, duplicate bool, confirm string) error {
	if h.scope == "step-only" {
		return errors.New(h.prefs.T("tempCreate"))
	}
	var clip O
	var err error
	if duplicate {
		if len(h.selection) == 0 {
			return nil
		}
		clip, err = h.canvasClipboard(r)
		if err != nil {
			return err
		}
	} else {
		text := readSlideClip()
		data, ok := strings.CutPrefix(text, objectClip)
		if !ok {
			return h.pasteExternal(text)
		}
		if strings.HasPrefix(data, "[") {
			// v0.0.x used an array of basic primitives.
			var objects []any
			if err = json.Unmarshal([]byte(data), &objects); err != nil {
				return err
			}
			clip = O{"scenes": []any{O{"base": O{"elements": objects}}}}
		} else {
			clip, err = store.Parse([]byte(data))
			if err != nil {
				return err
			}
		}
		receipt := fmt.Sprintf("%x", sha256.Sum256([]byte(data)))
		var detach O
		if confirm != "" {
			var req struct {
				Receipt, Scene, Workspace string
				Detach                    O
				Revision                  uint64
				Index                     int
			}
			if json.Unmarshal([]byte(confirm), &req) != nil || req.Workspace != h.token || req.Receipt != receipt || req.Revision != r.Revision || req.Scene != h.sceneID || req.Index != h.index {
				return errors.New("CONFLICT")
			}
			detach = req.Detach
		}
		review, err := prepareClipboard(clip, r.Book, h.token, detach)
		if err != nil {
			return err
		}
		if len(store.List(clip["scenes"])) != 1 {
			return errors.New("INVALID_COMMAND /clipboard")
		}
		source := store.Obj(store.List(clip["scenes"])[0])
		if clip["workspace"] != h.token || source["id"] != h.sceneID {
			for _, obj := range store.Definitions(source) {
				if target := store.Str(store.Obj(obj["anchor"])["targetId"]); target != "" && store.Definition(source, target) == nil {
					delete(obj, "anchor")
					review.missing = append(review.missing, store.Str(obj["id"])+" → "+target)
				}
			}
		}
		if review.needed() && confirm == "" {
			return h.reviewLinks(review, O{"receipt": receipt, "workspace": h.token, "objects": true, "index": h.index})
		}
	}
	same := h.token != "" && clip["workspace"] == h.token
	var selection []string
	_, err = h.doc.Change(r.Revision, false, func(d O, p *store.Plan) error {
		var e error
		selection, e = store.PasteObjects(d, p, h.sceneID, h.index, h.scope, clip, same)
		return e
	})
	if err != nil {
		if strings.HasPrefix(err.Error(), "MISSING_ENDPOINT") {
			return errors.New(h.prefs.T("copyEndpoints"))
		}
		return err
	}
	h.selection = selection
	h.refresh()
	return nil
}

// Include children and internal connectors before their parents, so deleting
// a group is valid both in Base and when compiled as several delete ops.
func removalIDs(s store.State, selected []string) []string {
	members := s.SelectionObjects(selected)
	ids := make([]string, 0, len(members))
	for _, v := range members {
		ids = append(ids, store.Str(v["id"]))
	}
	slices.Reverse(ids)
	return ids
}
