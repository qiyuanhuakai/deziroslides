package main

import (
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (h *host) initRecovery() {
	if cfg := prefsPath(); cfg != "" {
		h.drafts = store.NewDrafts(filepath.Join(filepath.Dir(cfg), "drafts"), func(err error) {
			mygo.RunOnMain(func() {
				if !h.win.IsDestroyed() {
					h.report(err)
				}
			})
		})
	}
}
func (b *editorServices) Drafts() []store.Draft { return b.h.drafts.List() }
func (b *editorServices) InspectDraft(id string) (O, error) {
	p, err := b.h.drafts.Read(id)
	if err != nil {
		return nil, err
	}
	first := p.Book.Pages[0]
	v := p.Book.Scenes[first.SceneID()]
	return O{"title": store.Obj(p.Doc["meta"])["title"], "pages": len(p.Book.Pages), "plan": &store.Plan{Base: v.Base, Steps: []store.Step{}, Doc: O{"meta": v.Doc["meta"], "steps": []any{}}}}, nil
}
func (b *editorServices) RecoverDraft(id string, discard bool) (bool, error) {
	h := b.h
	if discard {
		return true, h.drafts.Forget(id)
	}
	p, err := h.drafts.Recovered(id)
	if err != nil {
		return false, err
	}
	ok := false
	mygo.RunOnMain(func() {
		if h.files.cancel != nil || !h.discard() {
			return
		}
		h.recovered = id
		h.doc.RestoreProject(p)
		h.selection = nil
		h.index = 0
		h.scope = "global"
		h.workspace = workspace{token: store.Unique("work"), suggest: "Recovered.dzs"}
		h.readonly = false
		h.refresh()
		ok = true
	})
	return ok, nil
}
func (h *host) clearRecovered() {
	if h.recovered != "" {
		_ = h.drafts.Forget(h.recovered)
		h.recovered = ""
	}
}
