package app

import (
	"github.com/egoist/mygo/ui/video"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"os"
	"testing"
	"time"
)

func TestClipTiming(t *testing.T) {
	o := readClip(O{"playback": O{"startMs": 200, "endMs": 700, "loop": true, "volume": .4}})
	if at, end := o.at(750*time.Millisecond, 2*time.Second); end || at != 450*time.Millisecond || o.volume() != .4 {
		t.Fatal(at, end, o)
	}
	o.loop = false
	o.muted = true
	if at, end := o.at(time.Second, 400*time.Millisecond); !end || at != 399*time.Millisecond || o.volume() != 0 {
		t.Fatal(at, end, o)
	}
	if at, end := readClip(nil).at(10*time.Second, 0); end || at != 10*time.Second {
		t.Fatal(at, end)
	}
}
func filmDocument(t *testing.T) (O, string) {
	t.Helper()
	path := "../../frontend/tests/fixtures/fade.mp4"
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	clip, err := store.Resource("test.mp4", "video/mp4", "", b)
	if err != nil {
		t.Fatal(err)
	}
	poster, err := store.Resource("test.svg", "image/svg+xml", "", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="16"><rect width="24" height="16" fill="#e6b969"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	doc := shapeDoc(O{"id": "vid", "type": "image", "assetId": recID(poster), "x": 120, "y": 100, "w": 720, "h": 480, "data": O{"videoAssetId": recID(clip), "playback": O{"startMs": 60, "endMs": 2900, "muted": true}}})
	doc["assets"] = []any{clip, poster}
	return doc, path
}

func TestEditorClipPreview(t *testing.T) {
	doc, path := filmDocument(t)
	e, w := nativeEditorTest(t, doc, "en", 1450, 900)
	e.choose([]string{"vid"})
	w.Frame()
	target := e.targetTools()
	if target == nil || target.kind != "mediaClip" || e.film != nil {
		t.Fatal("silent movie selection")
	}
	if err := target.filmTool("clipGain", "25"); err != nil {
		t.Fatal(err)
	}
	want := readClip(store.Obj(e.stateAt().Elements["vid"]["x-data"]))
	if want.volume() != .25 || want.start != 60*time.Millisecond || want.end != 2900*time.Millisecond {
		t.Fatal(want)
	}
	if err := e.h.act("undo", ""); err != nil {
		t.Fatal(err)
	}
	e.choose([]string{"vid"})
	w.Frame()
	rev := e.cv.Revision
	decoder, err := video.NewReader(path, video.ReaderOptions{Software: true})
	if err != nil {
		t.Skip("system H.264 decoder unavailable", err)
	}
	decoder.Close()
	target = e.targetTools()
	if err := target.filmTool("clipToggle", ""); err != nil {
		t.Fatal(err)
	}
	defer e.stopFilm()
	until := time.Now().Add(10 * time.Second)
	for time.Now().Before(until) && e.film != nil && (e.film.img == nil || e.film.duration <= 0) {
		time.Sleep(12 * time.Millisecond)
		w.Frame()
	}
	f := e.film
	if f == nil || f.img == nil || f.duration <= 0 || e.h.show != nil {
		t.Fatal("no editor-only video frame")
	}
	if f.playing {
		if err := e.targetTools().filmTool("clipToggle", ""); err != nil {
			t.Fatal(err)
		}
	}
	if f.playing || e.cv.Revision != rev {
		t.Fatal("preview changed document")
	}
	w.Frame()
	saveNativeUI(t, w, "editor-clip")
	e.choose(nil)
	w.Frame()
	if e.film != nil || f.stop != nil || f.img != nil || e.renderer.Media != nil {
		t.Fatal("decoder or timer was not released")
	}
}

func TestEditClockSilentMovie(t *testing.T) {
	d, path := filmDocument(t)
	store.Find(d, "scenes", "s1")["steps"] = []any{O{"id": "read", "ops": []any{}, "minDurationMs": 3000.}}
	e, w := nativeEditorTest(t, d, "en", 1450, 900)
	e.do("seek", "1")
	e.seekMoment(320)
	f := e.clock.media["vid"]
	if f == nil || e.film != nil || !f.silentPreview || e.clock.clipHint != "timeClip" {
		t.Fatal("no local preview", e.clock.clipHint)
	}
	for j := 1; j <= 16; j++ {
		e.seekMoment(320 + j*30)
	}
	if f != e.clock.media["vid"] || f.elapsed != 800*time.Millisecond {
		t.Fatal("decoder not reused")
	}
	decoder, err := video.NewReader(path, video.ReaderOptions{Software: true})
	if err == nil {
		decoder.Close()
		until := time.Now().Add(10 * time.Second)
		for f.img == nil && !f.failed && time.Now().Before(until) {
			time.Sleep(12 * time.Millisecond)
			w.Frame()
		}
		if f.failed || f.img == nil || e.renderer.PreviewMedia("vid", f.id) != f.img || f.track != nil || f.voice != nil || f.last != 860*time.Millisecond {
			t.Fatal("silent preview", f.failed, f.last)
		}
		saveNativeUI(t, w, "edit-movie")
	}
	e.contentView()
	if f.stop != nil || e.renderer.PreviewMedia != nil || e.clock.media != nil || e.h.doc.Read().Dirty {
		t.Fatal("movie retained after leaving")
	}
}
