package exporter

import (
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A teaching sequence carries intermediate results that a final-frame-only
// export would lose. Ordinary entrance groups still use one PowerPoint slide.
type sceneDelivery struct {
	sequence bool
	live     bool
	effects  bool
}

func sceneFeatures(book *store.Book, id string, runtime store.O) sceneDelivery {
	if book == nil || book.Scenes[id] == nil {
		return sceneDelivery{}
	}
	def := book.Get("scenes", id)
	local := book.Scenes[id]
	f := sceneDelivery{
		sequence: len(store.List(def["composites"])) > 0 || def["algorithm"] != nil || slices.ContainsFunc(store.List(def["generators"]), func(v any) bool { return store.Obj(v)["animate"] == true }) || len(store.List(def["diagrams"])) > 0 || len(store.List(def["simulations"])) > 0,
		live:     len(store.List(runtime["controls"])) > 0 || len(store.List(def["events"])) > 0 || len(store.List(def["views"])) > 0 || hasInteractiveCue(local),
	}
	for _, s := range local.Steps {
		for _, m := range s.Motion {
			if m.Spec["kind"] == "shapePath" || m.Spec["x-formula"] != nil {
				f.sequence = true
			}
			if m.Spec["kind"] == "particles" {
				f.effects = true
			}
		}
	}
	return f
}

// Share only counts, public page numbers and policy. A preflight is also
// available to remote clients and must not reveal excluded titles or data.
func (d *Delivery) Disclosure() store.O {
	meta := store.Obj(d.Plan.Doc["meta"])
	live := d.Format == "html"
	hidden := []int{}
	aux := 0
	supplements := map[string]bool{}
	tables := 0
	controls := 0
	if live {
		aux = len(store.Obj(meta["x-subplans"]))
		tables = len(store.Obj(meta["x-tables"]))
		for _, def := range store.Obj(meta["x-scenes"]) {
			controls += len(store.List(store.Obj(def)["controls"]))
		}
	}
	statePages := map[int]bool{}
	affected := []int{}
	limited := map[string]bool{}
	for _, w := range d.Warnings {
		if len(w.IDs) > 0 && slices.Contains([]string{"STATIC_INTERACTION", "PPTX_LESSON_STATES", "STATIC_MOTION", "PPTX_COMPOSITE", "HTML_DECORATIONS"}, w.Code) {
			limited[w.IDs[0]] = true
		}
	}
	for _, s := range d.States {
		statePages[s.Page] = true
		if limited[s.Scene] && !slices.Contains(affected, s.Page) {
			affected = append(affected, s.Page)
		}
		if !live && s.Subplan {
			supplements[s.Scene] = true
		}
	}
	if d.SourceBook != nil {
		for _, p := range d.SourceBook.Pages {
			if statePages[p.Number] && p.Hidden() {
				hidden = append(hidden, p.Number)
			}
		}
	}
	return store.O{
		"notes":       d.Options.Notes && (live || d.Format == "pptx"),
		"hiddenPages": hidden, "linkedScenes": aux + len(supplements), "embeddedDataTables": tables,
		"liveControls": controls, "limitedPages": affected,
	}
}
