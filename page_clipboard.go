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

// The order of this list follows the selected pages, definitions and actions.
// Confirmation checks the workspace, revision, destination and clipboard first.
type clipboardReview struct {
	available, missing []string
	detach             O
}

func (r *clipboardReview) keep(text string, available bool) bool {
	if !available {
		r.missing = append(r.missing, text)
		return false
	}
	key := fmt.Sprint(len(r.available))
	r.available = append(r.available, text)
	return r.detach[key] != true
}

func (r *clipboardReview) needed() bool { return len(r.available)+len(r.missing) > 0 }

func (h *host) reviewLinks(r clipboardReview, extra O) error {
	extra["available"] = r.available
	extra["problems"] = r.missing
	return h.author("pasteLinks", extra)
}

// Internal targets are rewritten by the importer. For external targets only
// live records in the same workspace are eligible. An identical ID in a
// different document never silently redirects a label, semantic link or jump.
func prepareClipboard(clip O, b *store.Book, workspace string, detach O) (clipboardReview, error) {
	review := clipboardReview{detach: detach}
	same := b != nil && workspace != "" && workspace == store.Str(clip["workspace"])
	name := func(id string) string {
		if same {
			title := store.Str(b.Roots[id]["title"])
			if title == "" {
				title = store.Str(b.Get("scenes", id)["title"])
			}
			if title != "" {
				return title
			}
		}
		return id
	}
	targetExists := func(scene, element string) bool {
		return same && store.Definition(b.Get("scenes", scene), element) != nil
	}
	for _, item := range store.List(clip["scenes"]) {
		scene := store.Obj(item)
		sid := store.Str(scene["id"])
		for _, o := range store.Definitions(scene) {
			target := store.Obj(o["referenceKey"])
			key, to := store.Str(target["sceneId"]), store.Str(target["elementId"])
			if o["type"] != "reference" || key == "" || store.Definition(store.Find(clip, "scenes", key), to) != nil {
				continue
			}
			id := store.Str(o["id"])
			labels := store.List(clip["externalLabels"])
			idx := slices.IndexFunc(labels, func(v any) bool {
				label := store.Obj(v)
				return label["scene"] == sid && label["object"] == id
			})
			label := id
			if idx >= 0 && store.Str(store.Obj(labels[idx])["text"]) != "" {
				label = store.Str(store.Obj(labels[idx])["text"])
			}
			if review.keep(name(sid)+" · "+label+" → "+name(key)+" · "+to, targetExists(key, to)) {
				continue
			}
			if idx < 0 {
				return review, errors.New("DANGLING_REFERENCE /clipboard/referenceKey " + sid + " " + id)
			}
			o["type"], o["content"] = "text", store.Str(store.Obj(labels[idx])["text"])
			delete(o, "referenceKey")
			delete(o, "data")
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
					if a["type"] != "jump" || store.Find(clip, "slides", id) != nil {
						return false
					}
					title := id
					available := false
					if same {
						if target, ok := b.Page(id); ok {
							title = target.Title()
							available = b.Scenes[target.SceneID()].Index(store.Str(a["stepId"])) >= 0
						}
					}
					return !review.keep(name(sid)+" · "+store.Str(event["id"])+" → "+title, available)
				})
				return len(store.List(event["actions"])) == 0
			})
		}
	}
	store.ResolveClipboardLinks(clip, func(link, scene, object string) bool {
		return review.keep(link+" → "+name(scene)+" · "+object, targetExists(scene, object))
	})
	return review, nil
}

func (h *host) pasteSlides(r store.Snapshot, action, id string, ids []any, req O) (string, error) {
	section := store.Str(req["section"])
	var clip O
	var err error
	raw := ""
	if action == "page.paste" {
		var ok bool
		raw, ok = strings.CutPrefix(readSlideClip(), pageClip)
		if !ok {
			return "", errors.New(h.prefs.T("noPageClip"))
		}
		clip, err = store.Parse([]byte(raw))
	} else {
		copyBatch := store.CopyPages
		if action == "page.sectionDuplicate" {
			copyBatch = store.CopySections
		}
		clip, err = copyBatch(r.Plan, ids)
		if err == nil {
			clip["workspace"] = h.token
		}
	}
	if err != nil {
		return "", err
	}
	target, err := json.Marshal([]any{h.token, action, id, ids, section})
	if err != nil {
		return "", err
	}
	hash := sha256.New()
	hash.Write(target)
	hash.Write([]byte(raw))
	digest := fmt.Sprintf("%x", hash.Sum(nil))
	confirm := store.Str(req["receipt"])
	if confirm != "" && (digest != confirm || store.Num(req["revision"], -1) != float64(r.Revision)) {
		return "", errors.New("CONFLICT")
	}
	review, err := prepareClipboard(clip, r.Book, h.token, store.Obj(req["detach"]))
	if err != nil {
		return "", err
	}
	if review.needed() && confirm == "" {
		return "", h.reviewLinks(review, O{"receipt": digest, "operation": action, "ids": ids, "id": id, "section": section})
	}
	var next string
	_, err = h.doc.Change(r.Revision, false, func(d O, _ *store.Plan) error {
		switch action {
		case "page.continue":
			next, err = store.ContinuePages(d, clip, store.Str(ids[len(ids)-1]))
		case "page.duplicate":
			next, err = store.PastePages(d, clip, store.Str(ids[len(ids)-1]))
		case "page.sectionDuplicate":
			next, err = store.PasteSections(d, clip, store.Str(ids[len(ids)-1]))
		default:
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
