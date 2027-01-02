package store

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
)

const PresentationVersion = "2.0.0"

// Migrate wraps an existing single scene without touching the file or
// rewriting any element, operation or step IDs. Newer contracts fail closed.
func Migrate(doc O) (O, error) {
	if err := Validate(doc); err != nil {
		return nil, err
	}
	if doc["schemaVersion"] == PresentationVersion {
		return doc, nil
	}
	return wrapScene(Copy(doc)), nil
}

// wrapScene takes ownership of a fresh blank scene or a validated copy.
// The returned presentation still enters the normal v2 compiler.
func wrapScene(d O) O {
	d["schemaVersion"] = PresentationVersion
	d["sections"] = []any{O{"id": "sec1", "title": "", "slideIds": []any{"p1"}}}
	d["slides"] = []any{O{"id": "p1", "title": Str(Obj(d["meta"])["title"]), "sceneId": "s1"}}
	d["scenes"] = []any{O{"id": "s1", "base": d["base"], "steps": d["steps"]}}
	delete(d, "base")
	delete(d, "steps")
	return d
}

func NewPresentation() O {
	d := wrapScene(Blank())
	d["themes"] = []any{Theme("academic")}
	Obj(d["meta"])["themeId"] = "academic"
	// Let the platform choose fonts for the writing system, including
	// labels on charts and tables without an explicit paragraph role.
	Obj(d["meta"])["x-defaultFont"] = "system-ui"
	return d
}

// Book indexes the original, immutable v2 presentation. Each scene has a
// separate v1-compatible compiled plan; equal local IDs never alias.
type Book struct {
	Semantics   *SemanticIndex
	Collections map[string]map[string]O
	Pages       []Page
	Scenes      map[string]*Plan
	Roots       map[string]O
	Warnings    []Problem
	numbers     numbering
	reverse     backrefs
	projections map[string][]semanticLink
}
type Page struct {
	Slide, Section O
	Number         int
}

func (p Page) ID() string      { return Str(p.Slide["id"]) }
func (p Page) SceneID() string { return Str(p.Slide["sceneId"]) }
func (p Page) Hidden() bool    { return p.Slide["hidden"] == true || p.Section["hidden"] == true }
func (p Page) Title() string   { return Str(p.Slide["title"]) }
func (b *Book) Page(id string) (Page, bool) {
	for _, page := range b.Pages {
		if page.ID() == id {
			return page, true
		}
	}
	return Page{}, false
}
func (b *Book) Get(collection, id string) O { return b.Collections[collection][id] }
func Find(d O, collection, id string) O {
	for _, v := range List(d[collection]) {
		if Obj(v)["id"] == id {
			return Obj(v)
		}
	}
	return nil
}

var collections = strings.Fields("sections slides scenes themes masters layouts assets datasets references routes variables links entities components outline")

func indexCollection(data []any, path string) (map[string]O, error) {
	m := make(map[string]O, len(data))
	for i, item := range data {
		o := Obj(item)
		id := Str(o["id"])
		if id == "" {
			return nil, issue("INVALID_ID", fmt.Sprintf("%s/%d/id", path, i))
		}
		if m[id] != nil {
			return nil, issue("DUPLICATE_ID", fmt.Sprintf("%s/%d/id", path, i), id)
		}
		m[id] = o
	}
	return m, nil
}

type semanticLink struct{ from, to string }
type projectionEffects struct {
	links    []semanticLink
	external bool
}

// A local projection reads its own scene and the shared document records.
// Even a single scene edit can renumber figures or citations in other scenes.
// Compare those indexes and all header records before considering reuse.
// Cross-scene panel lookups and warnings always take the regular code path.
func (b *Book) canReuseProjections(d O, old *Plan) bool {
	if old == nil || old.Book == nil || old.Book.projections == nil {
		return false
	}
	n, prev := b.numbers, old.Book.numbers
	if !maps.Equal(n.objects, prev.objects) || !maps.Equal(n.citations, prev.citations) || !slices.Equal(n.cited, prev.cited) {
		return false
	}
	for k, v := range d {
		if k != "scenes" && k != "origins" && (!Has(old.Doc, k) || !sameJSON(v, old.Doc[k])) {
			return false
		}
	}
	for k := range old.Doc {
		if k != "scenes" && k != "origins" && !Has(d, k) {
			return false
		}
	}
	return true
}

