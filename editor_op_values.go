package main

import (
	"cmp"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The canvas always shows the complete frame. When the author chooses an
// earlier operation at a tie, use its own source values, never the final
// state of the selected object.
func (t *motionTimeline) editValues(l *seqLane) {
	if l == nil || !l.legacy || t.source <= 0 {
		return
	}
	if t.cv.ReadOnly {
		t.warn("readonly")
		return
	}
	if t.locked(l) {
		t.warn("seqLocked")
		return
	}
	step := t.cv.Plan.ID(t.source)
	d := t.newDialog("seqValues", 540)
	raw := store.Find(d.local(), "steps", step)
	var op O
	for _, val := range store.List(raw["ops"]) {
		if candidate := store.Obj(val); l.id != "" && candidate["op_id"] == l.id {
			op = candidate
			break
		}
	}
	values := store.OperationValues(op)
	if len(values) == 0 {
		t.warn("TIME_DERIVED")
		return
	}
	label := cmp.Or(l.owner, t.msg("camera"))
	scope := cmp.Or(store.Str(op["scope"]), "from-step")
	if l.kind == "create" {
		scope = "timeCreate"
	}
	ms := min(t.duration, max(0, l.end-t.offset))
	d.previewMS = &ms
	index := t.idx
	if index == 0 {
		index = t.source
		d.previewStop = ui.NewSignal(step)
	}
	src := t.cv.Plan.ObjectSources(index, l.owner)
	keys := slices.Sorted(maps.Keys(values))
	var readers []func() error
	patch := O{}
	d.build = func() {
		readers = nil
		d.hint(fmt.Sprintf("%s  ·  %s  ·  %s  ·  %s", label, l.id, clockText(ms)+" s", d.T(scope)))
		d.hint(d.T("seqValuesInfo"))
		for _, k := range keys {
			v := values[k]
			field := strings.TrimPrefix(k, "style.")
			switch field {
			case "w":
				field = "width"
			case "h":
				field = "height"
			case "textAlign":
				field = "align"
			case "strokeWidth":
				field = "borderWidth"
			}
			var input func() (any, error)
			switch n := v.(type) {
			case bool:
				toggle := d.flag(field, n)
				input = func() (any, error) { return toggle.Peek(), nil }
			case string:
				var box *inputValue
				if k == "text" || k == "content" {
					box = d.area("seqTextValue", n, 112, false)
					if strings.Contains(n, "<") && strings.Contains(n, ">") {
						d.hint(d.T("seqValueMarkup"))
					}
				} else {
					box = d.field(field, n)
				}
				input = func() (any, error) { return box.Peek(), nil }
			default:
				box := d.num(field, store.Num(n, 0))
				input = func() (any, error) { return numberField(box, -math.MaxFloat64, math.MaxFloat64) }
			}
			if f := src.At(ms, k); f.StepID == step && f.OpID != "" && f.OpID != l.id && f.Start == l.end {
				d.hint(fmt.Sprintf(d.T("seqSuperseded"), f.OpID))
			}
			readers = append(readers, func() error {
				val, err := input()
				if err != nil {
					return fmt.Errorf("%s · %s", d.T(field), d.T("invalid"))
				}
				if val == v {
					return nil
				}
				if n, ok := val.(float64); ok && n == store.Num(v, math.NaN()) {
					return nil
				}
				if sub, ok := strings.CutPrefix(k, "style."); ok {
					store.Ensure(patch, "style")[sub] = val
				} else {
					patch[k] = val
				}
				return nil
			})
		}
	}
	d.transaction(func() ([]any, O, error) {
		patch = O{}
		for _, read := range readers {
			if err := read(); err != nil {
				return nil, nil, err
			}
		}
		if len(patch) == 0 {
			return nil, nil, nil
		}
		return []any{O{"type": "edit_timeline", "operation": "patch_values", "scene_id": d.scene, "step_id": step, "op_id": l.id, "patch": patch}}, nil, nil
	})
	d.show()
}
