package store

import (
	"github.com/qiyuanhuakai/deziroslides/internal/lessonpacks/tracegen"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func manualSort(t *testing.T) O {
	t.Helper()
	doc, err := NewExample("sort", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := Find(doc, "scenes", "scene")
	Obj(Definition(sc, "item_C")["style"])["bg"] = "#BD7354"
	base := Obj(sc["base"])
	base["elements"] = append(List(base["elements"]), O{"id": "myLabel", "type": "text", "x": 60., "y": 220., "w": 160., "h": 35., "content": "第二个 3"})
	sc["relations"] = []any{O{"id": "link", "type": "follow", "sourceId": "item_C", "targetId": "myLabel", "params": O{"offsetY": -32.}}}
	step := Find(sc, "steps", "event_insert_C")
	step["note"] = "Keep this note"
	mark := O{"id": "break", "ops": []any{}, "stopBefore": O{"stepId": "event_insert_C", "atMs": 180.}}
	for i, v := range List(sc["steps"]) {
		if Obj(v)["id"] == "event_insert_C" {
			sc["steps"] = slices.Insert(List(sc["steps"]), i, any(mark))
			break
		}
	}
	return doc
}
func TestAlgorithmTraceRebuild(t *testing.T) {
	doc := manualSort(t)
	db, err := New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	before := db.Read()
	original := Digest(before.Doc)
	sc := Find(before.Doc, "scenes", "scene")
	cmd := O{"type": "rebuild_algorithm", "scene_id": "scene", "input": append([]any{0.}, List(Obj(sc["algorithm"])["input"])...)}
	cmd = prepareTestTrace(t, doc, cmd)
	candidate, err := RebuildAlgorithm(sc, cmd)
	if err != nil || len(candidate.Review) > 0 {
		t.Fatal(err, candidate.Review)
	}
	if _, err = db.ManualCommands(before.Revision, []any{cmd}, false); err != nil {
		t.Fatal(err)
	}
	changed := db.Read()
	sc = Find(changed.Doc, "scenes", "scene")
	if Obj(Definition(sc, "item_C")["style"])["bg"] != "#BD7354" || Find(sc, "relations", "link")["sourceId"] != "item_C" || Find(sc, "steps", "event_insert_C")["note"] != "Keep this note" || Find(sc, "steps", "break") == nil {
		t.Fatal("manual edit lost")
	}
	m := Obj(sc["algorithm"])
	ev := List(m["events"])
	order := List(Obj(ev[len(ev)-1])["order"])
	if !slices.Equal(order, []any{"r1", "B", "D", "A", "C"}) {
		t.Fatal("not stable", order)
	}
	dest := filepath.Join(t.TempDir(), "sort.dzs")
	if err = db.SaveProject(t.Context(), dest, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	round, err := OpenProject(dest, true)
	if err != nil {
		t.Fatal(err)
	}
	if Digest(Find(round.Doc, "scenes", "scene")["algorithm"]) != Digest(m) {
		t.Fatal("model lost")
	}
	if !db.History(false) || Digest(db.Read().Doc) != original {
		t.Fatal("single undo")
	}
}
func TestAlgorithmUnkeyedInsertion(t *testing.T) {
	doc := manualSort(t)
	sc := Find(doc, "scenes", "scene")
	cmd := O{"input": []any{0., 3., 1., 3., 2.}}
	cmd = prepareTestTrace(t, doc, cmd)
	change, err := RebuildAlgorithm(sc, cmd)
	if err != nil {
		t.Fatal(err)
	}
	next := change.Scene
	if len(change.Review) != 0 || Obj(Definition(next, "item_C")["style"])["bg"] != "#BD7354" ||
		Find(next, "relations", "link")["sourceId"] != "item_C" || Find(next, "steps", "event_insert_C")["note"] != "Keep this note" ||
		Find(next, "steps", "break") == nil {
		t.Fatal("unique insertion lost identity", change.Review)
	}
	before := List(Obj(sc["algorithm"])["input"])
	for _, tc := range []struct {
		in   []any
		want []any
	}{
		{[]any{3., 1., 3., 2.}, []any{"A", "B", "C", "D"}},
		{[]any{3., 3., 1., 3., 2.}, []any{"r1", "r2", "B", "C", "D"}},
		{[]any{3., 3., 2.}, []any{"A", "C", "D"}},
		{[]any{3., 1., O{"id": "new", "value": 3.}, 3., 2.}, []any{"A", "B", "new", "C", "D"}},
		{[]any{3., 1., 3., 3., 2.}, []any{"A", "B", "r1", "r2", "D"}},
		{[]any{3., 2., 3., 4.}, []any{"r1", "D", "r2", "r3"}},
	} {
		rows, _, err := algorithmInput(tc.in, before)
		if err != nil || !slices.Equal(algorithmOrder(rows), tc.want) {
			t.Errorf("%v: got %v, want %v, err %v", tc.in, rows, tc.want, err)
		}
	}
}

func TestAlgorithmCandidateReview(t *testing.T) {
	doc := manualSort(t)
	db, err := New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	original := Digest(db.Read().Doc)
	sc := Find(doc, "scenes", "scene")
	cmd := O{"type": "rebuild_algorithm", "scene_id": "scene", "input": []any{3., 2., 3., 4.}}
	cmd = prepareTestTrace(t, doc, cmd)
	draft, err := RebuildAlgorithm(sc, cmd)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(draft.Review, "item_C") || !slices.Contains(draft.Review, "link") {
		t.Fatal(draft.Review)
	}
	if _, err = db.Commands(db.Read().Revision, []any{cmd}, false, false); err == nil || !strings.Contains(err.Error(), "REVIEW") {
		t.Fatal("unsafe write", err)
	}
	if Digest(db.Read().Doc) != original {
		t.Fatal("modified source")
	}
	cmd["accept_candidate"] = draft.Digest
	if _, err = db.Commands(db.Read().Revision, []any{cmd}, false, false); err == nil || !strings.Contains(err.Error(), "AUTHOR_ONLY") || Digest(db.Read().Doc) != original {
		t.Fatal("preview must not allow unattended adoption", err)
	}
	if _, err = db.ManualCommands(db.Read().Revision, []any{cmd}, false); err != nil {
		t.Fatal(err)
	}
	if !db.History(false) || Digest(db.Read().Doc) != original {
		t.Fatal("undo candidate")
	}
}
func TestAlgorithmNarratives(t *testing.T) {
	doc, err := NewExample("sort", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	sc := Find(doc, "scenes", "scene")
	summary := AlgorithmSummary(sc)
	brief, err := RebuildAlgorithm(sc, O{"route": "brief"})
	if err != nil {
		t.Fatal(err)
	}
	if len(brief.Review) != 0 || len(List(brief.Scene["steps"])) != 4 || len(List(summary["stops"])) != 12 {
		t.Fatal(brief.Review)
	}
	if Digest(Obj(sc["algorithm"])["events"]) != Digest(Obj(brief.Scene["algorithm"])["events"]) {
		t.Fatal("facts changed")
	}
	if Obj(List(AlgorithmSummary(brief.Scene)["stops"])[3])["comparisons"] != 5 {
		t.Fatal("counter")
	}
	trace := O{"kind": "trace", "input": Obj(sc["algorithm"])["input"], "events": Obj(sc["algorithm"])["events"]}
	data, err := RebuildAlgorithm(sc, trace)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = RebuildAlgorithm(data.Scene, O{"input": []any{1., 3.}}); err == nil || !strings.Contains(err.Error(), "STALE") {
		t.Fatal(err)
	}
	altered := Copy(trace)
	Obj(List(altered["events"])[0])["order"] = []any{"A", "B", "C", "C"}
	if _, err = RebuildAlgorithm(data.Scene, O{"input": []any{O{"id": "A", "value": 4.}, O{"id": "B", "value": 1.}, O{"id": "C", "value": 3.}, O{"id": "D", "value": 2.}}, "events": trace["events"]}); err == nil || !strings.Contains(err.Error(), "STALE") {
		t.Fatal("stale events re-used", err)
	}
	if _, err = RebuildAlgorithm(sc, altered); err == nil {
		t.Fatal("malformed trace")
	}
}

func TestAlgorithmPair(t *testing.T) {
	doc, err := NewExample("sortCompare", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	view := Find(doc, "scenes", "scene")
	if len(List(view["steps"])) != 4 {
		t.Fatal("expected 3 adjacent swaps and completion")
	}
	left, right := Find(doc, "scenes", "insertion"), Find(doc, "scenes", "bubble")
	Obj(Definition(left, "item_C")["style"])["bg"] = "#F28482"
	before := Digest(doc)
	db, err := New(doc, "")
	if err != nil {
		t.Fatal(err)
	}
	state := db.Read()
	cmd := O{"type": "rebuild_algorithm", "scene_id": "scene", "input": append([]any{0.}, List(Obj(right["algorithm"])["input"])...), "alignment": "compare"}
	cmd = prepareTestTrace(t, state.Doc, cmd)
	plan, info, err := PreviewAlgorithm(state.Plan, cmd)
	if err != nil || info["requires_review"] != false || len(List(info["stops"])) < 6 {
		t.Fatal(info, err)
	}
	if _, err = db.ManualCommands(state.Revision, []any{cmd}, false); err != nil {
		t.Fatal(err)
	}
	updated := db.Read()
	if diff := Differences(plan.Doc, updated.Doc); len(diff) > 0 {
		t.Fatal("preview mismatch", diff[0].Path)
	}
	for _, id := range []string{"insertion", "bubble"} {
		sc := Find(updated.Doc, "scenes", id)
		if len(List(Obj(sc["algorithm"])["input"])) != 5 || (Obj(Definition(sc, "item_C")["style"])["bg"] == "#F28482") != (id == "insertion") {
			t.Fatal(id)
		}
	}
	if _, info, err := PreviewAlgorithm(updated.Plan, O{"scene_id": "scene", "alignment": "move"}); err != nil || info["requires_review"] != false {
		t.Fatal("generated metadata is not a hand edit", err, info["review"])
	}
	if !db.History(false) || Digest(db.Read().Doc) != before {
		t.Fatal("one undo must restore both sides")
	}
}

func prepareTestTrace(t *testing.T, doc, cmd O) O {
	t.Helper()
	input := With(cmd, O{"scene_id": "scene"})
	if _, err := PrepareAlgorithm(doc, input, nil); err == nil {
		t.Fatal("changed input without grant")
	}
	req, err := PrepareAlgorithm(doc, input, tracegen.Compute(t.Context(), pkgmanager.User(), luahost.Run))
	if err != nil {
		t.Fatal(err)
	}
	return req
}
func TestSavedTraceWithoutProvider(t *testing.T) {
	doc := manualSort(t)
	t.Setenv("DZS_PACKAGE_DIR", t.TempDir())
	t.Setenv("DZS_DISABLE_LUA", "1")
	plan, err := Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := plan.Playback(false); err != nil {
		t.Fatal(err)
	}
	cmd, err := PrepareAlgorithm(doc, O{"scene_id": "scene", "route": "brief"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := PreviewAlgorithm(plan, cmd); err != nil {
		t.Fatal(err)
	}
	model := Obj(Find(doc, "scenes", "scene")["algorithm"])
	for _, v := range List(model["events"]) {
		ev := Obj(v)
		if ev["kind"] == "move" {
			ev["order"] = algorithmOrder(List(model["input"]))
			if checkTrace(model) == nil {
				t.Fatal("inconsistent move accepted")
			}
			return
		}
	}
	t.Fatal("no move")
}
