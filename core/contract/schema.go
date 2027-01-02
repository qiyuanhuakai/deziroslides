package contract

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Schema is a closed, portable subset of JSON Schema. Every object is closed,
// references and remote keywords are not supported. Units and UI hints are
// descriptive and never change the data during validation.
type Schema struct {
	Type                 string            `json:"type"`
	Title                string            `json:"title,omitempty"`
	Description          string            `json:"description,omitempty"`
	Unit                 string            `json:"unit,omitempty"`
	Default              any               `json:"default,omitempty"`
	Enum                 []any             `json:"enum,omitempty"`
	Minimum              *float64          `json:"minimum,omitempty"`
	Maximum              *float64          `json:"maximum,omitempty"`
	MinLength            int               `json:"minLength,omitempty"`
	UniqueBy             string            `json:"uniqueBy,omitempty"`
	KeyString            bool              `json:"key,omitempty"`
	Live                 bool              `json:"live,omitempty"`
	MaxLength            *int              `json:"maxLength,omitempty"`
	MinItems             int               `json:"minItems,omitempty"`
	MaxItems             *int              `json:"maxItems,omitempty"`
	Items                *Schema           `json:"items,omitempty"`
	Properties           map[string]Schema `json:"properties,omitempty"`
	Required             []string          `json:"required,omitempty"`
	AdditionalProperties bool              `json:"additionalProperties,omitempty"`
}

func Ptr[T any](v T) *T { return &v }

func (s Schema) Check() error {
	n := 4096
	return s.check("$", 0, &n)
}
func (s Schema) check(path string, depth int, left *int) error {
	*left--
	if depth > 20 || *left < 0 {
		return Error("budget_exceeded", path, "schema too large or recursive")
	}
	fail := func(msg string) error { return Error("invalid_schema", path, msg) }
	if !Label(s.Unit, 64) || !Label(s.Description, 4096) || !Label(s.Title, 256) || s.AdditionalProperties {
		return fail("bounded, closed schema required")
	}
	if s.Type != "array" && (s.UniqueBy != "" || s.MinItems != 0 || s.MaxItems != nil || s.Items != nil) ||
		s.Type != "object" && (len(s.Properties) > 0 || len(s.Required) > 0) ||
		s.Type != "string" && (s.MaxLength != nil || s.MinLength != 0 || s.KeyString) ||
		s.Type != "number" && s.Type != "integer" && (s.Minimum != nil || s.Maximum != nil) {
		return fail("keyword incompatible with type")
	}
	switch s.Type {
	case "object":
		seen := make(map[string]bool)
		for _, k := range s.Required {
			if _, ok := s.Properties[k]; !ok || seen[k] {
				return fail("required property missing or duplicated: " + k)
			}
			seen[k] = true
		}
		for _, k := range Sorted(s.Properties) {
			if !Key(k) {
				return fail("invalid property name")
			}
			if err := s.Properties[k].check(path+"."+k, depth+1, left); err != nil {
				return err
			}
		}
	case "array":
		if s.Items == nil || s.MinItems < 0 || s.MinItems > 250000 || s.MaxItems != nil && (*s.MaxItems < s.MinItems || *s.MaxItems > 250000) {
			return fail("invalid array constraints")
		}
		if s.UniqueBy != "" && (s.Items.Type != "object" || !slices.Contains(s.Items.Required, s.UniqueBy) || s.Items.Properties[s.UniqueBy].Type != "string") {
			return fail("uniqueBy needs a required string item property")
		}
		if err := s.Items.check(path+"[]", depth+1, left); err != nil {
			return err
		}
	case "string":
		if s.MinLength < 0 || s.MinLength > 65536 || s.MaxLength != nil && (*s.MaxLength < s.MinLength || *s.MaxLength > 65536) {
			return fail("invalid length")
		}
	case "boolean":
	case "number", "integer":
		if s.Minimum != nil && !Finite(*s.Minimum) || s.Maximum != nil && !Finite(*s.Maximum) || s.Maximum != nil && s.Minimum != nil && *s.Minimum > *s.Maximum {
			return fail("invalid numeric range")
		}
	default:
		return fail("unsupported type")
	}
	if len(s.Enum) > 0 {
		if s.Type == "object" || s.Type == "array" || len(s.Enum) > 256 {
			return fail("invalid enum")
		}
		z := s
		z.Enum = nil
		for i, item := range s.Enum {
			if z.Validate(item) != nil || slices.ContainsFunc(s.Enum[:i], func(v any) bool { return equal(v, item) }) {
				return fail("invalid or duplicate enum value")
			}
		}
	}
	if s.Default != nil {
		if err := s.Validate(s.Default); err != nil {
			return fail("invalid default: " + err.Error())
		}
	}
	return nil
}
func equal(a, b any) bool {
	if x, ok := Number(a); ok {
		y, ok := Number(b)
		return ok && x == y
	}
	switch v := a.(type) {
	case bool:
		return v == b
	case string:
		return v == b
	}
	return false
}
func (s Schema) Validate(v any) error { return s.ValidateAt("$", v) }
func (s Schema) ValidateAt(path string, v any) error {
	n := 500000
	return s.validate(path, v, 0, &n)
}
func (s Schema) validate(path string, v any, d int, remaining *int) error {
	*remaining--
	if *remaining < 0 || d > 32 {
		return Error("budget_exceeded", path, "too many values")
	}
	bad := func(msg string) error { return Error("invalid_input", path, msg) }
	if len(s.Enum) > 0 && !slices.ContainsFunc(s.Enum, func(a any) bool { return equal(a, v) }) {
		return bad("value is not in enum")
	}
	switch s.Type {
	case "object":
		obj, ok := v.(Object)
		if !ok || obj == nil {
			return bad("expected record")
		}
		if len(obj) > 4096 {
			return bad("object too large")
		}
		for _, k := range s.Required {
			if _, ok := obj[k]; !ok {
				return Error("invalid_input", path+"."+k, "missing required property")
			}
		}
		for _, k := range Sorted(obj) {
			z, ok := s.Properties[k]
			if !ok {
				return Error("invalid_input", path+"."+k, "unexpected property")
			}
			if err := z.validate(path+"."+k, obj[k], d+1, remaining); err != nil {
				return err
			}
		}
	case "array":
		arr, ok := v.([]any)
		if !ok || arr == nil || len(arr) > 250000 || len(arr) < s.MinItems || s.MaxItems != nil && len(arr) > *s.MaxItems || s.Items == nil {
			return bad("invalid array length or item type")
		}
		var seen map[string]bool
		if s.UniqueBy != "" {
			seen = make(map[string]bool, len(arr))
		}
		for i, item := range arr {
			if err := s.Items.validate(path+"["+strconv.Itoa(i)+"]", item, d+1, remaining); err != nil {
				return err
			}
			if seen != nil {
				obj, _ := item.(Object)
				k, ok := obj[s.UniqueBy].(string)
				if !ok {
					return bad("invalid unique key")
				}
				if seen[k] {
					return Error("invalid_input", fmt.Sprintf("%s[%d].%s", path, i, s.UniqueBy), "duplicate stable key")
				}
				seen[k] = true
			}
		}
	case "number", "integer":
		n, ok := Number(v)
		if !ok || s.Type == "integer" && math.Trunc(n) != n {
			return bad("expected finite " + s.Type)
		}
		if s.Minimum != nil && n < *s.Minimum || s.Maximum != nil && n > *s.Maximum {
			return bad("outside declared range")
		}
	case "string":
		str, ok := v.(string)
		if !ok || !Label(str, 262144) || s.KeyString && !Key(str) || s.MinLength > 0 && utf8.RuneCountInString(str) < s.MinLength || s.MaxLength != nil && utf8.RuneCountInString(str) > *s.MaxLength {
			return bad("invalid or too long string")
		}
	case "boolean":
		if _, ok := v.(bool); !ok {
			return bad("expected boolean")
		}
	default:
		return bad("unknown schema type")
	}
	return nil
}

