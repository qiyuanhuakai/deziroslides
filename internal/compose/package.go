package compose

import (
	"cmp"
	"context"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/marks"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaauthor"
	"github.com/qiyuanhuakai/deziroslides/luaext"
)

type Placement struct {
	ID    string   `json:"id"`
	Ref   string   `json:"ref,omitempty"`
	Input O        `json:"input,omitempty"`
	X     *float64 `json:"x,omitempty"`
	Y     *float64 `json:"y,omitempty"`
	Scale *float64 `json:"scale,omitempty"`
}
type Command struct {
	Placement
	Type      string `json:"type"`
	Scene     string `json:"scene_id"`
	Digest    string `json:"source_digest,omitempty"`
	TargetSHA string `json:"target_sha256,omitempty"`
	Required  bool   `json:"required,omitempty"`
}

func (x *builder) component(it luaauthor.Item) error {
	var p Placement
	if err := decode(it.Fields, &p); err != nil {
		return err
	}
	return x.insert(p, it.Step, true, "")
}

// Package edits use the same baseline and ordinary store preflight as an
// authoring script. "generator" is an outer task grant only.
func Package(ctx context.Context, head store.Snapshot, raw O, o Options, generator bool) (*Candidate, error) {
	return packageCandidate(ctx, head, raw, o, generator, false)
}

