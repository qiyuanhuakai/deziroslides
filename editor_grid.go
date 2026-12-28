package main

import (
	"bytes"
	"cmp"
	"encoding/csv"
	"errors"
	"fmt"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	dom "golang.org/x/net/html"
	"html"
	"maps"
	"strconv"
	"strings"
)

var errDataDialog = errors.New("grid edit awaiting confirmation")

type gridBatch struct {
	input            *inlineEdit
	edits            []any
	patch            O
	summary, preview string
	formats          O
	confirm          bool
}

func (e *nativeEditor) gridEdit(n *stage.Node, change gridBatch) error {
	if n == nil || e.cv.ReadOnly || e.frame == nil || e.frame.ByID(n.ID) == nil || e.frame.ByID(n.ID).Dataset["id"] != n.Dataset["id"] {
		return errors.New("CONFLICT")
	}
	doc := e.h.doc.Read().Doc
	sid := store.Str(n.Dataset["id"])
	data := store.Find(doc, "datasets", sid)
	if data == nil || store.GridReadOnly(data) {
		return fmt.Errorf("%s · %s", e.h.prefs.T("gridReadOnly"), sid)
	}
	if len(change.edits) == 0 {
		return e.localData(n.ID, O{"data": change.patch})
	}
	scene, rev, id := e.h.sceneID, e.cv.Revision, n.ID
	timed := e.inTime()
	at := e.clock.ms
	addr := e.clock.address
	var owner store.TimedField
	if timed {
		owner = e.clockSource(id, "datasetId")
		if owner.Kind != "base" && (owner.OpID == "" || owner.StepID == "" || owner.Kind != "create" && owner.Kind != "update") {
			return errors.New(e.h.prefs.T("gridReadOnly"))
		}
	}
	refs := store.GridBindings(doc, sid)
	shared := len(refs) > 1
	var key [3]string
	key[0], key[1] = sid, scene+"\x00"+id+"\x00"+owner.StepID+"\x00"+owner.OpID
	for _, r := range refs {
		key[2] += r.Scene + "\x00" + r.Element + "\x00" + r.StepID + "\x00" + r.OpID + "\x00"
	}
	execute := func(mode string, keepStyle bool) error {
		if e.cv.Revision != rev || e.h.sceneID != scene || e.inTime() != timed || timed && (e.clock.ms != at || e.clock.address != addr) {
			return errors.New("CONFLICT")
		}
		if e.sheet != nil {
			if d := e.sheet.Peek(); d != nil && d.id == id {
				already := d.writing
				d.writing = true
				defer func() { d.writing = already }()
			}
		}
		cmd := O{"type": "edit_grid", "scene_id": scene, "element_id": id, "dataset_id": sid, "mode": mode, "edits": change.edits}
		cfg := change.patch
		if keepStyle && change.formats != nil {
			cfg = change.formats
		}
		if timed {
			if owner.OpID != "" {
				cmd["step_id"], cmd["op_id"] = owner.StepID, owner.OpID
			}
			_, err := e.h.doc.Change(rev, false, func(doc O, root *store.Plan) error {
				if err := store.ApplyGridEdit(doc, cmd); err != nil {
					return err
				}
				if cfg == nil {
					return nil
				}
				plan, err := root.Local("", scene)
				if err != nil {
					return err
				}
				return store.EditLocal(doc, "", scene, func(d O) error {
					ed := store.Edit{Doc: d, Plan: plan, Scope: e.h.scope, I: e.cv.Index, IDs: []string{id}}
					return e.writeMoment(ed, id, O{"data": cfg})
				})
			})
			if err != nil {
				return err
			}
			e.h.selection = []string{id}
			e.h.refresh()
		} else {
			commands := []any{cmd}
			if cfg != nil {
				commands = append(commands, patchObject(scene, id, O{"data": cfg}))
			}
			if err := e.h.act("page.commands", jsonText(O{"revision": rev, "scene": scene, "commands": commands, "select": []string{id}})); err != nil {
				return err
			}
		}
		if mode == "shared" {
			e.gridGrant = key
		}
		return nil
	}
	mode := ""
	if shared && e.gridGrant == key {
		mode = "shared"
	}
	if !change.confirm && (!shared || mode != "") {
		return execute(mode, true)
	}
	d := e.newDialog("gridReview", 486)
	var share *inputValue
	var format *ui.Signal[bool]
	x := change.input
	d.build = func() {
		d.hint(fmt.Sprintf(d.T("gridSource"), cmp.Or(store.Str(data["title"]), sid), len(refs)))
		if owner.OpID != "" {
			d.hint(fmt.Sprintf(d.T("gridBinding"), owner.StepID, owner.OpID))
		}
		if shared {
			share = d.selectEnum("gridWrite", cmp.Or(mode, "local"), "local=gridLocal shared=gridShared")
			d.hint(d.T("gridCopyScope"))
			for i, v := range refs {
				if i >= 4 {
					d.hint(fmt.Sprintf(d.T("gridOtherRefs"), len(refs)-i))
					break
				}
				where := d.T("timeBase")
				if v.OpID != "" {
					where = v.StepID + " / " + v.OpID
				}
				d.hint(v.Scene + " / " + v.Element + "     ·     " + where)
			}
		}
		d.hint(change.summary)
		if change.preview != "" {
			d.hint(change.preview)
		}
		if change.formats != nil {
			format = d.flag("gridPasteFormats", true)
		}
	}
	d.apply = func() error {
		if share != nil {
			mode = share.Peek()
		}
		if x != nil && e.text != x {
			return errors.New("CONFLICT")
		}
		if x != nil {
			e.text = nil
			e.inline.Set(nil)
		}
		if err := execute(mode, format == nil || format.Peek()); err != nil {
			if x != nil {
				e.text = x
				e.inline.Set(x)
			}
			return err
		}
		if x != nil {
			e.rememberText(x)
		}
		e.plane.Focus()
		e.repaint()
		return nil
	}
	d.cancel = func() {
		if x != nil && e.text == x {
			x.element.Focus()
		} else {
			e.plane.Focus()
		}
	}
	d.show()
	return errDataDialog
}

