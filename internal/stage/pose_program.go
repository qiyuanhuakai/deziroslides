package stage

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/pose"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const minPoseTracks = pose.MinTracks

func preparePoseStep(step *store.Step) bool { return pose.PrepareStep(step) }
func poseEase(e string, r float64) float64  { return pose.Ease(e, r) }
func compatibleScene(scene string, index int, opts store.O) bool {
	return pose.CompatibleScene(scene, index, opts)
}

type poseProgram struct {
	*pose.Program
	identity *streamRevision
	items    []nativePose
}
type nativePose struct {
	base     Node
	previous *pose.Node
	native   *Node
}

func (q *poseProgram) compatibleAt(index int, opts store.O) bool { return q.CompatibleAt(index, opts) }
func bindNative(p *pose.Program, author bool) *poseProgram {
	if p == nil {
		return nil
	}
	q := &poseProgram{Program: p, identity: new(streamRevision), items: make([]nativePose, p.Len())}
	for i := range q.items {
		src := p.Base(i)
		n := &q.items[i].base
		*n = Node{ID: src.ID, Source: src.Source, Type: src.Type, Kind: src.Kind, Shape: src.Shape, Text: src.Text, Master: src.Master, Name: src.Name, Role: src.Role, Alt: src.Alt, AutoFit: src.AutoFit, TimeFields: src.TimeFields, Parents: src.Parents}
		n.bindContent(src.Input)
		if !author && src.StableFace {
			n.bindFace()
		}
	}
	return q
}

func freezePaint() pose.Freeze {
	catalog := motionCatalog{paths: map[string]*motionPoints{}, geometry: map[uint64][][]ui.Point{}}
	return catalog.freeze
}

func (l *playbackPlan) program(index int) *poseProgram {
	if l.attempted != index {
		l.poses = bindNative(pose.Bind(l.source, index, l.author, freezePaint()), l.author)
		l.attempted = index
	}
	return l.poses
}
func compilePose(p *store.Plan, state store.State, pos, start, end, elapsed int) *poseProgram {
	return bindNative(pose.Compile(p, state, pos, start, end, elapsed, freezePaint()), false)
}
