package app

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// Form state is independent of the widget tree. Expanding a group, changing
// the language or reopening a preview cannot reset a hidden input.
type libraryField struct {
	key, label                   string
	spec                         contract.Schema
	text                         *inputValue
	optional, deep, color, lines bool
	enabled                      *ui.Signal[bool]
}
type libraryForm struct {
	schema contract.Schema
	fields []*libraryField
}

func authorSchema(b *compose.Binding) contract.Schema {
	props := map[string]contract.Schema{}
	for _, p := range b.Parameters {
		kind := p.Kind
		if kind == "color" {
			kind = "string"
		}
		x := contract.Schema{Type: kind, Title: p.Label, Default: p.Default, Minimum: p.Min, Maximum: p.Max, Enum: p.Options}
		if kind == "string" {
			x.MaxLength = contract.Ptr(1024)
		}
		props[p.ID] = x
	}
	return contract.Record(props)
}
func newLibraryForm(spec contract.Schema, data O) *libraryForm {
	out := &libraryForm{schema: spec}
	for _, key := range contract.Sorted(spec.Properties) {
		p := spec.Properties[key]
		v, exists := data[key]
		if !exists {
			v = p.Default
		}
		f := &libraryField{key: key, label: cmp.Or(p.Title, key), spec: p, optional: p.Default == nil && !slices.Contains(spec.Required, key), enabled: ui.NewSignal(v != nil)}
		if p.Unit != "" {
			f.label += " (" + p.Unit + ")"
		}
		switch p.Type {
		case "object", "array":
			f.deep = true
			if p.Type == "array" && p.Items != nil && p.Items.Type == "string" {
				f.lines = true
				for _, it := range store.List(v) {
					if store.Str(it) == "" || strings.ContainsAny(store.Str(it), "\n\r") {
						f.lines = false
						break
					}
				}
				f.deep = !f.lines
			}
		case "string":
			_, err := s.ParseHex(store.Str(v))
			f.color = strings.HasPrefix(store.Str(v), "#") && err == nil
		}
		if v == nil {
			if len(p.Enum) != 0 {
				v = p.Enum[0]
			} else {
				switch p.Type {
				case "boolean":
					v = false
				case "object":
					v = O{}
				case "array":
					v = []any{}
				default:
					v = ""
				}
			}
		}
		f.text = ui.NewSignal(f.display(v))
		out.fields = append(out.fields, f)
	}
	return out
}
func (f *libraryField) display(v any) string {
	if f.lines {
		items := []string{}
		for _, it := range store.List(v) {
			items = append(items, store.Str(it))
		}
		return strings.Join(items, "\n")
	}
	if f.deep {
		raw, _ := json.Marshal(v)
		if len(raw) > 32<<10 {
			return string(raw)
		}
		return indentJSON(v)
	}
	return fmt.Sprint(v)
}
func (f *libraryField) read() (any, error) {
	value := f.text.Peek()
	p := f.spec
	var v any
	var err error
	switch {
	case f.lines:
		a := []any{}
		if value != "" {
			for _, line := range strings.Split(strings.TrimSuffix(strings.ReplaceAll(value, "\r\n", "\n"), "\n"), "\n") {
				a = append(a, line)
			}
		}
		v = a
	case f.deep:
		err = contract.Decode([]byte(value), &v, 12<<20)
	case p.Type == "number" || p.Type == "integer":
		v, err = strconv.ParseFloat(strings.TrimSpace(value), 64)
	case p.Type == "boolean":
		v, err = strconv.ParseBool(value)
	default:
		v = value
	}
	if err != nil {
		return nil, contract.Error("invalid_input", f.key, err.Error())
	}
	if err = p.ValidateAt(f.key, v); err != nil {
		return nil, err
	}
	return v, nil
}
func (form *libraryForm) read() (O, error) {
	data := O{}
	for _, f := range form.fields {
		if f.optional && !f.enabled.Peek() {
			continue
		}
		v, err := f.read()
		if err != nil {
			return nil, err
		}
		data[f.key] = v
	}
	return form.schema.Resolve(data)
}

func readFieldData(ctx context.Context, path string, p contract.Schema) (any, error) {
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(path), "."))
	var value any
	if ext == "json" {
		if err := readCLIData(path, 6<<20, &value); err != nil {
			return nil, err
		}
	} else {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			return nil, contract.Error("invalid_input", "file", "expected a regular file")
		}
		value, err = batch.ReadRecords(ctx, file, ext, p)
		if err != nil {
			return nil, err
		}
	}
	if err := p.Validate(value); err != nil {
		return nil, err
	}
	return value, ctx.Err()
}

