// Package extract builds an independent DZSP in memory. A package export
// crosses this boundary only by a verified manifest reference. Document
// data is reserved for the local comparison; it never becomes a fixture.
package extract

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaext"
)

type Request struct {
	Scene, Component        string
	Static, Dry, Generators bool
	Options                 compose.Options
	Preview                 func(context.Context, *store.Plan) ([]byte, error)
}
type Report struct {
	ID            string   `json:"package_id,omitempty"`
	Export        string   `json:"export,omitempty"`
	Scene         string   `json:"scene"`
	Mode          string   `json:"mode"`
	Members       int      `json:"members"`
	Stops         int      `json:"sample_stops,omitempty"`
	Events        int      `json:"sample_events,omitempty"`
	Fields        []string `json:"inputs,omitempty"`
	Files         []string `json:"files,omitempty"`
	Excluded      []string `json:"excluded"`
	Warnings      []string `json:"warnings,omitempty"`
	License       string   `json:"license,omitempty"`
	SourceChecked bool     `json:"source_checked"`
	SampleChecked bool     `json:"sample_checked"`
	Approval      bool     `json:"generator_required"`
	SHA256        string   `json:"sha256,omitempty"`
	Written       bool     `json:"written"`
}

func blocked(path, reason string) error {
	d := contract.Error("not_extractable", path, reason)
	d.Hint = "Choose --static for a local layout draft with placeholder content."
	return d
}

type selection struct {
	sc    store.O
	owner string
	unit  *compose.Instance
}

func find(h store.Snapshot, q Request) (selection, error) {
	var out selection
	if h.Plan == nil || !contract.Key(q.Component) {
		return out, contract.Error("invalid_input", "component", "use the stable binding or component key")
	}
	for _, v := range store.List(h.Doc["scenes"]) {
		sc := store.Obj(v)
		if q.Scene != "" && sc["id"] != q.Scene {
			continue
		}
		for _, r := range store.List(sc[compose.Bindings]) {
			raw := store.Obj(r)
			if raw["id"] != q.Component && store.Find(raw, "packages", q.Component) == nil {
				continue
			}
			if out.sc != nil {
				return out, contract.Error("ambiguous_binding", "component", "select one scene with --scene and one component")
			}
			id := store.Str(raw["id"])
			b, e := compose.Read(sc, id)
			if e != nil {
				return out, e
			}
			out = selection{sc: sc, owner: b.ID}
			for i, a := range b.Packages {
				if a.ID == q.Component {
					if out.unit != nil {
						return out, contract.Error("ambiguous_binding", "component", "duplicate member")
					}
					out.unit = &b.Packages[i]
				}
			}
		}
	}
	if out.sc == nil {
		return out, contract.Error("missing_binding", "component", "component not found in selected scenes")
	}
	return out, nil
}

