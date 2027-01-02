//go:build !js || !wasm || !dzs_compiled

package store

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestFreshPresentationMatchesValidatedMigration(t *testing.T) {
	original := Blank()
	want, err := Migrate(original)
	if err != nil {
		t.Fatal(err)
	}
	want["themes"] = []any{Theme("academic")}
	Obj(want["meta"])["themeId"] = "academic"
	Obj(want["meta"])["x-defaultFont"] = "system-ui"
	got := NewPresentation()
	if !reflect.DeepEqual(got, want) || !reflect.DeepEqual(original, Blank()) {
		t.Fatal("blank initialization or migration changed the document")
	}
	if _, err := Compile(got); err != nil {
		t.Fatal(err)
	}
	Obj(Obj(List(got["scenes"])[0])["base"])["elements"] = "invalid"
	if _, err := Compile(got); err == nil {
		t.Fatal("accepted invalid presentation")
	}
	if !reflect.DeepEqual(NewPresentation(), want) {
		t.Fatal("shared mutable blank content")
	}
	original["base"] = "invalid"
	if _, err := Migrate(original); err == nil {
		t.Fatal("accepted invalid legacy scene")
	}
}

// Opening a file from the shell can make its directory the current directory.
// Compile fresh schemas so sync.OnceValue cannot hide a startup failure.
func TestEmbeddedSchemasIgnoreWorkingDirectory(t *testing.T) {
	for _, folder := range []string{"演示", "with spaces", "slides#1", "50%"} {
		t.Run(folder, func(t *testing.T) {
			dir := filepath.Join(t.TempDir(), folder)
			if err := os.Mkdir(dir, 0700); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			for _, name := range []string{"deziro.schema.json", "deziro-v2.schema.json", "motion.schema.json"} {
				if err := os.WriteFile(name, []byte("false"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			for _, name := range []string{"deziro.schema.json", "projected", "projected-fast", "deziro-v2.schema.json"} {
				doc := Blank()
				if name == "deziro-v2.schema.json" {
					doc = NewPresentation()
				}
				spec := schemaFor(name)
				if err := spec.Validate(doc); err != nil {
					t.Fatalf("%s rejected valid document: %v", name, err)
				}
				if err := spec.Validate(O{}); err == nil {
					t.Fatalf("%s accepted an empty document", name)
				}
			}
		})
	}
}

func TestProjectionRequiresDisjointTags(t *testing.T) {
	branch := func(tag O) O {
		return O{"type": "object", "required": []any{"type"}, "properties": O{"type": tag}}
	}
	refs := func() O {
		return O{"oneOf": []any{O{"$ref": "#/$defs/text"}, O{"$ref": "#/$defs/shape"}}}
	}
	defs := O{"element": refs(), "text": branch(O{"const": "text"}), "shape": branch(O{"enum": []any{"shape", "edge"}})}
	optimize := func() O {
		preferTaggedUnion(defs, "element", "type", "shape")
		return Obj(defs["element"])
	}
	optimized := optimize()
	if Has(optimized, "oneOf") || len(List(optimized["anyOf"])) != 2 || Obj(List(optimized["anyOf"])[0])["$ref"] != "#/$defs/shape" {
		t.Fatal("did not specialize distinct tags")
	}
	optional := branch(O{"const": "shape"})
	delete(optional, "required")
	noType := branch(O{"const": "shape"})
	delete(noType, "type")
	for _, test := range []O{
		branch(O{"const": "text"}), branch(O{"enum": []any{"shape", "text"}}),
		branch(O{"type": "string"}), optional, noType, nil,
	} {
		defs["element"] = refs()
		defs["shape"] = test
		if v := optimize(); !Has(v, "oneOf") || Has(v, "anyOf") {
			t.Fatal("ambiguous variants:", test)
		}
	}
}

func TestProjectionKeepsSchemaErrors(t *testing.T) {
	d := Blank()
	steps := []any{}
	for _, id := range []string{"s1", "s2"} {
		steps = append(steps, O{"id": id, "ops": []any{O{"op_id": id, "action": "update", "targetId": "a", "set": O{"x": 5.}, "anim": O{"type": "morph", "duration": 100.}}}})
	}
	d["steps"] = steps
	old := &Plan{Doc: Copy(d)}
	if err := validateProjection(d, nil); err != nil {
		t.Fatal(err)
	}
	Obj(Obj(List(Obj(steps[1])["ops"])[0])["anim"])["type"] = "bad-motion"
	for _, err := range []error{validateAgainst(d, projectedContract()), validateProjection(d, nil), validateProjection(d, old)} {
		p, ok := err.(*Problem)
		if !ok || p.Path != "/steps/1/ops/0/anim/type" || p.Code != "INVALID_SCHEMA" {
			t.Fatal("schema diagnostics changed", err)
		}
	}
}
