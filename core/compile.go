package core

import (
	"context"

	"slices"
	"sort"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

// Each changed field has sparse checkpoints. Seeking to an event reads just
// the last checkpoint per field. There are no snapshots per step or frame.
type revision struct {
	stop, event int
	value       any
	track       *Track
}
type compiled struct {
	doc       Snapshot
	order     []string
	used      map[string]bool
	members   map[string]*member
	eventByID map[string]int
	stopByID  map[string]int
	end       []int
	relations map[string][]revision
	changes   int
}

func (c *compiled) steps() error {
	doc := &c.doc
	explicit := len(doc.Stops) != 0
	add := func(s Stop) error {
		if !MemberKey(s.ID) || !contract.Label(s.Name, 1024) || !contract.Label(s.Note, 16384) || s.Duration < 0 || s.Duration > 86400000 || c.stopByID[s.ID] != 0 || len(c.stopByID) >= MaxStops {
			return invalid(s.ID, "invalid, repeated or excessive milestone")
		}
		c.stopByID[s.ID] = len(c.stopByID) + 1
		if !explicit {
			doc.Stops = append(doc.Stops, s)
		}
		return nil
	}
	for _, s := range doc.Stops {
		if err := add(s); err != nil {
			return err
		}
	}
	for i := range doc.Events {
		e := &doc.Events[i]
		if e.Milestone == "" {
			e.Milestone = e.ID
		}
		if !explicit && c.stopByID[e.Milestone] == 0 {
			if err := add(Stop{ID: e.Milestone}); err != nil {
				return err
			}
		}
	}
	if !explicit {
		for _, tr := range doc.Tracks {
			if c.stopByID[tr.Milestone] == 0 {
				if err := add(Stop{ID: tr.Milestone, Duration: 400}); err != nil {
					return err
				}
			}
		}
	}
	c.end = make([]int, len(doc.Stops)+1)
	return nil
}

func (c *compiled) event(e *Event, at, stop int) error {
	bad := func(s string) error { return invalid(e.ID, s) }
	if !MemberKey(e.ID) || c.eventByID[e.ID] != 0 || len(e.Sources) > 1024 {
		return bad("invalid or repeated event")
	}
	if e.Revision != "" && (c.doc.Result == nil || c.doc.Result.Revision != e.Revision) {
		return bad("input revision mismatch")
	}
	for _, id := range e.Sources {
		if c.eventByID[id] == 0 {
			return bad("unknown or future event " + id)
		}
	}
	c.eventByID[e.ID] = at
	t := e.Target
	m := c.members[t.Entity]
	if m != nil && m.entity != nil && t.Field == "label" {
		t.Field = "text"
		e.Target = t
	}
	if (e.Kind == "entity.add") != (e.New != nil) || (e.Kind == "relation.set") != (e.Relation != nil) || (e.Kind == "range.mark") != (e.Span != nil) {
		return bad("wrong event payload")
	}
	if e.Kind != "value.set" && e.Kind != "cell.focus" && e.Kind != "cell.visit" && (t.Field != "" || t.Row != "" || t.Column != "" || t.Key != "" || e.Kind != "select" && e.Value != nil) {
		return bad("unexpected target or value")
	}
	switch e.Kind {
	case "entity.add":
		if t.Entity != e.New.ID {
			return bad("new member does not match target")
		}
		return c.add(e.New, at)
	case "relation.set", "relation.remove":
		if e.Kind == "relation.set" {
			if !c.relation(e.Relation, at) || e.Relation.ID != t.Entity {
				return bad("invalid relation")
			}
		} else if r := c.relations[t.Entity]; len(r) == 0 || r[len(r)-1].value == nil {
			return bad("missing relation")
		}
		var v any
		if e.Relation != nil {
			v = *e.Relation
		}
		c.relations[t.Entity] = append(c.relations[t.Entity], revision{stop: stop, event: at, value: v})
		return nil
	}
	if !m.active(at) {
		return bad("no active member " + t.Entity)
	}
	v := e.Value
	switch e.Kind {
	case "entity.remove":
		m.last = at
		return nil
	case "value.set":
		if !m.valid(t, v) {
			return bad("unknown field, cell, key, or value outside its range")
		}
		if t.Row != "" {
			m.put(Target{Entity: t.Entity, Field: "cursor"}, revision{stop: stop, event: at, value: at})
		}
	case "cell.focus", "cell.visit":
		if t.Row == "" || v != nil || !m.valid(t, nil) {
			return bad("invalid cell reference")
		}
		if e.Kind == "cell.visit" {
			value := m.cells[t]
			if h := m.history[t]; len(h) > 0 {
				value = h[len(h)-1].value
			}
			if value == nil {
				return bad("path visits an absent or missing value")
			}
			path := Target{Entity: t.Entity, Field: "trail"}
			t.Field = "visit"
			m.put(t, revision{stop: stop, event: at, value: len(m.history[path]) + 1})
			m.put(path, revision{stop: stop, event: at, value: at})
		}
		t = Target{Entity: t.Entity, Field: "cursor"}
		v = at
	case "select":
		t.Field = "selected"
		if _, ok := v.(bool); !ok {
			return bad("selection requires true or false")
		}
	case "range.mark":
		if !m.span(e.Span) {
			return bad("invalid range")
		}
		v = *e.Span
		t.Field = "span"
	case "range.clear":
		t.Field = "span"
	default:
		return bad("unknown event kind")
	}
	m.put(t, revision{stop: stop, event: at, value: v})
	c.changes++
	return nil
}

func (m *member) put(t Target, r revision) {
	if m.history == nil {
		m.history = map[Target][]revision{}
	}
	if t.Key != "" && len(m.history[t]) == 0 {
		if m.markFields == nil {
			m.markFields = map[string][]Target{}
		}
		m.markFields[t.Key] = append(m.markFields[t.Key], t)
	}
	m.history[t] = append(m.history[t], r)
}

func (c *compiled) track(tr *Track) error {
	t := tr.Target
	if t.Field == "label" && t.Key == "" {
		t.Field = "text"
		tr.Target = t
	}
	step := c.stopByID[tr.Milestone]
	m := c.members[t.Entity]
	if step == 0 || !m.active(c.end[step-1]) || !m.active(c.end[step]) || t.Field == "" || len(tr.Keys) < 2 || tr.Keys[0].T != 0 || tr.Keys[len(tr.Keys)-1].T != 1 {
		return invalid(tr.Milestone, "track needs an active target and endpoints at 0 and 1")
	}
	last := -1.
	kind := ""
	for _, key := range tr.Keys {
		if !m.valid(t, key.Value) || key.T <= last || key.T > 1 || !slices.Contains([]string{"", "linear", "hold", "smooth", "smoother", "in", "out", "classic", "inertia", "spring"}, key.Ease) || kind != "" && scalar(key.Value) != kind {
			return invalid(tr.Milestone, "invalid keyframe sequence")
		}
		last = key.T
		kind = scalar(key.Value)
	}
	m.put(t, revision{stop: step, event: c.end[step-1], track: tr})
	c.changes++
	return nil
}

func compile(ctx context.Context, doc Snapshot) (*compiled, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if doc.Width == 0 {
		doc.Width = 1280
	}
	if doc.Height == 0 {
		doc.Height = 720
	}
	if doc.ID == "" {
		doc.ID = "scene"
	}
	if doc.Format == "" {
		doc.Format = Format
	}
	if !contract.Label(doc.Title, 512) || doc.Background != "" && !color(doc.Background) || doc.Format != Format || !MemberKey(doc.ID) || !dimension(doc.Width) || !dimension(doc.Height) {
		return nil, invalid("scene", "unsupported format, invalid key or canvas size")
	}
	if len(doc.Events) > MaxEvents || len(doc.Tracks) > MaxEvents || len(doc.Stops) > MaxStops || len(doc.Controls) > 1024 || len(doc.Bindings) > MaxEntities || len(doc.Handlers) > reaction.MaxHandlers || len(doc.Resources) > 4096 {
		return nil, contract.Error("budget_exceeded", "scene", "too many items")
	}
	c := &compiled{doc: doc, used: map[string]bool{}, members: map[string]*member{}, eventByID: map[string]int{}, stopByID: map[string]int{}, relations: map[string][]revision{}}
	if err := c.steps(); err != nil {
		return nil, err
	}
	if d := doc.Result; d != nil {
		if !contract.Key(d.Revision) || !contract.Label(d.Convention, 4096) || !contract.Label(d.Name, 512) || !contract.Label(d.Method, 512) || len(d.Parameters) > 128 {
			return nil, invalid("result", "invalid provenance record")
		}
		for k, v := range d.Parameters {
			if !contract.Key(k) || scalar(v) == "" {
				return nil, invalid("result", "invalid parameter")
			}
		}
	}
	if src := doc.Source; src != nil {
		if !src.Package.Valid() || !contract.Key(src.Export) || !DigestKey(src.Definition) || !DigestKey(src.InputHash) {
			return nil, invalid("source", "invalid package lock")
		}
		for _, d := range src.Dependencies {
			if !d.Valid() {
				return nil, invalid("source", "invalid dependency")
			}
		}
	}
	for _, key := range contract.Sorted(doc.Resources) {
		if !validResource(key, doc.Resources[key]) {
			return nil, invalid(key, "invalid resource or digest mismatch")
		}
	}
	for _, e := range doc.Initial.Labels {
		if e.Kind != "" && e.Kind != "text" {
			return nil, invalid(e.ID, "expected label")
		}
		e.Kind = "text"
		if err := c.add(&e, 0); err != nil {
			return nil, err
		}
	}
	for i := range doc.Initial.Entities {
		if err := c.add(&doc.Initial.Entities[i], 0); err != nil {
			return nil, err
		}
	}
	for _, l := range doc.Initial.Layers {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if c.members[l.ID] != nil || len(c.members) >= MaxEntities {
			return nil, invalid(l.ID, "duplicate or excessive layers")
		}
		b, err := l.Index()
		if err != nil {
			return nil, err
		}
		c.members[l.ID] = &member{layer: b}
		c.order = append(c.order, l.ID)
	}
	for _, id := range doc.Initial.HiddenLayers {
		m := c.members[id]
		if m == nil || m.layer == nil || m.hidden {
			return nil, invalid(id, "unknown or duplicate hidden layer")
		}
		m.hidden = true
	}
	for _, r := range doc.Initial.Relations {
		if !c.relation(&r, 0) || c.relations[r.ID] != nil {
			return nil, invalid(r.ID, "duplicate or invalid relation")
		}
		c.relations[r.ID] = []revision{{value: r}}
	}
	step := 0
	for i := range c.doc.Events {
		if i%1024 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
		}
		e := &c.doc.Events[i]
		next := c.stopByID[e.Milestone]
		if next == 0 || next < step || !unit(e.At) || next == step && e.At < c.doc.Events[i-1].At {
			return nil, invalid(e.ID, "missing milestone or out-of-order event")
		}
		step = next
		c.end[step] = i + 1
		if err := c.event(e, i+1, step); err != nil {
			return nil, err
		}
	}
	for i := 1; i < len(c.end); i++ {
		c.end[i] = max(c.end[i], c.end[i-1])
	}
	keys := 0
	for i := range c.doc.Tracks {
		tr := &c.doc.Tracks[i]
		keys += len(tr.Keys)
		if keys > MaxKeys {
			return nil, contract.Error("budget_exceeded", "tracks", "too many keys")
		}
		if err := c.track(tr); err != nil {
			return nil, err
		}
	}
	if len(c.doc.Tracks) > 0 {
		for _, id := range c.order {
			for target, edits := range c.members[id].history {
				sort.SliceStable(edits, func(i, j int) bool { return edits[i].stop < edits[j].stop })
				for i := 1; i < len(edits); i++ {
					if edits[i-1].stop == edits[i].stop && (edits[i].track != nil || edits[i-1].track != nil) {
						return nil, invalid(target.Entity+"."+target.Field, "conflicting track at milestone")
					}
				}
			}
		}
	}
	if err := c.checkInputs(ctx); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *compiled) checkInputs(ctx context.Context) error {
	for _, k := range contract.Sorted(c.doc.Controls) {
		s := c.doc.Controls[k]
		if !contract.Key(k) || s.Type == "object" || s.Type == "array" || s.Default == nil {
			return invalid("controls."+k, "scalar with an initial value required")
		}
		if err := s.Check(); err != nil {
			return err
		}
	}
	seen := map[Target]bool{}
	for _, b := range c.doc.Bindings {
		if _, err := typeExpression(c.doc.Controls, b.Expr, 0); err != nil {
			return err
		}
		if b.Target.Field == "label" && b.Target.Key == "" {
			return invalid(b.Target.Entity, "bind text directly")
		}
		m := c.members[b.Target.Entity]
		if m == nil || b.Target.Field == "" || seen[b.Target] || m.history[b.Target] != nil {
			return invalid(b.Target.Entity, "invalid or conflicting binding")
		}
		seen[b.Target] = true
	}
	used := map[string]bool{}
	members := map[string]bool{}
	for k, m := range c.members {
		if m.entity != nil {
			members[k] = true
		}
	}
	for _, h := range c.doc.Handlers {
		if used[h.ID] {
			return invalid(h.ID, "duplicate handler")
		}
		used[h.ID] = true
		if err := h.Check(); err != nil {
			return err
		}
		if err := h.RequireMembers(h.Instance, members); err != nil {
			return err
		}
		var conflict string
		err := h.Visit(h.Initial, func(id, field string, v any) {
			if field == "label" {
				field = "text"
			}
			t := Target{Entity: id, Field: field}
			m := c.members[id]
			if m == nil || seen[t] || m.history[t] != nil || !m.valid(t, v) {
				conflict = id + "." + field
			}
			seen[t] = true
		})
		if err != nil {
			return err
		}
		if conflict != "" {
			return invalid(conflict, "invalid or conflicting handler slot")
		}
	}
	if _, err := c.frame(ctx, 0, 0, 0, nil); err != nil {
		return err
	}
	for _, s := range c.doc.HostOnly {
		if strings.TrimSpace(s) == "" || !contract.Label(s, 512) {
			return invalid("hostOnly", "invalid feature")
		}
	}
	return nil
}
