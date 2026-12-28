package store

import (
	"cmp"
	"fmt"
	"html"
	"slices"
	"strconv"
	"strings"
)

type elementKey struct{ scene, id string }
type numbering struct {
	objects   map[elementKey]string
	cited     []string
	citations map[string]int
	links     map[elementKey][]elementKey
}

func citationIDs(o O) []any {
	if ids := List(o["citationIds"]); len(ids) > 0 {
		return ids
	}
	if id := Str(o["referenceId"]); id != "" {
		return []any{id}
	}
	return nil
}
func (b *Book) indexReferences(d O) error {
	idx := numbering{objects: map[elementKey]string{}, citations: map[string]int{}, links: map[elementKey][]elementKey{}}
	counts := map[string]int{}
	dois := map[string]string{}
	for _, item := range List(d["references"]) {
		ref := Obj(item)
		doi := NormalizeDOI(Str(ref["doi"]))
		if doi == "" {
			continue
		}
		if other, ok := dois[doi]; ok {
			return issue("DUPLICATE_DOI", "/references", other, Str(ref["id"]))
		}
		dois[doi] = Str(ref["id"])
	}
	// Always use reading order. Reordering slides, figure panels or citations
	// invalidates these display numbers but never changes their stable IDs.
	scenes := []string{}
	for _, p := range b.Pages {
		scenes = append(scenes, p.SceneID())
	}
	for _, it := range List(d["scenes"]) {
		id := Str(Obj(it)["id"])
		if b.Roots[id] == nil {
			scenes = append(scenes, id)
		}
	}
	for _, sid := range scenes {
		for _, obj := range allObjects(b.Get("scenes", sid)) {
			id, typ := Str(obj["id"]), Str(obj["type"])
			kind := ""
			switch typ {
			case "chart", "figure", "image", "svg":
				kind = "figure"
			case "table", "equation":
				kind = typ
			case "citation":
				for _, v := range citationIDs(obj) {
					key := Str(v)
					if b.Get("references", key) == nil {
						return issue("DANGLING_CITATION", "/scenes/citationIds", sid, id, key)
					}
					if idx.citations[key] == 0 {
						idx.cited = append(idx.cited, key)
						idx.citations[key] = len(idx.cited)
					}
				}
			case "reference":
				target := Obj(obj["referenceKey"])
				if target != nil {
					k := elementKey{cmp.Or(Str(target["sceneId"]), sid), Str(target["elementId"])}
					idx.links[k] = append(idx.links[k], elementKey{sid, id})
				}
			}
			if kind != "" {
				counts[kind]++
				idx.objects[elementKey{sid, id}] = strconv.Itoa(counts[kind])
			}
		}
	}
	b.numbers = idx
	return nil
}
func NormalizeDOI(s string) string {
	x := strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{"doi:", "https://doi.org/", "http://doi.org/", "https://dx.doi.org/", "http://dx.doi.org/"} {
		x = strings.TrimSpace(strings.TrimPrefix(x, p))
	}
	return x
}
func FormatReference(entry O) string {
	title, author, year, journal, doi := Str(entry["title"]), Str(entry["author"]), Str(entry["year"]), Str(entry["journal"]), NormalizeDOI(Str(entry["doi"]))
	var fields []string
	for _, v := range []string{author, year, title, journal} {
		if v != "" {
			fields = append(fields, strings.TrimRight(v, ".。"))
		}
	}
	if doi != "" {
		fields = append(fields, "https://doi.org/"+doi)
	}
	return strings.Join(fields, ". ")
}
func (b *Book) resolveReference(sid string, o O) error {
	kind := Str(o["type"])
	id := Str(o["id"])
	if kind == "citation" {
		keys := citationIDs(o)
		nums := make([]int, 0, len(keys))
		for _, v := range keys {
			n := b.numbers.citations[Str(v)]
			if n > 0 && !slices.Contains(nums, n) {
				nums = append(nums, n)
			}
		}
		slices.Sort(nums)
		labels := make([]string, len(nums))
		for i, n := range nums {
			labels[i] = strconv.Itoa(n)
		}
		if len(labels) > 0 {
			o["content"] = "[" + strings.Join(labels, ", ") + "]"
		}
	}
	if kind == "reference" {
		key := Obj(o["referenceKey"])
		data := Obj(o["data"])
		switch data["variant"] {
		case "bibliography", "agenda":
			o["content"] = b.listText(sid, data, nil, nil)
			return nil
		}
		if key == nil {
			return issue("DANGLING_REFERENCE", "/scenes/referenceKey", sid, id)
		}
		scene := cmp.Or(Str(key["sceneId"]), sid)
		target := Str(key["elementId"])
		num := b.numbers.objects[elementKey{scene, target}]
		if num == "" {
			return issue("DANGLING_REFERENCE", "/scenes/referenceKey", sid, id, scene, target)
		}
		if panel := Str(key["itemId"]); panel != "" {
			// A panel can move within its figure without changing the figure number.
			if scene != sid && b.Semantics != nil && b.Semantics.recording != nil {
				b.Semantics.recording.external = true
			}
			original := Definition(b.Get("scenes", scene), target)
			items := List(Obj(original["data"])["items"])
			j := indexOf(items, "id", panel)
			if j < 0 {
				return issue("DANGLING_REFERENCE", "/scenes/referenceKey/itemId", sid, id, scene, target, panel)
			}
			num += string(rune('A' + j))
		}
		o["content"] = html.EscapeString(Str(data["prefix"]) + num + Str(data["suffix"]))
	}
	// Resolve and validate the link even when its display label is overridden.
	if kind == "citation" || kind == "reference" {
		if display, ok := Obj(o["data"])["displayLabel"].(string); ok {
			o["content"] = display
		}
	}
	if n := b.numbers.objects[elementKey{sid, id}]; n != "" {
		o["x-number"] = n
		if caption := Str(o["caption"]); caption != "" {
			o["caption"] = strings.ReplaceAll(caption, "{n}", n)
		}
	}
	return nil
}