func (d *editDialog) packageData(f *libraryField) {
	ext := []string{"json"}
	if f.spec.Type == "array" && f.spec.Items != nil && f.spec.Items.Type == "object" {
		ext = append(ext, "csv", "tsv", "jsonl", "ndjson")
		d.hint(d.T("pkgColumns"))
	}
	edit := ui.NewSignal(false)
	ui.Row().Style(centeredRow).Children(func() {
		d.Button(d.T("pkgRows"), false, false, func() {
			if d.busy.Peek() {
				return
			}
			paths, err := d.openFile("pkgLoadInput", false, ext...)
			if err != nil || len(paths) == 0 {
				d.report(err)
				return
			}
			ctx := d.packageContext()
			var text string
			d.async(func() error {
				v, err := readFieldData(ctx, paths[0], f.spec)
				if err == nil {
					text = f.display(v)
				}
				return err
			}, func() { f.text.Set(text); edit.Set(len(text) <= 64<<10) })
		})
		ui.Dynamic(func() {
			if len(f.text.Get()) > 64<<10 && !edit.Get() {
				d.hint(d.T("pkgDataSize"))
				return
			}
			key := "pkgJSON"
			if edit.Get() {
				key = "close"
			}
			d.Button(d.T(key), false, false, func() { edit.Set(!edit.Peek()) })
		})
	})
	ui.Dynamic(func() {
		if edit.Get() {
			d.Area(f.label, f.text, false, true).Style(s.Width(s.Fill), s.Height(164))
			return
		}
		value := f.text.Get()
		snippet := []rune(value[:min(640, len(value))])
		summary := strings.Join(strings.Fields(string(snippet)), " ")
		ui.Text(summary).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(s.Palette.TextMuted))
	})
}
func (d *editDialog) packageField(f *libraryField) {
	if f.optional {
		d.Toggle(fmt.Sprintf(d.T("pkgFieldOptional"), f.label), f.enabled.Peek(), f.enabled.Set)
	}
	ui.Dynamic(func() {
		if f.optional && !f.enabled.Get() {
			return
		}
		p := f.spec
		if !f.color && p.Type != "boolean" {
			d.headerText(f.label)
		}
		d.hint(p.Description)
		switch {
		case f.deep:
			d.packageData(f)
		case f.lines:
			d.hint(d.T("pkgDataText"))
			d.Area(f.label, f.text, false, false).Style(s.Width(s.Fill), s.Height(112))
		case len(p.Enum) > 0:
			options := []desktop.Choice{}
			for _, v := range p.Enum {
				key := fmt.Sprint(v)
				options = append(options, desktop.Choice{ID: key, Label: key})
			}
			d.Select(f.label, f.text.Peek(), options, f.text.Set).Style(s.Width(s.Fill))
		case p.Type == "boolean":
			d.Toggle(f.label, f.text.Peek() == "true", func(v bool) { f.text.Set(strconv.FormatBool(v)) })
		case f.color:
			d.colorInput(f.label, f.text, "#3374dd")
		case p.Type == "string" && (f.key == "assetId" || f.key == "asset_id" || f.key == "resource_id"):
			choices := []desktop.Choice{}
			for _, r := range store.List(d.deck()["assets"]) {
				a := store.Obj(r)
				if key := recID(a); key != "" && !store.IsPrivate(a) {
					choices = append(choices, desktop.Choice{ID: key, Label: cmp.Or(store.Str(a["name"]), key)})
				}
			}
			if key := f.text.Peek(); key != "" && !slices.ContainsFunc(choices, func(c desktop.Choice) bool { return c.ID == key }) {
				choices = append(choices, desktop.Choice{ID: key, Label: key})
			}
			if len(choices) > 0 {
				d.Select(f.label, f.text.Peek(), choices, f.text.Set).Style(s.Width(s.Fill))
			} else {
				d.Field(f.label, f.text).Style(s.Width(s.Fill))
			}
		case p.Type == "string" && (len(f.text.Peek()) > 90 || strings.Contains(f.text.Peek(), "\n")):
			d.Area(f.label, f.text, false, false).Style(s.Width(s.Fill), s.Height(80))
		default:
			d.Field(f.label, f.text).Style(s.Width(s.Fill))
			var span []string
			if p.Minimum != nil {
				span = append(span, "≥ "+fmt.Sprint(*p.Minimum))
			}
			if p.Maximum != nil {
				span = append(span, "≤ "+fmt.Sprint(*p.Maximum))
			}
			d.hint(strings.Join(span, "   "))
		}
	})
}
func (d *editDialog) packageInputs(form *libraryForm) {
	if len(form.fields) == 0 {
		d.hint(d.T("pkgNoFields"))
		return
	}
	d.header("pkgInputs")
	var normal, advanced []*libraryField
	expand := false
	for _, f := range form.fields {
		if f.deep || f.optional || f.color {
			advanced = append(advanced, f)
			expand = expand || (!f.optional && f.spec.Default == nil && !f.enabled.Peek())
		} else {
			normal = append(normal, f)
		}
	}
	render := func(list []*libraryField) {
		for i := 0; i < len(list); {
			f := list[i]
			i++
			if f.deep || f.lines || i == len(list) || list[i].deep || list[i].lines {
				d.packageField(f)
				continue
			}
			g := list[i]
			i++
			d.pair(func() { d.packageField(f) }, func() { d.packageField(g) })
		}
	}
	render(normal)
	if len(advanced) != 0 {
		open := ui.NewSignal(expand || len(normal) == 0)
		d.Toggle(d.T("pkgExperts"), open.Peek(), open.Set)
		ui.Dynamic(func() {
			if open.Get() {
				render(advanced)
			}
		})
	}
}
