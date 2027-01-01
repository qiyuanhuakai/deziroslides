package stage

import (
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Page boundaries reset Deck's P/S snapshots, clocks and motion lists.
// Keep the original stop numbers (including empty stops) for navigation,
// acknowledgements, cue indexes and the speaker's preview. Only compile the
// heavy elements, tracks and numeric buffers for the pages being evaluated.
type playbackRange struct{ first, last int }

type playbackPlan struct {
	source       *store.Plan
	pages        []playbackRange
	bound        playbackRange
	poses        *poseProgram
	attempted    int
	transitionAt int
	transition   *transitionRecipe
	author       bool
}

// NewPlaybackEvaluator accepts an immutable playback plan. Ordinary editor
// and export evaluators keep their eager validation and random access.
func NewPlaybackEvaluator(p *store.Plan) (*Evaluator, error) {
	if len(p.Steps) == 0 || len(p.Steps) > 4096 {
		return NewEvaluator(p)
	}
	weight, transitions := len(p.Base.Order), 0
	dense := len(p.Base.Order) >= minPoseTracks
	for _, s := range p.Steps {
		if len(s.Span) > 0 || s.Window != nil {
			return NewEvaluator(p)
		}
		if s.Transition != nil {
			transitions++
			weight += len(s.Transition.Base.Order)
			dense = dense || len(s.Transition.Base.Order) >= minPoseTracks
		}
		n := len(s.Tracks) + len(s.Motion)
		weight += n
		if !dense && preparePoseStep(&s) {
			dense = true
		}
	}
	split := transitions >= 2 && weight >= 2048
	if !dense && !split {
		return NewEvaluator(p)
	}
	source := withoutResources(p)
	source.Book = nil
	live := &playbackPlan{source: source, attempted: -1}
	if split {
		live.pages = make([]playbackRange, len(p.Steps)+1)
		for start := 0; start < len(live.pages); {
			end := start + 1
			for end < len(live.pages) && p.Steps[end-1].Transition == nil {
				end++
			}
			for i := start; i < end; i++ {
				live.pages[i] = playbackRange{start, end - 1}
			}
			start = end
		}
	}
	return &Evaluator{revision: new(streamRevision), count: len(p.Steps), live: live}, nil
}

func (p *playbackPlan) required(index int, options store.O) playbackRange {
	if len(p.pages) == 0 || index >= len(p.pages) || !localPlayback(index, options) {
		return playbackRange{0, len(p.source.Steps)}
	}
	if len(options) != 0 && len(p.source.Stops) > index {
		local := store.Obj(store.Obj(options["explore"])["local"])
		if store.Str(local["sceneId"]) != p.source.Stops[index].SceneID {
			return playbackRange{0, len(p.source.Steps)}
		}
	}
	page := p.pages[index]
	// A transition needs the previous end pose, and may be requested as
	// the next-page preview while that previous page is still moving.
	if index == page.first && index > 0 {
		page.first = p.pages[index-1].first
	}
	return page
}

func localPlayback(index int, options store.O) bool {
	if len(options) == 0 {
		return true
	}
	if len(options) != 1 {
		return false
	}
	x := store.Obj(options["explore"])
	loc := store.Obj(x["local"])
	return store.Num(x["index"], -1) == float64(index) && len(store.List(x["stack"])) == 0 && loc["soloClock"] == nil && loc["beforeSolo"] == nil && len(store.Obj(loc["columns"])) == 0
}

func (p *playbackPlan) window(r playbackRange) *store.Plan {
	src := p.source
	if r.first == 0 && r.last == len(src.Steps) {
		return src
	}
	q := *src
	empty := store.State{Elements: map[string]store.O{}, Order: []string{}, Camera: store.O{}}
	if r.first > 0 {
		q.Base = empty
	}
	q.Steps = slices.Clone(src.Steps)
	for i := range q.Steps {
		if i+1 >= r.first && i+1 <= r.last {
			continue
		}
		s := &q.Steps[i]
		s.Tracks, s.Motion = nil, nil
		if s.Transition != nil {
			tr := *s.Transition
			tr.Base = empty
			s.Transition = &tr
		}
	}
	return &q
}

func (e *Evaluator) bindPage(index int, options store.O) error {
	p := e.live
	r := p.required(index, options)
	if e.eval != nil && r.first >= p.bound.first && r.last <= p.bound.last {
		return nil
	}
	bound, err := NewEvaluator(p.window(r))
	if err != nil {
		return err
	}
	e.eval, e.cues, p.bound = bound.eval, bound.cues, r
	return nil
}

// A fully landed page uses its base and the upcoming scene cues, with
// none of its timed edits applied. A transition in flight still needs both
// pages and Deck's pair matching. The speaker may sample a different step
// without evicting the audience's scratch array.
func (p *playbackPlan) locate(index int, ms float64, preview bool) *poseProgram {
	src := p.source
	if index < 0 || index > len(src.Steps) {
		return nil
	}
	at := index
	if index == 0 || src.Steps[index-1].Transition != nil {
		if index > 0 {
			s := src.Steps[index-1]
			if ms < float64(s.Duration) || len(s.Motion) > 0 || len(s.Tracks) > 0 || s.Hold != 0 {
				return nil
			}
		}
		if index >= len(src.Steps) {
			return nil
		}
		if len(src.Stops) > 0 && (index+1 >= len(src.Stops) || src.Stops[index].SceneID != src.Stops[index+1].SceneID || src.Stops[index].Background != src.Stops[index+1].Background) {
			return nil
		}
		at = index + 1
	}
	if preview && at != p.attempted {
		// A preview is sampled only once per stop. Borrow the immutable
		// plan but do not build a second evaluator or replace the active
		// pose scratch if the next stop is another numeric animation.
		scratch := *p
		return scratch.program(at)
	}
	return p.program(at)
}
