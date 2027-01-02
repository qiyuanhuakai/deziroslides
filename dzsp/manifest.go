package dzsp

import (
	"bytes"
	"context"
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

type Requirement struct {
	Capabilities []string `json:"capabilities,omitempty"`
}
type Dependency struct {
	ID    string `json:"id"`
	Range string `json:"version_range"`
}

type Manifest struct {
	Format        string            `json:"format"`
	FormatVersion int               `json:"format_version"`
	ID            string            `json:"id"`
	Version       string            `json:"version"`
	Name          map[string]string `json:"display_name"`
	LicenseFile   string            `json:"license_file"`
	Requires      Requirement       `json:"requires,omitempty"`
	Dependencies  []Dependency      `json:"dependencies,omitempty"`
	Exports       []Export          `json:"exports"`
	Checksums     string            `json:"checksums"`
	Renames       map[string]string `json:"renames,omitempty"`
}
type Export struct {
	Playback     string            `json:"playback,omitempty"`
	ID           string            `json:"id"`
	Kind         string            `json:"kind"`
	Path         string            `json:"path"`
	Name         map[string]string `json:"display_name,omitempty"`
	Description  string            `json:"description,omitempty"`
	Schema       string            `json:"schema,omitempty"`
	Output       string            `json:"output,omitempty"`
	OutputSchema string            `json:"output_schema,omitempty"`
	Portability  string            `json:"portability"`
	Keywords     []string          `json:"keywords,omitempty"`
	Guide        string            `json:"guide,omitempty"`
	Preview      string            `json:"preview,omitempty"`
	Sample       string            `json:"sample,omitempty"`
	Editable     []string          `json:"editable,omitempty"`
	Requires     Requirement       `json:"requires,omitempty"`
	Entry        string            `json:"entry,omitempty"`
	Uses         []File            `json:"uses,omitempty"`
	Definition   string            `json:"definition,omitempty"`
}
type File struct {
	Path             string `json:"path"`
	Kind             string `json:"kind"`
	License          string `json:"license,omitempty"`
	Credit           string `json:"credit,omitempty"`
	NoRedistribution bool   `json:"no_redistribution,omitempty"`
}
type item struct {
	meta       Export
	desc       core.Descriptor
	script     *Script
	definition *reaction.Definition
	rule       *rule
	static     *core.Snapshot
	assets     map[string]core.Resource
}

const GeneratorAPI = "lua.generator.v1"

var function = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]{0,63}$")

func validText(b []byte) bool { return utf8.Valid(b) && !bytes.ContainsAny(b, "\x00\x1b") }
func imageType(name string, b []byte) string {
	switch path.Ext(name) {
	case ".jpeg", ".jpg":
		if bytes.HasPrefix(b, []byte{255, 216, 255}) {
			return "image/jpeg"
		}
	case ".png":
		if bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")) {
			return "image/png"
		}
	case ".webp":
		if len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP" {
			return "image/webp"
		}
	case ".gif":
		if bytes.HasPrefix(b, []byte("GIF89a")) || bytes.HasPrefix(b, []byte("GIF87a")) {
			return "image/gif"
		}
	}
	return ""
}
func checkPayload(name, kind string, b []byte) bool {
	if len(b) == 0 {
		return false
	}
	ext := path.Ext(name)
	switch kind {
	case "license":
		return (name == "LICENSE" || ext == ".txt" || ext == ".md") && len(b) < 1<<20 && validText(b) && len(bytes.TrimSpace(b)) > 0
	case "guide":
		return (ext == ".txt" || ext == ".md") && validText(b)
	case "schema", "component", "rule", "recipe", "events", "style", "mapping", "test", "definition", "dataset":
		var data any
		return ext == ".json" && contract.Decode(b, &data, 16<<20) == nil && data != nil
	case "asset", "preview":
		return imageType(name, b) != ""
	case "template", "scene", "example":
		if kind == "example" && strings.HasSuffix(name, ".deziro.json") {
			var raw contract.Object
			return contract.Decode(b, &raw, 16<<20) == nil && raw["schemaVersion"] != nil && raw["sourceFormat"] == nil
		}
		if kind == "example" && ext == ".json" {
			var body Example
			return contract.Decode(b, &body, 16<<20) == nil && body.Valid()
		}
		return ext == map[string]string{"template": ".dzst", "scene": ".dzss", "example": ".dzs"}[kind] && bytes.HasPrefix(b, []byte("PK\x03\x04"))
	case "generator", "handler":
		return ext == ".lua" && len(b) <= 256<<10 && validText(b) && len(bytes.TrimSpace(b)) != 0
	}
	return false
}

type declarations map[string]string

