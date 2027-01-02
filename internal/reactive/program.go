// Package reactive implements the data-only part of live presentation
// controls. It cannot open a file, execute user code or grant a permission.
// Both the desktop player and the Standard WASM decoder use this package.
package reactive

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
)

const (
	Field      = "x-playback"
	Manifest   = "x-public-handlers"
	Disabled   = "x-disabled-controls"
	MaxCatalog = 8 << 20
)

type Object = contract.Object

// Program contains the only executable role eligible for distribution.
// Consent binds the material reviewed by the author, not the reader's
// permission to execute it. A reader must always opt in independently.
type Program struct {
	Handler reaction.Definition `json:"handler"`
	Notice  string              `json:"notice"`
	Consent string              `json:"consent"`
}

func digest(h reaction.Definition, notice string) (string, error) {
	return contract.Hash([]any{reaction.Capability, h, notice})
}

func Publish(h reaction.Definition, notice string) (Program, error) {
	if err := public(h, notice); err != nil {
		return Program{}, err
	}
	sum, err := digest(h, notice)
	if err != nil {
		return Program{}, err
	}
	return contract.Copy(Program{h, notice, sum})
}

func (p Program) Verify() error {
	if err := public(p.Handler, p.Notice); err != nil {
		return err
	}
	sum, err := digest(p.Handler, p.Notice)
	if err != nil || sum != p.Consent {
		return contract.Error("source_changed", p.Handler.ID, "confirm public inputs, code and license after changes")
	}
	return nil
}

// High-confidence disclosure indicators are an extra check, never a
// substitute for reviewing the distribution declaration and the input.
var disclosure = regexp.MustCompile(`(?i)(?:file:/{2}|\b[a-z]:[\\/]|/(?:home|users|root|private|tmp|var/folders)/|-----begin (?:[a-z0-9 ]* )?private key-----|(?:bearer|api[_-]?key|access[_-]?token|password)\s*[:= ]\s*["']?[a-z0-9._/+-]{8,}|(?:ghp_|github_pat_|sk-)[a-z0-9_-]{18,})`)

func public(h reaction.Definition, notice string) error {
	if err := h.Check(); err != nil {
		return err
	}
	if h.Source == "" || !h.Public || !contract.Label(notice, 32<<10) || strings.TrimSpace(notice) == "" {
		return contract.Error("not_portable", h.ID, "explicit public handler source and redistribution notice required")
	}
	b, err := json.Marshal([]any{h, notice})
	if err != nil {
		return contract.Error("invalid_input", h.ID, "invalid public value")
	}
	if disclosure.Match(b) || disclosure.MatchString(h.Source) || sensitiveValue(h.Input) || sensitiveValue(h.Initial.State) {
		return contract.Error("private_content", h.ID, "remove private fields, local paths and credentials before sharing")
	}
	return nil
}

func sensitiveValue(v any) bool {
	switch x := v.(type) {
	case string:
		return disclosure.MatchString(x)
	case []any:
		for _, a := range x {
			if sensitiveValue(a) {
				return true
			}
		}
	case Object:
		for k, a := range x {
			switch strings.ToLower(k) {
			case "private", "x-private", "password", "apikey", "api_key", "accesstoken", "access_token", "credential", "secret", "speakernotes", "localpath", "x-authoring", "author_source", "generator_source":
				return true
			}
			if sensitiveValue(a) {
				return true
			}
		}
	}
	return false
}

// Program targets are relative. The shared host binds them below exactly
// one instance namespace. No parent traversal, selector, path or wildcard.
func Target(h reaction.Definition, member string) string { return h.Instance + "/" + member }

// Catalog is a whitelist of reviewed handlers, indexed by reachable scene.
type Catalog map[string][]Program

func Parse(value any) (Catalog, error) {
	if value == nil {
		return nil, nil
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, contract.Error("invalid_input", Manifest, "invalid interactive manifest")
	}
	var c Catalog
	if err = contract.Decode(raw, &c, MaxCatalog); err != nil {
		return nil, err
	}
	if err = c.Verify(); err != nil {
		return nil, err
	}
	return c, nil
}
func (c Catalog) Verify() error {
	if len(c) > reaction.MaxHandlers {
		return contract.Error("budget_exceeded", Manifest, "too many reactive scenes")
	}
	count := 0
	for _, scene := range contract.Sorted(c) {
		list := c[scene]
		if !contract.Label(scene, 256) || scene == "" || len(list) == 0 {
			return contract.Error("invalid_input", Manifest, "missing scene or controls")
		}
		seen := map[string]bool{}
		for _, item := range list {
			count++
			if count > reaction.MaxHandlers {
				return contract.Error("budget_exceeded", Manifest, "too many live controls")
			}
			if err := item.Verify(); err != nil {
				return err
			}
			name := item.Handler.Instance
			if seen[name] {
				return contract.Error("conflict", scene, "two handlers cannot write into the same instance")
			}
			seen[name] = true
		}
	}
	return nil
}
func (c Catalog) Public() (Object, error) {
	raw, err := json.Marshal(c)
	if err != nil {
		return nil, err
	}
	var out Object
	if err = contract.Decode(raw, &out, MaxCatalog); err != nil {
		return nil, err
	}
	return out, nil
}
