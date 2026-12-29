package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func (h *host) flushNote() error {
	if id, text := h.shell.PendingNote(); id != "" {
		if id == pageNoteKey {
			return h.act("pageNote", text)
		}
		return h.act("note."+id, text)
	}
	return nil
}

func (h *host) act(k, v string) error {
	if h.editor != nil {
		if k == "shortcutGuide" {
			h.editor.shortcutGuide()
			return nil
		}
		if k == "perfView" {
			h.editor.showPerformance()
			return nil
		}
		if h.editor.perf != nil && h.editor.perf.active {
			label := "perfAction"
			switch k {
			case "save", "saveAs":
				label = "perfSaving"
			case "page.scene", "page.goto", "seek":
				label = "perfNavigation"
			case "select", "selection":
				label = "perfSelection"
			}
			h.editor.traceAction(label)
		}
	}
	if h.editor != nil {
		if k == "findText" || k == "replaceText" || k == "replaceFonts" {
			return h.editor.searchAction(k)
		}
		if handled, err := h.editor.beforeAction(k, v); handled || err != nil {
			return err
		}
	}
	if (k == "shapeLibrary" || k == "shapeMenu") && h.editor != nil && h.editor.eval != nil {
		return h.editor.shapePicker(k == "shapeMenu")
	}
	if k == "placeText" {
		if h.editor != nil && h.editor.eval != nil {
			return h.editor.placeText()
		}
		// A shell-only host has no canvas to collect placement coordinates.
		k = "text"
	}
	if k == "shapeLibrary" {
		k = "shape"
	}
	if strings.HasPrefix(k, "files.") || k == "fileShare" || k == "fileInsert" || k == "fileLibrary" {
		return h.fileAction(k, v)
	}
	if k == "wideDialog" {
		h.shell.WideDialog.Set(v == "open")
		return nil
	}
	if k == "inheritPose" && h.editor != nil && !h.readonly {
		h.editor.seq.requestNextPose()
		return nil
	}
	if k == "author" {
		if v == "termEditor" && !h.readonly && h.editor != nil && h.editor.cv != nil {
			if err := h.flushNote(); err != nil {
				return err
			}
			h.editor.openTerms()
			return nil
		}
		if v == "motionEditor" && !h.readonly && h.editor != nil && h.editor.cv != nil && h.editor.cv.Navigator.Current != "" {
			if err := h.flushNote(); err != nil {
				return err
			}
			h.editor.seq.openEffectPicker(false)
			return nil
		}
		return h.author(v, nil)
	}
	if strings.HasPrefix(k, "page.") || k == "pageNote" || k == "pageTitle" || k == "background" || k == "transition" {
		if k != "pageNote" {
			if err := h.flushNote(); err != nil {
				return err
			}
		}
		return h.pageAction(k, v)
	}
	switch k {
	case "save", "saveAs", "export", "play", "current", "reading", "reopen", "rehearse", "timings", "install", "seek", "add", "delStep", "reorder":
		if err := h.flushNote(); err != nil {
			return err
		}
	}
	if fn := h.actions[k]; fn != nil {
		return fn()
	}
	p := &h.prefs
	t := p.T
	switch k {
	case "updateChannel":
		return h.setUpdateChannel(v)
	case "density", "fontUnit", "dark", "language", "material", "private", "keep", "wheelZoom", "reverseWheel", "auto", "autoInstall":
		switch k {
		case "density":
			if !desktop.ValidDensity(v) {
				return errors.New("INVALID_DENSITY")
			}
			p.Density = v
		case "fontUnit":
			if v != "px" && v != "pt" {
				return errors.New("INVALID_FONT_UNIT")
			}
			p.FontUnit = v
		case "dark":
			p.Dark = !p.Dark
		case "language":
			p.Language = "zh"
			if v == "English" {
				p.Language = "en"
			}
			mygo.App.SetLocale(p.Locale())
		case "material":
			p.Material = (desktop.Prefs{Material: v}).ThemeKey()
			if h.win != nil {
				h.win.SetVibrancy(p.Vibrancy())
			}
		case "private":
			p.Strip = !p.Strip
		case "wheelZoom":
			p.WheelZoom = !p.WheelZoom
		case "reverseWheel":
			p.ReverseWheel = !p.ReverseWheel
		case "keep":
			p.Keep = !p.Keep
		case "auto":
			p.Auto = !p.Auto
		case "autoInstall":
			p.AutoInstall = !p.AutoInstall
		}
		h.refresh()
		return h.writePrefs()
	case "open", "new", "example", "exampleReport", "exampleExplore":
		return h.load(k, "")
	case "preview":
		if h.editor != nil {
			h.editor.preview()
		}
		return nil
	case "selection":
		var ids []string
		if err := json.Unmarshal([]byte(v), &ids); err != nil {
			return err
		}
		if h.editor.inTime() {
			h.editor.selectObjects(ids)
			h.editor.publishTime()
			return nil
		}
		h.selection = ids
		if h.editor != nil {
			h.editor.selectObjects(ids)
		}
		h.shell.Model.Set(h.model())
		return nil
	case "select":
		if h.editor.inTime() {
			h.editor.selectObjects([]string{v})
			h.editor.publishTime()
			return nil
		}
		h.selection = []string{v}
		h.refresh()
		return nil
	case "ortho":
		h.ortho = !h.ortho
		h.refresh()
		return nil
	case "scope":
		if h.index == 0 && v != "global" {
			return errors.New(t("needStep"))
		}
		h.scope = v
		h.refresh()
		return nil
	case "seek":
		i, e := strconv.Atoi(v)
		if e != nil {
			return e
		}
		if i < 0 || i > len(h.local(h.doc.Read()).Steps) {
			return errors.New("NOT_FOUND")
		}
		h.index = i
		if i == 0 {
			h.scope = "global"
		} else if h.scope == "global" {
			h.scope = "from-step"
		}
		h.refresh()
		return nil
	}
	if h.readonly && k != "copy" {
		return errors.New(t("readonly"))
	}
	root := h.doc.Read()
	if k == "delStep" && h.index > 0 && root.Book != nil && h.editor != nil && h.editor.seq != nil && h.editor.cv != nil {
		h.editor.seq.stepCommand(k)
		return nil
	}
	r := h.local(root)
	switch k {
	case "undo", "redo":
		changed, err := h.doc.ManualHistory(k == "redo")
		if err != nil {
			return err
		}
		if changed && h.editor != nil {
			h.editor.restorePosition(h.doc.HistoryStamp())
		}
		h.refresh()
		return nil
	case "save", "saveAs":
		return h.requestSave(k == "saveAs")
	case "copy":
		return h.copyObjects(root)
	case "duplicate", "paste":
		return h.pasteObjects(root, k == "duplicate", v)
	}
	if h.editor != nil && h.editor.seq != nil {
		if ok, err := h.editor.seq.input(k, v); ok {
			return err
		}
	}
	i, ids := h.index, h.selection
	if k == "copyStyle" {
		if len(ids) != 1 {
			return errors.New(t("copyOne"))
		}
		o := h.editorState(r).Elements[ids[0]]
		if o["type"] == "group" {
			return errors.New(t("copyOne"))
		}
		h.format = collectFormat(o)
		if h.editor != nil {
			h.editor.notify(h.prefs.T("paintReady"))
		}
		return nil
	}
	if (k == "pasteStyle" || k == "lockObject") && len(ids) == 0 {
		return errors.New(t("needSelection"))
	}
	if k == "pasteStyle" && len(h.format) == 0 {
		return errors.New(t("usePainter"))
	}
	cut := k == "cut"
	if cut {
		k = "delete"
	}
	if k == "delete" && h.scope != "step-only" {
		ids = removalIDs(r.At(i).S, ids)
	}
	if k == "ungroup" && (len(ids) != 1 || r.At(i).S.Elements[ids[0]]["type"] != "group") {
		return errors.New(t("NOT_A_GROUP"))
	}
	if k == "delete" || k == "group" || k == "ungroup" || k == "effect" || strings.HasPrefix(k, "prop.") || strings.HasPrefix(k, "style.") {
		if k == "delete" && (h.scope == "global" || i == 0) && slices.ContainsFunc(ids, func(key string) bool { return r.At(i).S.Elements[key]["x-plane"] == true }) {
			return h.author("spacePlanes", nil)
		}
		if slices.ContainsFunc(ids, func(key string) bool { return r.At(i).S.Elements[key]["x-locked"] == true }) {
			return errors.New(t("unlockFirst"))
		}
	}
	if cut {
		if err := h.copyObjects(root); err != nil {
			return err
		}
	}
	if k == "unlinkDelete" {
		var req struct {
			Revision uint64
			Scene    string
			IDs      []string
		}
		if json.Unmarshal([]byte(v), &req) != nil || req.Revision != r.Revision || req.Scene != h.sceneID || !slices.Equal(req.IDs, ids) {
			return errors.New("CONFLICT")
		}
		ids = removalIDs(r.At(i).S, ids)
		_, err := h.doc.Change(req.Revision, false, func(d O, _ *store.Plan) error {
			for _, id := range ids {
				if err := store.DetachReferences(d, h.sceneID, id); err != nil {
					return err
				}
			}
			return store.EditLocal(d, "", h.sceneID, func(local O) error {
				store.Edit{Doc: local, Scope: "global", IDs: ids}.Delete()
				return nil
			})
		})
		if err == nil {
			h.selection = nil
			h.refresh()
		}
		return err
	}
	scene := h.editorState(r)
	next, sel, scope := i, ids, h.scope
	change := h.changeScene
	if k == "patch" {
		change = h.doc.ChangeProperties
	}
	_, err := change(r.Revision, h.sceneID, func(d O, plan *store.Plan) error {
		ed := store.Edit{Doc: d, Plan: plan, I: i, Scope: scope, IDs: ids}
		timed := i > 0 && h.editor.inTime()
		apply := func(id string, patch O) error {
			if e := h.editor; e != nil && e.cv != nil && e.cv.Revision == r.Revision && e.cv.Navigator.Scene == h.sceneID && e.cv.Index == i {
				if reason := e.controlledPatch(id, patch); reason != "" {
					return errors.New(t(reason))
				}
			}
			if timed {
				e := h.editor
				if e.cv.Revision != r.Revision || e.cv.Index != i || e.cv.Plan.ID(i) != plan.ID(i) || e.cv.Navigator.Scene != h.sceneID {
					return outputProblem("CONFLICT")
				}
				return e.writeMoment(ed, id, patch)
			}
			if id == "" {
				ed.Camera(patch)
				return nil
			}
			return ed.Patch(id, patch, false)
		}
		steps := store.List(d["steps"])
		meta := store.Obj(d["meta"])
		w, height := store.Viewport(d)
		if scope == "step-only" && slices.Contains([]string{"group", "ungroup", "shape", "text", "edge"}, k) {
			return errors.New(t("tempCreate"))
		}
		switch k {
		case "lockObject":
			lock := slices.ContainsFunc(ids, func(key string) bool { return scene.Elements[key]["x-locked"] != true })
			for _, id := range ids {
				o := store.Definition(d, id)
				if o == nil {
					return errors.New(t("needSelection"))
				}
				if lock {
					o["locked"] = true
				} else {
					delete(o, "locked")
					delete(o, "x-locked")
				}
			}
		case "pasteStyle":
			for _, id := range ids {
				o := scene.Elements[id]
				if o["type"] == "group" || o["x-locked"] == true {
					continue
				}
				look := paintStyle(h.format, o)
				if len(look) == 0 {
					continue
				}
				patch := O{"style": look}
				h.reflowText(id, patch)
				if e := apply(id, patch); e != nil {
					return e
				}
			}
		case "title":
			meta["title"] = v
		case "stepTitle":
			if i > 0 {
				ed.Step()["title"] = v
			}
		case "add":
			next = i + 1
			scope = "from-step"
			d["steps"] = slices.Insert(steps, i, any(O{"id": store.Unique("step"), "title": t("step") + " " + strconv.Itoa(next), "ops": []any{}}))
		case "delStep":
			if i > 0 {
				d["steps"] = slices.Delete(steps, i-1, i)
				next = i - 1
				if next == 0 {
					scope = "global"
				}
			}
		case "reorder":
			var a, b int
			if _, e := fmt.Sscanf(v, "%d,%d", &a, &b); e != nil || a < 1 || b < 1 || a > len(steps) || b > len(steps) {
				return errors.New(t("invalid"))
			}
			move := steps[a-1]
			steps = slices.Delete(steps, a-1, a)
			d["steps"] = slices.Insert(steps, b-1, move)
			next = b
		case "text", "shape", "edge":
			id := store.Unique(k)
			o := O{"id": id, "type": k}
			if k == "edge" {
				if len(ids) != 2 {
					return errors.New(t("pair"))
				}
				o["from"] = ids[0]
				o["to"] = ids[1]
				o["style"] = O{"color": "#385CDD", "strokeWidth": 3}
			} else {
				offset := float64((len(scene.Elements) % 6) * 14)
				o["x"] = w/2 - 120 + offset
				o["y"] = height/2 - 60 + offset
				o["w"] = 240.
				o["h"] = 90.
				if root.Book != nil {
					o["role"] = "Body"
				} else {
					o["style"] = O{"color": "#17284D", "fontSize": 32, "fontFamily": "Segoe UI"}
					if k == "shape" {
						store.Obj(o["style"])["bg"] = "#D7E4FF"
					}
				}
				if k == "text" {
					o["content"] = t("text")
				} else {
					o["shape"] = "rect"
					o["text"] = t("shape")
				}
			}
			ed.Add(o)
			sel = []string{id}
		case "group", "ungroup":
			var e error
			sel, e = ed.Group(k == "ungroup")
			return e
		case "delete":
			ed.Delete()
			sel = nil
		case "effect":
			if i == 0 {
				return errors.New(t("needStep"))
			}
			if ed.Scope == "global" {
				ed.Scope = "from-step"
				scope = ed.Scope
			}
			ed.Effect(v)
		case "patch":
			var data struct {
				Revision uint64
				Patches  map[string]O
				Offsets  map[string]O
			}
			if e := json.Unmarshal([]byte(v), &data); e != nil {
				return e
			}
			if data.Revision != r.Revision {
				return errors.New("CONFLICT")
			}
			for id, delta := range data.Offsets {
				rel := store.Find(d, "relations", id)
				if rel == nil || rel["disabled"] == true || scene.Elements[store.Str(rel["targetId"])]["x-locked"] == true {
					return errors.New(t("invalid"))
				}
				for axis, val := range delta {
					if axis != "dx" && axis != "dy" {
						return errors.New(t("invalid"))
					}
					store.Ensure(rel, "params")[axis] = val
				}
			}
			for id, patch := range data.Patches {
				if scene.Elements[id]["x-locked"] == true {
					return errors.New(t("unlockFirst"))
				}
				for key := range patch {
					if !store.DirectEditable(scene.Elements[id], key) {
						return errors.New(t("invalid"))
					}
				}
				h.reflowText(id, patch)
				if e := apply(id, patch); e != nil {
					return e
				}
			}
		case "layerVisibility":
			if o := scene.Elements[v]; o != nil {
				return apply(v, O{"visible": o["visible"] == false})
			}
			return errors.New(t("invalid"))
		case "visible", "lockedLayout":
			// A mixed selection should converge on one state, never invert each
			// object's value independently.
			on := false
			for _, id := range ids {
				if k == "lockedLayout" {
					on = on || store.Obj(scene.Elements[id]["meta"])[k] != true
				} else {
					on = on || scene.Elements[id][k] == false
				}
			}
			for _, id := range ids {
				if k == "lockedLayout" {
					o := store.Ensure(store.Definition(d, id), "meta")
					o[k] = on
				} else if err := apply(id, O{k: on}); err != nil {
					return err
				}
			}
		default:
			a, key, _ := strings.Cut(k, ".")
			switch a {
			case "note":
				n := plan.Index(key)
				if n > 0 && n <= len(steps) {
					store.Obj(steps[n-1])["note"] = v
				}
			case "op":
				pos, field, _ := strings.Cut(key, ".")
				n, _ := strconv.Atoi(pos)
				return ed.EditOp(n, field, v)
			case "prop", "style", "camera", "viewport":
				var val any = v
				if store.Geometric(key) || key == "opacity" || key == "fontSize" || key == "fontWeight" || a == "camera" || a == "viewport" || key == "curve" {
					f, e := strconv.ParseFloat(v, 64)
					if e != nil || math.IsNaN(f) || math.IsInf(f, 0) || key == "fontSize" && f <= 0 {
						return errors.New(t("invalid"))
					}
					val = f
				}
				if a == "viewport" {
					vp := store.Ensure(meta, "viewport")
					vp["width"] = w
					vp["height"] = height
					if key == "w" {
						vp["width"] = val
					} else {
						vp["height"] = val
					}
					return nil
				}
				if a == "camera" {
					return apply("", O{key: val})
				}
				for _, id := range ids {
					patch := O{key: val}
					if a == "style" {
						if val == "" {
							patch[key] = nil
						}
						patch = O{"style": patch}
						if timed {
							ed.FormatTextAt(id, key, patch, scene.Elements[id])
						} else {
							ed.FormatText(id, key, patch)
						}
					}
					h.reflowText(id, patch)
					if e := apply(id, patch); e != nil {
						return e
					}
				}
			default:
				return fmt.Errorf("%s (%s)", t("invalid"), k)
			}
		}
		return nil
	})
	if k == "delete" && err != nil && strings.HasPrefix(err.Error(), "DANGLING_REFERENCE /scenes/referenceKey") {
		return h.author("unlink", nil)
	}
	if err == nil {
		h.index = next
		h.selection = sel
		h.scope = scope
	}
	h.refresh()
	return err
}
