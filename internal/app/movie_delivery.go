package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"io"
	"os"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/film"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func previewMovie(ctx context.Context, d *exporter.Delivery, info O) {
	if d.Timeline == nil {
		return
	}
	info["timeline"] = d.Timeline
	if d.Format == "mp4" {
		err := film.Available(ctx, d.Options.Narration)
		info["encoderAvailable"] = err == nil
		if err != nil {
			info["encoderIssue"] = "ENCODER_UNAVAILABLE"
		}
	}
}
func checkMovie(ctx context.Context, root *os.Root, d *exporter.Delivery) error {
	t := d.Timeline
	free, e := film.Free(root.Name())
	if e != nil {
		return outputProblem("SPACE_CHECK_FAILED")
	}
	if free < t.Bytes+1<<20 {
		return outputProblem("INSUFFICIENT_SPACE")
	}
	if d.Format == "mp4" {
		if e = film.Available(ctx, t.Audio); e != nil {
			return outputProblem("ENCODER_UNAVAILABLE")
		}
		size := t.Bytes
		if t.Audio {
			size += int64(store.VoiceSamples(t.Duration)) * 2
		}
		tmp, e := film.Free(os.TempDir())
		if e != nil || tmp < size+1<<20 {
			return outputProblem("INSUFFICIENT_SPACE")
		}
	}
	return nil
}
func movieDelivery(ctx context.Context, root *os.Root, name string, d *exporter.Delivery, replace bool) (O, error) {
	if err := checkMovie(ctx, root, d); err != nil {
		return nil, err
	}
	t := d.Timeline
	// The timeout scales with frame count and dimensions. Each successful
	// frame also resets an independent stall watchdog.
	budget := time.Duration(t.Frames)*time.Second*time.Duration(4+(t.Width*t.Height)/(1<<20)) + 3*time.Minute
	timed, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	var result O
	var err error
	// A lost native surface can be recreated once. Only an explicit HTML
	// target can launch a browser, even during a retry.
	for pass := range 2 {
		result, err = encodeMovie(timed, root, name, d, replace)
		if pass > 0 || !errors.Is(err, errSurface) || timed.Err() != nil || d.Renderer != "mygo.offscreen" {
			break
		}
		d.Fallback = append(d.Fallback, O{"code": "stageSurface", "restarted": true})
	}
	if err != nil && timed.Err() != nil {
		return nil, timed.Err()
	}
	return result, err
}
func encodeMovie(parent context.Context, root *os.Root, name string, d *exporter.Delivery, replace bool) (O, error) {
	ctx, cancel := context.WithCancel(parent)
	defer cancel()
	watchdog := time.AfterFunc(3*time.Minute, cancel)
	defer watchdog.Stop()
	t := d.Timeline
	progressDelivery(ctx, "moviePreparing", 0, t.Frames)
	engine, err := newMovieEngine(ctx, d)
	if err != nil {
		return nil, err
	}
	defer engine.close()
	dir, tmp, clean, err := stageDirectory(root)
	if err != nil {
		return nil, err
	}
	defer clean()
	result := O{"scope": d.Disclosure(), "files": []string{name}, "renderer": d.Renderer, "fallback": d.Fallback, "pages": len(d.States), "timeline": t, "warnings": d.Warnings}
	var size int64
	if d.Format == "sequence" {
		err = engine.each(ctx, func(i int, img image.Image) error {
			data, e := encodePNG(img)
			if e != nil {
				return e
			}
			watchdog.Reset(3 * time.Minute)
			size += int64(len(data))
			return writeResource(dir, fmt.Sprintf("frame-%06d.png", i+1), data)
		})
		if err != nil {
			return nil, err
		}
		manifest, err := json.MarshalIndent(t, "", "  ")
		if err != nil {
			return nil, err
		}
		if err = writeResource(dir, "manifest.json", append(manifest, '\n')); err != nil {
			return nil, err
		}
		size += int64(len(manifest) + 1)
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if err = dir.Close(); err != nil {
			return nil, err
		}
		if err = newDirectory(root, tmp, name); err != nil {
			return nil, err
		}
	} else {
		spec := film.Spec{Width: d.Width, Height: d.Height, FPS: t.FPS, Frames: t.Frames, High: t.Quality == "high"}
		if t.Audio {
			spec.Audio = func(w io.Writer) error { return t.Recording.WriteWAV(ctx, d.SourceBook, w) }
		}
		encoder, err := film.Start(ctx, spec)
		if err != nil {
			return nil, err
		}
		defer encoder.Discard()
		err = engine.each(ctx, func(index int, img image.Image) error {
			watchdog.Reset(3 * time.Minute)
			return encoder.Frame(ctx, index, img)
		})
		if err != nil {
			return nil, err
		}
		progressDelivery(ctx, "verifyingOutput", t.Frames, t.Frames)
		const base = "video.mp4"
		f, e := dir.OpenFile(base, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if e != nil {
			return nil, outputProblem("OUTPUT_FAILED")
		}
		e = encoder.Finish(ctx, f)
		if e == nil {
			e = f.Sync()
		}
		if e == nil {
			var stat os.FileInfo
			if stat, e = f.Stat(); e == nil {
				size = stat.Size()
			}
		}
		if ce := f.Close(); e == nil {
			e = ce
		}
		if e != nil {
			return nil, e
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if replace {
			e = root.Rename(tmp+"/"+base, name)
		} else {
			e = publishNew(root, tmp+"/"+base, name)
		}
		if e != nil {
			return nil, outputProblem("OUTPUT_FAILED")
		}
	}
	result["bytes"] = size
	return result, nil
}
