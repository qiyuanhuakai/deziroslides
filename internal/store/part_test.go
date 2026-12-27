package store

import (
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestFineEditsPreserveMarkupAndRecover(t *testing.T) {
	d := gridBook()
	sc := Find(d, "scenes", "s1")
	raw := `图😀<a href="https://example.org/unchanged"><b>A</b><i>B</i></a> &amp; C`
	Obj(sc["base"])["elements"] = append(List(Obj(sc["base"])["elements"]), item("text", "line", O{"content": raw}))
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	rev := db.Read().Revision
	rangeCmd := O{"type": "edit_text_range", "scene_id": "s1", "element_id": "line", "start": 2., "end": 4., "expected": "AB", "replacement": "甲<乙", "format": O{"fontSize": 27.5, "color": "#1473d9"}}
	cell := O{"type": "edit_part", "scene_id": "s1", "element_id": "display", "part": "cell", "row_id": "r2", "column_id": "amount", "patch": O{"bg": "#336699", "fontWeight": 660.}}
	point := O{"type": "edit_part", "scene_id": "s2", "element_id": "display", "part": "point", "row_id": "r2", "column_id": "amount", "patch": O{"bg": "#d72707"}}
	legend := O{"type": "edit_part", "scene_id": "s2", "element_id": "display", "part": "legend", "column_id": "amount", "label": "Label without source change"}
	check := func() {
		t.Helper()
		r := db.Read()
		tc := Obj(Definition(Find(r.Doc, "scenes", "s1"), "display")["data"])
		cc := Obj(Definition(Find(r.Doc, "scenes", "s2"), "display")["data"])
		if GridStyle(tc, "r2", "amount")["bg"] != "#336699" || Obj(Obj(cc["partStyles"])[`["point","amount","r2"]`])["bg"] != "#d72707" || Obj(cc["labelOverrides"])[`["legend","amount",""]`] != legend["label"] {
			t.Fatal(tc, cc)
		}
		got := Str(Definition(Find(r.Doc, "scenes", "s1"), "line")["content"])
		chars, _ := visibleRuns(got, true)
		if string(chars) != "图😀甲<乙 & C" || !strings.Contains(got, `<a href="https://example.org/unchanged"><b>`) || !strings.Contains(got, `font-size:27.5px`) || !strings.Contains(got, "</i></a> &amp; C") || Digest(r.Doc["datasets"]) != Digest(d["datasets"]) {
			t.Fatal(got)
		}
	}
	if _, err := db.Commands(rev, []any{rangeCmd, cell, point, legend}, true, false); err != nil {
		t.Fatal(err)
	}
	check()
	// A failure in the second command may not leave the first one applied.
	rev = db.Read().Revision
	clear := With(legend, O{"label": nil})
	for _, stale := range []O{rangeCmd, With(point, O{"row_id": "missing"}), With(cell, O{"expected": O{"bg": "#ffffff"}}), With(rangeCmd, O{"expected": "甲<", "format": O{"fontFamily": "X;position:absolute"}})} {
		if _, err := db.Commands(rev, []any{clear, stale}, true, false); err == nil || db.Read().Revision != rev {
			t.Fatal(stale, err)
		}
		check()
	}
	delete(cell, "patch")
	cell["unset"] = []any{"bg"}
	if _, err := db.Commands(rev, []any{clear, cell}, true, false); err != nil {
		t.Fatal(err)
	}
	table := Obj(Definition(Find(db.Read().Doc, "scenes", "s1"), "display")["data"])
	chart := Obj(Definition(Find(db.Read().Doc, "scenes", "s2"), "display")["data"])
	if st := GridStyle(table, "r2", "amount"); st["bg"] != nil || st["fontWeight"] != 660. || len(Obj(chart["labelOverrides"])) > 0 {
		t.Fatal(table, chart)
	}
}

func TestFineKeyEdit(t *testing.T) {
	d := keyFixture(keyMotion("change", "opacity", .2, 1.))
	db, err := New(d, "")
	if err != nil {
		t.Fatal(err)
	}
	sc := Obj(List(d["scenes"])[0])
	run := func(k string, fields O) error {
		_, err := db.Commands(db.Read().Revision, []any{With(O{"type": "edit_timeline", "scene_id": sc["id"], "step_id": "point", "action_id": "change", "operation": k, "key_time": .4}, fields)}, true, false)
		return err
	}
	get := func() []any {
		return List(Find(Find(Find(db.Read().Doc, "scenes", Str(sc["id"])), "steps", "point"), "motion", "change")["keys"])
	}
	add := O{"patch": O{"value": .7, "ease": "spring", "damping": 12.}}
	if err = run("insert_key", add); err != nil || len(get()) != 3 {
		t.Fatal(err, get())
	}
	if err = run("insert_key", add); err == nil {
		t.Fatal("implicit overwrite")
	}
	if err = run("patch_key", O{"patch": O{"value": .4}, "expected": .1}); err == nil {
		t.Fatal("missed expected value")
	}
	if err = run("patch_key", O{"patch": O{"value": .4}, "expected": .7}); err != nil || Obj(get()[1])["ease"] != "spring" {
		t.Fatal(err, get())
	}
	if err = run("remove_key", O{"key_time": 1.}); err == nil {
		t.Fatal("deleted endpoint")
	}
	if err = run("remove_key", O{"expected": .4}); err != nil || len(get()) != 2 {
		t.Fatal(err, get())
	}
}

func TestDirectFeaturesAndGitSource(t *testing.T) {
	db, entry, _ := gitStore(t)
	initial := db.Read()
	sid := Str(Obj(List(initial.Doc["scenes"])[0])["id"])
	id := initial.Origin.ID()
	// Legacy viewport crops and ordinary text do not require a new reader.
	for _, x := range []O{{"type": "image", "crop": O{"x": .1, "width": .75}}, {"type": "text", "content": "v1"}, {"appearance": O{"stroke": 3.}}} {
		features, _ := dzs.Features(x)
		if slices.Contains(features, any(dzs.Direct)) {
			t.Fatal("upgraded old content", x)
		}
	}
	for _, x := range []O{{"type": "image", "crop": O{"space": "source"}}, {"type": "text", "x-timeFields": true}, {"appearance": O{"geometry": O{"points": []any{}}}}, {"data": O{"items": []any{O{"crop": O{"space": "source"}}}}}} {
		features, _ := dzs.Features(x)
		if !slices.Contains(features, any(dzs.Direct)) {
			t.Fatal("new layout unmarked", x)
		}
	}
	steps := List(Find(initial.Doc, "scenes", sid)["steps"])
	var after any
	if len(steps) > 0 {
		after = Obj(steps[len(steps)-1])["id"]
	}
	action := keyMotion("timeTrack", "opacity", .5, 1.)
	action["targets"] = []any{"clock"}
	cmds := []any{
		O{"type": "create_base_element", "scene_id": sid, "element": O{"type": "text", "id": "clock", "x": 32., "y": 34., "w": 340., "h": 90., "content": "Time {time}", "x-timeFields": true, "style": O{"boxMode": "wrap"}}},
		O{"type": "edit_text_range", "scene_id": sid, "element_id": "clock", "start": 0., "end": 4., "expected": "Time", "replacement": "时间", "format": O{"fontWeight": 700.}},
		O{"type": "insert_step", "scene_id": sid, "after_step_id": after, "step": O{"id": "newStep", "ops": []any{}, "motion": []any{action}}},
		O{"type": "edit_timeline", "scene_id": sid, "step_id": "newStep", "operation": "insert_key", "action_id": "timeTrack", "key_time": .5, "patch": O{"value": .7, "ease": "spring"}}}
	if _, err := db.Commands(initial.Revision, cmds, true, false); err != nil {
		t.Fatal(err)
	}
	content := Digest(db.Read().Doc)
	if err := db.Save(entry); err != nil {
		t.Fatal(err)
	}
	p, err := OpenInitial(entry)
	if err != nil {
		t.Fatal(err)
	}
	if p.Origin.ID() != id || Digest(p.Doc) != content {
		t.Fatal("source changed identity or data")
	}
	out := filepath.Join(t.TempDir(), "direct.dzs")
	if err = WriteProject(t.Context(), dzs.Transaction{Path: out}, p.Doc, p.Origin.Container); err != nil {
		t.Fatal(err)
	}
	q, err := OpenProject(out, true)
	if err != nil {
		t.Fatal(err)
	}
	a := q.Origin.Container.Archive
	defer a.Close()
	if Digest(q.Doc) != content || q.Origin.ID() != id {
		for i, x := range Differences(p.Doc, q.Doc) {
			if i < 5 {
				t.Log(x.Path)
			}
		}
		t.Fatal("container changed identity or direct edits", id == q.Origin.ID(), content, Digest(q.Doc))
	}
	for _, k := range []string{dzs.Sequence, dzs.Direct, dzs.Keyframes} {
		if !slices.Contains(List(a.Meta["requiredFeatures"]), any(k)) {
			t.Fatal(k, a.Meta["requiredFeatures"])
		}
	}
}
