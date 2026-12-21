package main

import (
	"bytes"
	"io/fs"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/google/uuid"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The editor gets a short-lived URL for each visible image and font. Nothing
// in the document can supply a file path, URL, or additional read permission.
// This uses the existing in-process WebView scheme, with no TCP listener.
const resourcePrefix = "/__dzs/"

type canvasMedia struct {
	mu        sync.RWMutex
	workspace string
	paths     map[string]string
	current   map[string]O
}

func (m *canvasMedia) mount(frontend fs.FS) error {
	static := mygo.FileServer(frontend)
	return mygo.Protocol.HandleFunc("mygo", func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, resourcePrefix) {
			m.ServeHTTP(w, r)
			return
		}
		static.ServeHTTP(w, r)
	})
}

func (m *canvasMedia) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	m.mu.RLock()
	item := m.current[r.URL.Path]
	m.mu.RUnlock()
	if item == nil || (r.Method != http.MethodGet && r.Method != http.MethodHead) {
		http.NotFound(w, r)
		return
	}
	data, release, err := dzs.AssetBytes(item)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer release()
	w.Header().Set("Content-Type", store.Str(item["mediaType"]))
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'")
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(data))
}

// Plan is immutable, shared with export, playback and undo. Replace only its
// editor transport. The SVG layer editor still needs the sanitized markup.
func (m *canvasMedia) plan(workspace string, root, local *store.Plan) (*store.Plan, error) {
	previous := m.paths
	if workspace != m.workspace {
		previous = nil
	}
	paths := map[string]string{}
	current := map[string]O{}
	meta := store.Obj(local.Doc["meta"])
	assets := maps.Clone(store.Obj(meta["x-assets"]))
	var first error
	if root.Book != nil {
		for id, value := range assets {
			record := root.Book.Get("assets", id)
			typ := store.Str(record["mediaType"])
			if record == nil || typ == "video/mp4" {
				continue
			}
			key := store.Str(record["digest"]) + "|" + typ + "|" + store.Str(record["family"])
			url := paths[key]
			if url == "" {
				url = previous[key]
			}
			if url == "" {
				if e := store.CheckRenderedAsset(record); e != nil {
					if first == nil {
						first = e
					}
					delete(assets, id)
					continue
				}
				url = resourcePrefix + uuid.NewString()
			}
			paths[key] = url
			if typ == "image/svg+xml" {
				continue
			}
			item := maps.Clone(store.Obj(value))
			delete(item, "data")
			item["localURL"] = url
			assets[id] = item
			current[url] = record
		}
	}
	m.mu.Lock()
	m.current, m.workspace, m.paths = current, workspace, paths
	m.mu.Unlock()
	if len(store.Obj(meta["x-assets"])) == 0 || root.Book == nil {
		return local, first
	}
	out := *local
	out.Doc = maps.Clone(local.Doc)
	next := maps.Clone(meta)
	out.Doc["meta"] = next
	next["x-assets"] = assets
	// InspectScene collects its closure in the parent asset map. Child
	// transports must not cause a second encoding of the same payload.
	if children := store.Obj(meta["x-subplans"]); len(children) > 0 {
		sub := maps.Clone(children)
		for id, v := range sub {
			if plan, ok := v.(*store.Plan); ok {
				clone := *plan
				clone.Doc = maps.Clone(plan.Doc)
				childMeta := maps.Clone(store.Obj(clone.Doc["meta"]))
				delete(childMeta, "x-assets")
				clone.Doc["meta"] = childMeta
				sub[id] = &clone
			}
		}
		next["x-subplans"] = sub
	}
	return &out, first
}
