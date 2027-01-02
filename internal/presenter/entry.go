package presenter

import (
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// RestoreEntry begins a retake from a rebased visit, including the local
// exploration stack. Keep this live session's clock and input identity.
func (l *Leader) RestoreEntry(index int, entry State) bool {
	if index < 0 || index > len(l.Plan.Steps) || l.journey != nil && entry.Explore == nil {
		return false
	}
	entry.Session = l.Session
	entry.Revision = l.Revision
	entry.Sequence = l.Sequence
	entry.Sent = l.Sent
	entry.Timer = l.Timer
	if entry.Explore != nil {
		entry.Explore = store.Copy(entry.Explore)
	}
	entry.Strokes = slices.Clone(entry.Strokes)
	if entry.Strokes == nil {
		entry.Strokes = []Stroke{}
	}
	entry.Tool = "pointer"
	l.index = index
	l.State = entry
	l.published = false
	l.syncTiming()
	return true
}
