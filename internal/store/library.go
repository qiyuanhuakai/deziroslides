package store

import (
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

// Review is shared by the dialog, the CLI and MCP. It contains counts,
// document-local identifiers, and decision points, never actual media bytes.
type Review struct {
	Kind             string         `json:"kind"`
	Entry            O              `json:"entryPoint"`
	Counts           map[string]int `json:"counts"`
	Text             []string       `json:"text,omitempty"`
	Files            []string       `json:"files,omitempty"`
	Fonts            []string       `json:"fonts,omitempty"`
	Data             []string       `json:"data,omitempty"`
	Issues           []Problem      `json:"issues,omitempty"`
	Conflicts        []string       `json:"conflicts,omitempty"`
	RequiresTimeline bool           `json:"requiresTimeline"`
	Scale            float64        `json:"scale"`
}
type Bundle struct {
	Doc    O
	File   dzs.Package
	Review Review
}

func IsPrivate(o O) bool { return o["private"] == true || o["x-private"] == true }
func collectReview(d O, file dzs.Package) Review {
	r := Review{Kind: file.Kind, Entry: file.Entry, Counts: map[string]int{}, Scale: 1}
	for _, key := range collections {
		r.Counts[key] = len(List(d[key]))
	}
	for _, item := range List(d["assets"]) {
		a := Obj(item)
		name := Str(a["filename"])
		if name == "" {
			name = Str(a["id"])
		}
		if strings.HasPrefix(Str(a["mediaType"]), "font/") {
			r.Fonts = append(r.Fonts, Str(a["family"]))
		} else {
			r.Files = append(r.Files, name)
		}
	}
	for _, item := range List(d["datasets"]) {
		a := Obj(item)
		r.Data = append(r.Data, Str(a["id"]))
	}
	var walk func(any)
	seenText := map[string]bool{}
	walk = func(v any) {
		switch val := v.(type) {
		case O:
			for _, k := range slices.Sorted(maps.Keys(val)) {
				x := val[k]
				if slices.Contains([]string{"content", "text", "title", "description", "alt", "caption", "footer", "header", "source", "label", "backContent"}, k) {
					if text := strings.TrimSpace(Str(x)); text != "" && !seenText[text] {
						r.Text = append(r.Text, text)
						seenText[text] = true
					}
				}
				walk(x)
			}
		case []any:
			for _, it := range val {
				walk(it)
			}
		}
	}
	walk(d)
	r.RequiresTimeline = requiresTimeline(d)
	return r
}

func requiresTimeline(d O) bool {
	scenes := List(d["scenes"])
	if len(scenes) > 1 {
		return true
	}
	for _, v := range scenes {
		s := Obj(v)
		if len(List(s["steps"])) > 0 || len(Obj(Obj(s["base"])["camera"])) > 0 || len(List(s["views"])) > 0 || len(List(s["planes"])) > 0 || len(List(s["layers"])) > 0 || len(List(s["stages"])) > 0 || len(List(s["events"])) > 0 || len(List(s["bindings"])) > 0 || len(List(s["diagrams"])) > 0 || len(List(s["simulations"])) > 0 || len(List(s["composites"])) > 0 || len(List(s["generators"])) > 0 || len(List(s["containers"])) > 0 {
			return true
		}
	}
	return false
}

// InlineComponent reports whether insert can flatten the selection without
// discarding its own timeline. This is a structural test, not a content scan.
func (p *Project) InlineComponent() bool {
	return p != nil && p.Origin.Container.Entry["mode"] == "component" && !requiresTimeline(p.Doc)
}

func finishBundle(d O, file dzs.Package, issues []Problem) (*Bundle, error) {
	rev := collectReview(d, file)
	rev.Issues = issues
	if len(issues) == 0 {
		p, e := Compile(d)
		if e == nil {
			e = ValidateReferences(p)
		}
		if e != nil {
			rev.Issues = append(rev.Issues, *FileError(e))
		}
	}
	return &Bundle{d, file, rev}, nil
}
func (b *Bundle) Ready() error {
	if len(b.Review.Issues) > 0 {
		p := b.Review.Issues[0]
		return issue("MISSING_DEPENDENCY", p.Path, p.IDs...)
	}
	return nil
}
func stripShared(v any, template bool) any {
	switch x := v.(type) {
	case O:
		o := O{}
		for k, y := range x {
			if fields := Obj(y); fields != nil && (k == "values" || k == "itemOpacity" || k == "colors") {
				// Keys are authors' column or item IDs, even when named
				// "note" or "author". Only filter the values themselves.
				out := O{}
				for id, value := range fields {
					if dzs.LocalPath(Str(value)) || template && IsPrivate(Obj(value)) {
						continue
					}
					out[id] = stripShared(value, template)
				}
				o[k] = out
				continue
			}
			key := strings.ToLower(strings.TrimPrefix(k, "x-"))
			switch key {
			case "path":
				// Motion paths carry authored coordinates. Never copy local
				// filenames or arbitrary path-like extension payloads.
				if k != "path" || List(y) == nil || slices.ContainsFunc(List(y), func(v any) bool {
					p := Obj(v)
					return !Has(p, "x") || !Has(p, "y")
				}) {
					continue
				}
			case "visualintent", "origins", "recordings", "prompts", "brief", "history", "absolutepath", "filepath", "localpath", "recent", "undo", "redo", "sourcepath", "cache", "authorpath", "username", "comments", "comment", "revision":
				continue
			}
			if template && (key == "note" || key == "notes" || key == "author") {
				continue
			}
			if s, ok := y.(string); ok && dzs.LocalPath(s) {
				continue
			}
			if a := Obj(y); a != nil && template && IsPrivate(a) {
				continue
			}
			o[k] = stripShared(y, template)
		}
		return o
	case []any:
		out := []any{}
		for _, y := range x {
			if s, ok := y.(string); ok && dzs.LocalPath(s) {
				continue
			}
			if template && IsPrivate(Obj(y)) {
				continue
			}
			out = append(out, stripShared(y, template))
		}
		return out
	}
	return v
}
func (p *Plan) PublicPage(page Page) bool {
	return !page.Hidden() && !IsPrivate(page.Slide) && !IsPrivate(page.Section) && !IsPrivate(p.Book.Get("scenes", page.SceneID()))
}
func copyDesignDependencies(p *Plan, d O, problems *[]Problem) {
	var take func(string, string)
	take = func(k, id string) {
		if id == "" || Find(d, k, id) != nil || k == "layouts" && slices.Contains(Layouts, id) {
			return
		}
		it := p.Book.Get(k, id)
		if it == nil && k == "variables" {
			return
		}
		if it == nil || IsPrivate(it) {
			*problems = append(*problems, Problem{Code: "MISSING_DEPENDENCY", Path: "/" + k, IDs: []string{id}})
			return
		}
		row := Copy(it)
		d[k] = append(List(d[k]), row)
		walkFields(row, func(v O, key, kind string) {
			take(kind, Str(v[key]))
			for _, item := range List(v[key]) {
				take(kind, Str(item))
			}
		})
	}
	walkFields(d, func(o O, key, k string) {
		take(k, Str(o[key]))
		for _, v := range List(o[key]) {
			take(k, Str(v))
		}
	})
	for _, v := range List(p.Doc["assets"]) {
		a := Obj(v)
		if strings.HasPrefix(Str(a["mediaType"]), "font/") && needsFont(d, Str(a["family"])) {
			take("assets", Str(a["id"]))
		}
	}
}
func MakeTemplate(p *Plan, examples bool, lang string) (*Bundle, error) {
	if p.Book == nil {
		return nil, issue("INVALID_SCHEMA", "/slides")
	}
	d := NewPresentation()
	first := Obj(List(d["slides"])[0])
	start := Str(first["id"])
	first["title"] = ""
	meta := Obj(d["meta"])
	for _, k := range []string{"viewport", "fps", "masterId", "themeId", "x-defaultFont", "motionStyle"} {
		if v, ok := Obj(p.Doc["meta"])[k]; ok {
			meta[k] = clone(v)
		}
	}
	for _, k := range []string{"themes", "layouts", "masters"} {
		if Has(p.Doc, k) {
			d[k] = stripShared(p.Doc[k], true)
		} else {
			delete(d, k)
		}
	}
	if Find(d, "themes", Str(meta["themeId"])) == nil && meta["themeId"] == "academic" && !Has(Obj(p.Doc["meta"]), "themeId") {
		delete(meta, "themeId")
	}
	var ids []any
	layout := ""
	for _, page := range p.Book.Pages {
		if !p.PublicPage(page) {
			continue
		}
		if len(ids) == 0 {
			for _, k := range []string{"masterId", "themeId", "background"} {
				if v, ok := page.Slide[k]; ok {
					first[k] = v
				}
			}
			layout = Str(page.Slide["layoutId"])
		}
		ids = append(ids, page.ID())
	}
	var issues []Problem
	if layout != "" {
		if e := ApplyLayout(d, start, layout, lang); e != nil {
			issues = append(issues, *FileError(e))
		}
	}
	file := dzs.New(dzs.Template)
	idsOut := []any{}
	if examples && len(ids) > 0 {
		clip, e := CopyPages(p, ids)
		if e != nil {
			return nil, e
		}
		for _, k := range []string{"externalLinks", "externalLabels"} {
			for _, v := range List(clip[k]) {
				issues = append(issues, Problem{Code: "MISSING_DEPENDENCY", Path: "/" + k, IDs: []string{Str(Obj(v)["id"])}})
			}
			delete(clip, k)
		}
		for _, v := range List(clip["scenes"]) {
			sc := Obj(v)
			sid := Str(sc["id"])
			page := p.Book.Roots[sid]
			if IsPrivate(sc) || page != nil && !slices.Contains(ids, page["id"]) {
				issues = append(issues, Problem{Code: "PRIVATE_SCENE", Path: "/scenes", IDs: []string{sid}})
			} else if e := p.Book.checkPublic(sid); e != nil {
				issues = append(issues, *FileError(e))
			}
			for _, evt := range List(sc["events"]) {
				for _, op := range List(Obj(evt)["actions"]) {
					if id := Str(Obj(op)["slideId"]); id != "" && !slices.Contains(ids, any(id)) {
						issues = append(issues, Problem{Code: "MISSING_DEPENDENCY", Path: "/slideId", IDs: []string{sid, id}})
					}
				}
			}
		}
		if len(issues) == 0 {
			clip = Obj(stripShared(clip, true))
			if _, e = PastePages(d, clip, start); e != nil {
				return nil, e
			}
			idsOut = append(idsOut, List(Obj(List(d["sections"])[0])["slideIds"])[1:]...)
		}
	}
	copyDesignDependencies(p, d, &issues)
	d = Obj(stripShared(d, true))
	file.Entry = O{"slideId": start, "exampleSlideIds": idsOut}
	return finishBundle(d, file, issues)
}

type Selection struct {
	SceneID string            `json:"scene_id"`
	SlideID string            `json:"slide_id"`
	IDs     []string          `json:"element_ids"`
	Step    int               `json:"step_index"`
	Resolve string            `json:"resolve"`
	Rebind  map[string]string `json:"rebind"`
}

func usedBy(root any, fn func(O)) {
	switch x := root.(type) {
	case O:
		fn(x)
		for _, v := range x {
			usedBy(v, fn)
		}
	case []any:
		for _, v := range x {
			usedBy(v, fn)
		}
	}
}
func dependencyIssue(path string, ids ...string) Problem {
	return Problem{Code: "MISSING_DEPENDENCY", Path: path, IDs: ids}
}

// Promote a supplementary scene into a one-page logical view solely for
// dependency collection. The caller's book stays immutable.
func sceneClip(p *Plan, sid string, sc O) (O, error) {
	b := *p.Book
	source := b.Roots[sid]
	if source == nil {
		source = O{"id": "page", "sceneId": sid, "title": Str(sc["title"])}
	}
	b.Pages = []Page{{source, O{}, 1}}
	b.Collections = maps.Clone(b.Collections)
	b.Collections["slides"] = map[string]O{Str(source["id"]): source}
	b.Collections["scenes"] = maps.Clone(b.Collections["scenes"])
	b.Collections["scenes"][sid] = sc
	doc := maps.Clone(p.Doc)
	if Has(doc, "links") {
		doc["links"] = slices.DeleteFunc(slices.Clone(List(doc["links"])), func(x any) bool {
			for _, raw := range linkPoints(Obj(x)) {
				pt := Obj(raw)
				if pt["sceneId"] == sid && Definition(sc, Str(pt["elementId"])) != nil {
					return false
				}
			}
			// Multi-view endpoints can live entirely inside child scenes.
			return len(List(sc["views"])) == 0
		})
	}
	return CopyPages(&Plan{Book: &b, Doc: doc}, []any{source["id"]})
}
func Extract(p *Plan, opt Selection) (*Bundle, error) {
	if p.Book == nil {
		return nil, issue("INVALID_SCHEMA", "/scenes")
	}
	sid := opt.SceneID
	if sid == "" {
		sid = SlideScene(p.Doc, opt.SlideID)
		if sid == "" && opt.SlideID != "" {
			return nil, issue("NOT_FOUND", "/slide_id", opt.SlideID)
		}
	}
	local, e := p.Local("", sid)
	if e != nil {
		return nil, e
	}
	if sid == "" {
		sid = p.Book.Pages[0].SceneID()
	}
	root := Copy(p.Book.Get("scenes", sid))
	mode := "scene"
	anchor := O{"x": 0, "y": 0}
	var issues []Problem
	if len(opt.IDs) > 0 {
		mode = "component"
		root, anchor, issues, e = component(p, sid, local, opt)
		if e != nil {
			return nil, e
		}
	}
	clip, e := sceneClip(p, sid, root)
	if e != nil {
		return nil, e
	}
	page := Obj(List(clip["slides"])[0])
	file := dzs.New(dzs.Scene)
	file.Entry = O{"sceneId": sid, "mode": mode, "anchor": anchor}
	d := O{"schemaVersion": PresentationVersion, "meta": O{"title": Str(page["title"])}, "sections": []any{O{"id": "section", "slideIds": []any{page["id"]}}}}
	for _, k := range []string{"viewport", "fps", "x-defaultFont"} {
		if v, ok := Obj(p.Doc["meta"])[k]; ok {
			Obj(d["meta"])[k] = clone(v)
		}
	}
	if mode == "component" {
		page["hideMaster"] = true
		delete(page, "layoutId")
		delete(page, "masterId")
		delete(page, "note")
		delete(page, "unplaced")
		delete(page, "transition")
		delete(clip, "masters")
		delete(clip, "layouts")
		if size := Obj(root["x-componentSize"]); size != nil {
			Obj(d["meta"])["viewport"] = size
			delete(Find(clip, "scenes", sid), "x-componentSize")
		}
	}
	for _, k := range []string{"externalLinks", "externalLabels"} {
		if opt.Resolve != "detach" {
			for _, v := range List(clip[k]) {
				info := Obj(v)
				issues = append(issues, dependencyIssue("/"+k, Str(info["id"]), Str(info["scene"]), Str(info["object"])))
			}
		} else if k == "externalLabels" {
			for _, v := range List(clip[k]) {
				info := Obj(v)
				el := Definition(Find(clip, "scenes", Str(info["scene"])), Str(info["object"]))
				if el != nil {
					el["type"] = "text"
					el["content"] = info["text"]
					delete(el, "referenceKey")
				}
			}
		}
		delete(clip, k)
	}
	for _, v := range List(clip["scenes"]) {
		scene := Obj(v)
		if style := motionCascade(Obj(p.Doc["meta"]), scene); len(style) > 0 {
			scene["motionStyle"] = Copy(style)
		}
		for _, ev := range List(scene["events"]) {
			event := Obj(ev)
			var actions []any
			for _, a := range List(event["actions"]) {
				act := Obj(a)
				id := Str(act["slideId"])
				if act["type"] == "jump" && id != page["id"] {
					if opt.Resolve == "detach" {
						continue
					}
					if opt.Rebind[id] == Str(page["id"]) {
						act["slideId"] = page["id"]
					} else {
						issues = append(issues, dependencyIssue("/events", Str(scene["id"]), Str(event["id"]), id))
					}
				}
				actions = append(actions, a)
			}
			event["actions"] = actions
		}
		if Has(scene, "events") {
			scene["events"] = slices.DeleteFunc(List(scene["events"]), func(v any) bool { return len(List(Obj(v)["actions"])) == 0 })
		}
	}
	maps.Copy(d, clip)
	// Eliminate assets of unrelated objects which shared the original page.
	if mode == "component" {
		for _, k := range []string{"assets", "datasets", "references"} {
			delete(d, k)
		}
		copyDesignDependencies(p, d, &issues)
		copyParameters(p, d)
	}
	return finishBundle(Obj(stripShared(d, false)), file, issues)
}

func ReviewImport(p *Plan, source *Project) Review {
	r := collectReview(source.Doc, source.Origin.Container)
	w, h := Viewport(p.Doc)
	u, v := Viewport(source.Doc)
	r.Scale = min(w/u, h/v)
	for _, key := range []string{"themes", "masters", "layouts", "datasets", "variables", "components", "entities"} {
		for _, item := range List(source.Doc[key]) {
			id := Str(Obj(item)["id"])
			if x := Find(p.Doc, key, id); x != nil && !reflect.DeepEqual(x, item) {
				r.Conflicts = append(r.Conflicts, fmt.Sprint(key, "/", id))
			}
		}
	}
	if source.Origin.Kind() != dzs.Scene {
		r.Issues = append(r.Issues, Problem{Code: "KIND_MISMATCH", Path: "/kind"})
	}
	return r
}
