// Package film is a bounded, ordered writer of silent or narrated H.264.
// The encoder receives only selected pixels, frame rate and an optional
// sample-aligned WAV. It never opens a user-provided URL or records a screen.
package film

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type Spec struct {
	Width, Height, FPS, Frames int
	High                       bool
	Audio                      func(io.Writer) error
}
type Encoder struct {
	spec      Spec
	dir, file string
	pipe      io.WriteCloser
	proc      *exec.Cmd
	count     int
	packed    *image.RGBA
}

func bin(name string) (string, error) {
	path, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(path) {
		return "", errors.New("ENCODER_UNAVAILABLE")
	}
	return path, nil
}
func Available(ctx context.Context, audio bool) error {
	ffmpeg, e := bin("ffmpeg")
	if e != nil {
		return e
	}
	timed, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(timed, ffmpeg, "-nostdin", "-hide_banner", "-encoders")
	command(cmd)
	data, e := cmd.Output()
	if e != nil || !bytes.Contains(data, []byte(" libx264 ")) || audio && !bytes.Contains(data, []byte(" aac ")) {
		return errors.New("ENCODER_UNAVAILABLE")
	}
	return nil
}
func Start(ctx context.Context, opt Spec) (*Encoder, error) {
	if e := ctx.Err(); e != nil {
		return nil, e
	}
	if opt.Width < 2 || opt.Height < 2 || opt.Width%2 != 0 || opt.Height%2 != 0 || opt.FPS != 30 && opt.FPS != 60 || opt.Frames < 1 {
		return nil, errors.New("MOVIE_CONFLICT")
	}
	ffmpeg, e := bin("ffmpeg")
	if e != nil {
		return nil, e
	}
	dir, e := os.MkdirTemp("", "dzs-encode-")
	if e != nil {
		return nil, errors.New("OUTPUT_FAILED")
	}
	ok := false
	defer func() {
		if !ok {
			_ = os.RemoveAll(dir)
		}
	}()
	file := filepath.Join(dir, "movie.mp4")
	args := []string{"-nostdin", "-nostats", "-hide_banner", "-loglevel", "error", "-f", "rawvideo", "-pix_fmt", "rgba", "-video_size", fmt.Sprintf("%dx%d", opt.Width, opt.Height), "-framerate", strconv.Itoa(opt.FPS), "-i", "pipe:0"}
	if opt.Audio != nil {
		name := filepath.Join(dir, "voice.wav")
		f, err := os.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err != nil {
			return nil, errors.New("OUTPUT_FAILED")
		}
		err = opt.Audio(f)
		if ce := f.Close(); ce != nil && err == nil {
			err = ce
		}
		if err != nil {
			return nil, err
		}
		args = append(args, "-f", "wav", "-i", name, "-map", "0:v:0", "-map", "1:a:0", "-c:a", "aac", "-b:a", "96k", "-ar", "48000")
	} else {
		args = append(args, "-an")
	}
	crf := "19"
	if opt.High {
		crf = "15"
	}
	// Do not use -shortest. A fractional final video frame must not truncate
	// narration, and an empty or short audio track never removes visual frames.
	args = append(args, "-map_metadata", "-1", "-c:v", "libx264", "-threads", "4", "-preset", "veryfast", "-crf", crf, "-vf", "scale=out_color_matrix=bt709:out_range=tv,format=yuv420p", "-colorspace", "bt709", "-color_primaries", "bt709", "-color_trc", "bt709", "-movflags", "+faststart", "-f", "mp4", file)
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	command(cmd)
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return nil, errors.New("ENCODER_UNAVAILABLE")
	}
	if err = cmd.Start(); err != nil {
		_ = pipe.Close()
		return nil, errors.New("ENCODER_UNAVAILABLE")
	}
	ok = true
	return &Encoder{spec: opt, dir: dir, file: file, pipe: pipe, proc: cmd}, nil
}
func (e *Encoder) Discard() {
	if e.pipe != nil {
		_ = e.pipe.Close()
		e.pipe = nil
	}
	if e.proc != nil {
		_ = e.proc.Process.Kill()
		_ = e.proc.Wait()
		e.proc = nil
	}
	_ = os.RemoveAll(e.dir)
}
func (e *Encoder) Frame(ctx context.Context, i int, bitmap image.Image) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	w, h := e.spec.Width, e.spec.Height
	if e.pipe == nil || i != e.count || i >= e.spec.Frames || bitmap.Bounds().Dx() != w || bitmap.Bounds().Dy() != h {
		return errors.New("MOVIE_FRAME")
	}
	var raw []byte
	switch m := bitmap.(type) {
	case *image.RGBA:
		if m.Stride == w*4 {
			raw = m.Pix[:w*h*4]
		}
	case *image.NRGBA:
		if m.Stride == w*4 {
			raw = m.Pix[:w*h*4]
		}
	}
	if raw == nil {
		if e.packed == nil {
			e.packed = image.NewRGBA(image.Rect(0, 0, w, h))
		}
		draw.Draw(e.packed, e.packed.Bounds(), bitmap, bitmap.Bounds().Min, draw.Src)
		raw = e.packed.Pix
	}
	n, err := e.pipe.Write(raw)
	if err != nil || n != len(raw) {
		return errors.New("ENCODER_FAILED")
	}
	e.count++
	return nil
}
func (e *Encoder) Finish(ctx context.Context, out io.Writer) error {
	if e.pipe == nil || e.count != e.spec.Frames {
		return errors.New("MOVIE_FRAME")
	}
	_ = e.pipe.Close()
	e.pipe = nil
	err := e.proc.Wait()
	e.proc = nil
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err != nil {
		return errors.New("ENCODER_FAILED")
	}
	file, err := os.Open(e.file)
	if err != nil {
		return errors.New("ENCODER_FAILED")
	}
	defer file.Close()
	if err = e.verify(ctx, file); err != nil {
		return err
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	_, err = io.Copy(out, file)
	return err
}
func (e *Encoder) verify(ctx context.Context, f *os.File) error {
	bad := errors.New("MOVIE_VERIFY_FAILED")
	var head [64]byte
	if _, err := f.ReadAt(head[:], 0); err != nil || string(head[4:8]) != "ftyp" || !bytes.Contains(head[:], []byte("moov")) {
		return bad
	}
	path, err := bin("ffprobe")
	if err != nil {
		return nil
	}
	timed, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(timed, path, "-v", "error", "-show_entries", "stream=codec_type,codec_name,nb_frames,width,height,r_frame_rate,duration", "-of", "json", e.file)
	command(cmd)
	raw, err := cmd.Output()
	if err != nil {
		return bad
	}
	var meta struct {
		Streams []struct {
			Type          string `json:"codec_type"`
			Name          string `json:"codec_name"`
			Count         string `json:"nb_frames"`
			Rate          string `json:"r_frame_rate"`
			Width, Height int
			Duration      string `json:"duration"`
		}
	}
	if json.Unmarshal(raw, &meta) != nil {
		return bad
	}
	video, audio := 0, 0
	for _, s := range meta.Streams {
		switch s.Type {
		case "video":
			if s.Name != "h264" || s.Width != e.spec.Width || s.Height != e.spec.Height || s.Count != strconv.Itoa(e.count) || s.Rate != strconv.Itoa(e.spec.FPS)+"/1" {
				return bad
			}
			video++
		case "audio":
			if s.Name != "aac" || strings.TrimSpace(s.Duration) == "" {
				return bad
			}
			audio++
		default:
			return bad
		}
	}
	if video != 1 || audio > 1 || (audio == 1) != (e.spec.Audio != nil) {
		return bad
	}
	return nil
}
