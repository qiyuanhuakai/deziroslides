package recording

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func testPlan(t *testing.T) (*store.Store, *store.Plan) {
	t.Helper()
	raw, err := os.ReadFile("../../examples/route.deziro.json")
	if err != nil {
		t.Fatal(err)
	}
	doc, e := store.Parse(raw)
	if e != nil {
		t.Fatal(e)
	}
	db, e := store.New(doc, "")
	if e != nil {
		t.Fatal(e)
	}
	plan, e := db.Read().Playback(false)
	if e != nil {
		t.Fatal(e)
	}
	return db, plan
}
func TestVisitReplayAndPrivateAssets(t *testing.T) {
	db, p := testPlan(t)
	r := db.Read()
	r.Plan = p
	leader := presenter.New(r, 0, false)
	c := New(p, r.DocumentID(), r.Revision, "", "Private take")
	c.Sample(0, leader.Snapshot(0), presenter.Input{})
	send := func(ms float64, in presenter.Input) {
		in.ID = store.Unique("input")
		leader.Dispatch(in, ms)
		c.Sample(ms, leader.Snapshot(ms), in)
	}
	send(50, presenter.Input{Type: "tool", Tool: "pen"})
	send(60, presenter.Input{Type: "stroke", Point: presenter.Point{.1, .2}})
	send(65, presenter.Input{Type: "point", Point: presenter.Point{.3, .45}})
	send(70, presenter.Input{Type: "laser", Point: presenter.Point{.42, .82}})
	send(75, presenter.Input{Type: "zoom", Value: 2, Point: presenter.Point{.4, .6}})
	send(90, presenter.Input{Type: "clear"})
	send(150, presenter.Input{Type: "jump", Value: 1})
	send(280, presenter.Input{Type: "jump", Value: 0})
	take := c.End(620)
	if len(take.Visits) != 3 || take.Visits[0].ID == take.Visits[2].ID || take.Visits[2].Duration != 340 {
		t.Fatalf("visits %v", take)
	}
	// A silent PCM fixture exercises storage and timestamps without accessing
	// any microphone. Values mark the boundaries of visits.
	pcm := make([]byte, 2*store.VoiceSamples(take.Duration()))
	pcm[0] = 100
	pcm[2*store.VoiceSamples(150)] = 110
	pcm[2*store.VoiceSamples(280)] = 120
	media, err := take.Attach(pcm)
	if err != nil {
		t.Fatal(err)
	}
	obj, err := take.Object()
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.EditRecording(r.Revision, take.ID, obj, media); err != nil {
		t.Fatal(err)
	}
	current := db.Read()
	if len(store.AssetUses(current.Doc)[take.Visits[1].Audio]) != 1 {
		t.Fatal("audio reference missing")
	}
	got, err := Read(current.Book.Get("recordings", take.ID))
	if err != nil {
		t.Fatal(err)
	}
	played, err := current.Playback(false)
	if err != nil {
		t.Fatal(err)
	}
	for _, part := range []any{played, store.WithoutRecordings(current.Doc), store.RecordingSummaries(current.Doc)} {
		raw, err := json.Marshal(part)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(raw, []byte("audio/wav")) || bytes.Contains(raw, []byte(take.Visits[0].Audio)) || bytes.Contains(raw, []byte(`"pose":`)) {
			t.Fatal("private media or event stream escaped")
		}
	}
	replay := Resolve(played, got)
	if len(replay.Issues) != 0 || replay.Duration != 620 {
		t.Fatal(replay.Issues)
	}
	cursor := &Cursor{}
	a := replay.Frame(cursor, 82)
	if a.Index != 0 || len(a.State.Strokes) != 1 || len(a.State.Strokes[0].Points) != 2 || !a.State.Laser.Active || a.State.View.Zoom != 2 {
		t.Fatal(a.State)
	}
	if len(replay.Frame(cursor, 92).State.Strokes) != 0 {
		t.Fatal("clear ignored")
	}
	if replay.Frame(cursor, 150).Index != 1 || replay.Frame(cursor, 490).Index != 0 || len(replay.Frame(cursor, 61).State.Strokes[0].Points) != 1 {
		t.Fatal("random access mismatch")
	}
	var wav bytes.Buffer
	if err = replay.WriteWAV(context.Background(), current.Book, &wav); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(wav.Bytes()[44:], pcm) {
		t.Fatal("voice alignment changed")
	}
	part, err := Select(got, "2-3")
	if err != nil || len(part.Visits) != 2 || part.Visits[0].ID != take.Visits[1].ID {
		t.Fatal("range", err)
	}
	previous := got.Visits[0].Events[0].Pose
	previous.StepID = "removedStep"
	if len(Resolve(played, got).Issues) != 1 {
		t.Fatal("silently rebound missing step")
	}
	if _, err = db.EditRecording(current.Revision, take.ID, nil, nil); err != nil {
		t.Fatal(err)
	}
	if db.Read().Book.Get("assets", take.Visits[0].Audio) != nil {
		t.Fatal("unreferenced audio retained")
	}
	if db.Read().Book.Get("recordings", take.ID) != nil {
		t.Fatal("recording retained")
	}
}
func TestClockDirection(t *testing.T) {
	_, p := testPlan(t)
	mark := address(p, 2, nil)
	d := float64(p.At(2).Duration)
	if d == 0 {
		t.Skip("fixture has no transition")
	}
	wire := func(at, position float64, dir, status string) Event {
		return Event{At: at, Pose: &Pose{Address: mark, Position: position, Direction: dir, Duration: d, Status: status}}
	}
	take := Take{Visits: []Visit{{SceneID: mark.SceneID, SlideID: mark.SlideID, Duration: 210, Events: []Event{wire(0, 0, "forward", "playing"), wire(60, 60, "forward", "paused"), wire(140, 60, "reverse", "playing")}}}}
	replay := Resolve(p, take)
	if len(replay.Issues) > 0 {
		t.Fatal(replay.Issues)
	}
	c := new(Cursor)
	for _, s := range [][2]float64{{40, 40}, {118, 60}, {150, 50}, {175, 25}, {90, 60}} {
		if n := replay.Frame(c, s[0]).State.Position; n != s[1] {
			t.Fatal(s, n)
		}
	}
}

func TestVisitRangePreservesFinalSample(t *testing.T) {
	a := Visit{ID: "a", Duration: 100.025}
	b := Visit{ID: "b", Duration: 100.025}
	take := Take{Visits: []Visit{a, b}}
	pcm := make([]byte, store.VoiceSamples(take.Duration())*2)
	pcm[len(pcm)-2] = 99
	media, e := take.Attach(pcm)
	if e != nil {
		t.Fatal(e)
	}
	book := &store.Book{Collections: map[string]map[string]O{"assets": {}}}
	for _, v := range media {
		book.Collections["assets"][store.Str(v["id"])] = v
	}
	r := &Replay{Starts: []float64{0}, Segments: []Segment{{Visit: take.Visits[1]}}, Duration: b.Duration}
	var out bytes.Buffer
	if e := r.WriteWAV(t.Context(), book, &out); e != nil {
		t.Fatal(e)
	}
	raw := out.Bytes()[44:]
	if !bytes.Equal(raw, pcm[2*store.VoiceSamples(a.Duration):]) || raw[len(raw)-2] != 99 {
		t.Fatal("range lost final sample")
	}
}