func compileBook(d O, old *Plan) (*Plan, error) {
	b := &Book{Collections: map[string]map[string]O{}, Scenes: map[string]*Plan{}, Roots: map[string]O{}}
	for _, kind := range collections {
		index, err := indexCollection(List(d[kind]), "/"+kind)
		if err != nil {
			return nil, err
		}
		b.Collections[kind] = index
	}
	if err := b.indexRecordings(d); err != nil {
		return nil, err
	}
	if err := b.indexSemantics(d); err != nil {
		return nil, err
	}
	if err := b.checkSpace(d); err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for si, v := range List(d["sections"]) {
		section := Obj(v)
		for i, x := range List(section["slideIds"]) {
			id := Str(x)
			slide := b.Get("slides", id)
			path := fmt.Sprintf("/sections/%d/slideIds/%d", si, i)
			if slide == nil {
				return nil, issue("DANGLING_SLIDE", path, id)
			}
			if seen[id] {
				return nil, issue("DUPLICATE_MEMBERSHIP", path, id)
			}
			seen[id] = true
			b.Pages = append(b.Pages, Page{slide, section, len(b.Pages) + 1})
		}
	}
	for i, x := range List(d["slides"]) {
		o := Obj(x)
		id, sid := Str(o["id"]), Str(o["sceneId"])
		path := "/slides/" + strconv.Itoa(i)
		if !seen[id] {
			return nil, issue("UNASSIGNED_SLIDE", path, id)
		}
		if b.Get("scenes", sid) == nil {
			return nil, issue("DANGLING_SCENE", path+"/sceneId", id, sid)
		}
		if prior := b.Roots[sid]; prior != nil {
			return nil, issue("SHARED_ROOT", path+"/sceneId", Str(prior["id"]), id, sid)
		}
		b.Roots[sid] = o
	}
	for i, r := range List(d["routes"]) {
		for j, id := range List(Obj(r)["slideIds"]) {
			if !seen[Str(id)] {
				return nil, issue("DANGLING_SLIDE", fmt.Sprintf("/routes/%d/slideIds/%d", i, j), Str(id))
			}
		}
	}
	if err := b.validateResources(d, old); err != nil {
		return nil, err
	}
	if err := b.indexReferences(d); err != nil {
		return nil, err
	}
	reuse := b.canReuseProjections(d, old)
	b.projections = make(map[string][]semanticLink)
	for i, x := range List(d["scenes"]) {
		scene := Obj(x)
		id := Str(scene["id"])
		path := "/scenes/" + strconv.Itoa(i)
		var previous *Plan
		if old != nil && old.Book != nil {
			previous = old.Book.Scenes[id]
		}
		if reuse && previous != nil && sameMap(old.Book.Get("scenes", id), scene) {
			if links, ok := old.Book.projections[id]; ok {
				for _, edge := range links {
					b.Semantics.link(edge.from, edge.to)
				}
				b.projections[id] = links
				b.Scenes[id] = previous
				continue
			}
		}
		before := len(b.Warnings)
		var effects projectionEffects
		b.Semantics.recording = &effects
		flat, err := b.project(d, scene, path)
		b.Semantics.recording = nil
		if err != nil {
			return nil, err
		}
		if !effects.external && len(b.Warnings) == before {
			b.projections[id] = effects.links
		}
		if previous != nil && sameJSON(flat, previous.Doc) {
			b.Scenes[id] = previous
			continue
		}
		local, err := compileProjection(flat, previous)
		if err != nil {
			if p, ok := err.(*Problem); ok {
				p.Path = path + p.Path
				p.IDs = append(p.IDs, id)
			}
			return nil, err
		}
		b.Scenes[id] = local
	}
	var prior *Book
	if old != nil {
		prior = old.Book
	}
	if err := b.validateInteractions(d, prior); err != nil {
		return nil, err
	}
	for _, r := range List(d["routes"]) {
		if err := b.validateStops(Obj(r)); err != nil {
			return nil, err
		}
	}
	b.reverse = dependencyGraph(d, prior)
	p := &Plan{Doc: d, Book: b}
	route, err := p.Route("", false)
	// Hidden pages remain editable even if nothing is currently presentable.
	if err != nil {
		return p, nil
	}
	return route, nil
}

// Local resolves a read or edit target. Multi-page edits must be explicit.
func (p *Plan) Local(slide, scene string) (*Plan, error) {
	if p.Book == nil {
		if slide != "" || scene != "" {
			return nil, issue("NOT_FOUND", "/scene_id", slide, scene)
		}
		return p, nil
	}
	b := p.Book
	if slide != "" {
		page, ok := b.Page(slide)
		if !ok {
			return nil, issue("NOT_FOUND", "/slide_id", slide)
		}
		if scene != "" && scene != page.SceneID() {
			return nil, issue("AMBIGUOUS_TARGET", "/scene_id", slide, scene)
		}
		scene = page.SceneID()
	}
	if scene == "" {
		if len(b.Pages) != 1 {
			return nil, issue("AMBIGUOUS_TARGET", "/slide_id")
		}
		scene = b.Pages[0].SceneID()
	}
	local := b.Scenes[scene]
	if local == nil {
		return nil, issue("NOT_FOUND", "/scene_id", scene)
	}
	return local, nil
}