func Build(ctx context.Context, h store.Snapshot, q Request) ([]byte, Report, error) {
	s, err := find(h, q)
	r := Report{Scene: store.Str(s.sc["id"]), Excluded: []string{"author_source", "document_inputs", "datasets", "annotations", "manual_content", "paths", "speaker_notes", "playback_scripts"}}
	if err != nil {
		return nil, r, err
	}
	for _, raw := range store.List(store.Obj(s.sc["base"])["elements"]) {
		if s.match(store.Obj(raw)) {
			r.Members++
		}
	}
	if q.Static {
		return draft(ctx, s, q, r)
	}
	if s.unit == nil {
		return nil, r, blocked("component", "whole author programs cannot be redistributed as package functions")
	}
	unit := s.unit
	origin := unit.Origin
	sess, err := q.Options.Manager.OpenLocked(ctx, origin, dzsp.AllowExtensions())
	if err != nil {
		return nil, r, blocked("component", err.Error())
	}
	defer sess.Close()
	config, err := sess.Package.Manifest()
	if err != nil {
		return nil, r, err
	}
	if len(config.Dependencies) != 0 || len(origin.Dependencies) != 0 {
		return nil, r, blocked("dependencies", "extract a self-contained export or resolve and review each external license first")
	}
	n := slices.IndexFunc(config.Exports, func(v dzsp.Export) bool { return v.ID == origin.Export })
	if n < 0 {
		return nil, r, blocked("component", "no matching export")
	}
	meta := config.Exports[n]
	if meta.Portability != "portable" || !slices.Contains([]string{"component", "generator", "recipe", "events", "rule"}, meta.Kind) {
		return nil, r, blocked("component", "only portable components with no live code are reusable")
	}
	desc, err := sess.Package.Describe(meta.ID)
	if err != nil || desc.Definition != origin.Definition {
		return nil, r, blocked("definition", "source digest differs")
	}
	effective, err := desc.Input.Resolve(unit.Input)
	if err != nil {
		return nil, r, err
	}
	if hash, err := contract.Hash(effective); err != nil || hash != origin.InputHash {
		return nil, r, blocked("input", "saved result does not match current inputs")
	}
	r.Fields = contract.Sorted(desc.Input.Properties)
	r.Mode = "component"
	r.Export = meta.ID
	r.Approval = meta.Kind == "generator"
	sample, err := sess.Package.Sample(meta.ID)
	if err != nil {
		return nil, r, err
	}
	if err = desc.Validate(sample); err != nil {
		return nil, r, blocked("sample", "no valid independent input example")
	}
	files, meta, err := portableFiles(sess.Package, config, meta, sample)
	if err != nil {
		return nil, r, err
	}
	r.License = "LicenseRef-MITNC-1.0"
	r.Warnings = []string{"Reuses the declared component with a synthetic example. Original values, document changes and placement are excluded."}
	root := manifest(meta, config.Requires)
	r.ID = root.ID
	if r.Approval && (!q.Generators || q.Options.Runner == nil) {
		if q.Dry {
			r.Files = contract.Sorted(files)
			r.Warnings = append(r.Warnings, "No code was run. The original-input comparison and preview require --allow-generator.")
			return nil, r, nil
		}
		return nil, r, contract.Error("permission_denied", "generator", "use --allow-generator for a local comparison and sample generation, or --static")
	}
	var executor dzsp.Executor
	if r.Approval {
		vm := luaext.New(ctx, q.Options.Runner, q.Options.Limits)
		defer vm.Close()
		executor = vm
	}
	// Build the isolated copy before comparing anything supplied by the
	// document. Do not add the new identity to the installed index.
	packed, err := pack(ctx, root, files)
	if err != nil {
		return nil, r, err
	}
	isolated, err := open(ctx, packed)
	if err != nil {
		return nil, r, err
	}
	defer isolated.Close()
	left, err := sess.Build(ctx, meta.ID, unit.Input, "source", executor)
	if err != nil {
		return nil, r, err
	}
	right, err := isolated.Build(ctx, meta.ID, unit.Input, "isolated", executor)
	if err != nil {
		return nil, r, err
	}
	if !equalModel(left, right) {
		return nil, r, blocked("result", "isolated result differs from source or embeds live handlers")
	}
	r.SourceChecked = true
	model, err := isolated.Build(ctx, meta.ID, sample, "example", executor)
	if err != nil {
		return nil, r, err
	}
	return finish(ctx, q, r, root, files, sample, model, executor)
}

func (s selection) match(el store.O) bool {
	if compose.Owner(el) != s.owner {
		return false
	}
	return s.unit == nil || s.owner == s.unit.ID || el["x-component"] == s.unit.ID
}
func open(ctx context.Context, raw []byte) (*pkgmanager.Session, error) {
	p, err := dzsp.OpenContext(ctx, bytes.NewReader(raw), int64(len(raw)), dzsp.AllowExtensions())
	if err != nil {
		return nil, err
	}
	return &pkgmanager.Session{Package: p}, nil
}

