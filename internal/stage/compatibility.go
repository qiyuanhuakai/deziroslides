package stage

import (
	"crypto/sha256"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type Reason struct {
	Code   string `json:"code"`
	Scene  string `json:"scene,omitempty"`
	ID     string `json:"id,omitempty"`
	Detail string `json:"detail,omitempty"`
}
type Selection struct {
	Preference string   `json:"preference"`
	Backend    string   `json:"backend"`
	Version    int      `json:"version"`
	Reasons    []Reason `json:"reasons"`
}

func (s *Selection) Report(code, scene, id, detail string) {
	reason := Reason{code, scene, id, detail}
	if len(s.Reasons) < 32 && !slices.Contains(s.Reasons, reason) {
		s.Reasons = append(s.Reasons, reason)
	}
}

// Select accepts legacy preference values so opening an old profile does not
// change what it can play. All desktop surfaces use the same MyGo painter.
func Select(p *store.Plan, _ string) (Selection, *Renderer) {
	r := NewRenderer()
	selected := Selection{"stageNative", "mygo", Version, []Reason{}}
	r.Bind(p)
	for id, err := range r.failed {
		selected.Report("stageEmbeddedFont", "", id, err.Error())
	}
	return selected, r
}

// Only fonts explicitly included in the public resources can be requested.
// Give each embedded family its own name so opening a deck cannot silently
// change the application UI or the typography of an unrelated document.
var registered struct {
	sync.Mutex
	digests map[string]bool
	bytes   int
}

func register(id string, a store.O) (string, error) {
	registered.Lock()
	defer registered.Unlock()
	raw, done, err := store.RenderBytes(a)
	if err != nil {
		return "", err
	}
	defer done()
	id = fmt.Sprintf("%x", sha256.Sum256(raw))
	key := "DeziroSlides/" + id
	if registered.digests[id] {
		return key, nil
	}
	if len(raw)+registered.bytes > 256<<20 {
		return "", fmt.Errorf("FONT_BUDGET")
	}
	if err = ui.RegisterFont(slices.Clone(raw), key); err != nil {
		return "", err
	}
	if registered.digests == nil {
		registered.digests = map[string]bool{}
	}
	registered.digests[id] = true
	registered.bytes += len(raw)
	return key, nil
}

// Bind reuses decoded resources across editor revisions. Images are opened
// on demand, so an unrelated slide never uses up the current bitmap budget.
func (r *Renderer) Bind(p *store.Plan) {
	r.cache.primer.stop()
	r.cache.cancelPictures()
	meta := store.Obj(p.Doc["meta"])
	old := r.identities
	r.identities = map[string]string{}
	r.resources = store.Obj(meta["x-assets"])
	r.fonts = map[string]string{}
	r.failed = map[string]error{}
	for id, raw := range r.resources {
		a := store.Obj(raw)
		if family := store.Str(a["family"]); family != "" && strings.HasPrefix(store.Str(a["mediaType"]), "font/") {
			key, err := register(id, a)
			if err != nil {
				r.failed[id] = err
				continue
			}
			r.fonts[family] = key
		}
	}
	for id := range r.vectors {
		if a := store.Obj(r.resources[id]); a == nil || r.identity(id, a) != old[id] {
			delete(r.vectors, id)
			delete(r.contours, id)
			r.blends = nil
		}
	}
	for id, v := range r.cache.images {
		if a := store.Obj(r.resources[id]); a == nil || r.identity(id, a) != v.digest {
			r.cache.release(id)
		}
	}
}

func (r *Renderer) ensure(id string) error { return r.ensureSize(id, 0) }
func (r *Renderer) ensureSize(id string, limit int) error {
	if r.vectors[id] != nil {
		return nil
	}
	if err := r.failed[id]; err != nil {
		return err
	}
	a := store.Obj(r.resources[id])
	if a == nil {
		return fmt.Errorf("MISSING_RESOURCE")
	}
	err := r.loadSize(id, a, limit)
	if err != nil {
		r.failed[id] = err
	}
	return err
}

// Check reports missing resources before an export is written. An ordinary
// editor or live playback can still show the other objects and the alt text.
func (r *Renderer) Check(f *Frame) *Reason {
	r.frameID++
	defer r.finishFrame()
	return r.checkFrame(f)
}
func (r *Renderer) checkFrame(f *Frame) *Reason {
	if len(f.Issues) > 0 {
		return &Reason{"stageRuntime", f.Scene, "", f.Issues[0]}
	}
	if _, ok := paintColor(f.Background); !ok {
		return &Reason{"stageColor", f.Scene, "", f.Background}
	}
	for _, n := range f.Nodes {
		if n.Kind == "image" || n.Kind == "svg" {
			if err := r.ensureSize(n.Asset, r.pictureLimit(n, content(n))); err != nil {
				return &Reason{"stageMedia", f.Scene, n.ID, err.Error()}
			}
		}
		if n.Kind == "svg" {
			for _, m := range n.Motion {
				if id := store.Str(store.Obj(m["destination"])["x-assetId"]); id != "" {
					if err := r.ensure(id); err != nil {
						return &Reason{"stageMedia", f.Scene, n.ID, err.Error()}
					}
				}
			}
		}
		if n.Kind == "figure" {
			for _, it := range store.List(n.Data["items"]) {
				if err := r.ensureSize(store.Str(store.Obj(it)["assetId"]), r.pictureLimit(n, content(n))); err != nil {
					return &Reason{"stageMedia", f.Scene, n.ID, err.Error()}
				}
			}
		}
	}
	for _, p := range f.Panes {
		if p.Frame != nil {
			if err := r.checkFrame(p.Frame); err != nil {
				return err
			}
		}
	}
	return nil
}