// EditLocal lends just the original base and steps to pre-existing scene
// commands. Presentation-wide assets and other scenes remain untouched.
func EditLocal(d O, slide, scene string, edit func(O) error) error {
	if d["schemaVersion"] != PresentationVersion {
		return edit(d)
	}
	if slide != "" {
		o := Find(d, "slides", slide)
		if o == nil {
			return issue("NOT_FOUND", "/slide_id", slide)
		}
		if scene != "" && scene != o["sceneId"] {
			return issue("AMBIGUOUS_TARGET", "/scene_id", slide, scene)
		}
		scene = Str(o["sceneId"])
	}
	if scene == "" {
		pages := List(d["slides"])
		if len(pages) != 1 {
			return issue("AMBIGUOUS_TARGET", "/slide_id")
		}
		scene = Str(Obj(pages[0])["sceneId"])
	}
	o := Find(d, "scenes", scene)
	if o == nil {
		return issue("NOT_FOUND", "/scene_id", scene)
	}
	local := O{"schemaVersion": "1.0.0", "meta": d["meta"], "base": o["base"], "steps": o["steps"]}
	if Has(o, "planes") {
		local["planes"] = o["planes"]
	}
	for _, field := range []string{"containers", "relations", "occurrences", "instances", "overrides"} {
		if Has(o, field) {
			local[field] = o[field]
		}
	}
	if Has(o, "occurrences") || Has(o, "instances") {
		local["entities"] = d["entities"]
		local["components"] = d["components"]
	}
	if err := edit(local); err != nil {
		return err
	}
	o["base"], o["steps"] = local["base"], local["steps"]
	for _, field := range []string{"containers", "relations", "occurrences", "instances", "overrides"} {
		if Has(local, field) {
			o[field] = local[field]
		}
	}
	return nil
}

type Transition struct {
	Matches   []any  `json:"matches,omitempty"`
	Type      string `json:"type"`
	Direction string `json:"direction,omitempty"`
	Base      State  `json:"base"`
}

// Stop is a stable page/step address. Key is the timeline's unique wire ID,
// including the route occurrence when a page occurs more than once.
type Stop struct {
	Key        string `json:"key"`
	SlideID    string `json:"slideId"`
	SceneID    string `json:"sceneId"`
	StepID     string `json:"stepId"`
	Number     int    `json:"number"`
	Index      int    `json:"stepIndex"`
	Route      int    `json:"routeIndex"`
	Count      int    `json:"stepCount"`
	Section    string `json:"section"`
	Title      string `json:"title"`
	Background string `json:"background,omitempty"`
}

func (p *Plan) Route(id string, includeHidden bool) (*Plan, error) {
	if p.Book == nil {
		if id != "" {
			return nil, issue("NOT_FOUND", "/route", id)
		}
		return p, nil
	}
	b := p.Book
	var pages []Page
	if id != "" {
		route := b.Get("routes", id)
		if route == nil {
			return nil, issue("NOT_FOUND", "/route", id)
		}
		for _, x := range List(route["slideIds"]) {
			page, _ := b.Page(Str(x))
			pages = append(pages, page)
		}
	} else {
		for _, page := range b.Pages {
			if !IsPrivate(page.Slide) && !IsPrivate(page.Section) && !IsPrivate(b.Get("scenes", page.SceneID())) && (includeHidden || !page.Hidden()) {
				pages = append(pages, page)
			}
		}
	}
	if len(pages) == 0 {
		return nil, issue("EMPTY_ROUTE", "/sections")
	}
	return p.ForPages(pages).condensed(Obj(b.Get("routes", id)["stops"])), nil
}
func (p *Plan) ForPages(pages []Page) *Plan {
	out := &Plan{Doc: p.Doc, Book: p.Book, Steps: []Step{}}
	for route, page := range pages {
		scene := p.Book.Scenes[page.SceneID()]
		if route == 0 {
			out.Base = scene.Base
		} else {
			t := Obj(page.Slide["transition"])
			typ := cmp.Or(Str(t["type"]), "cut")
			defaultMs := 400.0
			if typ == "cover" || typ == "pushIn" || typ == "pullOut" {
				defaultMs = 350
			}
			duration := int(Num(t["duration"], defaultMs))
			pairs := []any{}
			for _, m := range List(t["matches"]) {
				if Obj(m)["slideId"] == pages[route-1].ID() {
					entry := O{"from": Obj(m)["from"], "to": Obj(m)["to"]}
					if Obj(m)["disabled"] == true {
						entry["disabled"] = true
					}
					pairs = append(pairs, entry)
				}
			}
			if typ == "cut" {
				duration = 0
			}
			out.Steps = append(out.Steps, Step{P: scene.Base, S: scene.Base, Tracks: []*Track{}, Duration: duration,
				Transition: &Transition{Matches: pairs, Type: typ, Direction: Str(t["direction"]), Base: scene.Base}})
		}
		out.Steps = append(out.Steps, scene.Steps...)
		for i := 0; i <= len(scene.Steps); i++ {
			key := scene.ID(i)
			if len(pages) > 1 && (route > 0 || i > 0) {
				key = fmt.Sprintf("r%d.%d", route, i)
			}
			out.Stops = append(out.Stops, Stop{Key: key, SlideID: page.ID(), SceneID: page.SceneID(), StepID: scene.ID(i),
				Number: page.Number, Index: i, Route: route, Count: len(scene.Steps), Title: page.Title(),
				Section: Str(page.Section["title"]), Background: Str(Obj(scene.Doc["meta"])["x-background"])})
		}
	}
	return out
}
func (p *Plan) Locate(slide string, step int) int {
	return slices.IndexFunc(p.Stops, func(stop Stop) bool { return stop.SlideID == slide && stop.Index == step })
}
