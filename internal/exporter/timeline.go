package exporter

import (
	"cmp"
	"fmt"
	"math"
	"regexp"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type Interval struct {
	Still
	Start  float64 `json:"startMs"`
	End    float64 `json:"endMs"`
	Motion float64 `json:"motionMs,omitempty"`
	Hold   float64 `json:"holdMs,omitempty"`
	First  int     `json:"firstFrame"`
	Last   int     `json:"lastFrame"`
	Visit  string  `json:"visitId,omitempty"`
	Steps  []O     `json:"stops,omitempty"`
}
type Timeline struct {
	Version    int               `json:"version"`
	Format     string            `json:"format"`
	Width      int               `json:"width"`
	Height     int               `json:"height"`
	Timing     string            `json:"timing"`
	FPS        int               `json:"fps"`
	Frames     int               `json:"frames"`
	Duration   float64           `json:"durationMs"`
	Bytes      int64             `json:"estimatedBytes"`
	Audio      bool              `json:"narration"`
	Ink        bool              `json:"annotations"`
	Laser      bool              `json:"laser"`
	Alpha      bool              `json:"transparent"`
	Background string            `json:"background,omitempty"`
	Quality    string            `json:"quality,omitempty"`
	Segments   []Interval        `json:"segments"`
	Recording  *recording.Replay `json:"-"`
}
type MovieFrame struct {
	Still
	Time         float64
	IndexInMovie int
	Segment      int
	Runtime      *presenter.State
}

func (o Options) movieOptions() bool {
	return o.Timing != "" || o.FPS != 0 || o.Resolution != "" || o.Quality != "" || o.HoldMS != nil || o.RecordingID != "" || o.Visits != "" || o.Narration || o.Ink || o.Laser || o.Transparent || o.Background != "" || o.From != "" || o.To != ""
}
func (o Options) stillOptions() Options {
	o.Sequence = false
	o.Timing, o.Resolution, o.Quality, o.RecordingID, o.Visits, o.Background, o.From, o.To = "", "", "", "", "", "", "", ""
	o.HoldMS = nil
	o.FPS = 0
	o.Narration, o.Ink, o.Laser, o.Transparent = false, false, false, false
	return o
}

var rgb = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

func planMovie(plan *store.Plan, format string, o Options) (*Delivery, error) {
	if format == "sequence" && !o.Sequence {
		return nil, fail("MOVIE_CONFLICT", "sequence")
	}
	if o.Sequence {
		if format == "mp4" {
			return nil, fail("MOVIE_CONFLICT", "sequence")
		}
		format = "sequence"
	}
	if o.Folder || o.Verify || o.Reading || o.Notes || o.Position != nil || o.Progress != nil || o.Stage != "" || o.Scale != 0 && o.Scale != 1 || o.Width != 0 || o.Height != 0 {
		return nil, fail("MOVIE_CONFLICT", "format")
	}
	if (o.Transparent || o.Background == "transparent") && format != "sequence" || o.Transparent && o.Background != "" && o.Background != "transparent" {
		return nil, fail("MOVIE_CONFLICT", "background")
	}
	if o.Background != "" && o.Background != "source" && o.Background != "transparent" && !rgb.MatchString(o.Background) {
		return nil, fail("MOVIE_CONFLICT", "background")
	}
	if format == "sequence" && (o.Narration || o.Quality != "") {
		return nil, fail("MOVIE_CONFLICT", "sequence")
	}
	if o.FPS == 0 {
		o.FPS = 30
	}
	if o.FPS != 30 && o.FPS != 60 {
		return nil, fail("MOVIE_CONFLICT", "fps")
	}
	if format == "mp4" {
		o.Quality = cmp.Or(o.Quality, "standard")
		if o.Quality != "standard" && o.Quality != "high" {
			return nil, fail("MOVIE_CONFLICT", "quality")
		}
	}
	o.Resolution = cmp.Or(o.Resolution, "1080p")
	res := map[string]int{"720p": 720, "1080p": 1080, "4k": 2160, "4K": 2160, "2160p": 2160}[o.Resolution]
	if res == 0 {
		return nil, fail("MOVIE_CONFLICT", "resolution")
	}
	if o.RecordingID != "" {
		o.Timing = cmp.Or(o.Timing, "recording")
	} else if o.HoldMS != nil {
		// An explicit hold selects fixed timing when no source was chosen.
		// Explicit animation/recording timing still rejects a conflicting hold.
		o.Timing = cmp.Or(o.Timing, "fixed")
	}
	o.Timing = cmp.Or(o.Timing, "animation")
	if o.Timing == "motion" {
		o.Timing = "animation"
	}
	if !slices.Contains([]string{"animation", "fixed", "rehearsal", "recording"}, o.Timing) {
		return nil, fail("MOVIE_CONFLICT", "timing")
	}
	hold := 2000.
	if o.HoldMS != nil {
		hold = *o.HoldMS
		if o.Timing != "fixed" && o.Timing != "rehearsal" || hold < 0 || hold > 86400000 || math.IsNaN(hold) {
			return nil, fail("MOVIE_CONFLICT", "hold_ms")
		}
	}
	var take recording.Take
	if o.Timing == "recording" {
		if plan.Book == nil || o.RecordingID == "" || o.Pages != "" || o.States != "" || o.SceneID != "" || o.Mode != "" || len(o.Camera) > 0 || o.NamedView != "" || len(o.Interactions) > 0 || o.Supplements || o.From != "" || o.To != "" {
			return nil, fail("MOVIE_CONFLICT", "recording_id")
		}
		var e error
		take, e = recording.Read(plan.Book.Get("recordings", o.RecordingID))
		if e != nil {
			return nil, e
		}
		take, e = recording.Select(take, o.Visits)
		if e != nil {
			return nil, e
		}
		if o.Route != "" && o.Route != take.RouteID {
			return nil, fail("MOVIE_CONFLICT", "route")
		}
		o.Route = take.RouteID
	} else if o.RecordingID != "" || o.Visits != "" || o.Narration || o.Ink || o.Laser {
		return nil, fail("MOVIE_CONFLICT", "timing")
	}
	if (o.From != "" || o.To != "") && o.States != "" {
		return nil, fail("MOVIE_CONFLICT", "states")
	}
	settings := o.stillOptions()
	settings.States = cmp.Or(o.States, "all")
	// Limit the longest edge for panoramic slides as well as the short side
	// for standard and portrait layouts. H.264 yuv420p needs even dimensions.
	vw, vh := store.Viewport(plan.Doc)
	scale := math.Min(float64(res)/math.Min(vw, vh), float64(res)*16/9/math.Max(vw, vh))
	settings.Width = max(2, 2*int(math.Round(vw*scale/2)))
	settings.Height = max(2, 2*int(math.Round(vh*scale/2)))
	if settings.SceneID != "" && plan.Book != nil && plan.Book.Roots[settings.SceneID] == nil {
		settings.Supplements = true
	}
	d, err := PlanDelivery(plan, "png", settings)
	if err != nil {
		return nil, err
	}
	// This is a timeline, not a sequence of independent stills. It samples
	// motion and replays recorded interactions at their original times.
	d.Warnings = slices.DeleteFunc(d.Warnings, func(w store.Problem) bool {
		return w.Code == "STATIC_MOTION" || w.Code == "STATIC_INTERACTION"
	})
	o.Language = d.Options.Language
	d.Options = o
	d.Format = format
	timeline := &Timeline{Version: 1, Format: format, Width: d.Width, Height: d.Height, FPS: o.FPS, Timing: o.Timing, Audio: o.Narration, Ink: o.Ink, Laser: o.Laser, Alpha: o.Transparent || o.Background == "transparent", Background: o.Background, Quality: o.Quality}
	d.Timeline = timeline
	if err = d.timelineRange(plan, take, hold); err != nil {
		return nil, err
	}
	if timeline.Recording != nil {
		assets := store.Ensure(store.Obj(d.Plan.Doc["meta"]), "x-assets")
		available := map[string]bool{}
		for _, w := range d.Warnings {
			if w.Code == "VIDEO_POSTER" && len(w.IDs) > 0 {
				available[w.IDs[0]] = true
			}
		}
		for _, v := range timeline.Recording.Segments {
			for _, ev := range v.Visit.Events {
				if ev.Pose == nil || ev.Pose.Clip == "" {
					continue
				}
				id := ev.Pose.Clip
				if !available[id] {
					return nil, fail("MOVIE_MEDIA_UNAVAILABLE", "recordings", v.Visit.ID)
				}
				asset := plan.Book.Get("assets", id)
				if asset == nil || store.IsPrivate(asset) {
					return nil, fail("MOVIE_MEDIA_UNAVAILABLE", "recordings", v.Visit.ID)
				}
				assets[id] = store.PublicAsset(asset)
			}
		}
		d.Warnings = slices.DeleteFunc(d.Warnings, func(w store.Problem) bool {
			return w.Code == "VIDEO_POSTER" && len(w.IDs) > 0 && assets[w.IDs[0]] != nil
		})
	}
	if timeline.Duration <= 0 || timeline.Duration > 24*60*60*1000 {
		return nil, fail("MOVIE_LIMIT", "duration")
	}
	timeline.Frames = timeline.frameCount(timeline.Duration)
	pixels := int64(d.Width * d.Height)
	if format == "sequence" {
		timeline.Bytes = pixels * int64(timeline.Frames) * 2
	} else {
		rate := float64(pixels) * float64(o.FPS) * .13
		if o.Quality == "high" {
			rate *= 2
		}
		if o.Narration {
			rate += 128000
		}
		timeline.Bytes = int64(rate * timeline.Duration / 8000)
	}
	if timeline.Alpha {
		d.Warnings = append(d.Warnings, store.Problem{Code: "TRANSPARENT_EFFECTS", Path: "/background"})
	}
	return d, nil
}
func (t *Timeline) frameCount(ms float64) int { return int(math.Ceil(ms*float64(t.FPS)/1000 - 1e-8)) }
func (t *Timeline) add(v Interval, ms float64) {
	v.Start = t.Duration
	v.First = t.frameCount(v.Start) + 1
	t.Duration += ms
	v.End = t.Duration
	v.Last = t.frameCount(v.End)
	t.Segments = append(t.Segments, v)
}
func (d *Delivery) timelineRange(plan *store.Plan, take recording.Take, hold float64) error {
	t, o := d.Timeline, d.Options
	if o.Timing == "recording" {
		r := recording.Resolve(d.Plan, take)
		if len(r.Issues) > 0 {
			return &r.Issues[0]
		}
		if o.Narration {
			if e := r.CheckVoice(plan.Book); e != nil {
				return e
			}
		}
		t.Recording = r
		d.States = nil
		for _, seg := range r.Segments {
			event := seg.Poses[0]
			stop := d.Plan.Stops[event.Index]
			still := Still{Page: stop.Number, Route: stop.Route + 1, Step: stop.Index, Scene: stop.SceneID, Index: event.Index}
			d.States = append(d.States, still)
			interval := Interval{Still: still, Visit: seg.Visit.ID}
			prior := -1
			for i, e := range seg.Visit.Events {
				if e.Pose == nil {
					continue
				}
				idx := seg.Poses[i].Index
				if idx == prior {
					continue
				}
				mark := d.Plan.Stops[idx]
				interval.Steps = append(interval.Steps, O{"atMs": e.At, "step": mark.Index, "stepId": mark.StepID})
				prior = idx
			}
			t.add(interval, seg.Visit.Duration)
		}
		return nil
	}
	match := func(id string, s Still) bool {
		if id == fmt.Sprintf("%d.%d", s.Page, s.Step) {
			return true
		}
		if len(d.Plan.Stops) > s.Index && !s.Subplan {
			stop := d.Plan.Stops[s.Index]
			return stop.StepID == id || stop.SceneID+"/"+stop.StepID == id
		}
		return s.Index > 0 && d.StepAt(s).Duration >= 0 && s.Index <= len(d.Plan.Steps) && d.Plan.ID(s.Index) == id
	}
	if o.From != "" || o.To != "" {
		a, b := 0, len(d.States)-1
		for _, bound := range []string{o.From, o.To} {
			if bound == "" {
				continue
			}
			hit := -1
			for i, s := range d.States {
				if match(bound, s) {
					if hit != -1 {
						return fail("AMBIGUOUS_STOP", "from", bound)
					}
					hit = i
				}
			}
			if hit < 0 {
				return fail("INVALID_STATES", "from", bound)
			}
			if bound == o.From {
				a = hit
			}
			if bound == o.To {
				b = hit
			}
		}
		if b < a {
			return fail("INVALID_STATES", "to", o.To)
		}
		d.States = d.States[a : b+1]
	}
	static := true
	for _, s := range d.States {
		if o.Route == "" && len(o.Interactions) == 0 && plan.Book != nil {
			def := plan.Book.Get("scenes", s.Scene)
			destinations := map[string]bool{}
			for _, raw := range store.List(def["events"]) {
				ev := store.Obj(raw)
				for _, act := range store.List(ev["actions"]) {
					a := store.Obj(act)
					if a["type"] == "jump" {
						destinations[store.Str(a["slideId"])] = true
					}
				}
			}
			if len(destinations) > 1 {
				return fail("MOVIE_BRANCH", "route", s.Scene)
			}
		}
		motion, stay := float64(d.StepAt(s).Duration), 0.
		if motion > 0 {
			static = false
		}
		if o.Timing == "fixed" {
			stay = hold
		}
		if o.Timing == "rehearsal" {
			source := d.Plan
			if s.Subplan {
				source, _ = store.Obj(store.Obj(source.Doc["meta"])["x-subplans"])[s.Scene].(*store.Plan)
			}
			var value any
			if source != nil {
				if s.Index == 0 {
					value = store.Obj(source.Doc["meta"])["x-advanceMs"]
				} else if steps := store.List(source.Doc["steps"]); len(steps) >= s.Index {
					value = store.Obj(steps[s.Index-1])["advanceMs"]
				}
			}
			stay = store.Num(value, -1)
			if stay <= 0 {
				stay = hold
				d.Warnings = append(d.Warnings, store.Problem{Code: "REHEARSAL_FALLBACK", Path: "/timing", IDs: []string{s.Scene, fmt.Sprint(s.Step)}})
			}
		}
		t.add(Interval{Still: s, Motion: motion, Hold: stay}, math.Max(motion+stay, 1000/float64(o.FPS)))
	}
	if static && o.Timing == "animation" {
		d.Warnings = append(d.Warnings, store.Problem{Code: "MOVIE_STATIC", Path: "/timing"})
	}
	return nil
}
func (d *Delivery) FrameAt(index int, c *recording.Cursor) MovieFrame {
	t := d.Timeline
	ms := float64(index) * 1000 / float64(t.FPS)
	i, _ := slices.BinarySearchFunc(t.Segments, index+1, func(s Interval, frame int) int { return cmp.Compare(s.Last, frame) })
	i = min(i, len(t.Segments)-1)
	seg := &t.Segments[i]
	f := MovieFrame{Still: seg.Still, Time: ms, IndexInMovie: index, Segment: i}
	pos := min(seg.Motion, max(0., ms-seg.Start))
	if t.Recording != nil {
		sample := c.At(&t.Recording.Segments[i], max(0., ms-seg.Start))
		s := &sample.State
		f.Index = sample.Index
		stop := d.Plan.Stops[sample.Index]
		f.Scene, f.Step = stop.SceneID, stop.Index
		if !t.Laser {
			s.Laser = presenter.Laser{}
		}
		if !t.Ink {
			s.Strokes = nil
		}
		f.Runtime = s
		pos = s.Position
		f.Snapshot = O{"explore": s.Explore, "view": s.View, "blackout": s.Blackout}
	}
	f.Position = &pos
	return f
}
