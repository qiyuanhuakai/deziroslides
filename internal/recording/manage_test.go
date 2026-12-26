package recording

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestStoreMotionAndCopy(t *testing.T) {
	doc, e := store.NewExample("flow", "en", "")
	if e != nil {
		t.Fatal(e)
	}
	db, e := store.New(doc, "")
	if e != nil {
		t.Fatal(e)
	}
	snap := db.Read()
	public, e := snap.Playback(false)
	if e != nil {
		t.Fatal(e)
	}
	snap.Plan, e = snap.Playback(true)
	if e != nil {
		t.Fatal(e)
	}
	leader := presenter.New(snap, 0, false)
	leader.BeginTiming(false, 0)
	capture := New(public, snap.DocumentID(), snap.Revision, "", "Motion")
	capture.Sample(0, leader.Snapshot(0), presenter.Input{Type: "sync"})
	in := presenter.Input{ID: "step", Type: "next"}
	leader.Dispatch(in, 50)
	capture.Sample(50, leader.State, in)
	capture.Sample(60, leader.Snapshot(60), presenter.Input{})
	capture.Sample(600, leader.Snapshot(600), presenter.Input{})
	take := capture.End(650.137)
	obj, e := take.Object()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.EditRecording(snap.Revision, take.ID, obj, nil); e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	a, b := filepath.Join(dir, "first.dzs"), filepath.Join(dir, "second.dzs")
	if e = db.SaveProject(t.Context(), a, store.SaveOptions{}); e != nil {
		t.Fatal(e)
	}
	if db.Read().DocumentID() != take.DocumentID {
		t.Fatal("first save changed the document id")
	}
	if e = db.SaveProject(t.Context(), b, store.SaveOptions{Copy: true}); e != nil {
		t.Fatal(e)
	}
	now := db.Read()
	if now.Dirty || now.DocumentID() == take.DocumentID || now.Book.Get("recordings", take.ID)["documentId"] != now.DocumentID() {
		t.Fatal("new identity missing in memory")
	}
	for _, path := range []string{a, b} {
		p, e := store.OpenProject(path, true)
		if e != nil {
			t.Fatal(e)
		}
		data, e := Read(p.Book.Get("recordings", take.ID))
		if e != nil {
			t.Fatal(e)
		}
		if data.DocumentID != p.Origin.ID() {
			t.Fatal("wrong document")
		}
		plan, e := p.Playback(false)
		if e != nil {
			t.Fatal(e)
		}
		if issues := Resolve(plan, data).Issues; len(issues) != 0 {
			t.Fatal(issues)
		}
	}
}

func TestVisitReplacement(t *testing.T) {
	db, p := testPlan(t)
	snap := db.Read()
	snap.Plan = p
	leader := presenter.New(snap, 0, false)
	c := New(p, snap.DocumentID(), snap.Revision, "", "Take")
	log := func(at float64, step int) {
		in := presenter.Input{Type: "jump", ID: store.Unique("go"), Value: float64(step)}
		leader.Dispatch(in, at)
		c.Sample(at, leader.Snapshot(at), in)
	}
	log(0, 0)
	log(200, 1)
	log(430, 0)
	take := c.End(700)
	entry, e := Entry(p, take, take.Visits[1].ID)
	if e != nil || entry.Index != 1 {
		t.Fatal(e)
	}
	leader = presenter.New(snap, 0, false)
	if !leader.RestoreEntry(entry.Index, entry.State) {
		t.Fatal("cannot restore visit")
	}
	c = New(p, snap.DocumentID(), snap.Revision, "", "Retake")
	c.OneVisit = true
	c.Sample(0, leader.Snapshot(0), presenter.Input{})
	log(350, 0)
	if !c.Complete {
		t.Fatal("retake crossed page")
	}
	fresh := c.End(350)
	if len(fresh.Visits) != 1 {
		t.Fatal("wrong visit count")
	}
	result, e := Replace(take, take.Visits[1].ID, fresh, false)
	if e != nil {
		t.Fatal(e)
	}
	if take.Duration() != 700 || result.Duration() != 820 || result.Visits[1].ID != take.Visits[1].ID || Resolve(p, result).Starts[2] != 550 {
		t.Fatal("incorrect replacement")
	}
	fresh.Visits[0].Events[0].Pose.View.Zoom = 2
	if _, e = Replace(take, take.Visits[1].ID, fresh, false); e == nil || !strings.Contains(e.Error(), "RECORDING_EXIT_MISMATCH") {
		t.Fatal("incompatible exit accepted")
	}
	if _, e = Replace(take, take.Visits[1].ID, fresh, true); e != nil {
		t.Fatal(e)
	}
	take.Visits[1].Events[0].Pose.StepID = "removed"
	fixed, e := Rebind(p, take, take.Visits[1].ID, "removed", 1)
	if e != nil || len(Resolve(p, fixed).Issues) != 0 || len(Resolve(p, take).Issues) != 1 {
		t.Fatal(e)
	}
}