// PackageDocument applies the host's initial page conventions once. An
// insertion into a live page never changes that page's title or background.
func PackageDocument(ctx context.Context, ref string, input O, o Options, generator bool) (*Candidate, error) {
	head, err := NewDocument("lesson")
	if err != nil {
		return nil, err
	}
	return packageCandidate(ctx, head, O{"type": "insert_package_item", "scene_id": "lesson", "id": "unit", "ref": ref, "input": input}, o, generator, true)
}
func packageCandidate(ctx context.Context, head store.Snapshot, raw O, o Options, generator, fresh bool) (*Candidate, error) {
	var cmd Command
	if err := decode(raw, &cmd); err != nil {
		return nil, err
	}
	if head.Plan == nil || !contract.Key(cmd.ID) || cmd.Scene == "" {
		return nil, invalid("id", "expected a presentation scene and instance ID")
	}
	if cmd.Type != "insert_package_item" && cmd.Type != "refresh_package_item" || (cmd.Type == "refresh_package_item") != (cmd.Digest != "") {
		return nil, contract.Error("source_required", cmd.ID, "provide source_digest only when refreshing")
	}
	prior, err := authorized(head, Request{Scene: cmd.Scene, Binding: cmd.ID, Digest: cmd.Digest})
	if err != nil {
		return nil, err
	}
	if prior != nil && prior.Kind != "package" {
		return nil, contract.Error("source_mismatch", cmd.ID, "this is not a package instance")
	}
	b := Binding{ID: cmd.ID, Kind: "package", API: luaauthor.API}
	x := newBuilder(ctx, head, cmd.Scene, o, prior, b)
	if err = x.insert(cmd.Placement, "", generator, cmd.TargetSHA); err != nil {
		return nil, err
	}
	x.binding.SourceDigest = fingerprint(x.binding.Packages)
	c := &Candidate{Head: head}
	if err = x.finish(c, luaauthor.Scene{ID: cmd.Scene, Title: cmp.Or(x.title, cmd.Ref), Background: cmp.Or(x.background, "#ffffff")}, fresh, 0); err != nil {
		return nil, err
	}
	if x.playback != nil && !c.Review {
		if err = x.validatePlayback(c); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (x *builder) insert(p Placement, step string, generator bool, targetSHA string) error {
	if len(x.binding.Packages) >= 64 {
		return budget(p.ID)
	}
	for _, v := range x.binding.Packages {
		if v.ID == p.ID {
			return invalid(p.ID, "duplicate component")
		}
	}
	var prior *Instance
	if x.prior != nil {
		for i, v := range x.prior.Packages {
			if v.ID == p.ID {
				prior = &x.prior.Packages[i]
				break
			}
		}
	}
	if prior != nil {
		if p.Ref == "" {
			p.Ref = prior.Origin.Package.ID + "/" + prior.Origin.Export
		}
		if p.Input == nil {
			p.Input = prior.Input
		}
		if p.Scale == nil {
			p.Scale = &prior.Scale
		}
		if p.X == nil {
			p.X = &prior.X
		}
		if p.Y == nil {
			p.Y = &prior.Y
		}
	}
	name, id, err := pkgmanager.Split(p.Ref)
	if err != nil {
		return err
	}
	if x.options.ExistingExportsOnly && x.binding.Kind == "lua" && prior == nil {
		return contract.Error("permission_denied", p.Ref, "this component was not present in the approved binding")
	}
	if x.binding.Kind == "lua" || x.options.Exports != nil {
		var allowed bool
		generator, allowed = x.options.Exports[p.Ref]
		if !allowed {
			return contract.Error("permission_denied", p.Ref, "export not authorized for this script")
		}
	}
	if p.Input == nil {
		p.Input = O{}
	}
	var session *pkgmanager.Session
	switch {
	case targetSHA != "":
		// A user must choose an exact release of this same provider. Resolve
		// it once and validate the entire new input before running any code.
		base, version, ok := strings.Cut(name, "@")
		if !ok || !core.Version(version) || !core.DigestKey(targetSHA) || x.binding.Kind != "package" {
			return contract.Error("invalid_input", "target_sha256", "select an exact package ID, version and digest")
		}
		if prior != nil && (base != prior.Origin.Package.ID || id != prior.Origin.Export || (version == prior.Origin.Package.Version && targetSHA != prior.Origin.Package.SHA256)) {
			return contract.Error("source_changed", p.Ref, "this is a different package, export or release")
		}
		if prior != nil && version == prior.Origin.Package.Version {
			session, err = x.options.Manager.OpenLocked(x.ctx, prior.Origin, dzsp.AllowExtensions())
		} else {
			session, err = x.options.Manager.Open(x.ctx, name, nil, dzsp.AllowExtensions())
		}
		if err == nil && session.Record.Package.SHA256 != targetSHA {
			session.Close()
			return contract.Error("source_changed", p.Ref, "package changed since preview")
		}
	case prior != nil:
		origin := prior.Origin
		if id != origin.Export || name != origin.Package.ID && name != origin.Package.ID+"@"+origin.Package.Version {
			return contract.Error("source_changed", p.ID, "an instance cannot change providers implicitly")
		}
		session, err = x.options.Manager.OpenLocked(x.ctx, origin, dzsp.AllowExtensions())
	default:
		session, err = x.options.Manager.Open(x.ctx, name, nil, dzsp.AllowExtensions())
	}
	if err != nil {
		return err
	}
	defer session.Close()
	var executor dzsp.Executor
	if generator && x.options.Runner != nil {
		vm := luaext.New(x.ctx, x.options.Runner, x.options.Limits)
		defer vm.Close()
		executor = vm
	}
	model, err := session.Build(x.ctx, id, p.Input, "compose-"+fingerprint([]any{x.head.DocumentID(), x.head.Revision, x.scene, p.ID, p.Ref})[:32], executor)
	if err != nil {
		return err
	}
	if model.Source == nil {
		return invalid(p.ID, "package origin missing")
	}
	unit := Instance{ID: p.ID, Result: model.Result, Input: p.Input, Origin: *model.Source, X: coord(p.X, 0), Y: coord(p.Y, 0), Scale: coord(p.Scale, 1)}
	if unit.Scale <= 0 || unit.Scale > 1000 || unit.X < -1e6 || unit.X > 1e6 || unit.Y < -1e6 || unit.Y > 1e6 {
		return invalid(p.ID, "invalid placement")
	}
	if prior != nil && unit.Origin.Package == prior.Origin.Package && unit.Origin.Definition != prior.Origin.Definition {
		return contract.Error("source_changed", p.Ref, "the saved and installed components differ")
	}
	desc, err := session.Package.Describe(id)
	if err != nil {
		return err
	}
	if x.binding.Kind == "package" {
		if err = x.playbackGrant(session.Package, id, unit, prior); err != nil {
			return err
		}
	}
	x.title, x.background = cmp.Or(model.Title, desc.Name["en"], desc.Name["zh"], id), model.Background
	x.binding.Packages = append(x.binding.Packages, unit)
	return x.materialize(unit, model, step)
}

func (i Instance) name(id string) string { return i.ID + "/" + id }
func (x *builder) materialize(i Instance, m core.Snapshot, when string) error {
	scene, err := core.Open(x.ctx, m)
	if err != nil {
		return err
	}
	defer scene.Close()
	progress, err := scene.Step(0)
	if err != nil {
		return err
	}
	if err := x.assets(m); err != nil {
		return err
	}
	defs := map[string]*core.Entity{}
	gridEvents := marks.ProjectCells(m.Events)
	add := func(e *core.Entity, frame core.Frame, step string, at float64) error {
		defs[e.ID] = e
		p, ok := frame.Pose(e.ID)
		if !ok {
			return invalid(e.ID, "no pose")
		}
		el, err := x.entity(i, p, e)
		if err != nil {
			return err
		}
		if e.Grid != nil {
			matrix, err := record(marks.Matrix{Data: *e.Grid, Events: gridEvents[e.ID]})
			if err != nil {
				return err
			}
			store.Obj(el["data"])["matrix"] = matrix
		}
		el["x-component"] = i.ID
		el["x-semanticKey"] = e.ID
		return x.putAt(el, step, at)
	}
	for _, a := range [][]core.Entity{m.Initial.Labels, m.Initial.Entities} {
		for j := range a {
			if err := x.ctx.Err(); err != nil {
				return err
			}
			if err := add(&a[j], progress, when, 0); err != nil {
				return err
			}
		}
	}
	for _, r := range m.Initial.Relations {
		if err := x.insertEdge(i, r, when, 0); err != nil {
			return err
		}
	}
	layerNames := map[string]string{}
	layerEvents := marks.Changes(m.Events)
	for _, l := range m.Initial.Layers {
		changes := layerEvents[l.ID]
		// Keep column and row keys intact. Layer IDs are local identifiers.
		id := i.ID + "." + l.ID
		layerNames[l.ID] = id
		visible, opacity := progress.LayerVisible(l.ID)
		l.ID = id
		width, height := cmp.Or(m.Width, x.width), cmp.Or(m.Height, x.height)
		if err := x.layer(l, when, i.X, i.Y, width, height); err != nil {
			return err
		}
		el := x.byID[id]
		if !visible {
			el["visible"] = false
		}
		if opacity != 1 {
			el["opacity"] = opacity
		}
		if len(changes) > 0 {
			data, err := record(O{"changes": changes})
			if err != nil {
				return err
			}
			store.Obj(el["data"])["changes"] = data["changes"]
		}
		el["w"] = width * i.Scale
		el["h"] = height * i.Scale
		el["x-component"] = i.ID
	}
	duration := map[string]float64{}
	for _, stop := range scene.Timeline() {
		id := i.name(stop.ID)
		duration[id] = stop.Duration
		if err := x.step(id, cmp.Or(stop.Name, stop.ID), stop.Duration, false); err != nil {
			return err
		}
		if stop.Note != "" {
			x.steps[id]["note"] = stop.Note
		}
	}
	// A recurring relation retains one editable definition across a gap.
	// Independent deletions still remove the edge entirely.
	lastLink := map[string]int{}
	for n, ev := range m.Events {
		if ev.Kind == "relation.set" {
			lastLink[ev.Target.Entity] = n
		}
	}
	origins := map[string]string{}
	for j := range m.Events {
		ev := &m.Events[j]
		origins[ev.ID] = i.name(ev.Target.Entity)
		if err := x.ctx.Err(); err != nil {
			return err
		}
		sid := i.name(cmp.Or(ev.Milestone, ev.ID))
		id := i.name(ev.Target.Entity)
		if lid := layerNames[ev.Target.Entity]; lid != "" && ev.Target.Key == "" && ev.Kind == "value.set" {
			op := O{"action": "update", "op_id": i.name(ev.ID), "targetId": lid, "at": ev.At * duration[sid], "set": O{ev.Target.Field: ev.Value}, "anim": O{"type": "morph", "duration": 0.}}
			if err := x.add("ops/"+sid, op); err != nil {
				return err
			}
			continue
		}
		if marks.MatrixEvent(*ev) || ev.Target.Key != "" {
			// One exact-time run has one drawable endpoint. Every fact is
			// still retained in the layer and seekable independently.
			if j+1 < len(m.Events) {
				next := m.Events[j+1]
				if next.Target.Entity == ev.Target.Entity && next.At == ev.At && ev.Milestone != "" && next.Milestone == ev.Milestone && (marks.MatrixEvent(next) || next.Target.Key != "") {
					continue
				}
			}
			if ev.Target.Key != "" {
				id = i.ID + "." + ev.Target.Entity
			}
			op := O{"action": "update", "op_id": i.name(ev.ID), "targetId": id, "at": ev.At * duration[sid], "set": O{"x-gridCursor": ev.ID}, "anim": O{"type": "morph", "duration": 0.}}
			if err := x.add("ops/"+sid, op); err != nil {
				return err
			}
			continue
		}
		frame, err := scene.Seek(x.ctx, ev.ID, nil)
		if err != nil {
			return err
		}
		switch ev.Kind {
		case "entity.add":
			if err := add(ev.New, frame, sid, ev.At*duration[sid]); err != nil {
				return err
			}
			if len(ev.Sources) > 0 {
				refs := make([]any, 0, len(ev.Sources))
				for _, src := range ev.Sources {
					refs = append(refs, origins[src])
				}
				x.byID[id]["x-sourceEntities"] = refs
			}
			continue
		case "relation.set":
			if x.byID[id] == nil {
				if err := x.insertEdge(i, *ev.Relation, sid, ev.At*duration[sid]); err != nil {
					return err
				}
			} else {
				el := edge(i, *ev.Relation)
				fields := O{"visible": true, "from": el["from"], "to": el["to"], "curve": el["curve"], "label": el["label"], "style": el["style"]}
				if err := x.add("ops/"+sid, O{"op_id": i.name(ev.ID), "action": "update", "targetId": id, "set": fields, "at": ev.At * duration[sid], "anim": O{"type": "morph", "duration": 0.}}); err != nil {
					return err
				}
			}
			continue
		case "entity.remove", "relation.remove":
			if ev.Kind == "relation.remove" && lastLink[ev.Target.Entity] > j {
				if err := x.add("ops/"+sid, O{"action": "update", "op_id": i.name(ev.ID), "targetId": id, "at": ev.At * duration[sid], "set": O{"visible": false}, "anim": O{"type": "morph", "duration": 0.}}); err != nil {
					return err
				}
				continue
			}
			if err := x.add("ops/"+sid, O{"action": "delete", "op_id": i.name(ev.ID), "targetId": id, "at": ev.At * duration[sid]}); err != nil {
				return err
			}
			continue
		case "value.set":
			if ev.Target.Key != "" || ev.Target.Row != "" {
				return unsupported(ev.ID)
			}
			p, ok := frame.Pose(ev.Target.Entity)
			if !ok {
				return unsupported(ev.ID)
			}
			el, err := x.entity(i, p, defs[ev.Target.Entity])
			if err != nil {
				return err
			}
			field := ev.Target.Field
			switch field {
			case "x", "y", "visible", "opacity":
			case "width":
				field = "w"
			case "height":
				field = "h"
			case "rotation":
				field = "rotateZ"
			case "text", "label":
				field = "content"
				if el["type"] == "shape" {
					field = "text"
				}
			case "fill", "stroke", "strokeWidth", "fontSize", "bold":
				key := map[string]string{"fill": "bg", "stroke": "border", "strokeWidth": "borderWidth", "fontSize": "fontSize", "bold": "fontWeight"}[field]
				if el["type"] == "text" && field == "fill" {
					key = "color"
				}
				field = "style"
				el[field] = O{key: store.Obj(el["style"])[key]}
			default:
				return unsupported(ev.ID)
			}
			if !store.Has(el, field) {
				return invalid(ev.ID, "unrepresentable target field")
			}
			op := O{"action": "update", "op_id": i.name(ev.ID), "targetId": id, "at": ev.At * duration[sid], "set": O{field: el[field]}, "anim": O{"type": "morph", "duration": 0.}}
			if err := x.add("ops/"+sid, op); err != nil {
				return err
			}
		default:
			return unsupported(ev.ID)
		}
	}
	if len(m.Bindings) > 0 {
		return unsupported(i.ID)
	}
	return x.tracks(i, m.Tracks, duration, defs)
}
func unsupported(id string) error {
	return contract.Error("unsupported_capability", id, "this output needs a richer presentation projection")
}
func (x *builder) entity(i Instance, p core.Pose, e *core.Entity) (O, error) {
	if e == nil {
		return nil, invalid(p.ID, "missing primitive")
	}
	size := i.Scale
	a := primitive{ID: i.name(p.ID), Role: p.Role, Tags: e.Tags, X: contract.Ptr(i.X + p.X*size), Y: contract.Ptr(i.Y + p.Y*size), W: p.Width * size, H: p.Height * size,
		Fill: p.Fill, Stroke: p.Stroke, Width: p.StrokeWidth * size, Size: p.FontSize * size, Text: p.Text, Font: p.Font, Align: p.Align, Closed: e.Closed}
	kind := p.Kind
	switch kind {
	case "image":
		return x.insertImage(i, p, e)
	case "grid":
		if a.W <= 0 || a.H <= 0 {
			return nil, invalid(p.ID, "a matrix needs a positive size")
		}
		el := O{"id": a.ID, "type": "chart", "x": *a.X, "y": *a.Y, "w": a.W, "h": a.H, "visible": p.Visible, "opacity": p.Opacity, "data": O{"chartType": "matrix"}}
		if p.Rotation != 0 {
			el["rotateZ"] = p.Rotation
		}
		if p.Role != "" {
			el["role"] = p.Role
		}
		return el, nil
	case "", "text":
		kind = "text"
		a.Size = cmp.Or(a.Size, 22*size)
		a.H = cmp.Or(a.H, 1.4*a.Size)
		a.W = cmp.Or(a.W, max(16., min(x.width-*a.X, (float64(len([]rune(p.Text)))+1)*a.Size)))
		if p.Bold {
			a.Weight = 700
		}
	case "circle", "ellipse", "rect":
		kind = "shape"
		a.Shape = p.Kind
		if p.Kind == "circle" {
			a.Shape = "ellipse"
			r := cmp.Or(p.Radius*size, 4.)
			a.W = 2 * r
			a.H = 2 * r
			*a.X -= r
			*a.Y -= r
		}
	case "path", "line":
		kind = "path"
		for _, v := range e.Points {
			a.Points = append(a.Points, v.X*size, v.Y*size)
		}
	default:
		return nil, unsupported(p.ID)
	}
	el, err := a.element(kind, x.width, x.height)
	if err != nil {
		return nil, err
	}
	if kind == "shape" && p.Text != "" {
		style := store.Obj(el["style"])
		style["fontSize"] = cmp.Or(p.FontSize, 22.) * size
		style["textAlign"] = cmp.Or(p.Align, "center")
		style["verticalAlign"] = "middle"
		style["color"] = "#101b30"
		if p.Bold {
			style["fontWeight"] = 700.
		}
	}
	if p.Kind == "rect" {
		store.Obj(el["style"])["radius"] = p.Radius * size
	}
	el["opacity"] = p.Opacity
	el["visible"] = p.Visible
	if p.Rotation != 0 {
		el["rotateZ"] = p.Rotation
	}
	return el, nil
}

func IsPackage(t string) bool { return t == "insert_package_item" || t == "refresh_package_item" }
