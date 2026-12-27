package main

import (
	"encoding/binary"
	"errors"
	"image"
	"io"
	"math"
	"os"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// The audio player pulls at most one second of decoded private narration
// at a time, not a second copy of the entire recording in the player.
type voiceDecoder struct {
	replay *liveReplay
	frame  int64
	bytes  []byte
}

func (v *voiceDecoder) SampleRate() int { return store.VoiceRate }
func (v *voiceDecoder) Channels() int   { return 1 }
func (v *voiceDecoder) Len() int64 {
	if v.replay.track != nil {
		return int64(v.replay.track.Samples)
	}
	return int64(store.VoiceSamples(v.replay.replay.Duration))
}
func (v *voiceDecoder) SetPosition(frame int64) error {
	v.frame = min(max(0, frame), v.Len())
	v.bytes = nil
	return nil
}
func (v *voiceDecoder) Read(out []float32) (int, error) {
	for i := range out {
		if v.frame >= v.Len() {
			return i, io.EOF
		}
		if len(v.bytes) < 2 {
			block, err := v.replay.sound(int(v.frame / store.VoiceRate))
			if err != nil {
				return i, err
			}
			offset := int(v.frame%store.VoiceRate) * 2
			if len(block) < offset+2 {
				return i, io.EOF
			}
			v.bytes = block[offset:]
		}
		out[i] = float32(int16(binary.LittleEndian.Uint16(v.bytes))) / 32768
		v.frame++
		v.bytes = v.bytes[2:]
	}
	return len(out), nil
}

type nativeMedia struct {
	id            string
	img           *ui.Bitmap
	duration      time.Duration
	stop          chan struct{}
	seek          chan time.Duration
	last          time.Duration
	voice, track  *audio.Player
	silentPreview bool
}

func (m *nativeMedia) bitmap(id string) *ui.Bitmap {
	if m.id == id {
		return m.img
	}
	return nil
}
func (m *nativeMedia) closeMovie() {
	if m.stop != nil {
		close(m.stop)
		m.stop = nil
	}
	if m.track != nil {
		m.track.Close()
		m.track = nil
	}
	m.id = ""
	m.img = nil
	m.duration = 0
	m.last = -time.Second
}
func (m *nativeMedia) close() {
	m.closeMovie()
	if m.voice != nil {
		m.voice.Close()
		m.voice = nil
	}
}
func syncSound(p *audio.Player, at time.Duration, play bool) {
	if p == nil {
		return
	}
	if !play && p.Playing() {
		p.Pause()
	}
	if math.Abs((p.Position() - at).Seconds()) > .18 {
		p.Seek(at)
	}
	if play && !p.Playing() && (p.Duration() <= 0 || at < p.Duration()) && p.Err() == nil {
		p.Play()
	}
}
func (m *nativeMedia) update(a *audienceSurface) {
	st := a.ink
	if r := a.show.review; r != nil && r.voice {
		if m.voice == nil {
			m.voice = audio.NewPlayer(&voiceDecoder{replay: r})
		}
		syncSound(m.voice, time.Duration(st.Timer.Value*1e6), st.Timer.Running)
	}
	if st.ClipID != m.id {
		m.closeMovie()
		if st.ClipID == "" {
			return
		}
		asset := store.Obj(store.Obj(store.Obj(a.show.public.Doc["meta"])["x-assets"])[st.ClipID])
		m.id = st.ClipID
		m.stop = make(chan struct{})
		m.seek = make(chan time.Duration, 1)
		go m.play(a, asset, m.stop, m.seek)
	}
	if m.id == "" {
		return
	}
	opts := readClip(nil)
	if a.current != nil {
		opts = clipIn(a.current.Nodes, m.id)
	}
	at, end := opts.at(time.Duration(st.ClipMS*1e6), m.duration)
	if end && a.show.review == nil && st.ClipPlaying {
		a.show.leader.ClipPlaying = false
		a.show.leader.ClipMS = 0
	}
	m.request(at, st.ClipPlaying && !end, opts.volume())
}

// The platform decoders take a file name. Materialize only a vetted MP4
// in a private temporary file, and delete it on close or decode failure.
func movieFile(asset O) (string, error) {
	if asset["mediaType"] != "video/mp4" {
		return "", errors.New("INVALID_ASSET")
	}
	raw, release, err := store.RenderBytes(asset)
	if err != nil {
		return "", err
	}
	defer release()
	f, err := os.CreateTemp("", "dzs-clip-*.mp4")
	if err != nil {
		return "", err
	}
	_, err = f.Write(raw)
	if e := f.Close(); err == nil {
		err = e
	}
	if err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}
func (m *nativeMedia) play(a *audienceSurface, asset O, stop chan struct{}, seek <-chan time.Duration) {
	m.decode(asset, stop, seek, func(fn func()) { mygo.RunOnMain(fn) }, func() bool { return a.show.host.show == a.show }, a.repaint, func() {
		a.warning.Set(a.prefs.T("movieReadError"))
		a.show.leader.ClipPlaying = false
	})
}

// Both clients decode on demand. Wait for the UI to consume the frame
// before advancing the decoder. A slow UI accumulates only one seek.
func (m *nativeMedia) decode(asset O, stop chan struct{}, seek <-chan time.Duration, post func(func()), owner func() bool, repaint, report func()) {
	active := func() bool { return m.stop == stop && owner() }
	failed := func() {
		post(func() {
			if active() {
				report()
			}
		})
	}
	path, err := movieFile(asset)
	if err != nil {
		failed()
		return
	}
	defer os.Remove(path)
	bounds := video.ReaderOptions{MaxWidth: 3840, MaxHeight: 2160}
	if m.silentPreview {
		bounds.MaxWidth, bounds.MaxHeight = 1920, 1080
	}
	reader, err := video.NewReader(path, bounds)
	if err != nil {
		failed()
		return
	}
	defer reader.Close()
	var sound *audio.Player
	if !m.silentPreview {
		if f, e := os.Open(path); e == nil {
			sound, e = audio.OpenStream(f)
			if e != nil {
				_ = f.Close()
			}
		}
	}
	duration := reader.Duration()
	post(func() {
		if !active() {
			if sound != nil {
				sound.Close()
			}
			return
		}
		m.track = sound
		m.duration = duration
		repaint()
	})
	var last *ui.YUVImage
	for {
		select {
		case <-stop:
			return
		case at := <-seek:
			pic, _, e := reader.Frame(at)
			if e != nil || pic == nil {
				failed()
				return
			}
			if last == pic && !m.silentPreview {
				continue
			}
			last = pic
			painted := make(chan struct{})
			post(func() {
				defer close(painted)
				if !active() || m.silentPreview && m.last != at {
					return
				}
				if m.img == nil {
					m.img = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
				}
				m.img.UpdateYUV(pic)
				repaint()
			})
			select {
			case <-stop:
				return
			case <-painted:
			}
		}
	}
}
