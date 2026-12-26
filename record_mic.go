package main

import (
	"encoding/binary"
	"errors"
	"math"
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/audiocapture"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// nil selects the system backend. The end-to-end build injects a synthetic
// recorder for both device enumeration and capture.
var microphoneBackend audiocapture.Backend

func microphoneDevices() ([]audiocapture.Device, error) {
	if microphoneBackend != nil {
		return microphoneBackend.Devices()
	}
	return audiocapture.Devices()
}

// Mic access belongs only to a private console, never an action embedded
// in a presentation. Only a user action here can request the device.
type micInput struct {
	rec          *audiocapture.Recorder
	mu           sync.Mutex
	save, failed bool
	pending      []byte
}

func (m *micInput) accept(samples []float32, _ audiocapture.FrameInfo) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.save || m.failed {
		return
	}
	if len(m.pending)+len(samples)*2 > 10*store.VoiceRate*2 {
		m.failed = true
		return
	}
	for _, v := range samples {
		n := int16(math.Round(max(-32768, min(32767, float64(v)*32768))))
		m.pending = binary.LittleEndian.AppendUint16(m.pending, uint16(n))
	}
}
func (m *micInput) recording(save bool) { m.mu.Lock(); m.save = save; m.mu.Unlock() }
func (m *micInput) drain(a *liveTake) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if a != nil && a.capture != nil && a.voice {
		if len(a.audio)+len(m.pending) > 512<<20 {
			m.failed = true
		}
		if !m.failed {
			a.audio = append(a.audio, m.pending...)
		}
	}
	m.pending = m.pending[:0]
	return m.failed
}
func (s *show) stopMic() {
	s.micRequest++
	m := s.microphone
	s.microphone = nil
	if m == nil {
		return
	}
	m.recording(false)
	m.drain(s.take)
	if m.rec != nil {
		go m.rec.Close()
	}
}
func (s *show) drainMic() {
	m := s.microphone
	if m == nil {
		return
	}
	if m.drain(s.take) || m.rec.Err() != nil {
		if s.take != nil {
			s.take.voice = false
			s.take.problem = "MIC_DISCONNECTED"
		}
		s.stopMic()
		s.surface.speaker.problem.Set(s.host.prefs.T("MIC_DISCONNECTED"))
	}
}
func (s *show) canRecord() bool {
	return s.host.show == s && s.speaker != nil && !s.rehearse && s.review == nil && !s.host.readonly && s.writableBook
}
func (s *show) startMic(device string, test bool) {
	if !s.canRecord() || s.take != nil && s.take.capture != nil {
		return
	}
	s.stopMic()
	request, window := s.micRequest, s.speaker
	c := &s.surface.speaker
	c.problem.Set("")
	c.busy.Set(true)
	go func() {
		m := &micInput{}
		r, err := audiocapture.Open(audiocapture.Options{Backend: microphoneBackend, DeviceID: device, Format: audiocapture.PresetSpeech, OnSamples: m.accept})
		if err == nil {
			err = r.Start()
		}
		m.rec = r
		mygo.RunOnMain(func() {
			if s.micRequest != request || !s.canRecord() || window != s.speaker {
				if r != nil {
					go r.Close()
				}
				return
			}
			c.busy.Set(false)
			if err != nil {
				if r != nil {
					go r.Close()
				}
				key := "MIC_UNAVAILABLE"
				if errors.Is(err, audiocapture.ErrPermissionDenied) {
					key = "MIC_DENIED"
				}
				c.problem.Set(s.host.prefs.T(key))
				return
			}
			s.microphone = m
			if !test {
				s.recordAction("start", true)
			}
			s.surface.updatePrivate()
		})
	}()
}
func (s *show) recordAction(action string, voice bool) {
	if !s.canRecord() {
		return
	}
	c := &s.surface.speaker
	c.problem.Set("")
	if s.take == nil {
		s.take = &liveTake{route: s.route, document: s.document}
	}
	a, h := s.take, s.host
	switch action {
	case "start":
		if a.capture != nil || h.pendingTake != nil || h.doc.Read().Revision != s.leader.Revision || len(s.public.Stops) == 0 {
			c.problem.Set(h.prefs.T("RECORDING_CONFLICT"))
			if a.capture == nil {
				s.stopMic()
			}
			return
		}
		if !voice {
			s.stopMic()
		} else if s.microphone == nil {
			c.problem.Set(h.prefs.T("MIC_UNAVAILABLE"))
			return
		}
		a.capture = recording.New(s.public, a.document, s.leader.Revision, a.route, a.title)
		a.capture.OneVisit = a.visit != ""
		a.ready = false
		a.voice = voice
		s.resumeCapture()
		a.start = s.now()
		if voice {
			s.microphone.recording(true)
		}
		s.logSample(s.leader.Snapshot(a.start), presenter.Input{Type: "sync"})
		c.setup.Set(false)
	case "pause":
		if a.capture == nil {
			return
		}
		if m := s.microphone; m != nil {
			m.recording(false)
			m.drain(a)
			_ = m.rec.Pause()
		}
		s.pauseCapture()
	case "resume":
		if a.capture == nil || a.paused == nil {
			return
		}
		s.resumeCapture()
		if m := s.microphone; m != nil {
			if err := m.rec.Resume(); err == nil {
				m.recording(true)
			} else {
				s.stopMic()
				a.voice = false
				a.problem = "MIC_DISCONNECTED"
			}
		}
	case "stop", "discard":
		s.stopMic()
		if action == "discard" {
			a.capture = nil
			a.audio = nil
		}
		h.finishShow()
		return
	default:
		return
	}
	s.emit()
}
