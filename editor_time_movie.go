package main

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"time"
)

type timeMovie struct {
	nativeMedia
	settings       clipSettings
	elapsed        time.Duration
	failed, active bool
}

func (e *nativeEditor) clearTimeMovies() {
	for _, clip := range e.clock.media {
		clip.close()
	}
	e.clock.media = nil
	e.clock.clipHint = ""
	if e.renderer != nil {
		e.renderer.PreviewMedia = nil
	}
}

func (e *nativeEditor) timeMovieBitmap(owner, id string) *ui.Bitmap {
	if clip := e.clock.media[owner]; clip != nil && clip.active && !clip.failed && e.inTime() && !e.previewing.Peek() {
		return clip.bitmap(id)
	}
	return nil
}

// Clip time is an estimate in the absence of a visit recording. Never open
// an audio stream, dispatch playback commands or touch the presenter clock.
// Two 1080p readers at most. Others keep the poster instead of disappearing.
func (e *nativeEditor) syncTimeMovies() {
	c := &e.clock
	if e.ctx == nil || e.frame == nil || e.h.show != nil {
		e.clearTimeMovies()
		return
	}
	c.clipHint = ""
	for _, clip := range c.media {
		clip.active = false
	}
	count := 0
	for _, n := range e.frame.Nodes {
		id := store.Str(n.Data["videoAssetId"])
		if id == "" || n.Alpha <= .002 || n.ComparisonOnly {
			continue
		}
		owner := n.ID
		clip := c.media[owner]
		if clip != nil && clip.active {
			continue
		}
		if count >= 2 {
			c.clipHint = "timePoster"
			continue
		}
		if c.clipHint == "" {
			c.clipHint = "timeClip"
		}
		count++
		if clip == nil || clip.id != id {
			if clip != nil {
				clip.close()
			}
			if c.media == nil {
				c.media = make(map[string]*timeMovie)
				e.renderer.PreviewMedia = e.timeMovieBitmap
			}
			clip = &timeMovie{nativeMedia: nativeMedia{id: id, silentPreview: true, last: -time.Second, stop: make(chan struct{}), seek: make(chan time.Duration, 1)}}
			c.media[owner] = clip
			asset := store.Find(e.h.doc.Read().Doc, "assets", id)
			if asset == nil || asset["mediaType"] != "video/mp4" {
				clip.failed = true
			} else {
				go clip.decode(asset, clip.stop, clip.seek, e.ctx.Post, func() bool { return c.media[owner] == clip && e.inTime() }, func() {
					if clip.img == nil {
						clip.seekLocal()
					} else {
						e.repaint()
					}
				}, func() { clip.failed = true; c.clipHint = "timePoster"; c.signal(); e.repaint() })
			}
		}
		clip.active = true
		if clip.failed {
			c.clipHint = "timePoster"
			continue
		}
		clip.settings = readClip(n.Data)
		start := 0
		src := e.clockSource(owner, "visible")
		source, offset := stepTiming(e.cv.Plan, e.cv.Index)
		if src.StepID == e.cv.Plan.ID(source) {
			start = max(0, src.Start-offset)
		}
		clip.elapsed = time.Duration(max(0, c.ms-start)) * time.Millisecond
		if clip.duration > 0 {
			clip.seekLocal()
		}
	}
	for owner, clip := range c.media {
		if !clip.active {
			clip.close()
			delete(c.media, owner)
		}
	}
	if len(c.media) == 0 && c.media != nil {
		e.clearTimeMovies()
	}
}
func (clip *timeMovie) seekLocal() {
	at, _ := clip.settings.at(clip.elapsed, clip.duration)
	clip.request(at, false, 0)
}
