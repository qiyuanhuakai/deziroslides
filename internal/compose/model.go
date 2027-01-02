// Package compose turns authorized authoring inputs into ordinary, editable
// DZS primitives. No dependency on this package is needed to open or run the
// resulting presentation.
package compose

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/batch"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/authorinput"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

type O = store.O

const (
	Bindings   = authorinput.Bindings
	ownerKey   = "x-author"
	maxRecords = 32768
	maxBytes   = 32 << 20
)

type Options struct {
	selectionBudget *selectionBudget
	// Playback controls distribution only, never runtime permission. This
	// grant is ignored in author scripts and cannot be set by an export.
	Playback PlaybackChoice
	Manager  pkgmanager.Manager
	Memo     *Memo
	next     *Memo
	// Both approvals are provided by the host, never by the script. A false
	// value allows data-only use of exactly the named export.
	Exports map[string]bool
	// ExistingExportsOnly binds a UI regeneration to the exact component instances reviewed in the saved authoring source, including their dependencies.
	ExistingExportsOnly bool
	Runner              luahost.Runner
	Limits              luahost.Limits
	Tables              map[string]*batch.Table
}

func Local() Options { return Options{Manager: pkgmanager.User(), Runner: luahost.Process} }

type Request struct {
	Source     string  `json:"source"`
	Scene      string  `json:"scene_id,omitempty"`
	Binding    string  `json:"binding_id,omitempty"`
	Digest     string  `json:"source_digest,omitempty"`
	Parameters O       `json:"parameters,omitempty"`
	Seed       *uint32 `json:"seed,omitempty"`
}
type Parameter struct {
	ID      string   `json:"id"`
	Label   string   `json:"label,omitempty"`
	Kind    string   `json:"kind"`
	Mode    string   `json:"mode"`
	Default any      `json:"default"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Step    *float64 `json:"step,omitempty"`
	Options []any    `json:"options,omitempty"`
}
type Instance struct {
	Result *core.ResultInfo `json:"result,omitempty"`
	ID     string           `json:"id"`
	Input  O                `json:"input"`
	Origin core.Origin      `json:"origin"`
	X      float64          `json:"x,omitempty"`
	Y      float64          `json:"y,omitempty"`
	Scale  float64          `json:"scale,omitempty"`
}
type Binding struct {
	ID           string            `json:"id"`
	Kind         string            `json:"kind"`
	API          string            `json:"api"`
	Runtime      string            `json:"runtime,omitempty"`
	Source       string            `json:"source,omitempty"`
	SourceDigest string            `json:"source_digest"`
	InputDigest  string            `json:"input_digest"`
	Seed         *uint32           `json:"seed,omitempty"`
	Parameters   []Parameter       `json:"parameters,omitempty"`
	Values       O                 `json:"values,omitempty"`
	Packages     []Instance        `json:"packages,omitempty"`
	Datasets     map[string]string `json:"datasets,omitempty"`
	Nodes        map[string]string `json:"nodes,omitempty"`
	// Baseline stores the generated field fingerprints, not another copy
	// of sampled geometry. Each collection is keyed by member ID.
	Baseline map[string]O      `json:"baseline"`
	Order    map[string]string `json:"order,omitempty"`
	Pending  string            `json:"pending_digest,omitempty"`
}

func (b Binding) Ref() string {
	if b.Pending != "" {
		return b.Pending
	}
	return b.SourceDigest
}

type Description struct {
	ID         string            `json:"binding_id"`
	Scene      string            `json:"scene_id"`
	Kind       string            `json:"kind"`
	API        string            `json:"api"`
	Runtime    string            `json:"runtime,omitempty"`
	Digest     string            `json:"source_digest"`
	Built      string            `json:"built_digest,omitempty"`
	Input      string            `json:"input_digest"`
	Objects    int               `json:"members"`
	Parameters []Parameter       `json:"parameters,omitempty"`
	Values     O                 `json:"values,omitempty"`
	Sources    []core.Origin     `json:"sources,omitempty"`
	Datasets   map[string]string `json:"datasets,omitempty"`
	Status     string            `json:"status"`
	Reason     string            `json:"reason,omitempty"`
}
type Change struct {
	ID     string `json:"id"`
	Path   string `json:"path,omitempty"`
	Reason string `json:"reason"`
}
type Frame struct {
	Scene string  `json:"scene_id"`
	Step  string  `json:"step_id"`
	At    float64 `json:"at_ms"`
}
type Report struct {
	Playback    string   `json:"playback,omitempty"`
	ReusedNodes []string `json:"reused_nodes,omitempty"`
	Description
	Added     int                   `json:"added"`
	Updated   int                   `json:"updated"`
	Removed   int                   `json:"removed"`
	Reused    int                   `json:"reused"`
	Changes   []string              `json:"affected_ids,omitempty"`
	Preserved []Change              `json:"preserved,omitempty"`
	Conflicts []Change              `json:"conflicts,omitempty"`
	Review    bool                  `json:"requires_review"`
	Samples   []Frame               `json:"suggested_frames,omitempty"`
	Matches   []batch.Metrics       `json:"selections,omitempty"`
	Mappings  []batch.MappingReport `json:"mappings,omitempty"`
	Nodes     []string              `json:"recomputed_nodes,omitempty"`
	Pipeline  []batch.Stats         `json:"pipeline,omitempty"`
}
type Candidate struct {
	Head     store.Snapshot   `json:"-"`
	Commands []any            `json:"-"`
	Reports  []Report         `json:"scenes"`
	Review   bool             `json:"requires_review"`
	Metrics  *luahost.Metrics `json:"metrics,omitempty"`
}

func (c *Candidate) Preview(task store.Task) (*store.Plan, error) {
	p, res, err := c.Head.Candidate(c.Commands, task)
	if err == nil && len(res.Skipped) > 0 {
		return nil, contract.Error("protected", "commands", "at least one generated change was locked")
	}
	return p, err
}

func invalid(path, msg string) error { return contract.Error("invalid_output", path, msg) }
func budget(path string) error {
	return contract.Error("budget_exceeded", path, "authoring budget exceeded")
}
func decode(raw any, out any) error {
	data, err := json.Marshal(raw)
	if err != nil {
		return invalid("", err.Error())
	}
	return contract.Decode(data, out, maxBytes)
}
func record(v any) (O, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if len(raw) > maxBytes {
		return nil, budget("record")
	}
	return store.Parse(raw)
}
func fingerprint(v any) string { h, _ := contract.Hash(v); return h }
func sliceOf[S any](a []S) []any {
	r := make([]any, len(a))
	for i, t := range a {
		r[i] = t
	}
	return r
}

func Read(sc O, id string) (*Binding, error) {
	var b *Binding
	for _, raw := range store.List(sc[Bindings]) {
		if store.Obj(raw)["id"] != id {
			continue
		}
		if b != nil {
			return nil, contract.Error("ambiguous_binding", id, "multiple sources have this binding ID")
		}
		b = new(Binding)
		if err := decode(raw, b); err != nil {
			return nil, contract.Error("invalid_binding", id, err.Error())
		}
	}
	if b == nil {
		return nil, contract.Error("missing_binding", id, "select an existing authoring binding")
	}
	if !contract.Key(id) || b.API != luaauthor.API || !core.DigestKey(b.SourceDigest) || !core.DigestKey(b.InputDigest) || b.Baseline == nil {
		return nil, contract.Error("unsupported_binding", id, "update the host or use ordinary edits")
	}
	if b.Kind == "lua" {
		if b.Source == "" || contract.Digest([]byte(b.Source)) != b.Ref() {
			return nil, contract.Error("source_mismatch", id, "source and digest disagree")
		}
	} else if b.Kind != "package" || b.Source != "" || len(b.Packages) != 1 || b.Pending != "" {
		return nil, contract.Error("invalid_binding", id, "unexpected source kind")
	}
	return b, nil
}
func (b *Binding) description(sc string) Description {
	d := Description{ID: b.ID, Scene: sc, Kind: b.Kind, API: b.API, Runtime: b.Runtime, Digest: b.Ref(), Input: b.InputDigest, Objects: len(b.Baseline), Parameters: b.Parameters, Values: b.Values, Datasets: b.Datasets, Status: "rebuildable"}
	for _, inst := range b.Packages {
		d.Sources = append(d.Sources, inst.Origin)
	}
	if b.Pending != "" {
		d.Status = "pending_rebuild"
		d.Built = b.SourceDigest
	}
	return d
}

// Describe is safe to send to a reader. It does not return source, package
// inputs, notes, generated samples, or local paths. It never opens a VM.
func Describe(doc O, sid string, index *pkgmanager.Index) []Description {
	out := []Description{}
	for _, raw := range store.List(doc["scenes"]) {
		sc := store.Obj(raw)
		s := store.Str(sc["id"])
		if sid != "" && s != sid {
			continue
		}
		for _, r := range store.List(sc[Bindings]) {
			id := store.Str(store.Obj(r)["id"])
			b, err := Read(sc, id)
			if err != nil {
				out = append(out, Description{ID: id, Scene: s, Status: "playback_only", Reason: contract.Code(err)})
				continue
			}
			d := b.description(s)
			if d.Kind == "lua" && (!pkgmanager.Enabled("authoring") || d.Runtime != luahost.Runtime) {
				d.Status = "playback_only"
				d.Reason = "runtime_unavailable"
			}
			for _, key := range contract.Sorted(d.Datasets) {
				if store.Find(doc, "datasets", key) == nil {
					d.Status = "input_required"
					d.Reason = "missing_dataset"
					break
				}
			}
			for _, o := range d.Sources {
				if index == nil {
					continue
				}
				for _, p := range append(slices.Clip(o.Dependencies), o.Package) {
					x, err := index.Find(p.ID + "@" + p.Version)
					if err != nil || x.Package != p {
						d.Status = "playback_only"
						d.Reason = "missing_package"
						break
					}
				}
			}
			out = append(out, d)
		}
	}
	return out
}
func authorized(head store.Snapshot, q Request) (*Binding, error) {
	if head.Plan == nil {
		if q.Digest != "" {
			return nil, contract.Error("missing_binding", "binding_id", "no input document")
		}
		return nil, nil
	}
	if head.Plan.Book == nil {
		return nil, contract.Error("unsupported_document", "schemaVersion", "convert to a presentation first")
	}
	if q.Scene == "" {
		return nil, contract.Error("scope_required", "scene_id", "select one scene for edits")
	}
	sc := store.Find(head.Plan.Doc, "scenes", q.Scene)
	if sc == nil {
		return nil, contract.Error("missing_scene", q.Scene, "choose an existing scene ID")
	}
	if q.Binding == "" && q.Digest != "" {
		return nil, contract.Error("scope_required", "binding_id", "provide the original binding ID")
	}
	if q.Binding != "" && q.Digest != "" {
		b, err := Read(sc, q.Binding)
		if err != nil {
			return nil, err
		}
		if b.Ref() != q.Digest {
			return nil, contract.Error("source_changed", q.Binding, "read the current source and preview again")
		}
		return b, nil
	}
	if store.Find(sc, Bindings, defaultID(q.Binding)) != nil {
		return nil, contract.Error("source_required", "source_digest", "provide binding_id and source_digest for a rebuild")
	}
	return nil, nil
}
func defaultID(id string) string {
	if id == "" {
		return "script"
	}
	return id
}

func NewDocument(id string) (store.Snapshot, error) {
	d := store.NewPresentation()
	store.Find(d, "slides", "p1")["sceneId"] = id
	store.Find(d, "scenes", "s1")["id"] = id
	st, err := store.New(d, "")
	if err != nil {
		return store.Snapshot{}, err
	}
	return st.Read(), nil
}

func Run(ctx context.Context, head store.Snapshot, q Request, o Options) (*Candidate, error) {
	if !pkgmanager.Enabled("authoring") || o.Runner == nil {
		return nil, contract.Error("execution_disabled", "authoring", "authoring scripts disabled")
	}
	if !contract.Key(defaultID(q.Binding)) {
		return nil, invalid("binding_id", "stable binding id required")
	}
	prior, err := authorized(head, q)
	if err != nil {
		return nil, err
	}
	fresh := head.Plan == nil
	values := O{}
	if prior != nil {
		if prior.Kind != "lua" {
			return nil, contract.Error("source_mismatch", prior.ID, "cannot replace a package instance with a script")
		}
		if prior.Runtime != luahost.Runtime {
			return nil, contract.Error("runtime_changed", prior.ID, "use the original runtime or review the migration")
		}
		if prior.Values != nil {
			values = store.Copy(prior.Values)
		}
		if q.Seed == nil {
			q.Seed = prior.Seed
		}
	}
	for k, v := range q.Parameters {
		values[k] = v
	}
	args := luaauthor.Request{Source: q.Source, Seed: q.Seed, Limits: o.Limits, Datasets: O{}, Parameters: map[string]O{}}
	if q.Scene != "" {
		args.Parameters[q.Scene] = values
	} else if len(values) > 0 {
		args.Parameters["*"] = values
	}
	for id, t := range o.Tables {
		if t == nil || t.ID() != id {
			return nil, invalid(id, "mismatched dataset handle")
		}
		args.Datasets[id] = O{"revision": t.Revision(), "key": t.Key(), "rows": float64(t.Len())}
	}
	prog, err := luaauthor.Evaluate(ctx, o.Runner, args)
	if err != nil {
		return nil, err
	}
	if q.Scene != "" && (len(prog.Scenes) != 1 || prog.Scenes[0].ID != q.Scene) {
		return nil, contract.Error("out_of_scope", "scene_id", "script must address exactly "+q.Scene)
	}
	if fresh && len(prog.Scenes) > 1 && len(values) > 0 {
		return nil, invalid("parameters", "choose a single scene for parameter overrides")
	}
	if fresh {
		head, err = NewDocument(prog.Scenes[0].ID)
		if err != nil {
			return nil, err
		}
	}
	if o.Memo != nil {
		o.next = new(Memo)
	}
	o.selectionBudget = &selectionBudget{}
	c := &Candidate{Head: head, Metrics: &prog.Metrics}
	for i, s := range prog.Scenes {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		b := Binding{ID: defaultID(q.Binding), Kind: "lua", API: luaauthor.API, Runtime: luahost.Runtime, Source: q.Source, SourceDigest: contract.Digest([]byte(q.Source)), Seed: q.Seed, Nodes: map[string]string{}}
		for _, n := range prog.Nodes {
			b.Nodes[n.ID] = fingerprint(n)
		}
		x := newBuilder(ctx, head, s.ID, o, prior, b)
		for i, it := range s.Items {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			if err := x.emit(it, values); err != nil {
				d := *contract.Explain(err)
				d.Path = strings.TrimRight(fmt.Sprintf("scenes.%s.commands[%d].%s", s.ID, i, d.Path), ".")
				if d.Ref == "" {
					d.Ref = store.Str(it.Fields["id"])
				}
				if d.Hint == "" {
					d.Hint = "Check this operation and re-run preview on the current revision."
				}
				return nil, &d
			}
		}
		for k := range q.Parameters {
			if !store.Has(x.binding.Values, k) {
				return nil, contract.Error("unknown_parameter", k, "parameter not declared by this scene")
			}
		}
		if err := x.finish(c, s, fresh, i); err != nil {
			return nil, err
		}
	}
	if o.Memo != nil {
		*o.Memo = *o.next
	}
	return c, nil
}
