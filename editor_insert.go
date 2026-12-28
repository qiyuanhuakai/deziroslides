package main

import (
	"cmp"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const defaultTeX = `\sum_{i=1}^{n} i = \frac{n(n+1)}{2}`

func (d *editDialog) newContent(kind string) O {
	wh := map[string][2]float64{"image": {630, 430}, "figure": {842, 490}, "chart": {768, 390}, "table": {740, 326}, "code": {754, 285}, "equation": {810, 148}, "markdown": {855, 330}}[kind]
	w, h := store.Viewport(d.deck())
	k := min(w/1280, h/720)
	role := cmp.Or(map[string]string{"code": "Code", "equation": "Equation", "markdown": "Body"}[kind], "Caption")
	o := O{"id": store.Unique(kind), "type": kind, "role": role, "x": (w - wh[0]*k) / 2, "y": (h - wh[1]*k) / 2, "w": wh[0] * k, "h": wh[1] * k}
	switch kind {
	case "equation":
		o["source"] = defaultTeX
		o["style"] = O{"textAlign": "center"}
	case "code":
		o["language"] = "python"
		o["source"] = "def square(x):\n    return x * x\n\nprint(square(3))"
		o["style"] = O{"fontFamily": "monospace", "color": "#172544", "bg": "#f2f5fa", "padding": 20, "radius": 12, "codeTheme": "light", "noWrap": false}
	case "markdown":
		o["source"] = d.T("mdExample")
	}
	return o
}

type contentDraft func(obj O) ([]any, error)

func (d *editDialog) insert() {
	kind := d.kind
	target := store.Str(d.request["target"])
	editing := target != ""
	if kind == "svg" {
		kind = "image"
	}
	assets := normalizeData[[]O](d.extra()["assets"])
	if len(assets) > 1 && kind == "image" && !editing {
		kind = "figure"
	}
	d.title = d.T(kind)
	base := d.newContent(kind)
	if editing {
		base = store.Copy(store.Definition(d.local(), target))
		if base == nil {
			d.build = func() { d.hint(d.T("needSelection")) }
			return
		}
		state := d.stateAt().Elements[target]
		if d.inTime() {
			for _, key := range []string{"x", "y", "w", "h", "style"} {
				if v, ok := state[key]; ok {
					base[key] = v
				}
			}
		}
		for _, k := range strings.Fields("assetId alt caption mask source data fit crop language codeLines datasetId") {
			if v, ok := state["x-"+k]; ok {
				base[k] = v
			}
		}
	}
	if x := store.Str(d.extra()["source"]); x != "" {
		base["source"] = x
	}
	var draft contentDraft
	d.build = func() {
		switch kind {
		case "chart", "table":
			draft = d.dataForm(kind, base)
		case "image", "figure":
			draft = d.imageForm(kind, base, assets, editing)
		}
	}
	d.transaction(func() ([]any, O, error) {
		o := store.Copy(base)
		commands, err := draft(o)
		if err != nil {
			return nil, nil, err
		}
		if editing {
			for k, v := range o {
				if k != "id" && k != "type" && reflect.DeepEqual(v, base[k]) {
					delete(o, k)
				}
			}
		}
		cmd, err := d.editElement(o, editing)
		if cmd != nil {
			commands = append(commands, cmd)
		}
		return commands, O{"select": []string{recID(o)}, "previewAtSource": editing && d.sourceTime != nil}, err
	})
}

func dataSheet(source string, previous O, id, title string) (O, error) {
	in := csv.NewReader(strings.NewReader(strings.TrimPrefix(source, "\uFEFF")))
	if strings.Contains(source, "\t") {
		in.Comma = '\t'
	}
	in.FieldsPerRecord = -1
	matrix, err := in.ReadAll()
	if err != nil {
		return nil, err
	}
	if len(matrix) < 2 {
		return nil, errors.New("CSV_QUOTE")
	}
	columns := store.List(previous["columns"])
	rows := store.List(previous["rows"])
	count := 0
	for _, r := range matrix {
		count = max(count, len(r))
	}
	if count < 1 || count > 4096 || len(matrix) > 100001 {
		return nil, errors.New("LIMIT_EXCEEDED")
	}
	old := map[string]bool{}
	for _, list := range [][]any{columns, rows} {
		for _, item := range list {
			old[recID(store.Obj(item))] = true
		}
	}
	reuse := func(before []any, n int, prefix string) O {
		if v := recAt(before, n); v != nil {
			return store.Copy(v)
		}
		for {
			n++
			key := fmt.Sprintf("%s%d", prefix, n)
			if !old[key] {
				old[key] = true
				return O{"id": key}
			}
		}
	}
	var fields, values []any
	for i := 0; i < count; i++ {
		col := reuse(columns, i, "c")
		col["title"] = ""
		if i < len(matrix[0]) {
			col["title"] = matrix[0][i]
		}
		fields = append(fields, col)
	}
	for i, line := range matrix[1:] {
		row := reuse(rows, i, "r")
		data := O{}
		prior := store.Obj(row["values"])
		for k, v := range fields {
			name := recID(store.Obj(v))
			raw := ""
			if k < len(line) {
				raw = line[k]
			}
			if prev, ok := prior[name]; ok && valText(prev) == raw {
				data[name] = prev
			} else {
				data[name] = raw
			}
		}
		row["values"] = data
		values = append(values, row)
	}
	out := O{}
	if previous != nil {
		out = store.Copy(previous)
	}
	out["id"], out["title"], out["rows"], out["columns"] = id, title, values, fields
	return out, nil
}
func dataTSV(data O) string {
	var buf strings.Builder
	w := csv.NewWriter(&buf)
	w.Comma = '\t'
	cols := store.List(data["columns"])
	cells := make([]string, len(cols))
	for i, col := range cols {
		cells[i] = valText(store.Obj(col)["title"])
	}
	_ = w.Write(cells)
	for _, raw := range store.List(data["rows"]) {
		values := store.Obj(store.Obj(raw)["values"])
		for i, col := range cols {
			cells[i] = valText(values[recID(store.Obj(col))])
		}
		_ = w.Write(cells)
	}
	w.Flush()
	return strings.TrimSuffix(buf.String(), "\n")
}

func (d *editDialog) openFile(label string, multiple bool, extensions ...string) ([]string, error) {
	return chooseOpenFile(mygo.OpenDialogOptions{Parent: d.h.win, Multiple: multiple, Title: d.T(label), Filters: []mygo.FileFilter{{Name: d.T(label), Extensions: extensions}}})
}
func readInputFile(path string, limit int64) ([]byte, error) {
	f, e := os.Open(path)
	if e != nil {
		return nil, e
	}
	defer f.Close()
	info, e := f.Stat()
	if e != nil || !info.Mode().IsRegular() || info.Size() > limit {
		return nil, errors.New("LIMIT_EXCEEDED")
	}
	b, e := io.ReadAll(io.LimitReader(f, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("LIMIT_EXCEEDED")
	}
	return b, e
}
func (d *editDialog) dataForm(kind string, base O) contentDraft {
	data := store.Obj(base["data"])
	initial := store.Str(base["datasetId"])
	datasets := store.List(d.deck()["datasets"])
	current := lookup(datasets, initial)
	var source, title *inputValue
	d.pair(func() { source = d.listSelect("reuseDataset", initial, datasets, "datasetFresh") }, func() { title = d.field("datasetName", cmp.Or(store.Str(current["title"]), d.T(kind))) })
	value := cmp.Or(store.Str(d.extra()["text"]), dataTSV(current), d.T("dataExample"))
	raw := d.area("datasetCells", value, 150, true)
	ui.Watch(source.Get, func(id, _ string) {
		if item := lookup(datasets, id); item != nil {
			title.Set(store.Str(item["title"]))
			raw.Set(dataTSV(item))
		}
	})
	d.hint(d.T("datasetTip"))
	d.Button(d.T("datasetLoad"), false, false, func() {
		paths, err := d.openFile("datasetLoad", false, "csv", "tsv", "txt")
		if err != nil || len(paths) == 0 {
			d.report(err)
			return
		}
		bytes, err := readInputFile(paths[0], 8<<20)
		if err != nil {
			d.report(err)
			return
		}
		raw.Set(string(bytes))
	})
	copyData := d.flag("datasetCopy", false)
	var sharing *inputValue
	if len(datasets) > 0 {
		sharing = d.selectEnum("gridWrite", "ask", "ask=gridSafe shared=gridShared")
		ui.Dynamic(func() {
			if sid := source.Get(); sid != "" {
				d.hint(fmt.Sprintf(d.T("gridSource"), sid, len(store.GridBindings(d.deck(), sid))))
			}
		})
	}
	var table, header *ui.Signal[bool]
	var chart *inputValue
	if kind == "table" {
		d.pair(func() { header = d.flag("dataHeaderRow", data["header"] != false) }, func() { table = d.flag("threeLine", data["threeLine"] != false) })
	} else {
		chart = d.selectEnum("chartType", cmp.Or(store.Str(data["chartType"]), "bar"), "bar line scatter pie")
	}
	more := store.Copy(data)
	if more == nil {
		more = O{}
	}
	for _, k := range []string{"chartType", "header", "threeLine"} {
		delete(more, k)
	}
	options := d.jsonArea("dataGridOptions", more, 79)
	uid := store.Unique("dataset")
	return func(obj O) ([]any, error) {
		id := source.Peek()
		prior := lookup(datasets, id)
		if id == "" || copyData.Peek() {
			id = uid
		}
		candidate, err := dataSheet(raw.Peek(), prior, id, title.Peek())
		if err != nil {
			return nil, fmt.Errorf("%s · %w", d.T("datasetFailed"), err)
		}
		if prior != nil && id == source.Peek() && !reflect.DeepEqual(prior, candidate) {
			if err := store.ValidateGridSource(d.deck(), prior, candidate); err != nil {
				return nil, err
			}
			if len(store.GridBindings(d.deck(), id)) > 1 && sharing.Peek() != "shared" {
				return nil, errors.New(d.T("SHARED_DATASET"))
			}
		}
		var params O
		if err := json.Unmarshal([]byte(options.Peek()), &params); err != nil {
			return nil, err
		}
		if params == nil {
			return nil, errors.New(d.T("invalid"))
		}
		if kind == "table" {
			params["header"] = header.Peek()
			params["threeLine"] = table.Peek()
		} else {
			if len(store.List(candidate["columns"])) < 2 {
				return nil, errors.New(d.T("noDataset"))
			}
			params["chartType"] = chart.Peek()
		}
		obj["datasetId"], obj["data"] = id, params
		return []any{upsert("datasets", candidate)}, nil
	}
}

// Image data stays in memory until the whole transaction is accepted.
// Cancelling a crop or panel edit never leaves orphan assets in the deck.
type pictureFields struct {
	item         O
	caption, alt *inputValue
	imported     bool
}

func (d *editDialog) imageForm(kind string, base O, assets []O, editing bool) contentDraft {
	multi := kind == "figure"
	data := store.Obj(base["data"])
	var pictures []*pictureFields
	known := store.List(d.deck()["assets"])
	pending := map[string]O{}
	add := func(item O, imported bool) {
		pictures = append(pictures, &pictureFields{item: item, caption: ui.NewSignal(store.Str(item["caption"])), alt: ui.NewSignal(store.Str(item["alt"])), imported: imported})
	}
	if multi && len(assets) == 0 {
		for _, v := range store.List(data["items"]) {
			add(store.Obj(v), false)
		}
		if !editing {
			for _, id := range d.selection {
				el := d.stateAt().Elements[id]
				if asset := store.Str(el["x-assetId"]); asset != "" {
					v := O{"id": id, "assetId": asset}
					for _, k := range []string{"alt", "caption", "crop", "fit"} {
						if x := el["x-"+k]; x != nil {
							v[k] = x
						}
					}
					add(v, true)
				}
			}
		}
	} else if !multi && editing {
		add(base, false)
	}
	incoming := func(loaded []O) {
		for _, asset := range loaded {
			id := recID(asset)
			pending[id] = asset
			if !multi && len(pictures) > 0 {
				pictures[0].item = store.With(pictures[0].item, O{"assetId": id})
			} else {
				add(O{"id": store.Unique("panel"), "assetId": id, "alt": store.Str(asset["alt"])}, false)
			}
		}
	}
	incoming(assets)
	changed := ui.NewSignal(0)
	refresh := func() { changed.Set(changed.Peek() + 1) }
	choose := func() {
		paths, err := d.openFile("imageFiles", multi, "png", "jpeg", "jpg", "gif", "webp", "svg")
		if err != nil || len(paths) == 0 {
			d.report(err)
			return
		}
		var imports []O
		d.async(func() error {
			for _, file := range paths {
				item, err := store.ResourceFile(file, imageType(file))
				if err != nil {
					return err
				}
				imports = append(imports, item)
			}
			return nil
		}, func() { incoming(imports); refresh() })
	}
	d.Button(d.T("imageFiles"), false, false, choose)
	ui.Dynamic(func() {
		changed.Get()
		if len(pictures) == 0 {
			d.hint(d.T(map[bool]string{true: "figureHint", false: "pickImage"}[multi]))
		}
		for i, v := range pictures {
			id := store.Str(v.item["assetId"])
			asset := pending[id]
			if asset == nil {
				asset = lookup(known, id)
			}
			ui.Row().Style(centeredRow).Children(func() {
				ui.Text(fmt.Sprintf("%d   %s", i+1, cmp.Or(store.Str(asset["filename"]), id))).Style(fillRest, smallLabel)
				if multi {
					d.Button("↑", false, i == 0, func() { pictures[i-1], pictures[i] = pictures[i], pictures[i-1]; refresh() })
					d.Button("↓", false, i == len(pictures)-1, func() { pictures[i+1], pictures[i] = pictures[i], pictures[i+1]; refresh() })
					d.Icon("delete", d.T("imageRemove"), false, false, func() { pictures = slices.Delete(pictures, i, i+1); refresh() })
				}
			})
			d.pair(func() { d.header("caption"); d.Field(d.T("caption"), v.caption) }, func() { d.header("altText"); d.Field(d.T("altText"), v.alt) })
		}
	})
	var fit, mask, cols, gap *inputValue
	var resize *ui.Signal[bool]
	var crop [4]*inputValue
	video := ui.NewSignal(store.Str(data["videoAssetId"]))
	if multi {
		d.pair(func() { cols = d.num("imageColumns", store.Num(data["columns"], 2)) }, func() { gap = d.num("imageSpace", store.Num(data["gap"], 14)) })
	} else {
		d.pair(func() {
			fit = d.selectEnum("imageMode", cmp.Or(store.Str(base["fit"]), "contain"), "contain cover=cropCover stretch=stretchPicture")
		}, func() {
			mask = d.selectEnum("mask", cmp.Or(store.Str(base["mask"]), "none"), "none rounded circle diamond")
		})
		if editing {
			resize = d.flag("replaceSize", false)
		}
		d.hint(d.T("cropPercent"))
		rect := store.Obj(base["crop"])
		x, y := store.Num(rect["x"], 0), store.Num(rect["y"], 0)
		values := [4]float64{x, 1 - x - store.Num(rect["width"], 1), y, 1 - y - store.Num(rect["height"], 1)}
		fields := []string{"cropLeft", "cropRight", "cropTop", "cropBottom"}
		makeField := func(i int) func() {
			return func() { crop[i] = d.num(fields[i], math.Round(max(0, values[i])*1e6)/1e4) }
		}
		d.pair(makeField(0), makeField(1))
		d.pair(makeField(2), makeField(3))
		d.Button(d.T("sourceVideo"), false, false, func() {
			paths, err := d.openFile("sourceVideo", false, "mp4")
			if err != nil || len(paths) == 0 {
				d.report(err)
				return
			}
			var asset O
			d.async(func() error { var e error; asset, e = store.ResourceFile(paths[0], "video/mp4"); return e }, func() { pending[recID(asset)] = asset; video.Set(recID(asset)) })
		})
		ui.Dynamic(func() {
			if id := video.Get(); id != "" {
				ui.Text(id).Style(smallLabel)
				d.Button(d.T("delete"), false, false, func() { video.Set("") })
			}
		})
	}
	return func(obj O) ([]any, error) {
		if len(pictures) == 0 {
			return nil, errors.New(d.T("pickImage"))
		}
		var commands, items []any
		added := map[string]bool{}
		use := func(id string) {
			if asset := pending[id]; asset != nil && !added[id] && lookup(known, id) == nil {
				commands = append(commands, upsert("assets", asset))
				added[id] = true
			}
		}
		for _, v := range pictures {
			id := store.Str(v.item["assetId"])
			use(id)
			caption, alt := v.caption.Peek(), v.alt.Peek()
			if multi {
				items = append(items, store.With(v.item, O{"caption": caption, "alt": alt}))
				if v.imported {
					commands = append(commands, patchObject(d.scene, recID(v.item), O{"visible": false}))
				}
			} else {
				obj["assetId"], obj["caption"], obj["alt"] = id, caption, alt
				obj["fit"], obj["mask"] = fit.Peek(), mask.Peek()
				if editing {
					for key, fallback := range map[string]string{"fit": "contain", "mask": "none", "caption": "", "alt": ""} {
						if !store.Has(base, key) && obj[key] == fallback {
							delete(obj, key)
						}
					}
				}
				if !editing || resize != nil && resize.Peek() {
					w, h := store.Viewport(d.deck())
					a := pending[id]
					if a == nil {
						a = lookup(known, id)
					}
					iw, ih := store.Num(a["width"], 0), store.Num(a["height"], 0)
					if (iw <= 0 || ih <= 0) && a["mediaType"] == "image/svg+xml" {
						raw, release, err := store.RenderBytes(a)
						if err == nil {
							defer release()
							if vec, err := ui.ParseSVG(raw); err == nil {
								sw, sh := vec.Size()
								iw, ih = float64(sw), float64(sh)
							}
						}
					}
					if iw > 0 && ih > 0 {
						k := min(1, .72*w/iw, .72*h/ih)
						cw, ch := w/2, h/2
						if editing {
							ow, oh := store.Num(obj["w"], 0), store.Num(obj["h"], 0)
							cw = store.Num(obj["x"], 0) + ow/2
							ch = store.Num(obj["y"], 0) + oh/2
							k = min(ow/iw, oh/ih)
						}
						if !editing {
							obj["lockAspect"] = true
						}
						iw *= k
						ih *= k
						if caption != "" {
							ih += min(ih*.5, store.Num(store.Obj(obj["style"])["fontSize"], 21)*1.85)
						}
						obj["w"], obj["h"], obj["x"], obj["y"] = iw, ih, cw-iw/2, ch-ih/2
					}
				}
				var v [4]float64
				for i, f := range crop {
					n, e := numberField(f, 0, 99.99)
					if e != nil {
						return nil, e
					}
					v[i] = n / 100
				}
				if v[0]+v[1] >= 1 || v[2]+v[3] >= 1 {
					return nil, errors.New(d.T("cropInvalid"))
				}
				if v != [4]float64{} || base["crop"] != nil {
					rect := store.Obj(base["crop"])
					next := O{"x": v[0], "y": v[2], "width": 1 - v[0] - v[1], "height": 1 - v[2] - v[3]}
					changed := rect == nil
					for k, n := range next {
						if math.Abs(store.Num(rect[k], 0)-store.Num(n, 0)) > 1.1e-6 {
							changed = true
						}
					}
					if changed {
						if rect == nil || rect["space"] == "source" {
							next["space"] = "source"
						}
						obj["crop"] = next
					}
				}
				if target := video.Peek(); target != "" {
					use(target)
					store.Ensure(obj, "data")["videoAssetId"] = target
				} else if data["videoAssetId"] != nil {
					store.Ensure(obj, "data")["videoAssetId"] = nil
				}
			}
		}
		if multi {
			c, err := d.integer(cols, 1, 20)
			if err != nil {
				return nil, err
			}
			g, err := numberField(gap, 0, 1000)
			if err != nil {
				return nil, err
			}
			cfg := store.Ensure(obj, "data")
			cfg["columns"], cfg["gap"], cfg["items"] = c, g, items
		}
		return commands, nil
	}
}

func (h *host) pasteExternal(text string) error {
	if text == "" && mygo.App.IsReady() {
		if raw := mygo.Clipboard.ReadImage(); len(raw) > 0 {
			asset, e := store.Resource("Clipboard.png", "image/png", "", raw)
			if e != nil {
				return e
			}
			return h.author("image", O{"assets": []O{asset}})
		}
	}
	if strings.HasPrefix(text, pageClip) {
		return h.pageAction("page.paste", "")
	}
	if strings.Contains(text, "\t") {
		return h.author("table", O{"text": text})
	}
	if strings.TrimSpace(text) != "" {
		return h.author("markdown", O{"source": text})
	}
	return nil
}
