package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/film"
	"github.com/qiyuanhuakai/deziroslides/internal/progress"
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
			_, e = deliverUsing(ctx, dir, target, p, opts, "en", false, video, browserExport)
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
			if _, e = deliverUsing(t.Context(), dir, target, p, opts, "en", false, false, browserExport); e == nil {
				t.Fatal("overwrote destination without permission")
			}
		})
	}
}