func TestGitRecordingDelta(t *testing.T) {
	db, p := testPlan(t)
	snap := db.Read()
	snap.Plan = p
	leader := presenter.New(snap, 0, false)
	c := New(p, snap.DocumentID(), snap.Revision, "", "Take")
	for n, step := range []int{0, 1, 0} {
		at := float64(n) * 100
		in := presenter.Input{Type: "jump", ID: store.Unique("go"), Value: float64(step)}
		leader.Dispatch(in, at)
		c.Sample(at, leader.Snapshot(at), in)
	}
	take := c.End(300)
	pcm := make([]byte, 2*store.VoiceSamples(300))
	for i := range 3 {
		pcm[2*store.VoiceSamples(float64(i)*100)] = byte(i + 1)
	}
	media, e := take.Attach(pcm)
	if e != nil {
		t.Fatal(e)
	}
	obj, e := take.Object()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.EditRecording(snap.Revision, take.ID, obj, media); e != nil {
		t.Fatal(e)
	}
	root := t.TempDir()
	src := filepath.Join(root, "private.dzs")
	if e = db.SaveProject(t.Context(), src, store.SaveOptions{}); e != nil {
		t.Fatal(e)
	}
	archive, e := dzs.Open(src)
	if e != nil {
		t.Fatal(e)
	}
	defer archive.Close()
	path := filepath.Join(root, dzs.GitEntry)
	if e = archive.ExportGit(t.Context(), path); e != nil {
		t.Fatal(e)
	}
	project, e := store.OpenProject(path, true)
	if e != nil {
		t.Fatal(e)
	}
	db.Adopt(project)
	if !project.Origin.Container.HasGitVisit(take.ID, take.Visits[0].ID) {
		t.Fatal("missing visit file")
	}
	visit := filepath.Join(root, "project.files", dzs.GitVisit(take.ID, take.Visits[1].ID))
	key := store.Str(media[1]["digest"])
	key = strings.TrimPrefix(key, "sha256:")
	remove := filepath.Join(root, "project.files", "assets", "sha256", key[:2], key)
	if _, e = os.Stat(remove); e != nil {
		t.Fatal(e)
	}
	stamps := map[string]dzs.Fingerprint{}
	if e = filepath.Walk(filepath.Join(root, "project.files"), func(name string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		stamps[name], err = dzs.Baseline(name)
		return err
	}); e != nil {
		t.Fatal(e)
	}
	current := db.Read()
	edited, e := Read(current.Book.Get("recordings", take.ID))
	if e != nil {
		t.Fatal(e)
	}
	edited.Visits[1].Audio = ""
	edited.Visits[1].Duration += 70
	obj, e = edited.Object()
	if e != nil {
		t.Fatal(e)
	}
	if _, e = db.EditRecording(current.Revision, take.ID, obj, nil); e != nil {
		t.Fatal(e)
	}
	if e = db.Save(path); e != nil {
		t.Fatal(e)
	}
	for file, old := range stamps {
		if file == remove {
			if _, e = os.Stat(file); !os.IsNotExist(e) {
				t.Fatal("orphaned audio")
			}
			continue
		}
		now, e := dzs.Baseline(file)
		if e != nil || (file != visit) != now.Equal(old) {
			t.Errorf("unexpected rewrite %s %v", file, e)
		}
	}
	reopened, e := store.OpenProject(path, true)
	if e != nil {
		t.Fatal(e)
	}
	restored, e := Read(reopened.Book.Get("recordings", take.ID))
	if e != nil || restored.Duration() != 370 || restored.Visits[1].Audio != "" || restored.Visits[2].Audio != take.Visits[2].Audio {
		t.Fatal("wrong visit restored", e)
	}
}