func gridTSV(data O, a stage.CellRange) string {
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	w.Comma = '\t'
	values := make([]string, a.LastC-a.C+1)
	for i := a.R; i <= a.LastR; i++ {
		for j := a.C; j <= a.LastC; j++ {
			values[j-a.C] = store.GridString(store.GridValue(data, i, j))
		}
		_ = w.Write(values)
	}
	w.Flush()
	return strings.TrimSuffix(buf.String(), "\n")
}
func gridCellName(r, c int) string {
	name := ""
	for i := c + 1; i > 0; i = (i - 1) / 26 {
		name = string(rune('A'+(i-1)%26)) + name
	}
	return name + strconv.Itoa(r+1)
}
func parseGridText(raw string) ([]any, int, error) {
	if len(raw) > 32<<20 {
		return nil, 0, errors.New("LIMIT_EXCEEDED")
	}
	raw = strings.TrimPrefix(raw, "\uFEFF")
	if raw == "" {
		return nil, 0, errors.New("EMPTY_CLIPBOARD")
	}
	in := csv.NewReader(strings.NewReader(raw))
	in.Comma = '\t'
	in.FieldsPerRecord = -1
	in.LazyQuotes = true
	// Preserve blank spreadsheet rows. encoding/csv otherwise skips them.
	if !strings.Contains(raw, "\"") {
		raw = strings.TrimSuffix(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
		if strings.Count(raw, "\n") >= 100000 {
			return nil, 0, errors.New("LIMIT_EXCEEDED")
		}
		lines := strings.Split(raw, "\n")
		m := make([]any, len(lines))
		w := 0
		for i, line := range lines {
			count := strings.Count(line, "\t") + 1
			w = max(w, count)
			if w > 4096 || w*len(lines) > 2000000 {
				return nil, 0, errors.New("LIMIT_EXCEEDED")
			}
			row := make([]any, count)
			for j, v := range strings.Split(line, "\t") {
				row[j] = v
			}
			m[i] = row
		}
		return m, w, nil
	}
	rows, err := in.ReadAll()
	if err != nil {
		return nil, 0, err
	}
	m := make([]any, len(rows))
	w := 0
	for i, line := range rows {
		w = max(w, len(line))
		if w > 4096 || w*len(rows) > 2000000 {
			return nil, 0, errors.New("LIMIT_EXCEEDED")
		}
		row := make([]any, len(line))
		for j, v := range line {
			row[j] = v
		}
		m[i] = row
	}
	return m, w, nil
}
func (e *nativeEditor) copyGrid(n *stage.Node, a stage.CellRange) {
	if a.Count() > 2000000 {
		e.notify(e.h.prefs.T("LIMIT_EXCEEDED"))
		return
	}
	plain := transfer.Bytes(transfer.Text, []byte(gridTSV(n.Dataset, a)))
	if a.Count() > 5000 {
		e.ctx.Clipboard().SetData(transfer.New(transfer.NewItem(plain)))
		return
	}
	g := stage.TableGrid(n)
	var body strings.Builder
	body.WriteString("<table>")
	for i := a.R; i <= a.LastR; i++ {
		body.WriteString("<tr>")
		for j := a.C; j <= a.LastC; j++ {
			st := g.Style(i, j)
			var styles []string
			for k, v := range st {
				if name := map[string]string{"align": "text-align", "bg": "background-color", "color": "color", "fontFamily": "font-family", "fontSize": "font-size", "fontWeight": "font-weight"}[k]; name != "" {
					val := store.GridString(v)
					if k == "fontSize" {
						val += "px"
					}
					if !strings.ContainsAny(val, ";:(){}\\") {
						styles = append(styles, name+":"+val)
					}
				}
			}
			if st["bold"] == true {
				styles = append(styles, "font-weight:bold")
			}
			if st["italic"] == true {
				styles = append(styles, "font-style:italic")
			}
			if st["underline"] == true {
				styles = append(styles, "text-decoration:underline")
			}
			fmt.Fprintf(&body, `<td style="%s">%s</td>`, html.EscapeString(strings.Join(styles, ";")), html.EscapeString(store.GridString(store.GridValue(n.Dataset, i, j))))
		}
		body.WriteString("</tr>")
	}
	body.WriteString("</table>")
	e.ctx.Clipboard().SetData(transfer.New(transfer.NewItem(plain, transfer.Bytes(transfer.HTML, []byte(body.String())))))
}

// Extract a small allowlist of presentation attributes. Never import HTML,
// links, formulas, event handlers, external styles or other active content.
func pasteGridFormat(raw []byte, cfg, data O, r, c, h, w int) O {
	if len(raw) == 0 || len(raw) > 4<<20 || w*h > 10000 {
		return nil
	}
	z := dom.NewTokenizer(bytes.NewReader(raw))
	row, col := -1, -1
	var out O
	for {
		token := z.Next()
		if token == dom.ErrorToken {
			break
		}
		if token != dom.StartTagToken {
			continue
		}
		t := z.Token()
		if t.Data == "tr" {
			row++
			col = -1
			continue
		}
		if (t.Data != "td" && t.Data != "th") || row < 0 || row >= h {
			continue
		}
		col++
		if col >= w {
			continue
		}
		st := O{}
		for _, a := range t.Attr {
			if a.Key != "style" {
				continue
			}
			for _, entry := range strings.Split(a.Val, ";") {
				key, val, ok := strings.Cut(entry, ":")
				key = strings.ToLower(strings.TrimSpace(key))
				val = strings.TrimSpace(val)
				if !ok || len(val) > 100 || strings.ContainsAny(val, ";:(){}\\") {
					continue
				}
				switch strings.ToLower(strings.TrimSpace(key)) {
				case "color", "background-color":
					if len(val) == 7 && val[0] == '#' {
						if _, err := strconv.ParseUint(val[1:], 16, 32); err == nil {
							if key == "color" {
								st["color"] = val
							} else {
								st["bg"] = val
							}
						}
					}
				case "font-weight":
					if val == "bold" {
						val = "700"
					}
					if n, err := strconv.Atoi(val); err == nil && n >= 100 && n <= 900 {
						st["fontWeight"] = n
					}
				case "font-style":
					st["italic"] = val == "italic"
				case "text-decoration":
					st["underline"] = val == "underline"
				case "font-family":
					st["fontFamily"] = strings.Trim(val, "\"'")
				case "font-size":
					num, err := strconv.ParseFloat(strings.TrimSuffix(strings.TrimSuffix(val, "px"), "pt"), 64)
					if strings.HasSuffix(val, "pt") {
						num *= 4. / 3
					}
					if err == nil && num > 0 && num < 1024 {
						st["fontSize"] = num
					}
				case "text-align":
					if val == "left" || val == "center" || val == "right" {
						st["align"] = val
					}
				}
			}
		}
		if len(st) > 0 {
			if out == nil {
				out = store.With(cfg, O{"cellStyles": maps.Clone(store.Obj(cfg["cellStyles"]))})
				if out["cellStyles"] == nil || store.Obj(out["cellStyles"]) == nil {
					out["cellStyles"] = O{}
				}
			}
			cell := store.CellKey(store.GridRow(data, r+row)["id"], store.Str(store.GridColumn(data, c+col)["id"]))
			styles := store.Obj(out["cellStyles"])
			styles[cell] = store.With(store.Obj(styles[cell]), st)
		}
	}
	return out
}
func (e *nativeEditor) pasteGrid(n *stage.Node, r, c int, valuesOnly bool) error {
	cb := e.ctx.Clipboard()
	m, w, err := parseGridText(cb.Text())
	if err != nil {
		return err
	}
	g := stage.TableGrid(n)
	row, col := g.Keys(r, c)
	edit := O{"kind": "paste", "row_id": row, "column_id": col, "values": m, "expand": true}
	change := gridBatch{edits: []any{edit}}
	after, err := store.EditGrid(n.Dataset, change.edits)
	if err != nil {
		return err
	}
	if !valuesOnly && n.Kind == "table" {
		if src, err := cb.Data(transfer.HTML).Read(transfer.HTML); err == nil {
			change.formats = pasteGridFormat(src, n.Data, after, r, c, len(m), w)
		}
	}
	expand := r+len(m) > g.Rows || c+w > g.Columns
	change.confirm = expand || len(m)*w >= 12 || change.formats != nil
	change.summary = fmt.Sprintf(e.h.prefs.T("gridPasteReview"), gridCellName(r, c), gridCellName(r+len(m)-1, c+w-1), len(m), w)
	if expand {
		change.summary += " · " + e.h.prefs.T("gridWillGrow")
	}
	var lines []string
	for _, line := range m[:min(4, len(m))] {
		var parts []string
		for _, v := range store.List(line)[:min(w, 6, len(store.List(line)))] {
			chunk := []rune(store.GridString(v))
			parts = append(parts, string(chunk[:min(18, len(chunk))]))
		}
		lines = append(lines, strings.Join(parts, "  │  "))
	}
	change.preview = strings.Join(lines, "\n")
	return e.gridEdit(n, change)
}
