package recording

import (
	"math"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestRestAdjustOnlyTheSelectedVisit(t *testing.T) {
	db, plan := testPlan(t)
	snap := db.Read()
	pose := func(at, pos float64, status, dir string) Event {
		return Event{At: at, Pose: &Pose{Address: address(plan, 0, nil), Position: pos, Duration: 3400, Status: status, Direction: dir, View: presenter.View{Zoom: 1}}}
	}
	events := []Event{pose(0, 0, "playing", "forward"), pose(2600, 2600, "paused", "forward"),
		{At: 2700, Kind: "clear"}, pose(3700, 2600, "playing", "reverse"), pose(6500, 0, "paused", "reverse")}
	v := Visit{ID: "a", SceneID: plan.Stops[0].SceneID, SlideID: plan.Stops[0].SlideID, Duration: 7800, Events: events}
	take := Take{ID: "rest", Private: true, DocumentID: snap.DocumentID(), Visits: []Visit{v, v}}
	take.Visits[1].ID = "b"
	original, _ := take.Object()
	replay := Resolve(plan, take)
	holds := replay.Segments[1].Rests()
	if len(holds) != 3 || holds[0].Start != 2700 || holds[0].End != 3700 || holds[0].Event != 1 || holds[1].Start != 6300 {
		t.Fatal(holds)
	}
	for _, ms := range []float64{0, 352.25, 2600.5} {
		edited, err := SetRest(plan, nil, take, "b", 1, ms)
		if err != nil {
			t.Fatal(err)
		}
		delta := ms - 1000
		after := Resolve(plan, edited)
		if after.Duration != replay.Duration+delta || len(after.Issues) > 0 || edited.Visits[0].Duration != 7800 {
			t.Fatal(after)
		}
		for j, x := range edited.Visits[1].Events {
			want := events[j].At
			if j >= 3 {
				want += delta
			}
			if x.At != want || x.Pose != events[j].Pose || edited.Visits[0].Events[j].At != events[j].At {
				t.Fatal("moved unrelated event", j, x)
			}
		}
		var c Cursor
		snap := after.Frame(&c, 7800+3700+delta+1200)
		if snap.State.Position != 1400 || snap.State.Direction != "reverse" {
			t.Fatal("retimed source", snap)
		}
	}
	again, _ := take.Object()
	if store.Digest(again) != store.Digest(original) {
		t.Fatal("input was modified")
	}
	for _, v := range []float64{-1, math.NaN(), math.Inf(1), 86400000} {
		if _, err := SetRest(plan, nil, take, "b", 1, v); err == nil {
			t.Fatal("bad duration", v)
		}
	}
	if _, err := SetRest(plan, nil, take, "b", 0, 200); err == nil {
		t.Fatal("shortened an interrupted motion")
	}
	if _, err := SetRest(plan, nil, take, "b", 2, 200); err == nil {
		t.Fatal("mutated a clear event")
	}
	if _, err := SetRest(plan, nil, take, "missing", 1, 200); err == nil {
		t.Fatal("guessed a visit")
	}
	events[1].Pose.ClipPlaying = true
	if _, err := SetRest(plan, nil, take, "b", 1, 200); err == nil {
		t.Fatal("retimed playing media")
	}
}
func TestRestPreservesPrivateNarration(t *testing.T) {
	db, p := testPlan(t)
	v := Visit{ID: "a", SceneID: p.Stops[0].SceneID, SlideID: p.Stops[0].SlideID, Duration: 1000,
		Events: []Event{{At: 0, Pose: &Pose{Address: address(p, 0, nil), Status: "idle"}}, {At: 500, Pose: &Pose{Address: address(p, 0, nil), Status: "paused"}}}}
	take := Take{ID: "voice", DocumentID: db.Read().DocumentID(), Private: true, Visits: []Visit{v}}
	media, err := take.Attach(make([]byte, store.VoiceSamples(900)*2))
	if err != nil {
		t.Fatal(err)
	}
	row, _ := take.Object()
	if _, err = db.EditRecording(db.Read().Revision, take.ID, row, media); err != nil {
		t.Fatal(err)
	}
	book := db.Read().Book
	if _, err = SetRest(p, book, take, "a", 0, 800); err == nil {
		t.Fatal("moved speech cue")
	}
	if _, err = SetRest(p, book, take, "a", 1, 230); err == nil {
		t.Fatal("truncated speech")
	}
	for _, ms := range []float64{400, 750} {
		updated, err := SetRest(p, book, take, "a", 1, ms)
		if err != nil || updated.Visits[0].Audio != take.Visits[0].Audio {
			t.Fatal(err)
		}
		if err = Resolve(p, updated).CheckVoice(book); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRestHistoryAndSave(t *testing.T) {
	db, plan := testPlan(t)
	snap := db.Read()
	pose := func(at float64) Event {
		return Event{At: at, Pose: &Pose{Address: address(plan, 0, nil), Status: "idle", Direction: "forward", View: presenter.View{Zoom: 1}}}
	}
	v := Visit{ID: "first", SceneID: plan.Stops[0].SceneID, SlideID: plan.Stops[0].SlideID, Duration: 1033.25, Events: []Event{pose(0), pose(250.125), pose(1033.25)}}
	src := Take{ID: "track", DocumentID: snap.DocumentID(), Private: true, Visits: []Visit{v, v}}
	src.Visits[1].ID = "repeat"
	save := func(take Take) {
		o, err := take.Object()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.EditRecording(db.Read().Revision, take.ID, o, nil); err != nil {
			t.Fatal(err)
		}
	}
	check := func(b *store.Book, want float64) {
		t.Helper()
		take, err := Read(b.Get("recordings", src.ID))
		if err != nil {
			t.Fatal(err)
		}
		if len(take.Visits) != 2 || take.Visits[0].Duration != v.Duration || take.Visits[1].Duration != want || take.Visits[1].Events[2].At != want {
			t.Fatal(take)
		}
		if issues := Resolve(plan, take).Issues; len(issues) > 0 {
			t.Fatal(issues)
		}
	}
	save(src)
	updated, err := SetRest(plan, snap.Book, src, "repeat", 0, 350.25)
	if err != nil {
		t.Fatal(err)
	}
	save(updated)
	want := v.Duration - 250.125 + 350.25
	check(db.Read().Book, want)
	if !db.History(false) {
		t.Fatal("undo")
	}
	check(db.Read().Book, v.Duration)
	if !db.History(true) {
		t.Fatal("redo")
	}
	check(db.Read().Book, want)
	path := filepath.Join(t.TempDir(), "rests.dzs")
	if err := db.SaveProject(t.Context(), path, store.SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	opened, err := store.OpenProject(path, true)
	if err != nil {
		t.Fatal(err)
	}
	check(opened.Book, want)
}
