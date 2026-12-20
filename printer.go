package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"math"
	"runtime"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/image/draw"
)

// Printer only serves the immutable delivery with the corresponding opaque
// window token. No active editor state is used by print/re-render requests.
type Printer struct{ jobs sync.Map }
type printJob struct {
	doc   *exporter.Delivery
	ready chan O
}

var printer = &Printer{}

func (p *Printer) Job(id string) O {
	x, ok := p.jobs.Load(id)
	if !ok {
		return nil
	}
	d := x.(*printJob).doc
	return O{"plan": d.Plan, "options": d.Options, "width": d.Width, "height": d.Height, "states": d.States, "format": d.Format}
}
func (p *Printer) Ready(id, payload string) {
	var v O
	if err := json.Unmarshal([]byte(payload), &v); err != nil {
		return
	}
	if job, ok := p.jobs.Load(id); ok {
		select {
		case job.(*printJob).ready <- v:
		default:
		}
	}
}

func normalizedPNG(raw []byte, width, height int) ([]byte, error) {
	frame, e := png.Decode(bytes.NewReader(raw))
	if e != nil {
		return nil, e
	}
	size := frame.Bounds()
	if size.Dx() == width && size.Dy() == height {
		return raw, nil
	}
	if size.Dx() < 1 || size.Dy() < 1 {
		return nil, fmt.Errorf("EMPTY_VIEWPORT")
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(dst, dst.Bounds(), frame, size, draw.Src, nil)
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := enc.Encode(&buf, dst); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}
func (p *Printer) render(ctx context.Context, d *exporter.Delivery, write func(int, []byte) error) ([]any, error) {
	id := store.Unique("delivery")
	job := &printJob{d, make(chan O, 1)}
	p.jobs.Store(id, job)
	defer p.jobs.Delete(id)
	var win *mygo.Window
	w, h := d.Width, d.Height
	if d.Format == "pdf" {
		w, h = 1024, 600
	}
	k := math.Max(1, math.Max(100/float64(w), 100/float64(h)))
	mygo.RunOnMain(func() {
		win = mygo.NewWindow(mygo.WindowOptions{Title: "DeziroSlides", URL: "/?mode=static&id=" + id,
			Width: int(math.Ceil(float64(w) * k)), Height: int(math.Ceil(float64(h) * k)), Frameless: true, DisableFocus: true, IgnoreMouseEvents: true, Hidden: true, SkipTaskbar: true, BackgroundColor: "#ffffff"})
		if runtime.GOOS == "linux" && win != nil {
			win.SetOpacity(0)
			win.ShowInactive()
		}
	})
	if win == nil {
		return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
	}
	defer mygo.RunOnMain(func() {
		if !win.IsDestroyed() {
			win.Destroy()
		}
	})
	var warnings []any
	for i := range d.States {
		if i > 0 {
			if _, err := win.Page().EvalContext(ctx, fmt.Sprintf("window.renderStill(%d);true", i)); err != nil {
				return nil, err
			}
		}
		select {
		case event := <-job.ready:
			if e := store.Str(event["error"]); e != "" {
				return nil, fmt.Errorf("%s", e)
			}
			if int(store.Num(event["index"], -1)) != i || store.Num(event["width"], 0) <= 0 || store.Num(event["height"], 0) <= 0 {
				return nil, fmt.Errorf("EMPTY_VIEWPORT")
			}
			warnings = append(warnings, store.List(event["issues"])...)
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(90 * time.Second):
			return nil, fmt.Errorf("RENDER_TIMEOUT")
		}
		if d.Format == "pdf" {
			width, height := store.Viewport(d.Plan.Doc)
			// Width and height are CSS pixels. Keep the physical page size equal
			// on all devices, regardless of display DPI and desktop zoom.
			pdf, err := win.Page().PrintToPDF(mygo.PDFOptions{PageSize: mygo.PageSize{Width: width / 96, Height: height / 96}, Margins: &mygo.Margins{}, Background: true})
			if err != nil {
				return nil, err
			}
			if !bytes.HasPrefix(pdf, []byte("%PDF-")) {
				return nil, fmt.Errorf("EMPTY_PDF")
			}
			return warnings, write(0, pdf)
		}
		raw, err := win.CapturePage()
		if err != nil {
			return nil, err
		}
		buf, err := normalizedPNG(raw, d.Width, d.Height)
		if err != nil {
			return nil, err
		}
		if err = write(i, buf); err != nil {
			return nil, err
		}
	}
	return warnings, nil
}
