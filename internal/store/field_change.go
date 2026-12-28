package store

import "strings"

// TimedChange names one authored channel. It is used by the property
// preview and commit, so a preview cannot silently apply another edit mode.
type TimedChange struct {
	Step, Object, Field, Mode, Scope string
	MS                               int
	Value                            any
}

func (c TimedChange) Apply(local O, plan *Plan) error {
	i := plan.Index(c.Step)
	if i <= 0 || c.MS < 0 || c.MS > plan.At(i).Duration {
		return issue("CONFLICT", "/steps", c.Step)
	}
	patch := O{c.Field: c.Value}
	if k, ok := strings.CutPrefix(c.Field, "style."); ok {
		patch = O{"style": O{k: c.Value}}
	}
	return (Edit{I: i, Doc: local, Plan: plan, Scope: c.Scope, IDs: []string{c.Object}}).PatchSource(c.MS, c.Object, patch, c.Mode)
}

// Preview runs only when the author requests it. Navigation and scrubbing
// reuse the resulting local plan without copying the document each frame.
func (c TimedChange) Preview(source *Plan, scene string) (*Plan, error) {
	local, err := source.Local("", scene)
	if err != nil {
		return nil, err
	}
	d := Copy(source.Doc)
	if err := EditLocal(d, "", scene, func(doc O) error { return c.Apply(doc, local) }); err != nil {
		return nil, err
	}
	candidate, err := recompile(d, source)
	if err != nil {
		return nil, err
	}
	return candidate.InspectScene(scene)
}

// SourceValue reads raw endpoint data. A displayed value halfway through
// an interpolation must never seed either endpoint's editor.
func (s *ObjectSources) SourceValue(f TimedField, key string) (any, bool) {
	key = projectedProperty(key)
	if f.Kind == "base" {
		v := fieldValue(s.initial, key)
		return v, v != nil
	}
	if f.OpID == "" {
		return nil, false
	}
	for _, r := range s.rows {
		t := r.track
		if r.authored == f.StepID && t.OpID == f.OpID && t.Action == f.Kind {
			v := fieldValue(t.Patch, key)
			return v, v != nil
		}
	}
	return nil, false
}
