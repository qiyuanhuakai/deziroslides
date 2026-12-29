package store

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
func TestConformance(t *testing.T) {
	var cases []struct {
		ID       string
		Document O
		Expect   []struct {
			DurationMs int
			P, S       map[string]O
		}
		Error string
	}
	if err := json.Unmarshal(read(t, "../../schema/conformance-tests/steps.json"), &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		t.Run(c.ID, func(t *testing.T) {
			p, e := Compile(c.Document)
			if c.Error != "" {
				if e == nil || e.(*Problem).Code != c.Error || e.(*Problem).Path == "" {
					t.Fatalf("want %s, got %v", c.Error, e)
				}
				return
			}
			if e != nil {
				t.Fatal(e)
			}
			for i, expect := range c.Expect {
				a := p.At(i + 1)
				if a.Duration != expect.DurationMs {
					t.Errorf("duration %d, want %d", a.Duration, expect.DurationMs)
				}
				check := func(want map[string]O, got State) {
					for id, o := range want {
						if o == nil && got.get(id) != nil {
							t.Error(id, "still present")
						}
						for k, v := range o {
							if !reflect.DeepEqual(got.get(id)[k], v) {
								t.Error(i, id, k, got.get(id)[k], v)
							}
						}
					}
				}
				check(expect.P, a.P)
				check(expect.S, a.S)
			}
			data, _ := json.Marshal(c.Document)
			d, _ := Parse(data)
			again, err := Compile(d)
			if err != nil || !reflect.DeepEqual(p, again) {
				t.Fatal("roundtrip", err)
			}
		})
	}
}
func TestSpec(t *testing.T) {
	text := string(read(t, "../../docs/spec.md"))
	_, s, _ := strings.Cut(text, "```json")
	s, _, _ = strings.Cut(s, "```")
	d, err := Parse([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	p, err := Compile(d)
	if err != nil {
		t.Fatal(err)
	}
	for i, n := range []int{800, 600, 200} {
		if p.Steps[i].Duration != n {
			t.Fatal(p.Steps[i])
		}
	}
	if !reflect.DeepEqual(p.At(1).S, p.At(3).S) {
		t.Fatal("temporary keys leaked")
	}
}
