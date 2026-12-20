package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const pageClip = "DeziroSlides/pages.v2:"

var writeSlideClip = func(text string) error { return mygo.Clipboard.Write(transfer.TextData(text)) }
var readSlideClip = func() string { return mygo.Clipboard.ReadText() }

func (h *host) copySlides(p *store.Plan, ids []any, chapters bool) error {
	copyBatch := store.CopyPages
	if chapters {
		copyBatch = store.CopySections
	}
	clip, err := copyBatch(p, ids)
	if err != nil {
		return err
	}
	if h.token == "" {
		h.token = store.Unique("work")
	}
	clip["workspace"] = h.token
	data, err := json.Marshal(clip)
	if err != nil {
		return err
	}
	// A failed clipboard handoff must never be followed by a cut.
	return writeSlideClip(pageClip + string(data))
}

// Keep references internal to the copied set, as well as references to
// surviving targets in the same workspace. A coincidental ID match in a
// different project must not silently redirect a label or a jump.
func prepareClipboard(clip O, b *store.Book, workspace string) ([]string, error) {
	same := workspace != "" && workspace == store.Str(clip["workspace"])
	problems := []string{}
	for _, item := range store.List(clip["scenes"]) {
		scene := store.Obj(item)
		sid := store.Str(scene["id"])
		for _, o := range store.Definitions(scene) {
			target := store.Obj(o["referenceKey"])
			key := store.Str(target["sceneId"])
			if o["type"] != "reference" || key == "" || store.Definition(store.Find(clip, "scenes", key), store.Str(target["elementId"])) != nil {
				continue
			}
			if same && store.Definition(b.Get("scenes", key), store.Str(target["elementId"])) != nil {
				continue
			}
			id := store.Str(o["id"])
			labels := store.List(clip["externalLabels"])
			idx := slices.IndexFunc(labels, func(v any) bool {
				label := store.Obj(v)
				return label["scene"] == sid && label["object"] == id
			})
			if idx < 0 {
				return nil, errors.New("DANGLING_REFERENCE /clipboard/referenceKey " + sid + " " + id)
			}
			o["type"], o["content"] = "text", store.Str(store.Obj(labels[idx])["text"])
			delete(o, "referenceKey")
			delete(o, "data")
			problems = append(problems, sid+" · "+id+" → "+key)
		}
		if events := store.List(scene["events"]); events != nil {
			scene["events"] = slices.DeleteFunc(events, func(v any) bool {
				event := store.Obj(v)
				actions := store.List(event["actions"])
				if len(actions) == 0 {
					return false
				}
				event["actions"] = slices.DeleteFunc(actions, func(v any) bool {
					a := store.Obj(v)
					id := store.Str(a["slideId"])
					if a["type"] != "jump" || store.Find(clip, "slides", id) != nil || same && b.Get("slides", id) != nil {
						return false
					}
					problems = append(problems, sid+" · "+store.Str(event["id"])+" → "+id)
					return true
				})
				return len(store.List(event["actions"])) == 0
			})
		}
	}
	return problems, nil
}

func (h *host) pasteSlides(r store.Snapshot, id string, req O) (string, error) {
	raw, ok := strings.CutPrefix(readSlideClip(), pageClip)
	if !ok {
		return "", errors.New(h.prefs.T("noPageClip"))
	}
	clip, err := store.Parse([]byte(raw))
	if err != nil {
		return "", err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(raw)))
	confirm := store.Str(req["receipt"])
	if confirm != "" && (digest != confirm || store.Num(req["revision"], -1) != float64(r.Revision)) {
		return "", errors.New("CONFLICT")
	}
	problems, err := prepareClipboard(clip, r.Book, h.token)
	if err != nil {
		return "", err
	}
	section := store.Str(req["section"])
	if len(problems) > 0 && confirm == "" {
		return "", h.author("pasteLinks", O{"receipt": digest, "problems": problems, "id": id, "section": section})
	}
	var next string
	_, err = h.doc.Change(r.Revision, false, func(d O, _ *store.Plan) error {
		if len(store.List(clip["sections"])) > 0 {
			if section == "" {
				target, ok := r.Book.Page(id)
				if !ok {
					return errors.New("NOT_FOUND")
				}
				section = store.Str(target.Section["id"])
			}
			next, err = store.PasteSections(d, clip, section)
		} else if section != "" {
			next, err = store.AppendToSection(d, clip, section)
		} else {
			next, err = store.PastePages(d, clip, id)
		}
		return err
	})
	return next, err
}

func batchPages(b *store.Book, sections []any) []any {
	var pages []any
	for _, sid := range sections {
		pages = append(pages, store.List(b.Get("sections", store.Str(sid))["slideIds"])...)
	}
	return pages
}

func followingPage(b *store.Book, current store.Page, ids []any) string {
	if !slices.Contains(ids, any(current.ID())) {
		return ""
	}
	for i := 0; i < len(b.Pages); i++ {
		p := b.Pages[(current.Number+i)%len(b.Pages)]
		if !slices.Contains(ids, any(p.ID())) {
			return p.ID()
		}
	}
	return ""
}
