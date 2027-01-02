// Package reaction is the host side of the public, reactive playback
// protocol. It contains no evaluator. A reader may inspect and play saved
// states, apply validated replies and restore checkpoints without any VM.
package reaction

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
)

type Object = contract.Object
type Schema = contract.Schema

const (
	Capability  = "lua.playback.v1"
	MaxBytes    = 2 << 20
	MaxState    = 512 << 10
	MaxMembers  = 20000
	MaxHandlers = 32
)

type Definition struct {
	Capability  string             `json:"capability"`
	ID          string             `json:"id"`
	Instance    string             `json:"instance"`
	Revision    string             `json:"revision"`
	Mode        string             `json:"mode"`
	Entry       string             `json:"entry"`
	SHA256      string             `json:"sha256"`
	Source      string             `json:"source,omitempty"`
	Public      bool               `json:"public,omitempty"`
	Seed        uint32             `json:"seed,omitempty"`
	Input       Object             `json:"input"`
	InputSchema Schema             `json:"inputSchema"`
	StateSchema Schema             `json:"stateSchema"`
	Events      map[string]Trigger `json:"events"`
	Outputs     map[string]Slot    `json:"outputs"`
	Initial     Result             `json:"initial"`
	Fallback    string             `json:"fallback"`
}
type Trigger struct {
	Label   string  `json:"label"`
	Value   Schema  `json:"value"`
	Initial any     `json:"initial"`
	Step    float64 `json:"step,omitempty"`
	// Latest is permitted only for absolute inputs, never relative increments.
	Kind   string `json:"kind"`
	Latest bool   `json:"latest,omitempty"`
}

// Slot binds a single scalar or an ordered column to the instance's local
// members. There is no property-by-path access to the document.
type Slot struct {
	Label    string   `json:"label,omitempty"`
	Property string   `json:"property"`
	Members  []string `json:"members"`
	Column   bool     `json:"column,omitempty"`
}
type Event struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}
type Result struct {
	State Object `json:"state"`
	Patch Object `json:"patch"`
}

