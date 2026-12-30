package presenter

import (
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Journey and the browser adapter share the same event transaction.
// Strokes have append-only points. Copy their headers before publishing a
// cursor or saving a return frame so an eraser cannot edit an old snapshot.
func clockData(s State) store.O {
	var id any
	if s.Step != nil {
		id = *s.Step
	}
	return store.O{
		"stepId": id, "positionMs": s.Position, "durationMs": s.Duration, "status": s.Status, "direction": s.Direction,
		"strokes": slices.Clone(s.Strokes), "explore": s.Explore,
		"view":   store.O{"zoom": s.View.Zoom, "center": []any{s.View.Center[0], s.View.Center[1]}},
		"clipId": s.ClipID, "clipMs": s.ClipMS, "clipPlaying": s.ClipPlaying,
	}
}

func (l *Leader) apply(in Input) bool {
	data, exit := l.journey.Run(clockData(l.State), store.O{"type": in.Type, "value": in.Value, "event": in.Event})
	l.Step = nil
	if id, ok := data["stepId"].(string); ok {
		l.Step = &id
	}
	l.Duration, l.Position = store.Num(data["durationMs"], 0), store.Num(data["positionMs"], 0)
	l.Status, l.Direction = store.Str(data["status"]), store.Str(data["direction"])
	l.ClipID, l.ClipMS = store.Str(data["clipId"]), store.Num(data["clipMs"], 0)
	l.ClipPlaying = data["clipPlaying"] == true
	l.Strokes = []Stroke{}
	if rows, ok := data["strokes"].([]Stroke); ok {
		l.Strokes = slices.Clone(rows)
	}
	l.View = normal
	view := store.Obj(data["view"])
	if pt := store.List(view["center"]); len(pt) == 2 {
		l.View = View{store.Num(view["zoom"], 1), Point{store.Num(pt[0], .5), store.Num(pt[1], .5)}}
	}
	l.Explore = store.Obj(data["explore"])
	l.index = int(store.Num(l.Explore["index"], 0))
	switch in.Type {
	case "next", "prev", "jump", "reset":
		l.Laser.Active = false
	}
	return exit
}