// Resolve copies the input and applies defaults only for omitted properties.
// No string-to-number conversion, implicit null handling or key folding.
func (s Schema) Resolve(data Object) (Object, error) {
	if err := s.Check(); err != nil {
		return nil, err
	}
	if s.Type != "object" {
		return nil, Error("invalid_schema", "$", "record schema required")
	}
	if data == nil {
		data = Object{}
	}
	v, err := Copy(data)
	if err != nil {
		return nil, Error("invalid_input", "$", err.Error())
	}
	var fill func(Schema, any) error
	fill = func(t Schema, item any) error {
		switch x := item.(type) {
		case Object:
			for _, k := range Sorted(t.Properties) {
				child := t.Properties[k]
				if _, ok := x[k]; !ok && child.Default != nil {
					def, e := Copy(child.Default)
					if e != nil {
						return e
					}
					x[k] = def
				}
				if err := fill(child, x[k]); err != nil {
					return err
				}
			}
		case []any:
			if t.Items != nil {
				for _, a := range x {
					if err := fill(*t.Items, a); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err = fill(s, v); err != nil {
		return nil, err
	}
	if err = s.Validate(v); err != nil {
		return nil, err
	}
	return v, nil
}

// Record is shorthand for a closed object with all its fields required.
func Record(fields map[string]Schema) Schema {
	return Schema{Type: "object", Properties: fields, Required: Sorted(fields)}
}
func Range(lo, hi float64) Schema { return Schema{Type: "number", Minimum: Ptr(lo), Maximum: Ptr(hi)} }
func Array(s Schema, min, max int) Schema {
	return Schema{Type: "array", Items: &s, MinItems: min, MaxItems: &max}
}

// Index permits only object paths (never code or a URL).
func Index(root Object, key string) (any, error) {
	var v any = root
	if Key(key) {
		for _, k := range strings.Split(key, ".") {
			rec, ok := v.(Object)
			if !ok {
				return nil, Error("invalid_input", key, "expected record")
			}
			v, ok = rec[k]
			if !ok {
				return nil, Error("invalid_input", key, fmt.Sprintf("missing field %q", k))
			}
		}
		return v, nil
	}
	return nil, Error("invalid_input", key, "invalid key path")
}