func manifest(e dzsp.Export, requires dzsp.Requirement) dzsp.Manifest {
	// An extraction is never presented as the original publisher.
	key, _ := contract.Hash(e)
	return dzsp.Manifest{Format: "dzsp", FormatVersion: 1, ID: "local.extract.p" + key[:18], Version: "1.0.0",
		Name: map[string]string{"en": "Local component", "zh": "本地组件"}, Requires: requires, LicenseFile: "LICENSE", Checksums: dzsp.ChecksumsFile, Exports: []dzsp.Export{e}}
}
func pack(ctx context.Context, m dzsp.Manifest, files map[string][]byte) ([]byte, error) {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	files[dzsp.ManifestFile] = b
	if files["agent.md"] == nil {
		files["agent.md"] = []byte("Independent sample. No original user inputs.\n")
	}
	return dzsp.Pack(ctx, files)
}
func equalModel(a, b core.Snapshot) bool {
	if len(a.Handlers) > 0 || len(b.Handlers) > 0 {
		return false
	}
	a.Source = nil
	b.Source = nil
	x, err := contract.Hash(a)
	y, e := contract.Hash(b)
	return err == nil && e == nil && x == y
}
func finish(ctx context.Context, q Request, r Report, m dzsp.Manifest, files map[string][]byte, sample core.Object, model core.Snapshot, executor dzsp.Executor) ([]byte, Report, error) {
	if len(model.Handlers) != 0 {
		return nil, r, blocked("handlers", "live code is outside this export")
	}
	if q.Preview == nil {
		return nil, r, blocked("preview", "native preview unavailable")
	}
	plan, err := compose.SamplePlan(ctx, model)
	if err != nil {
		return nil, r, err
	}
	image, err := q.Preview(ctx, plan)
	if err != nil {
		return nil, r, err
	}
	files["preview.png"] = image
	e := &m.Exports[0]
	e.Preview = "preview.png"
	e.Uses = append(e.Uses, dzsp.File{Kind: "test", Path: "tests/expected.json"})
	r.Events = len(model.Events)
	r.Stops = len(plan.Steps)
	model.Source = nil
	hash, err := contract.Hash(model)
	if err != nil {
		return nil, r, err
	}
	files["tests/expected.json"], err = json.MarshalIndent(core.Object{"model_sha256": hash, "events": r.Events, "stops": r.Stops}, "", "  ")
	if err != nil {
		return nil, r, err
	}
	// The installed identity also changes with the exported definition or
	// resources, so an edited component does not shadow an older extraction.
	id, err := contract.Hash(files)
	if err != nil {
		return nil, r, err
	}
	m.ID = "local.extract.p" + id[:18]
	r.ID = m.ID
	files["agent.md"] = []byte(fmt.Sprintf("Use %s/%s with %s. Mode: %s.\nInputs: %s. See tests/expected.json. No author data or source code is provided.\n", m.ID, e.ID, e.Sample, r.Mode, strings.Join(r.Fields, ", ")))
	raw, err := pack(ctx, m, files)
	if err != nil {
		return nil, r, err
	}
	fresh, err := open(ctx, raw)
	if err != nil {
		return nil, r, err
	}
	defer fresh.Close()
	check, err := fresh.Build(ctx, e.ID, sample, "check", executor)
	if err != nil {
		return nil, r, err
	}
	if !equalModel(model, check) {
		return nil, r, blocked("example", "independent sample does not round trip")
	}
	// Close the package and verify that the final output has no callbacks.
	fresh.Close()
	data, err := check.Bytes()
	if err != nil {
		return nil, r, err
	}
	var decoded core.Snapshot
	if err = json.Unmarshal(data, &decoded); err != nil {
		return nil, r, err
	}
	scene, err := core.Open(ctx, decoded)
	if err != nil {
		return nil, r, err
	}
	defer scene.Close()
	if _, err = scene.Step(len(decoded.Stops)); err != nil {
		return nil, r, err
	}
	r.SampleChecked = true
	r.Files = append(contract.Sorted(files), dzsp.ChecksumsFile)
	r.SHA256 = contract.Digest(raw)
	return raw, r, nil
}
