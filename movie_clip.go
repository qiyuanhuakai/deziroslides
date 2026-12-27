package main

import (
	"context"
	"errors"
	"image"
	"os"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/video"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Only the clip selected by the recorded presenter state is decoded. It
// follows the recorded playhead, including pauses, seeks and restarts.
// The offscreen bitmap and decoder belong to the export goroutine.
type movieClip struct {
	id, path string
	reader   *video.Reader
	img      *ui.Bitmap
	last     *ui.YUVImage
}

func (m *movieClip) close() {
	if m.reader != nil {
		m.reader.Close()
	}
	if m.path != "" {
		_ = os.Remove(m.path)
	}
	*m = movieClip{}
}

func (m *movieClip) bitmap(id string) *ui.Bitmap {
	if id != "" && id == m.id {
		return m.img
	}
	return nil
}

var errMovieMedia = errors.New("MOVIE_MEDIA_UNAVAILABLE")

func (m *movieClip) seek(ctx context.Context, plan *store.Plan, state *presenter.State, nodes []*stage.Node) error {
	if state == nil || state.ClipID == "" {
		if m.reader != nil {
			m.close()
		}
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if m.id != state.ClipID {
		m.close()
		asset := store.Obj(store.Obj(store.Obj(plan.Doc["meta"])["x-assets"])[state.ClipID])
		if asset == nil || store.IsPrivate(asset) {
			return errMovieMedia
		}
		path, err := movieFile(asset)
		if err != nil {
			return errMovieMedia
		}
		m.path = path
		m.reader, err = video.NewReader(path, video.ReaderOptions{MaxWidth: 3840, MaxHeight: 2160, Software: true})
		if err != nil {
			m.close()
			return errMovieMedia
		}
		m.id = state.ClipID
	}
	at, _ := clipIn(nodes, state.ClipID).at(time.Duration(state.ClipMS*float64(time.Millisecond)), m.reader.Duration())
	pic, _, err := m.reader.Frame(at)
	if err != nil || pic == nil {
		m.close()
		return errMovieMedia
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if pic != m.last {
		if m.img == nil {
			m.img = ui.NewBitmap(image.NewRGBA(image.Rect(0, 0, 1, 1)))
		}
		m.img.UpdateYUV(pic)
		m.last = pic
	}
	return nil
}
