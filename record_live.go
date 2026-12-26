package main

import (
	"context"
	"encoding/base64"
	"errors"
	"math"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type liveTake struct {
	ready                                bool
	title, route, document, prior, visit string
	capture                              *recording.Capture
	start                                float64
	paused                               *presenter.State
	voice                                bool
	audio                                []byte
	permission                           time.Time
	problem                              string
}
type takeDraft struct {
	recording.Take
	doc          *store.Store
	prior, visit string
	audio        []byte
	problem      string
}
type liveReplay struct {
	track     *recording.SoundTrack
	preview   []byte
	mu        sync.Mutex
	closed    bool
	asset     string
	samples   []byte
	release   func()
	replay    *recording.Replay
	cursor    recording.Cursor
	book      *store.Book
	voice     bool
	begun     bool
	origin    float64
	paused    bool
	pauseTime float64
	current   int
	finished  bool
}

func (s *show) recordingStatus() O {
	if s.take == nil {
		return O{"phase": "idle"}
	}
	a := s.take
	phase := "idle"
	if a.ready {
		phase = "ready"
	}
	if a.capture != nil {
		phase = "recording"
		if a.paused != nil {
			phase = "paused"
		}
	}
	ms := 0.
	if a.capture != nil {
		ms = math.Max(0, s.now()-a.start)
	}
	return O{"phase": phase, "elapsedMs": ms, "voice": a.voice, "issue": a.problem, "retake": a.visit != "", "frozen": s.frozen != nil}
}
func (s *show) logSample(st presenter.State, in presenter.Input) {
	a := s.take
	if a == nil || a.capture == nil || a.paused != nil || s.frozen != nil {
		return
	}
	a.capture.Sample(math.Max(0, st.Sent-a.start), st, in)
}
func (s *show) pauseCapture() {
	if s.take == nil || s.take.paused != nil {
		return
	}
	state := s.leader.Snapshot(s.now())
	s.logSample(state, presenter.Input{})
	if state.Status == "playing" {
		state.Status = "paused"
	}
	state.Timer.Running = false
	state.ClipPlaying = false
	s.take.paused = &state
}
func (s *show) resumeCapture() {
	if s.take == nil || s.take.paused == nil {
		return
	}
	s.start = time.Now().Add(-time.Duration(s.take.paused.Sent * 1e6))
	s.take.paused = nil
}
func (h *host) draftCapture(s *show) bool {
	a := s.take
	if a == nil || a.capture == nil {
		return false
	}
	state := s.snapshot()
	take := a.capture.End(math.Max(0, state.Sent-a.start))
	if len(take.Visits) == 0 {
		return false
	}
	if n := len(a.audio); n > 0 {
		// Keep a delivered final audio block intact. An audio device can finish
		// a few milliseconds later than the final navigation event.
		if tail := float64(n)*500/store.VoiceRate - take.Duration(); tail > 0 {
			take.Visits[len(take.Visits)-1].Duration += tail
		}
	}
	h.pendingTake = &takeDraft{Take: take, doc: h.doc, prior: a.prior, visit: a.visit, audio: a.audio, problem: a.problem}
	a.capture = nil
	a.audio = nil
	return true
}
func (s *show) permitMic(req mygo.PermissionRequest) bool {
	if s.speaker == nil {
		return false
	}
	page, err := url.Parse(s.speaker.Page().URL())
	request, other := url.Parse(req.Origin)
	return err == nil && other == nil && page.Scheme == request.Scheme && page.Host != "" && page.Host == request.Host && s.take != nil && time.Now().Before(s.take.permission) && len(req.Permissions) == 1 && req.Permissions[0] == mygo.PermissionMicrophone
}

// Controls and raw sound are accepted only from the private console for this
// native session. CLI, MCP, exported HTML and audience pages have no such API.
func (b *Bridge) RecordingControl(ctx context.Context, session, action string, voice bool) (O, error) {
	w := mygo.CallerWindow(ctx)
	var result O
	var err error
	mygo.RunOnMain(func() {
		h := b.h
		s := h.show
		if s == nil || w == nil || s.speaker != w || s.leader.Session != session || s.rehearse || s.review != nil || h.readonly || !s.writableBook {
			err = errors.New("RECORDING_UNAVAILABLE")
			return
		}
		if action == "status" {
			result = s.recordingStatus()
			return
		}
		if s.take == nil {
			s.take = &liveTake{route: s.route, document: s.document}
		}
		a := s.take
		if s.frozen != nil && action != "stop" && action != "discard" {
			err = errors.New("RECORDING_UNAVAILABLE")
			return
		}
		switch action {
		case "arm":
			if a.capture != nil {
				err = errors.New("RECORDING_UNAVAILABLE")
				return
			}
			a.permission = time.Now().Add(15 * time.Second)
		case "disarm":
			a.permission = time.Time{}
		case "start":
			if a.capture != nil || h.pendingTake != nil || h.doc.Read().Revision != s.leader.Revision || len(s.public.Stops) == 0 {
				err = errors.New("RECORDING_CONFLICT")
				return
			}
			a.capture = recording.New(s.public, a.document, s.leader.Revision, a.route, a.title)
			a.capture.OneVisit = a.visit != ""
			a.ready = false
			a.voice = voice
			a.permission = time.Time{}
			s.resumeCapture()
			a.start = s.now()
			s.logSample(s.leader.Snapshot(a.start), presenter.Input{Type: "sync"})
			s.emit()
		case "pause":
			if a.capture != nil {
				s.pauseCapture()
				s.emit()
			}
		case "resume":
			if a.capture != nil {
				s.resumeCapture()
				s.emit()
			}
		case "voiceLost":
			a.voice = false
			a.problem = "MIC_DISCONNECTED"
		case "stop", "discard":
			if action == "discard" {
				a.capture = nil
				a.audio = nil
			}
			result = O{"phase": "ended"}
			h.finishShow()
			return
		default:
			err = errors.New("INVALID_ARGUMENT")
			return
		}
		result = s.recordingStatus()
	})
	return result, err
}

func (b *Bridge) VoiceChunk(ctx context.Context, session string, start int, encoded string) error {
	if start < 0 || start > store.VoiceRate*86400 || len(encoded) > 65536 {
		return errors.New("INVALID_RECORDING")
	}
	raw, e := base64.StdEncoding.DecodeString(encoded)
	if e != nil || len(raw)%2 != 0 {
		return errors.New("INVALID_RECORDING")
	}
	w := mygo.CallerWindow(ctx)
	mygo.RunOnMain(func() {
		s := b.h.show
		if s == nil || s.leader.Session != session || s.speaker != w || w == nil || s.take == nil || s.take.capture == nil || !s.take.voice {
			e = errors.New("RECORDING_UNAVAILABLE")
			return
		}
		a := s.take
		if start > store.VoiceSamples(s.now()-a.start+2000) || start*2+len(raw) > 512<<20 {
			e = errors.New("VOICE_LENGTH")
			return
		}
		at := start * 2
		if at < len(a.audio) {
			e = errors.New("VOICE_ORDER")
			return
		}
		if at > len(a.audio) {
			a.audio = append(a.audio, make([]byte, at-len(a.audio))...)
		}
		a.audio = append(a.audio, raw...)
	})
	return e
}

func (s *show) playbackSnapshot() presenter.State {
	r := s.review
	now := s.now()
	if !r.begun {
		r.origin = now
	}
	ms := now - r.origin
	if r.paused {
		ms = r.pauseTime
	}
	r.finished = ms >= r.replay.Duration
	frame := r.replay.Frame(&r.cursor, min(ms, r.replay.Duration))
	state := frame.State
	s.leader.Sequence++
	state.Sent = now
	state.Sequence = s.leader.Sequence
	state.Session = s.leader.Session
	state.Revision = s.leader.Revision
	state.Timer = presenter.Timer{Value: min(ms, r.replay.Duration), Mode: "up", Running: !r.paused && !r.finished && r.begun}
	if r.paused || r.finished || !r.begun {
		if state.Status == "playing" {
			state.Status = "paused"
		}
		state.ClipPlaying = false
	}
	if state.Strokes == nil {
		state.Strokes = []presenter.Stroke{}
	}
	r.current = r.replay.Index(ms)
	return state
}
func (s *show) replayInput(in presenter.Input) {
	r := s.review
	now := s.now()
	ms := now - r.origin
	if r.paused {
		ms = r.pauseTime
	}
	switch in.Type {
	case "hold", "pause", "event", "timer":
		if in.Type == "event" && in.Event["type"] != "pause" && in.Event["type"] != "resume" && in.Event["type"] != "hold" && in.Event["type"] != "togglePause" {
			return
		}
		if r.finished {
			ms = 0
			r.paused = false
		} else {
			r.paused = !r.paused
		}
	case "jump":
		for i, seg := range r.replay.Segments {
			if seg.Poses[0].Index == int(in.Value) {
				ms = r.replay.Starts[i]
				break
			}
		}
	case "prev":
		ms = r.replay.Starts[max(0, r.current-1)]
	case "next":
		ms = r.replay.Starts[min(len(r.replay.Starts)-1, r.current+1)]
	}
	r.origin = now - ms
	r.pauseTime = ms
	s.emit()
}

func (r *liveReplay) closeSound() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	if r.release != nil {
		r.release()
		r.release = nil
	}
	r.samples = nil
}
func (r *liveReplay) sound(at int) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if !r.voice || r.closed || at < 0 || float64(at)*1000 >= r.replay.Duration {
		return "", errors.New("RECORDING_UNAVAILABLE")
	}
	first := store.VoiceRate * at
	total := store.VoiceSamples(r.replay.Duration)
	if r.track != nil {
		total = r.track.Samples
	}
	last := min(first+store.VoiceRate, total)
	pcm := make([]byte, max(0, last-first)*2)
	if len(r.preview) > 0 {
		if first*2 < len(r.preview) {
			copy(pcm, r.preview[first*2:])
		}
	} else {
		if r.track == nil {
			return "", errors.New("NO_NARRATION")
		}
		index, _ := slices.BinarySearch(r.track.Starts, first)
		for i := max(0, index-1); i < len(r.replay.Segments); i++ {
			base := r.track.Starts[i]
			if base >= last {
				break
			}
			v := r.replay.Segments[i].Visit
			end := total
			if i+1 < len(r.track.Starts) {
				end = r.track.Starts[i+1]
			}
			if v.Audio == "" || end <= first {
				continue
			}
			if r.asset != v.Audio {
				if r.release != nil {
					r.release()
					r.release = nil
					r.asset = ""
					r.samples = nil
				}
				data, release, e := recording.VoiceData(r.book, v.Audio)
				if e != nil {
					return "", e
				}
				r.samples, r.release, r.asset = data, release, v.Audio
			}
			offset := max(first, base)
			limit := min(last, end, base+len(r.samples)/2)
			if offset < limit {
				copy(pcm[(offset-first)*2:], r.samples[(offset-base)*2:(limit-base)*2])
			}
		}
	}
	return base64.StdEncoding.EncodeToString(pcm), nil
}

// Narration is streamed one second at a time, only to the playback
// surface, for a session in which the author opted into sound.
func (b *Bridge) ReplaySound(ctx context.Context, session string, second int) (string, error) {
	var replay *liveReplay
	caller := mygo.CallerPage(ctx)
	mygo.RunOnMain(func() {
		s := b.h.show
		if s != nil && s.review != nil && caller != nil && s.audiencePage() == caller && s.leader.Session == session && s.review.voice {
			replay = s.review
		}
	})
	if replay == nil {
		return "", errors.New("RECORDING_UNAVAILABLE")
	}
	return replay.sound(second)
}
