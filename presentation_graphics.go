package main

import "github.com/qiyuanhuakai/deziroslides/internal/graphics"

type gpuSummary struct {
	Last                                                       *graphics.Frame
	SpillPaths, SpillPixels                                    uint64
	SpillUS, FinishSpillsUS, UploadBytes, UploadUS             int64
	Submit, Present, CrossPresent, LocalPresent, FlipIntervals distribution
	CrossAdapterSubmits                                        int
}

// Restrict the interval to reports with matching refresh and timestamp
// counters, a known presentation in this capture and the same window.
// A submission timestamp or timer tick cannot fill in a missing flip.
func graphicsStats(rows []liveFrameStats) gpuSummary {
	var g gpuSummary
	var times, flips, calls, cross, local []int64
	var last *graphics.Frame
	var run, epoch uint64
	known := map[uint32]bool{}
	for _, r := range rows {
		f := r.Graphics
		if f == nil || f.Backend == "" {
			continue
		}
		g.Last = f
		g.SpillPaths += f.SpillPaths
		g.SpillPixels += f.SpillPixels
		g.SpillUS += f.SpillUS
		g.FinishSpillsUS += f.FinishSpillsUS
		g.UploadBytes += f.UploadBytes
		g.UploadUS += f.UploadUS
		if f.Submitted && !f.Deferred {
			times = append(times, f.SubmitUS)
			if f.PresentCalled {
				calls = append(calls, f.PresentUS)
				if f.OutputKnown {
					if f.CrossAdapter {
						cross = append(cross, f.PresentUS)
					} else {
						local = append(local, f.PresentUS)
					}
				}
			}
			if f.OutputKnown && f.CrossAdapter {
				g.CrossAdapterSubmits++
			}
		}
		if run != r.Run || epoch != r.Epoch || last != nil && last.Device != f.Device {
			run, epoch = r.Run, r.Epoch
			clear(known)
			last = nil
		}
		if f.Submitted && !f.Deferred && f.SubmittedID != 0 {
			known[f.SubmittedID] = true
		}
		if f.Frequency == 0 || !known[f.FlipID] || f.FlipRefresh != f.SyncRefresh || f.SyncQPC <= 0 {
			continue
		}
		if last != nil && f.FlipID > last.FlipID && f.Frequency == last.Frequency && f.SyncQPC > last.SyncQPC && f.FlipRefresh > last.FlipRefresh {
			flips = append(flips, int64(1e6*float64(f.SyncQPC-last.SyncQPC)/float64(f.Frequency)))
		}
		last = f
	}
	g.Submit = liveDistribution(times)
	g.Present = liveDistribution(calls)
	g.LocalPresent = liveDistribution(local)
	g.CrossPresent = liveDistribution(cross)
	g.FlipIntervals = liveDistribution(flips)
	return g
}

// Retain only aggregate, opt-in costs. Never write a frame log, identifiers,
// paths, user operations or scene contents to settings.
func (e *nativeEditor) rememberGraphics(t *liveTrace) {
	if t == nil || e.h == nil || e.h.win == nil {
		return
	}
	rows := t.recent()
	if len(rows) == 0 {
		return
	}
	f := rows[len(rows)-1].Graphics
	if f == nil || !f.Hardware || f.Device == "" || f.DesktopPixels == 0 {
		return
	}
	var times []int64
	for _, r := range rows {
		q := r.Graphics
		if q != nil && q.Hardware && q.Device == f.Device && q.DesktopPixels == f.DesktopPixels && q.Submitted && !q.Deferred && q.SubmitUS > 0 && r.Direction != 0 {
			times = append(times, q.SubmitUS)
		}
	}
	if len(times) < 30 {
		return
	}
	row := graphics.Cost{Device: f.Device, Pixels: f.DesktopPixels, Samples: len(times), SubmitUS: liveDistribution(times).P95US}
	next := &[4]graphics.Cost{row}
	prior := e.h.prefs.GPUHistory
	if prior != nil {
		i := 1
		for _, v := range prior {
			if i < len(next) && v.Device != "" && (v.Device != row.Device || v.Pixels != row.Pixels) {
				next[i] = v
				i++
			}
		}
	}
	e.h.prefs.GPUHistory = next
	if e.h.writePrefs() != nil {
		e.h.prefs.GPUHistory = prior
	}
}

// Match clips offline by ordinal, time range and size, without collecting
// file names, object IDs, text, monitor identity or screenshots.
type graphicsClip struct {
	Run, Epoch      uint64
	Step, Direction int
	Physical        [2]int
	Speaker         bool
	FirstMS, LastMS float64
	Draw            distribution
	Backend         gpuSummary
}

func graphicsClips(rows []liveFrameStats) []graphicsClip {
	var result []graphicsClip
	for len(rows) > 0 {
		s := rows[0]
		i := 1
		for i < len(rows) {
			f := rows[i]
			if f.Run != s.Run || f.Epoch != s.Epoch || f.Step != s.Step || f.Direction != s.Direction || f.Physical != s.Physical || f.Speaker != s.Speaker {
				break
			}
			i++
		}
		if s.Direction != 0 {
			if b := graphicsStats(rows[:i]); b.Last != nil {
				var intervals []int64
				for _, f := range rows[1:i] {
					if f.IntervalUS > 0 {
						intervals = append(intervals, f.IntervalUS)
					}
				}
				result = append(result, graphicsClip{Run: s.Run, Epoch: s.Epoch, Step: s.Step, Direction: s.Direction, Speaker: s.Speaker, Physical: s.Physical, FirstMS: s.TargetMS, LastMS: rows[i-1].TargetMS, Draw: liveDistribution(intervals), Backend: b})
			}
		}
		rows = rows[i:]
	}
	return result
}
