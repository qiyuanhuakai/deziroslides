package store

import (
	"context"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

type Damage struct {
	Code       string   `json:"code"`
	Collection string   `json:"collection"`
	ID         string   `json:"id"`
	Path       string   `json:"path,omitempty"`
	Pages      []string `json:"pages,omitempty"`
	Repaired   bool     `json:"repaired,omitempty"`
}
type Rescue struct {
	Issues    []Damage `json:"issues"`
	Recovered []string `json:"recovered"`
	Removed   []string `json:"removed"`
	Project   *Project `json:"-"`
}
type dependency struct{ collection, id string }
type backrefs map[dependency][]dependency

func dependencies(d O, kind string, row O, fn func(dependency)) {
	add := func(k, id string) {
		if id != "" {
			fn(dependency{k, id})
		}
	}
	if kind == "slides" {
		meta := Obj(d["meta"])
		if !Has(row, "themeId") {
			add("themes", Str(meta["themeId"]))
		}
		if !Has(row, "masterId") && row["hideMaster"] != true {
			add("masters", Str(meta["masterId"]))
		}
	}
	walkFields(row, func(o O, key, k string) {
		if kind == "slides" && o["hideMaster"] == true && k == "masters" {
			return
		}
		add(k, Str(o[key]))
		for _, v := range List(o[key]) {
			add(k, Str(v))
		}
	})
	usedBy(row, func(v O) {
		add("scenes", Str(v["sceneId"]))
		if v["type"] == "jump" {
			add("slides", Str(v["slideId"]))
		}
	})
}
func dependencyGraph(d O, prior *Book) backrefs {
	// Reuse references from unchanged scenes. Rebuild slide references
	// since slides can inherit document defaults. Keep document order
	// without sharing reverse slices with an undo snapshot.
	var previous map[string][]dependency
	if prior != nil && prior.reverse != nil {
		previous = make(map[string][]dependency)
		for ref, points := range prior.reverse {
			for _, p := range points {
				if p.collection == "scenes" {
					previous[p.id] = append(previous[p.id], ref)
				}
			}
		}
	}
	graph := backrefs{}
	for _, k := range collections {
		if k == "sections" || k == "routes" || k == "links" || k == "assets" {
			continue
		}
		for _, raw := range List(d[k]) {
			row := Obj(raw)
			point := dependency{k, Str(row["id"])}
			if k == "scenes" && previous != nil && row != nil && sameMap(row, prior.Get(k, point.id)) {
				for _, ref := range previous[point.id] {
					graph[ref] = append(graph[ref], point)
				}
				continue
			}
			deps := map[dependency]bool{}
			dependencies(d, k, row, func(ref dependency) {
				if !deps[ref] {
					graph[ref] = append(graph[ref], point)
					deps[ref] = true
				}
			})
		}
	}
	return graph
}
func (g backrefs) affected(q []dependency) map[dependency]bool {
	seen := map[dependency]bool{}
	for len(q) > 0 {
		key := q[0]
		q = q[1:]
		if seen[key] {
			continue
		}
		seen[key] = true
		q = append(q, g[key]...)
	}
	return seen
}
func affectedPageIDs(aff map[dependency]bool) []string {
	var pages []string
	for d := range aff {
		if d.collection == "slides" {
			pages = append(pages, d.id)
		}
	}
	slices.Sort(pages)
	return pages
}

// Restrict membership, routes and links to surviving records. Never call this
// on an editable source. Only reconstruction and partial indexing use it.
func pruneMembership(d O) {
	pages, scenes := map[string]bool{}, map[string]bool{}
	for _, v := range List(d["slides"]) {
		pages[Str(Obj(v)["id"])] = true
	}
	for _, v := range List(d["scenes"]) {
		scenes[Str(Obj(v)["id"])] = true
	}
	for _, kind := range []string{"sections", "routes"} {
		if !Has(d, kind) {
			continue
		}
		d[kind] = slices.DeleteFunc(List(d[kind]), func(v any) bool {
			o := Obj(v)
			o["slideIds"] = slices.DeleteFunc(List(o["slideIds"]), func(x any) bool { return !pages[Str(x)] })
			return len(List(o["slideIds"])) == 0
		})
	}
	if Has(d, "links") {
		d["links"] = slices.DeleteFunc(List(d["links"]), func(v any) bool {
			link := Obj(v)
			trimLink(link, func(x any) bool { return scenes[Str(Obj(x)["sceneId"])] })
			return len(linkPoints(link)) < 2
		})
	}
}

// Salvage is explicit, full and read-only. It does not try to guess the
// document structure from ZIP filenames if the global index is lost.
func Salvage(ctx context.Context, path string, replacements map[string]O) (*Rescue, error) {
	a, e := dzs.Open(path)
	if e != nil {
		return nil, e
	}
	keep := false
	defer func() {
		if !keep {
			a.Close()
		}
	}()
	if e = a.CheckKind(path); e != nil {
		return nil, e
	}
	if e = a.ReadRecoveryIndex(); e != nil {
		return nil, e
	}
	out := &Rescue{Issues: []Damage{}, Recovered: []string{}, Removed: []string{}}
	d := Copy(Obj(a.Index["header"]))
	var failures []dependency
	loss := func(kind, id, path string, err error, restored bool) {
		code := FileError(err).Code
		out.Issues = append(out.Issues, Damage{Collection: kind, ID: id, Path: path, Code: code, Repaired: restored})
		if !restored {
			failures = append(failures, dependency{kind, id})
		}
	}
	for _, kind := range []string{"slides", "scenes", "datasets"} {
		if !Has(a.Index, kind) {
			continue
		}
		rows := []any{}
		for _, raw := range List(a.Index[kind]) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			row := Obj(raw)
			item, err := a.Record(row)
			if err != nil {
				loss(kind, Str(row["id"]), Str(row["path"]), err, false)
				continue
			}
			rows = append(rows, item)
		}
		d[kind] = rows
	}
	if Has(a.Index, "assets") {
		rows := []any{}
		checked := map[string]error{}
		for _, raw := range a.Assets() {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			record := Obj(raw)
			id := Str(record["id"])
			blob := record["data"].(*dzs.Blob)
			key := blob.Path() + "\x00" + Str(record["mediaType"])
			err, ok := checked[key]
			if !ok || strings.HasPrefix(Str(record["mediaType"]), "font/") {
				err = CheckRenderedAsset(record)
				checked[key] = err
			}
			if err != nil {
				replacement := replacements[id]
				if replacement != nil {
					if err := CheckRenderedAsset(replacement); err != nil {
						return nil, err
					}
					if record["mediaType"] != replacement["mediaType"] && !(strings.HasPrefix(Str(record["mediaType"]), "image/") && strings.HasPrefix(Str(replacement["mediaType"]), "image/")) {
						return nil, issue("UNSUPPORTED_MEDIA", "/replacement", id)
					}
					for _, k := range []string{"mediaType", "digest", "data", "width", "height", "filename", "family", "weight", "italic", "embeddingAllowed"} {
						delete(record, k)
						if Has(replacement, k) {
							record[k] = replacement[k]
						}
					}
					record["id"] = id
				}
				loss("assets", id, blob.Path(), err, replacement != nil)
				if replacement == nil {
					continue
				}
			}
			rows = append(rows, record)
		}
		d["assets"] = rows
	}
	file := dzs.New(dzs.Presentation)
	file.Extensions = map[string][]byte{}
	file.Meta = maps.Clone(a.Meta)
	for _, n := range slices.Sorted(maps.Keys(Obj(a.Meta["entries"]))) {
		if !strings.HasPrefix(n, "extensions/") {
			continue
		}
		if e = a.Stream(n, io.Discard); e != nil {
			loss("extensions", n, n, e, false)
			continue
		}
		contents, e := a.Bytes(n)
		if e != nil {
			return nil, e
		}
		file.Extensions[n] = contents
	}
	graph := dependencyGraph(d, nil)
	for i := range out.Issues {
		x := &out.Issues[i]
		x.Pages = affectedPageIDs(graph.affected([]dependency{{x.Collection, x.ID}}))
	}
	filtered := func() O {
		bad := graph.affected(slices.Clone(failures))
		copy := Copy(d)
		for _, kind := range collections {
			if !Has(copy, kind) {
				continue
			}
			copy[kind] = slices.DeleteFunc(List(copy[kind]), func(v any) bool { return bad[dependency{kind, Str(Obj(v)["id"])}] })
		}
		for _, k := range []string{"themeId", "masterId"} {
			meta := Obj(copy["meta"])
			if bad[dependency{dependencyFields[k], Str(meta[k])}] {
				delete(meta, k)
			}
		}
		pruneMembership(copy)
		return copy
	}
	repaired := filtered()
	var plan *Plan
	for attempts := 0; len(List(repaired["slides"])) > 0; attempts++ {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		plan, e = Compile(repaired)
		if e == nil {
			e = ValidateReferences(plan)
		}
		if e == nil {
			break
		}
		// A syntactically sound but schema-invalid row can be isolated when
		// the compiler unambiguously identifies its containing record.
		p := FileError(e)
		parts := strings.Split(strings.TrimPrefix(p.Path, "/"), "/")
		if len(parts) < 2 || !slices.Contains([]string{"slides", "scenes", "datasets", "assets"}, parts[0]) || attempts >= 64 {
			return out, e
		}
		idx, err := strconv.Atoi(parts[1])
		values := List(repaired[parts[0]])
		if err != nil || idx < 0 || idx >= len(values) {
			return out, e
		}
		id := Str(Obj(values[idx])["id"])
		loss(parts[0], id, p.Path, e, false)
		out.Issues[len(out.Issues)-1].Pages = affectedPageIDs(graph.affected([]dependency{{parts[0], id}}))
		repaired = filtered()
		plan = nil
	}
	for _, item := range List(a.Index["slides"]) {
		id := Str(Obj(item)["id"])
		if plan != nil && plan.Book.Get("slides", id) != nil {
			out.Recovered = append(out.Recovered, id)
		} else {
			out.Removed = append(out.Removed, id)
		}
	}
	if plan == nil {
		return out, issue("NO_RECOVERABLE_PAGE", "/slides")
	}
	if e = ValidateMedia(plan.Doc); e != nil {
		return out, e
	}
	// Keep the old handle for validated lazy assets only. The new package
	// starts with a new identity and may never save back onto the source.
	out.Project = &Project{plan, Origin{Container: file, Protected: []string{path}}}
	keep = len(List(plan.Doc["assets"])) > 0
	return out, nil
}
