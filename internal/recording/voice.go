package recording

import (
	"bytes"
	"context"
	"io"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Split mono samples on the same clock as the event stream. Timestamps are
// absolute within the take to avoid a rounding error on each page change.
func (t *Take) Attach(pcm []byte) ([]O, error) {
	media := []O{}
	if len(pcm) == 0 {
		return media, nil
	}
	if len(pcm)%2 != 0 || len(pcm)/2 > store.VoiceSamples(t.Duration()) {
		return nil, problem("VOICE_LENGTH", t.ID)
	}
	offset := 0.
	for i := range t.Visits {
		visit := &t.Visits[i]
		a := store.VoiceSamples(offset) * 2
		offset += visit.Duration
		b := store.VoiceSamples(offset) * 2
		if a >= len(pcm) || a >= b {
			continue
		}
		// A disconnected microphone leaves a silent tail. Preserve the page clock.
		clip := pcm[a:min(b, len(pcm))]
		asset, e := store.VoiceAsset(clip)
		if e != nil {
			return nil, e
		}
		visit.Audio = store.Str(asset["id"])
		media = append(media, asset)
	}
	return media, nil
}
func VoiceData(book *store.Book, id string) ([]byte, func(), error) {
	if book == nil {
		return nil, nil, problem("RECORDING_MEDIA_MISSING", id)
	}
	asset := book.Get("assets", id)
	if asset == nil || !store.RecordingMedia(asset) || !store.IsPrivate(asset) {
		return nil, nil, problem("RECORDING_MEDIA_MISSING", id)
	}
	data, release, e := dzs.AssetBytes(asset)
	if e != nil {
		return nil, nil, problem("RECORDING_MEDIA_MISSING", id)
	}
	if len(data) <= 44 || len(data)%2 != 0 || !bytes.Equal(data[:44], store.VoiceHeader((len(data)-44)/2)) {
		release()
		return nil, nil, problem("CORRUPT_ASSET", id)
	}
	return data[44:], release, nil
}

// A selected range may begin between sample boundaries. One stored clip
// can then be one sample longer than round(end-start). Compute the new
// boundaries once, retain every sample, and leave gaps after a disconnect.
type SoundTrack struct {
	Starts  []int
	Samples int
}

func (r *Replay) Track(book *store.Book) (*SoundTrack, error) {
	result := &SoundTrack{Starts: make([]int, len(r.Segments))}
	end := 0
	has := false
	for i, seg := range r.Segments {
		v := seg.Visit
		start := max(end, store.VoiceSamples(r.Starts[i]))
		result.Starts[i] = start
		if v.Audio == "" {
			continue
		}
		data, release, e := VoiceData(book, v.Audio)
		if e != nil {
			return nil, e
		}
		n := len(data) / 2
		release()
		if n > store.VoiceSamples(v.Duration)+1 {
			return nil, problem("VOICE_LENGTH", v.ID)
		}
		end = start + n
		has = true
	}
	if !has {
		return nil, problem("NO_NARRATION")
	}
	result.Samples = max(end, store.VoiceSamples(r.Duration))
	if result.Samples > 0x7ffffff0-4 || result.Samples-store.VoiceSamples(r.Duration) > store.VoiceRate/100 {
		return nil, problem("VOICE_LENGTH")
	}
	return result, nil
}

func (r *Replay) CheckVoice(book *store.Book) error {
	_, e := r.Track(book)
	return e
}

func (r *Replay) WriteWAV(ctx context.Context, book *store.Book, out io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	track, err := r.Track(book)
	if err != nil {
		return err
	}
	if n, e := out.Write(store.VoiceHeader(track.Samples)); e != nil {
		return e
	} else if n != 44 {
		return io.ErrShortWrite
	}
	written := 0
	gap := make([]byte, 8192)
	silence := func(until int) error {
		for written < until {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			n, e := out.Write(gap[:min(until-written, len(gap))])
			if e != nil {
				return e
			}
			if n <= 0 {
				return io.ErrShortWrite
			}
			written += n
		}
		return nil
	}
	for i, seg := range r.Segments {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if key := seg.Visit.Audio; key != "" {
			if e := silence(track.Starts[i] * 2); e != nil {
				return e
			}
			data, release, e := VoiceData(book, key)
			if e != nil {
				return e
			}
			n, e := out.Write(data)
			release()
			if e != nil {
				return e
			}
			if n != len(data) {
				return io.ErrShortWrite
			}
			written += n
		}
	}
	return silence(track.Samples * 2)
}
