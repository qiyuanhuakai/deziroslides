package main

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Never resolve a scene-local ID by taking the first hit in the book.
// Pointers for Git projects address the actual split files; for containers
// they address the logical v2 model.
func locateSource(p *store.Project, f fileFlags) (O, error) {
	kind, id := "", ""
	for _, key := range []string{"element", "op", "asset"} {
		if f[key] == "" {
			continue
		}
		if id != "" {
			return nil, outputProblem("INVALID_ARGUMENT")
		}
		kind, id = key, f[key]
	}
	if id == "" {
		return nil, outputProblem("INVALID_ARGUMENT")
	}
	matches := []O{}
	refs := 0
	git := p.Origin.GitSource
	entry := filepath.Base(p.Origin.Source)
	prefix := ""
	if git {
		prefix = entry[:len(entry)-len(".deziro.json")] + ".files/"
	}
	add := func(file, path, scene, step, role string) {
		m := O{"pointer": path, "role": role}
		if git {
			m["file"] = file
		}
		if scene != "" {
			m["scene"] = scene
		}
		if step != "" {
			m["step"] = step
		}
		if role == "reference" {
			refs++
		}
		matches = append(matches, m)
	}
	var scan func(any, string, string, string, string)
	scan = func(value any, file, path, scene, step string) {
		switch o := value.(type) {
		case []any:
			for i, x := range o {
				scan(x, file, path+"/"+strconv.Itoa(i), scene, step)
			}
		case O:
			if kind == "op" && o["op_id"] == id {
				add(file, path, scene, step, "definition")
			}
			if kind == "element" && o["id"] == id && (strings.Contains(path, "/elements/") || strings.HasSuffix(path, "/element")) {
				add(file, path, scene, step, "definition")
			}
			for _, k := range slices.Sorted(maps.Keys(o)) {
				child := path + "/" + strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
				key := strings.TrimPrefix(k, "x-")
				if o[k] == id && (kind == "asset" && (key == "assetId" || key == "logoId") || kind == "element" && key == "targetId") {
					add(file, child, scene, step, "reference")
				}
				scan(o[k], file, child, scene, step)
			}
		}
	}
	for i, v := range store.List(p.Doc["scenes"]) {
		rec := store.Obj(v)
		scene := store.Str(rec["id"])
		if f["scene"] != "" && scene != f["scene"] {
			continue
		}
		path := "/scenes/" + strconv.Itoa(i)
		if git {
			path = ""
		}
		body := maps.Clone(rec)
		delete(body, "steps")
		scan(body, prefix+dzs.GitRecord("scenes", scene), path, scene, "")
		for j, x := range store.List(rec["steps"]) {
			step := store.Str(store.Obj(x)["id"])
			pointer := path + "/steps/" + strconv.Itoa(j)
			if git {
				pointer = ""
			}
			scan(x, prefix+dzs.GitStep(scene, step), pointer, scene, step)
		}
	}
	if kind == "asset" && f["scene"] == "" {
		header := maps.Clone(p.Doc)
		for _, k := range []string{"assets", "scenes", "slides", "datasets"} {
			delete(header, k)
		}
		base := ""
		if git {
			base = "/document/header"
		}
		scan(header, entry, base, "", "")
		for _, k := range []string{"slides", "datasets"} {
			for i, x := range store.List(p.Doc[k]) {
				pointer := "/" + k + "/" + strconv.Itoa(i)
				if git {
					pointer = ""
				}
				scan(x, prefix+dzs.GitRecord(k, store.Str(store.Obj(x)["id"])), pointer, "", "")
			}
		}
		for i, x := range store.List(p.Doc["assets"]) {
			rec := store.Obj(x)
			if rec["id"] != id {
				continue
			}
			path := "/assets/" + strconv.Itoa(i)
			if git {
				path = "/document" + path + "/record"
			}
			add(entry, path, "", "", "definition")
			if git {
				matches[len(matches)-1]["blob"] = prefix + store.Str(store.Obj(store.List(p.Origin.Container.Index["assets"])[i])["path"])
			}
		}
	}
	return O{"kind": kind, "id": id, "definitions": len(matches) - refs, "references": refs, "matches": matches}, nil
}
