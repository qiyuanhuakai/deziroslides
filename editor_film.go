package main

import (
	"errors"
	"fmt"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A poster owns a decoder only after an explicit play or seek. Its timeline
// is local to the editor, never the speaker session or undo history.
type canvasFilm struct {
	*nativeEditor
	nativeMedia
	owner   string
	playing bool
	elapsed time.Duration
	clock   time.Time
	cancel  func()
}

func (f *canvasFilm) clipID() string { return store.Str(f.data()["videoAssetId"]) }
func (f *canvasFilm) data() O        { return store.Obj(f.stateAt().Elements[f.owner]["x-data"]) }
func (e *nativeEditor) stopFilm() {
	if f := e.film; f != nil {
		e.film = nil
		if f.cancel != nil {
			f.cancel()
			f.cancel = nil
		}
		e.renderer.Media = nil
		f.nativeMedia.close()
		e.toolsChanged()
		e.repaint()
	}
}
func (f *canvasFilm) tick() {
	if f.film != f {
		return
	}
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
	if f.h.show != nil || f.previewing.Peek() || f.clipID() != f.id {
		f.stopFilm()
		return
	}
	opts := readClip(f.data())
	now := time.Now()
	if f.playing && !f.clock.IsZero() {
		f.elapsed += now.Sub(f.clock)
	}
	if f.duration > 0 {
		f.clock = now
	}
	at, done := opts.at(f.elapsed, f.duration)
	if done && f.playing {
		f.playing = false
		f.toolsChanged()
	}
	f.request(at, f.playing, opts.volume())
	f.repaint()
	if f.playing {
		f.cancel = f.ctx.After(time.Second/30, func() { f.cancel = nil; f.tick() })
	}
}
func (t *contextTarget) filmTool(k, v string) error {
	e := t.nativeEditor
	data := store.Obj(t.item["x-data"])
	opts := readClip(data)
	f := e.film
	switch k {
	case "clipStop":
		e.stopFilm()
		return nil
	case "clipToggle", "clipSeek":
		if f == nil || f.owner != t.id {
			assetID := store.Str(data["videoAssetId"])
			asset := store.Find(e.h.doc.Read().Doc, "assets", assetID)
			if asset == nil || asset["mediaType"] != "video/mp4" {
				return errors.New(t.T("movieReadError"))
			}
			e.stopFilm()
			f = &canvasFilm{nativeEditor: e, owner: t.id, nativeMedia: nativeMedia{id: assetID, last: -time.Second, stop: make(chan struct{}), seek: make(chan time.Duration, 1)}}
			e.film = f
			e.renderer.Media = f.bitmap
			go f.decode(asset, f.stop, f.seek, e.ctx.Post, func() bool { return e.film == f }, func() {
				if f.clock.IsZero() {
					f.tick()
				} else {
					e.repaint()
				}
			}, func() { e.stopFilm(); e.notify(t.T("movieReadError")) })
		}
		if k == "clipToggle" {
			if _, done := opts.at(f.elapsed, f.duration); done {
				f.elapsed = 0
			}
			f.clock = time.Time{}
			f.playing = !f.playing
			f.tick()
		} else {
			f.playing = false
			f.tick()
			t.filmTimes(f, true)
		}
		e.toolsChanged()
		return nil
	case "clipRange":
		t.filmTimes(f, false)
		return nil
	}
	edit := O{}
	switch k {
	case "clipGain":
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 || n > 100 {
			return errors.New(t.T("invalid"))
		}
		edit["volume"], edit["muted"] = float64(n)/100, false
	case "clipMute":
		edit["muted"] = !opts.muted
	case "clipLoop":
		edit["loop"] = !opts.loop
	case "clipReset":
		edit = O{"startMs": 0, "endMs": 0, "loop": false, "muted": false, "volume": 1}
	default:
		return errors.New(t.T("invalid"))
	}
	return t.saveClip(edit)
}
func (t *contextTarget) saveClip(patch O) error {
	data := store.Obj(t.item["x-data"])
	data = store.With(data, O{"playback": store.With(store.Obj(data["playback"]), patch)})
	if err := t.patchAll(map[string]O{t.id: {"data": data}}); err != nil {
		return err
	}
	if f := t.film; f != nil {
		if patch["startMs"] != nil || patch["endMs"] != nil {
			f.elapsed = 0
			f.clock = time.Time{}
		}
		f.tick()
	}
	return nil
}

func (t *contextTarget) filmTimes(f *canvasFilm, seek bool) {
	opts := readClip(store.Obj(t.item["x-data"]))
	name := "clipRange"
	if seek {
		name = "clipSeek"
	}
	d := t.newDialog(name, 420)
	d.build = func() {
		specs := []*optionNumber{{"clipFrom", opts.start.Seconds(), 0, 86400, nil}, {"clipTo", opts.end.Seconds(), 0, 86400, nil}}
		if seek {
			specs = []*optionNumber{{"clipPoint", max(0, f.last.Seconds()), 0, 86400, nil}}
		}
		apply := d.numberOptions(specs...)
		d.hint(d.T("clipRangeHint"))
		d.apply = func() error {
			values, err := apply()
			if err != nil {
				return err
			}
			if !t.valid() {
				return errors.New("CONFLICT")
			}
			ms := func(i int) time.Duration {
				v := specs[i]
				return time.Duration(store.Num(values[v.key], v.initial)*1000+.5) * time.Millisecond
			}
			if seek {
				if t.film != f {
					return errors.New("CONFLICT")
				}
				start, end := opts.bounds(f.duration)
				pos := ms(0)
				if end > 0 {
					pos = min(pos, end-time.Millisecond)
				}
				f.elapsed = max(0, pos-start)
				f.tick()
				return nil
			}
			a, b := ms(0), ms(1)
			if b != 0 && b <= a || f != nil && f.duration > 0 && (a >= f.duration || b > f.duration) {
				return errors.New(t.T("clipIntervalError"))
			}
			return t.saveClip(O{"startMs": a.Milliseconds(), "endMs": b.Milliseconds()})
		}
	}
	d.show()
}

func (f *canvasFilm) rail(tr canvasTransform) ui.Rect {
	n := f.frame.ByID(f.owner)
	if n == nil {
		return ui.Rect{}
	}
	b := tr.rect(n.Box)
	if b.W < 70 || b.H < 40 {
		return ui.Rect{}
	}
	return ui.Rect{X: b.X + 6, Y: b.Y + b.H - 37, W: b.W - 12, H: 30}
}
func (f *canvasFilm) paint(p *ui.Painter, tr canvasTransform, accent s.Color) {
	b := f.rail(tr)
	if b.W == 0 {
		return
	}
	p.Fill(b, s.RGBA(12, 20, 32, .9), 7)
	start, end := readClip(f.data()).bounds(f.duration)
	frac := float32(max(0, f.last-start)) / float32(max(1, end-start))
	text := fmt.Sprintf("%.1f / %.1f s", max(0, f.last.Seconds()), end.Seconds())
	label := ui.ShapeText(text, s.Of(s.FontSize(12)), 0)
	if b.W > label.Width+84 {
		p.Text(label, b.X+b.W-label.Width-10, b.Y+(b.H-label.Height)*.5, s.Hex("#ffffff"))
		b.W -= label.Width + 12
	}
	x, y := b.X+11, b.Y+b.H*.5
	w := b.W - 22
	p.Fill(ui.Rect{X: x, Y: y - 2, W: w, H: 4}, s.Hex("#899bb1"), 2)
	p.Fill(ui.Rect{X: x, Y: y - 2, W: w * min(1, frac), H: 4}, accent, 2)
	p.Fill(ui.Rect{X: x + w*min(1, frac) - 5, Y: y - 5, W: 10, H: 10}, s.Hex("#ffffff"), 5)
}
func (f *canvasFilm) press(ev ui.PointerEvent) bool {
	if f.duration <= 0 || ev.Kind != ui.PointerPress || ev.Button != 0 {
		return false
	}
	b := f.rail(f.tr())
	if b.W == 0 || !insideRect(b, ev.X, ev.Y) {
		return false
	}
	start, end := readClip(f.data()).bounds(f.duration)
	label := ui.ShapeText(fmt.Sprintf("%.1f / %.1f s", max(0, f.last.Seconds()), end.Seconds()), s.Of(s.FontSize(12)), 0)
	if b.W > label.Width+84 {
		b.W -= label.Width + 12
	}
	initial := f.elapsed
	resume := f.playing
	f.playing = false
	f.toolsChanged()
	move := func(next ui.PointerEvent) error {
		if f.film != f {
			return nil
		}
		pos := min(1, max(0, (next.X-b.X-11)/(b.W-22)))
		f.elapsed = time.Duration(float64(pos) * float64(max(0, end-start-time.Millisecond)))
		if next.Kind == ui.PointerRelease {
			f.playing = resume
			f.clock = time.Time{}
			f.toolsChanged()
		}
		f.tick()
		return nil
	}
	move(ev)
	f.newPartDrag(move, func() { f.elapsed = initial; f.playing = resume; f.clock = time.Time{}; f.tick() }, s.CursorPointer)
	return true
}
