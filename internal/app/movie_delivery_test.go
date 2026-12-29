package app

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui/video"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/film"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/progress"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestMovieCancelNoPartialOutput(t *testing.T) {
	for _, target := range []string{"frames", "video.mp4"} {
		t.Run(target, func(t *testing.T) {
			video := target == "video.mp4"
			if video && film.Available(t.Context(), false) != nil {
				t.Skip("FFmpeg not available")
			}
			dir := t.TempDir()
			prior := []byte("original destination")
			file := filepath.Join(dir, target)
			if video {
				if e := os.WriteFile(file, prior, 0600); e != nil {
					t.Fatal(e)
				}
			}
			p, e := store.Compile(store.NewPresentation())
			if e != nil {
				t.Fatal(e)
			}
			hold := 500.
			opts := exporter.Options{Timing: "fixed", HoldMS: &hold, Resolution: "720p", Sequence: !video, Target: "mygo"}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			first := -1
			ctx = progress.With(ctx, func(phase string, n, total int) {
				if phase == "exporting" && n > 0 {
					first = n
					cancel()
				}
			})
			_, e = deliverUsing(ctx, dir, target, p, opts, "en", false, video, renderExport)
			if first != 1 || !errors.Is(e, context.Canceled) {
				t.Fatal("cancel", first, e)
			}
			entries, e := os.ReadDir(dir)
			if e != nil || video && len(entries) != 1 || !video && len(entries) != 0 {
				t.Fatal("incomplete output", entries, e)
			}
			if video {
				if raw, e := os.ReadFile(file); e != nil || !bytes.Equal(raw, prior) {
					t.Fatal("overwrote existing file")
				}
			}
			if !video {
				if e = os.Mkdir(file, 0700); e != nil {
					t.Fatal(e)
				}
			}
			if _, e = deliverUsing(t.Context(), dir, target, p, opts, "en", false, false, renderExport); e == nil {
				t.Fatal("overwrote destination without permission")
			}
		})
	}
}

func TestMovieNativeClipSeekAndRelease(t *testing.T) {
	t.Setenv("DZS_BROWSER", "invalid-browser-for-native-export")
	source := "../../frontend/tests/fixtures/fade.mp4"
	raw, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	clip, err := store.Resource("fade.mp4", "video/mp4", "", raw)
	if err != nil {
		t.Fatal(err)
	}
	poster, err := store.Resource("poster.svg", "image/svg+xml", "", []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="24" height="16"><rect width="24" height="16" fill="#ff0000"/></svg>`))
	if err != nil {
		t.Fatal(err)
	}
	doc := store.NewPresentation()
	key := store.Str(clip["id"])
	doc["assets"] = []any{poster, clip}
	store.Obj(store.Find(doc, "scenes", "s1")["base"])["elements"] = []any{O{"id": "film", "type": "image", "x": 280, "y": 120, "w": 720, "h": 480, "assetId": poster["id"], "data": O{"videoAssetId": key}}}
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	hold := 1000.
	d, err := exporter.PlanDelivery(p, "sequence", exporter.Options{Timing: "fixed", HoldMS: &hold, Resolution: "720p", Sequence: true})
	if err != nil {
		t.Fatal(err)
	}
	assets := store.Obj(store.Obj(d.Plan.Doc["meta"])["x-assets"])
	assets[key] = store.PublicAsset(clip)
	m, err := newMovieEngine(t.Context(), d)
	if err != nil {
		t.Fatal(err)
	}
	defer m.close()
	if d.Renderer != "mygo.offscreen" || m.browser != nil {
		t.Fatal("unexpected browser", d.Renderer)
	}
	v := d.FrameAt(0, &recording.Cursor{})
	v.Runtime = &presenter.State{ClipID: "absent"}
	if _, err = m.paint(t.Context(), v); !errors.Is(err, errMovieMedia) {
		t.Fatal("missing movie was not reported", err)
	}
	decoder, err := video.NewReader(source, video.ReaderOptions{Software: true})
	if err != nil {
		t.Skipf("system H.264 decoder not installed: %v", err)
	}
	decoder.Close()
	center := func(id string, ms float64) [3]uint32 {
		v.Runtime = &presenter.State{ClipID: id, ClipMS: ms}
		img, err := m.paint(t.Context(), v)
		if err != nil {
			t.Fatal("paint", ms, err)
		}
		r, g, b, _ := img.At(d.Width/2, d.Height/2).RGBA()
		return [3]uint32{r >> 8, g >> 8, b >> 8}
	}
	posterRGB := center("", 0)
	early := center(key, 150)
	atEnd := center(key, 3600)
	if early[2]+50 >= atEnd[2] || center(key, 3600) != atEnd || center(key, 150) != early || posterRGB[0] < 230 {
		t.Fatal("missing clip, pause or seek", posterRGB, early, atEnd)
	}
	path := m.clip.path
	if center("", 0) != posterRGB || m.clip.reader != nil || path == "" {
		t.Fatal("did not restore poster")
	}
	if _, err = os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("temporary clip left behind", err)
	}
}
