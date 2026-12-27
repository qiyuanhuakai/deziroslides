package main

import (
	"math"
	"time"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type clipSettings struct {
	start, end  time.Duration
	gain        float64
	loop, muted bool
}

func readClip(data O) clipSettings {
	opts := store.Obj(data["playback"])
	toMS := func(k string) time.Duration {
		return time.Duration(min(86400000, max(0, store.Num(opts[k], 0)))) * time.Millisecond
	}
	return clipSettings{toMS("startMs"), toMS("endMs"), min(1, max(0, store.Num(opts["volume"], 1))), opts["loop"] == true, opts["muted"] == true}
}
func clipIn(nodes []*stage.Node, id string) clipSettings {
	for _, n := range nodes {
		if n != nil && n.Alpha > 0 && n.Data["videoAssetId"] == id {
			return readClip(n.Data)
		}
	}
	return readClip(nil)
}
func (o clipSettings) volume() float64 {
	if o.muted {
		return 0
	}
	return o.gain
}
func (o clipSettings) bounds(total time.Duration) (time.Duration, time.Duration) {
	end := total
	if o.end > 0 && (end <= 0 || o.end < end) {
		end = o.end
	}
	if end <= 0 {
		return o.start, 0
	}
	return min(o.start, max(0, end-time.Millisecond)), end
}

// Playback clocks measure elapsed time since activation. Keep that clock
// independent of the poster's trim range so replay and export agree.
func (o clipSettings) at(elapsed, total time.Duration) (time.Duration, bool) {
	start, end := o.bounds(total)
	t := max(0, elapsed)
	if end <= 0 {
		return start + t, false
	}
	if o.loop && end > start {
		return start + t%(end-start), false
	}
	return min(start+t, max(start, end-time.Millisecond)), t >= end-start
}
func (m *nativeMedia) request(at time.Duration, play bool, gain float64) {
	if m.track != nil && math.Abs(m.track.Volume()-gain) > .001 {
		m.track.SetVolume(gain)
	}
	syncSound(m.track, at, play)
	if at == m.last || m.seek == nil {
		return
	}
	m.last = at
	select {
	case <-m.seek:
	default:
	}
	m.seek <- at
}
