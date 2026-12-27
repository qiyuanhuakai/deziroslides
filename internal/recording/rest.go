package recording

import (
	"math"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A rest is the quiet tail of an occurrence. Neither an interrupted effect
// nor an active clip can be shortened here. All timestamps are visit-local.
type Rest struct {
	Event, Next int
	Start, End  float64
	Step        string
}

func (seg *Segment) Rests() []Rest {
	v := seg.Visit
	var out []Rest
	for i := 0; i < len(v.Events); {
		event := v.Events[i]
		stop, ok := seg.Poses[i]
		if event.Pose == nil || !ok {
			return nil
		}
		next := i + 1
		for next < len(v.Events) && v.Events[next].Pose == nil {
			next++
		}
		end := v.Duration
		if next < len(v.Events) {
			end = v.Events[next].At
		}
		state := stop.State
		start := event.At
		switch state.Status {
		case "playing":
			if state.Direction == "reverse" {
				start += state.Position / event.Pose.rate()
			} else {
				start += (state.Duration - state.Position) / event.Pose.rate()
			}
		case "paused", "idle":
		default:
			i = next
			continue
		}
		// Preserve every pen and laser timestamp. Change only the tail after
		// the last annotation and never move a later command against narration.
		start = math.Max(start, v.Events[next-1].At)
		if !state.ClipPlaying && start <= end+.00001 && (v.Audio == "" || next == len(v.Events)) {
			out = append(out, Rest{Event: i, Next: next, Start: math.Min(start, end), End: end, Step: event.Pose.StepID})
		}
		i = next
	}
	return out
}

// SetRest is a copy-on-write edit to one visit. Other visits, source
// durations, poses, audio and live controls retain their original values.
func SetRest(plan *store.Plan, book *store.Book, t Take, visit string, event int, ms float64) (Take, error) {
	i := VisitIndex(t, visit)
	if i < 0 || plan == nil {
		return Take{}, problem("INVALID_VISITS", visit)
	}
	v := t.Visits[i]
	single := t
	single.Visits = t.Visits[i : i+1]
	replay := Resolve(plan, single)
	if len(replay.Issues) > 0 {
		return Take{}, &replay.Issues[0]
	}
	for _, hold := range replay.Segments[0].Rests() {
		if hold.Event != event {
			continue
		}
		delta := ms - (hold.End - hold.Start)
		duration := v.Duration + delta
		if math.IsNaN(ms) || math.IsInf(ms, 0) || ms < 0 || duration <= 0 || duration > 86400000 {
			return Take{}, problem("RECORDING_REST_RANGE", v.ID)
		}
		if v.Audio != "" && delta < 0 {
			data, release, err := VoiceData(book, v.Audio)
			if err != nil {
				return Take{}, err
			}
			samples := len(data) / 2
			release()
			if store.VoiceSamples(duration)+1 < samples {
				return Take{}, problem("RECORDING_REST_AUDIO", v.ID)
			}
		}
		v.Duration = duration
		v.Events = slices.Clone(v.Events)
		for j := hold.Next; j < len(v.Events); j++ {
			v.Events[j].At = math.Min(duration, math.Max(hold.Start, v.Events[j].At+delta))
		}
		t.Visits = slices.Clone(t.Visits)
		t.Visits[i] = v
		return t, nil
	}
	return Take{}, problem("RECORDING_REST_MISSING", v.ID)
}
