package recording

import (
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"math"
)

// Bookmark records the specific occurrence of a pose. The same source time
// can appear many times, including a whole pause and a reverse pass.
type Bookmark struct {
	VisitID, SlideID, SceneID, StepID string
	Direction, Status                 string
	Ordinal, Pose                     int
	OffsetMS, VideoMS, SourceMS       float64
}

// Locate resolves a video timestamp through the replay cursor, exactly as a
// frame export does. Reading a bookmark never advances the playing cursor.
func (r *Replay) Locate(ms float64) (Bookmark, error) {
	if len(r.Segments) == 0 || len(r.Issues) > 0 || math.IsNaN(ms) || math.IsInf(ms, 0) || ms < 0 || ms > r.Duration {
		return Bookmark{}, problem("INVALID_RECORDING")
	}
	i := r.Index(ms)
	seg := &r.Segments[i]
	localMS := ms - r.Starts[i]
	ordinal := -1
	var last *Pose
	var start float64
	for _, event := range seg.Visit.Events {
		if event.At > localMS+.00001 {
			break
		}
		if event.Pose != nil {
			ordinal++
			last = event.Pose
			start = event.At
		}
	}
	if last == nil {
		return Bookmark{}, problem("INVALID_RECORDING", seg.Visit.ID)
	}
	var c Cursor
	st := c.At(seg, localMS).State
	scene, step := last.SceneID, last.StepID
	if last.LocalID != "" {
		scene, step = last.LocalID, last.LocalStep
	}
	local := store.Obj(st.Explore["local"])
	if id := store.Str(store.Obj(local["soloClock"])["viewId"]); id != "" {
		col := store.Obj(store.Obj(local["columns"])[id])
		var ok bool
		scene = store.Str(col["sceneId"])
		step, ok = last.Columns[id]
		if !ok || scene == "" {
			return Bookmark{}, problem("RECORDING_VIEW_MISSING", seg.Visit.ID)
		}
	}
	return Bookmark{VisitID: seg.Visit.ID, Ordinal: i + 1, Pose: ordinal, OffsetMS: math.Max(0, localMS-start), VideoMS: ms,
		SlideID: last.SlideID, SceneID: scene, StepID: step, Direction: last.Direction, Status: last.Status, SourceMS: st.Position}, nil
}

// ReturnMS re-evaluates the edited route. A change in a previous visit's
// length is harmless, but a missing or displaced anchor must never silently
// move the speaker onto a different occurrence.
func (r *Replay) ReturnMS(b Bookmark) (float64, error) {
	for i, seg := range r.Segments {
		if seg.Visit.ID != b.VisitID {
			continue
		}
		n := -1
		for _, event := range seg.Visit.Events {
			if event.Pose == nil {
				continue
			}
			n++
			if n != b.Pose {
				continue
			}
			ms := r.Starts[i] + event.At + b.OffsetMS
			at, err := r.Locate(ms)
			if err == nil && b.OffsetMS >= 0 && at.VisitID == b.VisitID && at.Pose == b.Pose && at.SlideID == b.SlideID &&
				at.SceneID == b.SceneID && at.StepID == b.StepID && at.Direction == b.Direction && at.Status == b.Status {
				return ms, nil
			}
			break
		}
		break
	}
	return 0, problem("RECORDING_RETURN_MISSING", b.VisitID, b.StepID)
}
