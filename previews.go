package main

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/png"
	"os"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/HugoSmits86/nativewebp"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

var errNoPreview = errors.New("PREVIEW_UNAVAILABLE")

func webpImage(img image.Image, limit int) ([]byte, error) {
	var b bytes.Buffer
	if e := nativewebp.Encode(&b, dzs.FitImage(img, limit), &nativewebp.Options{CompressionLevel: nativewebp.BestSpeed}); e != nil {
		return nil, e
	}
	return b.Bytes(), nil
}

var genericCover = sync.OnceValue(func() []byte {
	img, e := png.Decode(bytes.NewReader(icon))
	if e != nil {
		return nil
	}
	b, _ := webpImage(img, 512)
	return b
})

func systemThumbnail(src string, size int) ([]byte, error) {
	a, err := dzs.Open(src)
	if err != nil {
		return nil, err
	}
	defer a.Close()
	img, err := dzs.ReadCover(a)
	if err != nil {
		img, err = png.Decode(bytes.NewReader(icon))
	}
	if err != nil {
		return nil, errNoPreview
	}
	var buf bytes.Buffer
	e := png.Encode(&buf, dzs.FitImage(img, size))
	return buf.Bytes(), e
}

// Only include explicitly public pages. PlanDelivery then verifies the full
// reference closure (including child scenes, data, events and media).
func previewDelivery(p *store.Plan, cover string) (*exporter.Delivery, string, error) {
	if p.Book == nil {
		return nil, "", errNoPreview
	}
	first := ""
	var pages []string
	for _, page := range p.Book.Pages {
		if !p.PublicPage(page) {
			continue
		}
		pages = append(pages, strconv.Itoa(page.Number))
		if first == "" || page.ID() == cover {
			first = page.ID()
		}
	}
	if len(pages) == 0 || cover != "" && cover != first {
		return nil, "", errNoPreview
	}
	w, h := store.Viewport(p.Doc)
	o := exporter.Options{States: "base", Pages: strings.Join(pages, ",")}
	if w >= h {
		o.Width = 1280
	} else {
		o.Height = 1280
	}
	d, e := exporter.PlanDelivery(p, ".png", o)
	if e != nil {
		return nil, "", errNoPreview
	}
	// A cover shows the first stable speaker pose. Base remains separately
	// addressable for print/export and legacy documents keep their base.
	for i, st := range d.States {
		if st.Step == 0 && st.Index < len(d.Plan.Steps) && d.Plan.Steps[st.Index].Enter {
			d.States[i].Index++
			d.States[i].Step++
		}
	}
	return d, first, nil
}

type previewRender func(context.Context, *exporter.Delivery, func(int, []byte) error) ([]any, error)

func makePreviews(ctx context.Context, p *store.Plan, c dzs.Package, cover string, render previewRender) (map[string][]byte, error) {
	return savePreviews(ctx, p, c, cover, render, nil)
}

func savePreviews(ctx context.Context, p *store.Plan, c dzs.Package, cover string, render previewRender, saved *store.Plan) (map[string][]byte, error) {
	result := map[string][]byte{}
	if b := genericCover(); len(b) > 0 {
		result[dzs.Cover] = b
	}
	if render == nil {
		return result, errNoPreview
	}
	names, e := c.ThumbnailNames(p.Doc)
	if e != nil {
		return result, e
	}
	d, first, e := previewDelivery(p, cover)
	if e != nil {
		return result, e
	}
	if saved != nil && saved.Book != nil && c.Archive != nil {
		if err := reusePreviews(ctx, d, p, saved, c, first, names, result); err != nil {
			return nil, err
		}
		if len(d.States) == 0 {
			return result, nil
		}
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second+time.Duration(len(d.States))*4*time.Second)
	defer cancel()
	_, err := render(ctx, d, func(i int, b []byte) error {
		if e := ctx.Err(); e != nil {
			return e
		}
		n := d.States[i].Page
		if n < 1 || n > len(p.Book.Pages) {
			return errNoPreview
		}
		id := p.Book.Pages[n-1].ID()
		frame, err := png.Decode(bytes.NewReader(b))
		if err != nil {
			return errNoPreview
		}
		if id == first {
			cv, e := webpImage(frame, 1280)
			if e != nil {
				return e
			}
			result[dzs.Cover] = cv
		}
		thumb, e := webpImage(frame, 384)
		if e == nil && names[id] != "" {
			result[names[id]] = thumb
		}
		return e
	})
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, err
		}
		return result, errNoPreview
	}
	return result, nil
}

func cliPreviews(ctx context.Context, p *store.Plan, c dzs.Package, native bool) (map[string][]byte, error) {
	cover := store.Str(c.Meta["x-coverSlideId"])
	if native && consoleEntry {
		return makePreviews(ctx, p, c, cover, browserExport)
	}
	if !native || runtime.GOOS == "linux" && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "" {
		return makePreviews(ctx, p, c, cover, nil)
	}
	var images map[string][]byte
	e := runWithRenderer(func() error {
		var err error
		images, err = makePreviews(ctx, p, c, cover, printer.render)
		return err
	})
	if e != nil && !errors.Is(e, context.Canceled) {
		return map[string][]byte{dzs.Cover: genericCover()}, errNoPreview
	}
	return images, e
}

func coverPreview(ctx context.Context, p *store.Plan, file dzs.Package, cover string) ([]byte, error) {
	d, id, err := previewDelivery(p, cover)
	if err != nil {
		return genericCover(), err
	}
	for _, state := range d.States {
		if state.Page <= 0 || state.Page > len(p.Book.Pages) || p.Book.Pages[state.Page-1].ID() != id {
			continue
		}
		d.States = []exporter.Still{state}
		ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		defer cancel()
		var b []byte
		_, e := printer.render(ctx, d, func(_ int, raw []byte) error {
			frame, e := png.Decode(bytes.NewReader(raw))
			if e != nil {
				return e
			}
			b, e = webpImage(frame, 1280)
			return e
		})
		return b, e
	}
	return genericCover(), errNoPreview
}