func (s *state) declare(name, role string, seen declarations) error {
	if name == "" || name == ManifestFile || name == ChecksumsFile {
		return bad(name, "expected a payload path")
	}
	if prev, ok := seen[name]; ok {
		if prev == role || prev == "asset" && role == "preview" || prev == "preview" && role == "asset" {
			return nil
		}
		return bad(name, "incompatible roles for one payload")
	}
	if !checkPayload(name, role, s.files[name]) {
		return bad(name, "invalid or missing "+role+" payload")
	}
	seen[name] = role
	return nil
}

func (s *state) check(ctx context.Context) error {
	if err := contract.Decode(s.files[ManifestFile], &s.manifest, 1<<20); err != nil {
		return bad(ManifestFile, err.Error())
	}
	m := s.manifest
	s.id.ID = m.ID
	s.id.Version = m.Version
	if !s.id.Valid() || m.Format != "dzsp" || m.FormatVersion != 1 || m.Checksums != ChecksumsFile || len(m.Exports) == 0 || len(m.Exports) > 1024 || len(m.Dependencies) > 64 || len(m.Name) == 0 || len(m.Name) > 64 || len(m.Requires.Capabilities) > 256 {
		return bad(ManifestFile, "invalid format, package identity or manifest size")
	}
	for k, v := range m.Name {
		if !contract.Key(k) || !contract.Label(v, 256) || strings.TrimSpace(v) == "" {
			return bad("display_name", "invalid locale or name")
		}
	}
	for i, c := range m.Requires.Capabilities {
		if !contract.Key(c) || slices.Contains(m.Requires.Capabilities[:i], c) {
			return bad(c, "invalid capability")
		}
	}
	deps := map[string]bool{}
	for _, dep := range m.Dependencies {
		if _, ok := parseRange(dep.Range); !ok || !core.PackageID(dep.ID) || deps[dep.ID] {
			return bad(dep.ID, "invalid dependency or version range")
		}
		deps[dep.ID] = true
	}
	seen := declarations{ManifestFile: "manifest", ChecksumsFile: "checksums"}
	if err := s.declare(m.LicenseFile, "license", seen); err != nil {
		return err
	}
	exports := map[string]bool{}
	compiledSize := 0
	for _, x := range m.Exports {
		if err := ctx.Err(); err != nil {
			return err
		}
		if !contract.Key(x.ID) || exports[x.ID] || !core.Kind(x.Kind) || len(x.Uses) > 512 {
			return bad(x.ID, "invalid or repeated export")
		}
		exports[x.ID] = true
		// Repeated references cannot multiply a small package into unbounded work.
		for _, p := range []string{x.Path, x.Schema, x.OutputSchema, x.Definition, x.Sample} {
			compiledSize += len(s.files[p])
		}
		if compiledSize > MaxExpanded {
			return budget(x.ID, "export expansion limit")
		}
		it, err := s.checkItem(ctx, x, seen)
		if err != nil {
			d := contract.Explain(err)
			d.Ref = m.ID + "/" + x.ID
			return d
		}
		s.items = append(s.items, it)
	}
	// A public control is an optional, local export. Its absence in a
	// data-only host must never disable the static component.
	for _, x := range m.Exports {
		if x.Playback == "" {
			continue
		}
		if (x.Kind != "component" && x.Kind != "generator") || !sceneOutput(x.Output) || !contract.Key(x.Playback) {
			return bad(x.ID, "only scene components can opt into a local playback handler")
		}
		ok := false
		for _, t := range s.items {
			if t.meta.ID == x.Playback && t.definition != nil && t.definition.Public && t.definition.ID == x.Playback && len(t.meta.Uses) == 0 {
				ok = true
				break
			}
		}
		if !ok {
			return bad(x.ID, "missing public, self-contained playback handler")
		}
	}
	for _, k := range contract.Sorted(m.Renames) {
		if !contract.Key(k) || exports[k] || !exports[m.Renames[k]] {
			return bad(k, "invalid migration alias")
		}
	}
	if len(seen) != len(s.files) {
		for _, k := range contract.Sorted(s.files) {
			if seen[k] == "" {
				return bad(k, "undeclared payload")
			}
		}
	}
	return nil
}
func (s *state) checkItem(ctx context.Context, x Export, seen declarations) (item, error) {
	var it item
	for _, p := range [][2]string{{x.Path, x.Kind}, {x.Schema, "schema"}, {x.Guide, "guide"}, {x.Preview, "preview"}, {x.Sample, "test"}, {x.OutputSchema, "schema"}, {x.Definition, "definition"}} {
		if p[0] != "" {
			if err := s.declare(p[0], p[1], seen); err != nil {
				return it, err
			}
		}
	}
	d := core.Descriptor{Package: s.id, ID: x.ID, Kind: x.Kind, Name: x.Name, Description: x.Description, Keywords: x.Keywords, Input: core.Schema{Type: "object"}, Output: x.Output, Requires: x.Requires.Capabilities, Editable: x.Editable, Deterministic: true, Portability: x.Portability, Definition: s.hashes[x.Path]}
	if len(d.Name) == 0 {
		d.Name = map[string]string{"en": x.ID}
	}
	if x.Schema != "" {
		if err := contract.Decode(s.files[x.Schema], &d.Input, 1<<20); err != nil {
			return it, bad(x.Schema, err.Error())
		}
	}
	if x.OutputSchema != "" {
		d.OutputSchema = &core.Schema{}
		if err := contract.Decode(s.files[x.OutputSchema], d.OutputSchema, 1<<20); err != nil {
			return it, bad(x.OutputSchema, err.Error())
		}
	}
	if err := d.Check(); err != nil {
		return it, bad(x.ID, err.Error())
	}
	if x.Sample != "" {
		var sample core.Object
		if err := contract.Decode(s.files[x.Sample], &sample, 6<<20); err != nil || sample == nil || d.Validate(sample) != nil {
			return it, bad(x.Sample, "expected a valid independent example for this input schema")
		}
	}
	it.meta = x
	it.desc = d
	it.assets = map[string]core.Resource{}
	uses := map[string]bool{}
	for _, file := range x.Uses {
		if uses[file.Path] || !slices.Contains([]string{"asset", "style", "guide", "test", "dataset"}, file.Kind) || !contract.Label(file.Credit, 1024) || !contract.Label(file.License, 4096) {
			return it, bad(file.Path, "invalid use or payload metadata")
		}
		uses[file.Path] = true
		if err := s.declare(file.Path, file.Kind, seen); err != nil {
			return it, err
		}
		if file.Kind == "asset" {
			data := s.files[file.Path]
			it.assets[s.hashes[file.Path]] = core.Resource{Data: data, MIME: imageType(file.Path, data), License: file.License, Credit: file.Credit, NoRedistribution: file.NoRedistribution}
		}
	}
	src := s.files[x.Path]
	if x.Kind != "generator" && x.Kind != "handler" && x.Entry != "" || x.Kind != "handler" && x.Definition != "" {
		return it, bad(x.ID, "unexpected executable metadata")
	}
	switch x.Kind {
	case "example":
		if strings.HasSuffix(x.Path, ".deziro.json") {
			if x.Output != "dzs.document.v1" {
				return it, bad(x.ID, "unexpected document type")
			}
		} else if path.Ext(x.Path) == ".json" {
			var body Example
			if err := contract.Decode(src, &body, 16<<20); err != nil || x.Output != body.Format {
				return it, bad(x.ID, "example type mismatch")
			}
		}
	case "handler", "generator":
		api := GeneratorAPI
		if x.Kind == "handler" {
			api = reaction.Capability
		}
		if !function.MatchString(x.Entry) || !slices.Contains(x.Requires.Capabilities, api) && !slices.Contains(s.manifest.Requires.Capabilities, api) {
			return it, bad(x.ID, "expected declared role and entry")
		}
		if x.Kind == "handler" {
			var h reaction.Definition
			if x.Output != reaction.Capability || x.Definition == "" || contract.Decode(s.files[x.Definition], &h, reaction.MaxBytes) != nil || h.Source != "" || h.Entry != x.Entry || h.SHA256 != d.Definition || h.Check() != nil {
				return it, bad(x.ID, "invalid playback declaration")
			}
			it.definition = &h
		} else {
			if x.Schema == "" || !(sceneOutput(x.Output) || x.Output == "records.v1" && d.OutputSchema != nil) {
				return it, bad(x.ID, "missing input schema or unsupported generator output")
			}
			it.script = &Script{Package: s.id, ID: x.ID, Entry: x.Entry, Digest: d.Definition, Role: api}
		}
	case "component", "rule", "recipe", "mapping", "events":
		if x.Schema == "" || x.Kind == "mapping" && d.OutputSchema == nil || x.Kind != "mapping" && !sceneOutput(x.Output) {
			return it, bad(x.ID, "missing schema or invalid output kind")
		}
		if slices.Contains(x.Requires.Capabilities, "wasm.algorithm.v1") {
			it.desc.Unavailable = core.NotSupported(d.Ref(), []string{"wasm.algorithm.v1"})
			return it, nil
		}
		var header struct {
			Format string `json:"format"`
		}
		if err := json.Unmarshal(src, &header); err != nil {
			return it, bad(x.Path, err.Error())
		}
		if header.Format == "rules.v1" {
			r, err := parseRule(src, d)
			if err != nil {
				return it, err
			}
			it.rule = r
		} else {
			if x.Kind == "mapping" {
				return it, bad(x.Path, "mapping requires a typed rule")
			}
			snap, err := it.decode(ctx, src)
			if err != nil {
				return it, bad(x.Path, err.Error())
			}
			validation, err := core.Open(ctx, snap)
			if err != nil {
				return it, bad(x.Path, err.Error())
			}
			validation.Close()
			it.static = &snap
		}
	}
	return it, nil
}
func sceneOutput(v string) bool { return v == core.Format || v == "events.v1" }