func (b *Book) listText(scene string, data O, allowed, cited map[string]bool) string {
	var lines []string
	if data["variant"] == "bibliography" {
		for i, name := range b.numbers.cited {
			ref := b.Get("references", name)
			if IsPrivate(ref) || cited != nil && !cited[name] {
				continue
			}
			lines = append(lines, fmt.Sprintf("<p>[%d] %s</p>", i+1, html.EscapeString(FormatReference(ref))))
		}
	} else {
		for _, p := range b.Pages {
			if p.SceneID() == scene || p.Hidden() || IsPrivate(p.Slide) || IsPrivate(p.Section) || p.Slide["x-agenda"] == true || allowed != nil && !allowed[p.ID()] {
				continue
			}
			lines = append(lines, fmt.Sprintf("<p>%02d　%s</p>", p.Number, html.EscapeString(p.Title())))
		}
	}
	start := min(len(lines), max(0, int(Num(data["start"], 0))))
	count := min(len(lines)-start, max(0, int(Num(data["limit"], float64(len(lines))))))
	return strings.Join(lines[start:start+count], "")
}
func (b *Book) Cited() []string { return slices.Clone(b.numbers.cited) }
func (b *Book) UnlinkPages(pages []any) []any {
	var commands []any
	for _, page := range pages {
		sid := Str(b.Get("slides", Str(page))["sceneId"])
		for _, o := range allObjects(b.Get("scenes", sid)) {
			id := Str(o["id"])
			if len(b.numbers.links[elementKey{sid, id}]) != 0 {
				commands = append(commands, O{"type": "detach_references", "scene_id": sid, "element_id": id})
			}
		}
	}
	return commands
}
func Definitions(scene O) []O { return allObjects(scene) }

// DetachReferences turns visual labels into plain editable text before an
// intentional deletion. The delete command and this change form one batch.
func DetachReferences(d O, scene, id string) error {
	b, err := Compile(d)
	if err != nil {
		return err
	}
	if b.Book == nil {
		return issue("INVALID_COMMAND", "/schemaVersion")
	}
	for _, ref := range b.Book.numbers.links[elementKey{scene, id}] {
		source := Definition(Find(d, "scenes", ref.scene), ref.id)
		rendered := Definition(b.Book.Scenes[ref.scene].Doc, ref.id)
		source["type"], source["content"] = "text", Str(rendered["content"])
		delete(source, "referenceKey")
		delete(source, "data")
	}
	return nil
}

// ReferenceLabel returns the live number without changing the stored link.
func (b *Book) ReferenceLabel(scene, id string) (string, error) {
	o := Copy(Definition(b.Get("scenes", scene), id))
	if o == nil || o["type"] != "reference" && o["type"] != "citation" {
		return "", issue("NOT_FOUND", "/reference", scene, id)
	}
	delete(Obj(o["data"]), "displayLabel")
	if err := b.resolveReference(scene, o); err != nil {
		return "", err
	}
	return Str(o["content"]), nil
}
