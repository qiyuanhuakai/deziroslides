package compose

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/luaext"
	"github.com/qiyuanhuakai/deziroslides/luahost"
)

type lessonFixture struct {
	options Options
	id      string
	input   O
	name    string
}

func loadLesson(t *testing.T, name string) lessonFixture {
	t.Helper()
	m := pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	opt := Local()
	opt.Manager = m
	raw, err := dzsp.PackFS(t.Context(), os.DirFS("../../examples/extensions/"+name))
	if err != nil {
		t.Fatal(err)
	}
	r, err := m.Install(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	return lessonFixture{opt, r.Package.ID, lessonJSON(t, name+"-input"), name}
}
func lessonJSON(t *testing.T, name string) O {
	t.Helper()
	raw, err := os.ReadFile("../../examples/extensions/" + name + ".json")
	if err != nil {
		t.Fatal(err)
	}
	o, err := store.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	return o
}
func (l lessonFixture) build(t *testing.T) (core.Snapshot, error) {
	t.Helper()
	s, err := l.options.Manager.Open(t.Context(), l.id, nil, dzsp.AllowExtensions())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	vm := luaext.New(t.Context(), luahost.Run, luahost.Limits{})
	defer vm.Close()
	return s.Build(t.Context(), l.name, l.input, "test", vm)
}
func (l lessonFixture) open(t *testing.T) (core.Snapshot, *core.Scene) {
	t.Helper()
	m, err := l.build(t)
	if err != nil {
		t.Fatal(err)
	}
	s, err := core.Open(t.Context(), m)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return m, s
}
func (l lessonFixture) insert(t *testing.T) (*Candidate, *store.Plan) {
	t.Helper()
	head, err := NewDocument("lesson")
	if err != nil {
		t.Fatal(err)
	}
	cmd := O{"type": "insert_package_item", "scene_id": "lesson", "id": "unit", "ref": l.id + "/" + l.name, "input": l.input}
	c, err := Package(t.Context(), head, cmd, l.options, true)
	if err != nil {
		t.Fatal(err)
	}
	p, err := c.Preview(store.Task{})
	if err != nil {
		t.Fatal(err)
	}
	return c, p
}

func TestRecordedLesson(t *testing.T) {
	l := loadLesson(t, "alignment")
	expected := lessonJSON(t, "alignment-expected")
	var end core.GridTile
	for _, route := range []string{"brief", "full"} {
		l.input["route"] = route
		m, sc := l.open(t)
		if m.Result.Revision != expected["revision"] || len(m.Stops) != map[string]int{"brief": 12, "full": 16}[route] {
			t.Fatal(m.Result, m.Stops)
		}
		f, err := sc.Seek(t.Context(), "visit/t0", nil)
		if err != nil {
			t.Fatal(err)
		}
		grid, err := f.GridWindow("scores", nil)
		if err != nil {
			t.Fatal(err)
		}
		if end.Cells != nil && !reflect.DeepEqual(grid, end) {
			t.Fatal("different final state")
		}
		end = grid
		for row, cells := range store.Obj(expected["cells"]) {
			for col, want := range store.Obj(cells) {
				if v, ok := f.Cell("scores", row, col); !ok || v != want {
					t.Fatal(row, col, v, ok, want)
				}
			}
		}
		if v, ok := f.Cell("scores", "y3", "x4"); !ok || v != expected["final"] {
			t.Fatal("terminal score", v)
		}
		if _, ok := f.Cell("scores", "y3", "x0"); ok {
			t.Fatal("invented value")
		}
		var trace []any
		for _, k := range f.Visits("scores") {
			trace = append(trace, k.Row+"/"+k.Column)
		}
		if !reflect.DeepEqual(trace, expected["path"]) {
			t.Fatal(trace)
		}
		for id, values := range store.Obj(expected["coordinates"]) {
			for j, key := range store.List(l.input["columns"]) {
				if v, ok := f.Cell("symbols", "p."+id, store.Str(store.Obj(key)["id"])); !ok || v != store.List(values)[j] {
					t.Fatal(id, j, v, ok)
				}
			}
		}
		_, p := l.insert(t)
		if count := len(p.Book.Scenes["lesson"].Steps); count != len(m.Stops) {
			t.Fatalf("want %d stops, got %d", len(m.Stops), count)
		}
		scene := store.Find(p.Doc, "scenes", "lesson")
		snap, err := store.RecordedEvents(t.Context(), scene)
		if err != nil {
			t.Fatal(err)
		}
		replay, err := core.Open(t.Context(), snap)
		if err != nil {
			t.Fatal(err)
		}
		defer replay.Close()
		view, err := replay.Seek(t.Context(), "unit/visit/t0", nil)
		if err != nil || len(view.Visits("unit/scores")) != 5 {
			t.Fatal("incomplete playback", err)
		}
		scGrid := store.Definition(scene, "unit/scores")
		if store.Obj(scGrid["data"])["chartType"] != "matrix" {
			t.Fatal(scGrid)
		}
		data, err := p.Playback(false)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(data)
		if !strings.Contains(string(b), "x-gridCursor") || strings.Contains(string(b), "先沿 B") {
			t.Fatal("missing event or private note leak")
		}
	}
}

func TestRecordedLessonNoInventedEvents(t *testing.T) {
	l := loadLesson(t, "alignment")
	mat := store.Obj(l.input["matrix"])
	delete(l.input, "matrix")
	m, s := l.open(t)
	f, err := s.Step(0)
	if err != nil || f.Active("scores") || len(m.Stops) != 2 {
		t.Fatal(err, len(m.Stops))
	}
	l.insert(t)
	delete(l.input, "highlights")
	m, _ = l.open(t)
	if len(m.Events) != 0 || len(m.Stops) != 0 {
		t.Fatal("invented trace")
	}
	l.input["matrix"] = mat
	for _, breakIt := range []func(O){
		func(x O) { x["revision"] = "stale" },
		func(x O) { delete(x, "events") },
		func(x O) { delete(x, "rule") },
		func(x O) { store.Obj(x["final"])["score"] = 99. },
		func(x O) { store.Obj(store.List(x["events"])[0])["sources"] = []any{"last"} },
	} {
		test := lessonJSON(t, "alignment-input")
		breakIt(store.Obj(test["matrix"]))
		l.input = test
		if _, err := l.build(t); err == nil {
			t.Fatal("fabricated result accepted")
		}
	}
	l.input = lessonJSON(t, "alignment-input")
	l.input["requested"] = "different"
	if _, err := l.build(t); err == nil || !strings.Contains(err.Error(), "结果待更新") {
		t.Fatal(err)
	}
}

func TestRecordedLessonRebind(t *testing.T) {
	l := loadLesson(t, "alignment")
	c, plan := l.insert(t)
	st, err := store.New(plan.Doc, "")
	if err != nil {
		t.Fatal(err)
	}
	h := st.Read()
	cmd := O{"type": "edit_part", "scene_id": "lesson", "element_id": "unit/symbols", "part": "point", "column_id": "c2", "row_id": "s.top", "patch": O{"bg": "#112255"}}
	if _, err = st.Commands(h.Revision, []any{cmd}, true, false); err != nil {
		t.Fatal(err)
	}
	if _, err = st.Commands(st.Read().Revision, []any{store.With(cmd, O{"column_id": "absent"})}, true, false); err == nil {
		t.Fatal("edited nonexistent cell")
	}
	h = st.Read()
	rebind := func() (bool, O) {
		t.Helper()
		q := O{"type": "refresh_package_item", "scene_id": "lesson", "id": "unit", "input": l.input, "source_digest": c.Reports[0].Digest}
		next, e := Package(t.Context(), h, q, l.options, true)
		if e != nil {
			t.Fatal(e)
		}
		p, e := next.Preview(store.Task{})
		if e != nil {
			t.Fatal(e)
		}
		page := store.Find(p.Doc, "scenes", "lesson")
		if store.Obj(store.List(page["steps"])[0])["id"] != "unit/region/pair" {
			t.Fatal("record order not refreshed")
		}
		data := store.Obj(store.Definition(page, "unit/symbols")["data"])
		return next.Review, store.Obj(data["partStyles"])
	}
	highlights := store.List(l.input["highlights"])
	highlights[0], highlights[1] = highlights[1], highlights[0]
	cols := store.List(l.input["columns"])
	cols[1], cols[2] = cols[2], cols[1]
	for _, h := range highlights {
		store.Obj(h)["last"] = "c2"
		store.Obj(h)["first"] = "c2"
	}
	key := `["point","c2","s.top"]`
	if r, parts := rebind(); r || store.Obj(parts[key])["bg"] != "#112255" {
		t.Fatal(r, parts)
	}
	store.Obj(cols[2])["id"] = "other"
	for _, h := range highlights {
		store.Obj(h)["last"] = "other"
		store.Obj(h)["first"] = "other"
	}
	for _, k := range []string{"events", "path"} {
		for _, v := range store.List(store.Obj(l.input["matrix"])[k]) {
			if store.Obj(v)["atColumn"] == "c2" {
				store.Obj(v)["atColumn"] = "other"
			}
		}
	}
	if r, parts := rebind(); !r || len(parts) != 0 {
		t.Fatal("lost cell edited unrelated member", r, parts)
	}
	if fingerprint(h.Doc) != fingerprint(st.Read().Doc) {
		t.Fatal("preview modified the working deck")
	}
}