var entryName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)
var hexColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}([0-9a-fA-F]{2})?$`)
var hash = regexp.MustCompile(`^[0-9a-f]{64}$`)

func invalid(path, msg string) error { return contract.Error("invalid_input", path, msg) }
func bad(path, msg string) error     { return contract.Error("invalid_output", path, msg) }
func target(name string) bool {
	if len(name) > 256 {
		return false
	}
	for _, part := range strings.Split(name, "/") {
		if !contract.Key(part) {
			return false
		}
	}
	return true
}

// Check validates the stored fallback before an execution decision is made.
// A source-less definition still describes a usable static fallback.
func (d Definition) Check() error {
	if d.Capability != Capability || d.Mode != "reactive" || d.Fallback != "saved-state" {
		return contract.Error("unsupported_capability", d.ID, "expected reactive playback with saved-state fallback")
	}
	if !contract.Key(d.ID) || !contract.Key(d.Instance) || !contract.Key(d.Revision) || !entryName.MatchString(d.Entry) || !hash.MatchString(d.SHA256) {
		return invalid(d.ID, "invalid identity, entry or digest")
	}
	if d.Source != "" && (!contract.Label(d.Source, 65536) || strings.ContainsRune(d.Source, 27) || contract.Digest([]byte(d.Source)) != d.SHA256) {
		return invalid(d.ID, "invalid source or digest mismatch")
	}
	if len(d.Outputs) < 1 || len(d.Outputs) > 128 || len(d.Events) < 1 || len(d.Events) > 16 {
		return invalid(d.ID, "expected 1–16 events and 1–128 outputs")
	}
	if err := d.InputSchema.Check(); err != nil {
		return err
	}
	if err := d.StateSchema.Check(); err != nil {
		return err
	}
	if d.InputSchema.Type != "object" || d.StateSchema.Type != "object" {
		return invalid(d.ID, "input and state require record schemas")
	}
	if err := d.InputSchema.ValidateAt("input", d.Input); err != nil {
		return err
	}
	for _, name := range contract.Sorted(d.Events) {
		ev := d.Events[name]
		if !contract.Key(name) || !contract.Label(ev.Label, 160) || ev.Label == "" || !contract.Finite(ev.Step) || ev.Step < 0 {
			return invalid(name, "invalid event definition")
		}
		if err := ev.Value.Check(); err != nil {
			return err
		}
		if err := ev.Value.ValidateAt(name, ev.Initial); err != nil {
			return err
		}
		switch ev.Kind {
		case "absolute":
		case "increment", "click", "append":
			if ev.Latest {
				return invalid(name, "relative events cannot coalesce")
			}
		default:
			return invalid(name, "unsupported event semantics")
		}
		switch ev.Value.Type {
		case "boolean", "string":
			if ev.Value.Type == "string" && len(ev.Value.Enum) == 0 {
				return invalid(name, "string events must declare choices")
			}
		case "integer", "number":
			if ev.Value.Minimum == nil || ev.Value.Maximum == nil || *ev.Value.Minimum >= *ev.Value.Maximum {
				return invalid(name, "finite slider range required")
			}
		default:
			return invalid(name, "only scalar events are accepted")
		}
	}
	if err := d.CheckSlots(); err != nil {
		return err
	}
	raw, err := json.Marshal(d)
	if err != nil || len(raw) > MaxBytes {
		return contract.Error("budget_exceeded", d.ID, "playback descriptor limit")
	}
	return d.CheckResult(d.Initial)
}

// CheckSlots validates the public output signature independently of the
// program. A read-only presenter can validate a frame without script access.
func (d Definition) CheckSlots() error {
	if !contract.Key(d.Instance) || !contract.Key(d.ID) || !contract.Key(d.Revision) || !hash.MatchString(d.SHA256) || len(d.Outputs) < 1 || len(d.Outputs) > 128 {
		return invalid(d.ID, "invalid slot declaration")
	}
	members := make(map[[2]string]bool)
	for _, name := range contract.Sorted(d.Outputs) {
		s := d.Outputs[name]
		if !contract.Key(name) || !contract.Label(s.Label, 160) || len(s.Members) == 0 || !s.Column && len(s.Members) != 1 || len(s.Members)+len(members) > MaxMembers {
			return invalid(name, "invalid output name or size")
		}
		switch s.Property {
		case "x", "y", "width", "height", "opacity", "radius", "visible", "label", "count", "fill", "stroke", "rotation":
		default:
			return invalid(name, "undeclared property")
		}
		for _, id := range s.Members {
			property := s.Property
			if property == "count" {
				property = "label"
			}
			p := [2]string{id, property}
			if !target(id) || members[p] {
				return invalid(name, "invalid or repeated member/property")
			}
			members[p] = true
		}
	}
	return nil
}

// RequireMembers prevents an instance from addressing a neighbouring group.
// The host supplies its independently verified, frozen membership.
func (d Definition) RequireMembers(instance string, members map[string]bool) error {
	if instance != d.Instance {
		return invalid(d.ID, "instance mismatch")
	}
	for _, v := range d.Outputs {
		for _, m := range v.Members {
			if !members[m] {
				return invalid(m, "outside instance")
			}
		}
	}
	return nil
}
func (d Definition) CheckEvent(e Event) error {
	def, ok := d.Events[e.Name]
	if !ok {
		return invalid(e.Name, "undeclared event")
	}
	return def.Value.ValidateAt(e.Name, e.Value)
}
func (d Definition) CheckResult(r Result) error {
	if err := d.StateSchema.ValidateAt("state", r.State); err != nil {
		return bad("state", err.Error())
	}
	if len(r.Patch) != len(d.Outputs) {
		return bad("patch", "complete update required")
	}
	for _, key := range contract.Sorted(d.Outputs) {
		s := d.Outputs[key]
		value, ok := r.Patch[key]
		if !ok {
			return bad(key, "missing output")
		}
		a := []any{value}
		if s.Column {
			a, ok = value.([]any)
			if !ok || len(a) != len(s.Members) {
				return bad(key, "column length mismatch")
			}
		}
		for i, v := range a {
			if !validValue(s.Property, v) {
				return bad(key+"["+strconv.Itoa(i)+"]", "invalid "+s.Property)
			}
		}
	}
	b, err := json.Marshal(r)
	if err != nil || len(b) > MaxState {
		return contract.Error("budget_exceeded", "patch", "checkpoint too large")
	}
	return nil
}
func validValue(prop string, x any) bool {
	n, ok := contract.Number(x)
	switch prop {
	case "visible":
		_, ok := x.(bool)
		return ok
	case "fill", "stroke":
		c, ok := x.(string)
		return ok && hexColor.MatchString(c)
	case "label":
		s, ok := x.(string)
		return ok && contract.Label(s, 2048) && !strings.ContainsAny(s, "<>")
	case "opacity":
		return ok && n >= 0 && n <= 1
	case "width", "height":
		return ok && n > 0 && n <= 100000
	case "radius":
		return ok && n >= 0 && n <= 10000
	case "count":
		return ok && n >= 0 && n <= 1e12 && float64(int64(n)) == n
	case "x", "y", "rotation":
		return ok && n >= -100000 && n <= 100000
	}
	return false
}

// Visit calls f in stable slot/member order only after validating the entire
// reply. The values passed to f are immutable scalars.
func (d Definition) Visit(r Result, f func(id, property string, value any)) error {
	if err := d.CheckResult(r); err != nil {
		return err
	}
	for _, name := range contract.Sorted(d.Outputs) {
		slot := d.Outputs[name]
		for i, member := range slot.Members {
			x := r.Patch[name]
			if slot.Column {
				x = x.([]any)[i]
			}
			f(member, slot.Property, x)
		}
	}
	return nil
}
func (d Definition) Identity() string { return fmt.Sprintf("%s/%s@%s", d.Instance, d.ID, d.Revision) }
