// Package webplayer adapts the shared Go player to an offline browser.
// All document loading and sampling in this package also work on a native
// host, so the transport can be tested without a browser or a JS engine.
package webplayer

import (
	"encoding/json"
	"errors"
	"io"
	"math"
	"reflect"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/playwire"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type Object = engine.Object

type Session struct {
	mirror   *reactive.Mirror
	mirrored *reactive.Layer
	controls *engine.Controls
	deck     *engine.Deck
	journeys map[int]*engine.Journey
	// Maps uniquely identify immutable specs within this plan. Send a short
	// address on every frame instead of large trajectories already in the DOM.
	specs map[reflect.Value]address
	// At most one immutable tree is retained, and only during continuous playback.
	sequence uint32
	recent   *engine.Surface
	sheet    sheetProgram
	prelude  [2]sheetProgram
	sheetID  uint32
	// A stationary DOM frame can acknowledge a media-only page. Never arm
	// idle preparation from an arbitrary unretained sample or subplan.
	ordinaryAt   int
	frameOptions frameOptions
}

type address struct {
	Scene  string `json:"scene,omitempty"`
	Steps  []int  `json:"steps"`
	Action int    `json:"action"`
}

const MaxFileBytes = 128 << 20

// Open validates a user-selected file. Never try to interpret a file the
// user dropped as a precompiled plan, even when the file is called JSON.
func Open(raw []byte) (*store.Plan, error) {
	if len(raw) > MaxFileBytes {
		return nil, dzs.Fail("LIMIT_EXCEEDED", "/file")
	}
	return store.LoadPlayback(raw, fileLimits(), "")
}

// OpenSnapshot reads only a fixed, local byte source. It has the same
// validation and playback limits as Open, without copying a ZIP to WASM.
func OpenSnapshot(r io.ReaderAt, n int64) (*store.Plan, error) {
	if n <= 0 || n > MaxFileBytes {
		return nil, dzs.Fail("LIMIT_EXCEEDED", "/file")
	}
	a, err := dzs.OpenSnapshotReader(r, n, fileLimits())
	if err != nil {
		return nil, err
	}
	defer a.Close()
	return store.LoadPlaybackArchive(a, "")
}
func fileLimits() dzs.Limits {
	limits := dzs.Desktop()
	limits.Total, limits.Resource, limits.Structure, limits.Cache = 256<<20, 64<<20, 32<<20, 8<<20
	limits.Manifest, limits.Entries = 8<<20, 32000
	return limits
}

// Decode is only for the application's compiled transport. It never reads
// filenames. Subplans inside meta must be typed plans to share the same
// navigation and sampling code as the native presenter.
func Decode(data []byte) (*store.Plan, error) {
	var p store.Plan
	var series []byte
	if len(data) >= 4 && string(data[:4]) == "DZP1" {
		var e error
		data, series, e = playwire.Split(data)
		if e != nil {
			return nil, e
		}
	}
	w := playwire.Plan{Plan: &p}
	if err := json.Unmarshal(data, &w); err != nil {
		return nil, err
	}
	if !preparePlan(&p) {
		return nil, errors.New("INVALID_PLAN")
	}
	subs := store.Obj(engine.Meta(&p)["x-subplans"])
	for key, v := range subs {
		raw, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		q := new(store.Plan)
		if err = json.Unmarshal(raw, q); err != nil || !preparePlan(q) || engine.Meta(q)["x-subplans"] != nil {
			return nil, errors.New("INVALID_SUBPLAN")
		}
		subs[key] = q
	}
	if len(w.Series) > 0 {
		if series != nil {
			return nil, playwire.ErrInvalid
		}
		series = w.Series
	}
	if err := playwire.Restore(&p, series); err != nil {
		return nil, err
	}
	return &p, nil
}
func preparePlan(p *store.Plan) bool {
	if engine.Meta(p) == nil || len(p.Steps) > 100000 || len(p.Stops) > 0 && len(p.Stops) != len(p.Steps)+1 {
		return false
	}
	store.CompactPlaybackState(p.Base)
	var count int
	var validate func([]store.Step, int) bool
	validate = func(steps []store.Step, level int) bool {
		count += len(steps)
		if level > 8 || count > 200000 {
			return false
		}
		for _, s := range steps {
			if s.Duration < 0 || s.Hold < 0 || s.Hold > s.Duration || len(s.Span) > 0 && !validate(s.Span, level+1) {
				return false
			}
			if s.Transition != nil {
				store.CompactPlaybackState(s.Transition.Base)
			}
			for _, m := range s.Motion {
				store.CompactMotionPaths(m.Spec)
			}
			for _, tr := range s.Tracks {
				if tr == nil {
					return false
				}
			}
		}
		return true
	}
	return validate(p.Steps, 0)
}

func New(plan *store.Plan) *Session {
	s := &Session{controls: engine.NewControls(plan), deck: engine.NewDeck(plan), journeys: map[int]*engine.Journey{}, specs: map[reflect.Value]address{}}
	s.index("", plan.Steps, nil)
	for id, v := range store.Obj(engine.Meta(plan)["x-subplans"]) {
		if q, ok := v.(*store.Plan); ok {
			s.index(id, q.Steps, nil)
		}
	}
	return s
}

func (s *Session) index(scene string, steps []store.Step, prefix []int) {
	for i, step := range steps {
		if len(step.Motion) == 0 && len(step.Span) == 0 {
			continue
		}
		path := append(prefix[:len(prefix):len(prefix)], i)
		for j, action := range step.Motion {
			s.specs[reflect.ValueOf(action.Spec)] = address{scene, path, j}
		}
		s.index(scene, step.Span, path)
	}
}

func (s *Session) Close() {
	if s != nil {
		s.controls.Close()
		s.frameOptions = frameOptions{}
		s.mirror = nil
		s.mirrored = nil
		s.recent = nil
	}
}

type Request struct {
	Frame   reactive.Published `json:"published,omitempty"`
	Control reactive.Command   `json:"control,omitempty"`
	// Scratch is owned by a synchronous transport, never by a document.
	// If supplied, consume the sheet bytes and palette before the next call.
	Scratch  []byte  `json:"-"`
	Retain   bool    `json:"retain"`
	Sheet    uint32  `json:"sheet"`
	Stream   bool    `json:"stream"`
	Base     uint32  `json:"base"`
	Index    int     `json:"index"`
	MS       float64 `json:"ms"`
	Options  Object  `json:"options"`
	Subplan  string  `json:"subplan"`
	Previous Object  `json:"previous"`
	Input    Object  `json:"input"`
	Track    int     `json:"track"`
	Keep     bool    `json:"keep"`
}

func (s *Session) Call(cmd string, r Request) (any, error) {
	d := s.deck
	if r.Subplan != "" {
		d = d.Child(r.Subplan)
		if d == s.deck {
			return nil, errors.New("DANGLING_VIEW")
		}
	}
	if r.Index < 0 || r.Index > len(d.Plan.Steps) || r.MS < 0 || math.IsNaN(r.MS) || math.IsInf(r.MS, 0) {
		return nil, errors.New("INVALID_POSITION")
	}
	switch cmd {
	case "columns":
		return s.controls.Columns(), nil
	case "published":
		return s.controls.Published(), nil
	case "watch":
		if s.mirror == nil {
			columns := engine.Meta(d.Plan)[reactive.Projection]
			if columns == nil {
				columns = s.controls.Columns()
			}
			m, err := reactive.Watch(columns)
			if err != nil {
				return nil, err
			}
			s.mirror = m
		}
		layer, err := s.mirror.Receive(r.Frame)
		if err != nil {
			return nil, err
		}
		s.mirrored = layer
		s.recent = nil
		return true, nil
	case "controls":
		if s.mirror != nil {
			return nil, errors.New("READ_ONLY")
		}
		if r.Subplan != "" {
			return nil, errors.New("INVALID_POSITION")
		}
		reply := s.controls.Command(r.Index, r.MS, store.Obj(r.Options["explore"]), r.Control)
		if reply.Changed {
			s.recent = nil
		}
		return reply, nil
	case "pathExtent":
		if r.Subplan != "" {
			return [2]float32{}, nil
		}
		return s.pathExtent(r.Index, r.Sheet), nil
	case "prepare":
		return r.Subplan == "" && s.prepareSheets(r.Index, r.Sheet), nil
	case "frame":
		s.ordinaryAt = 0
		layer := s.controls.Layer()
		if s.mirror != nil {
			layer = s.mirrored
		}
		if r.Retain && r.Subplan == "" && layer == nil {
			if p := s.sampleSheet(r); p != nil {
				s.recent = nil
				return p, nil
			}
		}
		opts := store.With(r.Options, Object{"accessibleCharts": true})
		if layer != nil {
			opts["reactionLayer"] = layer
		}
		f, err := d.Render(r.Index, r.MS, opts)
		if err != nil {
			return nil, err
		}
		var prev *engine.Surface
		if r.Stream && r.Base != 0 && r.Base == s.sequence {
			prev = s.recent
		}
		p := s.packet(f, prev)
		// The previous base is no longer used for comparison. Particles
		// still need its nodes until the caller appends the binary buffer.
		if prev != nil && r.Subplan == "" && prev.Scene == f.Scene && !prev.HasParticles() {
			d.RetirePaint(prev)
		}
		if r.Retain && !r.Stream && r.Subplan == "" && layer == nil && r.Options["interactive"] == true {
			s.ordinaryAt = r.Index
		}
		s.recent = nil
		if r.Stream {
			p.Sequence = s.newSequence()
			s.recent = f
		}
		return p, nil
	case "replay":
		return d.Replay(r.Index, r.MS, r.Options)
	case "init":
		return engine.InitExplore(d.Plan, r.Index), nil
	case "stage":
		loc := r.Input
		return engine.AtStageTime(d.Plan, engine.Scene(d.Plan, store.Str(loc["sceneId"])), loc, r.MS)
	case "journey":
		j := s.journeys[r.Track]
		if j == nil {
			if len(s.journeys) >= 128 {
				return nil, errors.New("SESSION_LIMIT")
			}
			j = engine.NewJourney(d.Plan, r.Keep)
			s.journeys[r.Track] = j
		}
		state, exit := j.Run(r.Previous, r.Input)
		return Object{"state": state, "exit": exit}, nil
	case "forget":
		delete(s.journeys, r.Track)
		return nil, nil
	}
	return nil, errors.New("INVALID_ACTION")
}
