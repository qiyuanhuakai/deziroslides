// Package luaauthor describes a bounded, offline Lua authoring job. It has no
// file or document authority. Its output is declarative data to check against
// a particular revision, never a set of executable DZS commands.
package luaauthor

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

const API = "1"
const Capability = "lua.authoring.v1"

//go:embed api.lua
var prelude string

type Object = contract.Object

type Request struct {
	Source string
	Seed   *uint32
	// Parameters are scoped by scene ID. Datasets contain only the handles
	// authorized by the caller. Actual mapping takes place in the Go host.
	Parameters map[string]Object
	Datasets   Object
	Limits     luahost.Limits
}
type Program struct {
	Scenes  []Scene         `json:"scenes"`
	Nodes   []Node          `json:"nodes,omitempty"`
	Metrics luahost.Metrics `json:"-"`
}
type Scene struct {
	ID         string `json:"id"`
	Title      string `json:"title,omitempty"`
	Background string `json:"background,omitempty"`
	Items      []Item `json:"items"`
}
type Item struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	Step   string `json:"step_id,omitempty"`
	Fields Object `json:"fields"`
}
type Node struct {
	ID      string   `json:"id"`
	Depends []string `json:"depends,omitempty"`
	Value   any      `json:"value"`
}

func Operations() []string {
	return []string{"parameter", "step", "text", "shape", "formula", "path", "curve", "batch", "chart", "component", "motion", "control", "event", "select"}
}
func LanguageError() *contract.Diagnostic {
	d := contract.Error("unsupported_script_language", "language", "Only Lua authoring scripts are supported")
	d.Hint = "Open the existing presentation or rewrite the authoring script in Lua. No external interpreter is needed."
	return d
}

func Evaluate(ctx context.Context, run luahost.Runner, q Request) (*Program, error) {
	if run == nil {
		return nil, contract.Error("execution_disabled", "lua", "authoring not authorized")
	}
	params := Object{}
	for id, o := range q.Parameters {
		params[id] = o
	}
	values := Object{"datasets": q.Datasets, "parameters": params}
	r, err := run(ctx, luahost.Request{Source: q.Source, Seed: q.Seed, Prelude: prelude, Args: []any{values}, Limits: q.Limits})
	if err != nil {
		var f *luahost.Fault
		if errors.As(err, &f) {
			path := "source"
			if f.Line > 0 {
				path += fmt.Sprintf(":%d", f.Line)
			}
			d := contract.Error(f.Code, path, f.Message)
			d.Hint = "Check the indicated source and rerun preview. No changes were applied."
			return nil, d
		}
		return nil, err
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	raw, err := json.Marshal(r.Value)
	if err != nil {
		return nil, contract.Error("invalid_output", "program", err.Error())
	}
	var p Program
	if err = contract.Decode(raw, &p, luahost.MaxWire); err != nil {
		return nil, contract.Error("invalid_output", "program", err.Error())
	}
	if err = p.Check(); err != nil {
		return nil, err
	}
	p.Metrics = r.Metrics
	return &p, nil
}

func (p *Program) Check() error {
	if len(p.Scenes) == 0 || len(p.Scenes) > 256 || len(p.Nodes) > 512 {
		return contract.Error("budget_exceeded", "program", "invalid scene or node count")
	}
	names := map[string]bool{}
	count := 0
	for _, s := range p.Scenes {
		if !contract.Key(s.ID) || names[s.ID] || !contract.Label(s.Title, 1024) || len(s.Items) == 0 {
			return contract.Error("invalid_output", s.ID, "distinct, named, nonempty scene required")
		}
		names[s.ID] = true
		count += len(s.Items)
		if count > 8192 {
			return contract.Error("budget_exceeded", s.ID, "too many operations")
		}
		for i, it := range s.Items {
			if !slices.Contains(Operations(), it.Kind) || it.Fields == nil || it.Step != "" && !contract.Key(it.Step) || (it.Kind == "motion") != (it.Target != "") || it.Target != "" && !contract.Key(it.Target) {
				return contract.Error("invalid_output", fmt.Sprintf("%s.items[%d]", s.ID, i), "invalid operation, step or target")
			}
		}
	}
	// Dependencies on other compute nodes are explicit. Parameter and data
	// reads are always covered by the entire request fingerprint. A Lua
	// closure may read more than it declares, so never replay it in isolation.
	edges := map[string][]string{}
	for _, n := range p.Nodes {
		if _, ok := edges[n.ID]; ok || !contract.Key(n.ID) || n.Value == nil || len(n.Depends) > 256 {
			return contract.Error("invalid_output", n.ID, "invalid or duplicate compute node")
		}
		edges[n.ID] = n.Depends
	}
	state := map[string]int{}
	var visit func(string) error
	visit = func(id string) error {
		if state[id] == 2 {
			return nil
		}
		if state[id] == 1 {
			return contract.Error("dependency_cycle", id, "cyclic computation")
		}
		state[id] = 1
		for _, dep := range edges[id] {
			if !contract.Label(dep, 256) || dep == "" {
				return contract.Error("invalid_output", id, "invalid dependency")
			}
			key, explicit := strings.CutPrefix(dep, "node:")
			if _, ok := edges[key]; ok {
				if err := visit(key); err != nil {
					return err
				}
			} else if explicit {
				return contract.Error("missing_dependency", id, "unknown node "+key)
			}
		}
		state[id] = 2
		return nil
	}
	for _, n := range p.Nodes {
		if err := visit(n.ID); err != nil {
			return err
		}
	}
	return nil
}
