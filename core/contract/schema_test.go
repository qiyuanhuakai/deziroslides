package contract

import (
	"context"
	"errors"
	"math"
	"strings"
	"testing"
)

func TestContracts(t *testing.T) {
	n := Range(0, 8)
	n.Default = 2
	s := Record(map[string]Schema{"scale": n, "points": Array(Record(map[string]Schema{"x": n, "name": {Type: "string", MaxLength: Ptr(1)}}), 1, 3)})
	a := Object{"name": "蓝"}
	v, err := s.Resolve(Object{"points": []any{a}})
	if err != nil {
		t.Fatal(err)
	}
	if v["scale"] != 2. || v["points"].([]any)[0].(Object)["x"] != 2. || len(a) != 1 {
		t.Fatal(v)
	}
	for _, value := range []any{0, Object{"points": []any{Object{"x": 1, "name": "xx"}}, "scale": 1}, Object{"scale": 4, "extra": 2, "points": []any{}}, nil} {
		if s.Validate(value) == nil {
			t.Fatal(value)
		}
	}
	if !errors.Is(Explain(context.Canceled), context.Canceled) {
		t.Fatal("context")
	}
	for _, bad := range []Schema{{Type: "object", Required: []string{"x"}}, {Type: "string", Default: true}, {Type: "array"}, Range(5, 1), Range(math.NaN(), 5), {Type: "number", Enum: []any{1, 1.}}} {
		if bad.Check() == nil {
			t.Fatal(bad)
		}
	}
}
func TestBoundedDecode(t *testing.T) {
	for _, s := range []string{`{"a":0,"\u0061":2}`, `{"a":1,"b":2}`, `{"a":1e500}`, "{}{}", strings.Repeat("[", 65) + strings.Repeat("]", 65), string([]byte{0xff})} {
		var v struct {
			A int `json:"a"`
		}
		if Decode([]byte(s), &v, 1024) == nil {
			t.Fatal(s)
		}
	}
}

func TestCanonicalWireKeys(t *testing.T) {
	var d struct {
		Details []struct {
			Enable bool `json:"enable"`
		} `json:"details"`
	}
	for _, s := range []string{`{"details":[{"enable":false,"Enable":true}]}`, `{"Details":[]}`, `{"details":[{"enable":true,"enable":false}]}`} {
		if Decode([]byte(s), &d, 1024) == nil {
			t.Fatal(s)
		}
	}
	if err := Decode([]byte(`{"details":[{"enable":true}]}`), &d, 1024); err != nil || !d.Details[0].Enable {
		t.Fatal(err)
	}
	var user Object
	if err := Decode([]byte(`{"a":1,"A":2}`), &user, 1024); err != nil || len(user) != 2 {
		t.Fatal(err, user)
	}
}
