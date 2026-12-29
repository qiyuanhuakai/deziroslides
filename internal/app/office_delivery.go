package app

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"

	"github.com/chromedp/cdproto/cdp"
	"github.com/chromedp/cdproto/emulation"
	"github.com/chromedp/chromedp"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type officeSource struct {
	page   *exporter.OfficePage
	layer  exporter.OfficeLayer
	full   func() ([]byte, error)
	issues []any
}
type sheetReader func(int) (officeSource, error)

// Keep physical slide and font sizes independent of the raster scale.
func officeExtent(d *exporter.Delivery) (int, int) {
	w, h := store.Viewport(d.Plan.Doc)
	k := math.Min(float64(d.Width)/w, float64(d.Height)/h)
	return int(math.Round(float64(d.Width) / k)), int(math.Round(float64(d.Height) / k))
}
func writeEditable(ctx context.Context, d *exporter.Delivery, w io.Writer) ([]any, error) {
	read, release, err := officeReader(ctx, d)
	if err != nil {
		return nil, err
	}
	defer release()
	width, height := officeExtent(d)
	ppt, err := exporter.NewPowerPoint(w, width, height)
	if err != nil {
		return nil, err
	}
	issues := []any{}
	for i, stop := range d.States {
		progressDelivery(ctx, "exporting", i, len(d.States))
		if err = ctx.Err(); err != nil {
			return nil, err
		}
		source, e := read(i)
		if e != nil {
			return nil, fmt.Errorf("PPTX_PAGE %d (%d.%d): %w", i+1, stop.Page, stop.Step, e)
		}
		sheet := source.page
		if sheet == nil {
			return nil, fmt.Errorf("PPTX_INVALID_PAGE %d", i+1)
		}
		issues = append(issues, source.issues...)
		if sheet.Fallback == "" {
			if e = d.ResolvePage(i, sheet, source.layer); e != nil {
				if ctx.Err() != nil {
					return nil, ctx.Err()
				}
				sheet.Fallback = "PPTX_ISOLATION_FAILED"
			}
		}
		if sheet.Fallback != "" {
			raw, e := source.full()
			if e != nil || len(raw) == 0 {
				return nil, fmt.Errorf("PPTX_PAGE_FAILED %d", i+1)
			}
			covers := []string{}
			for _, obj := range sheet.Objects {
				covers = append(covers, obj.Node.ID)
			}
			if sheet.SourceCount == 0 {
				sheet.SourceCount = len(covers)
			}
			sheet.Width, sheet.Height = float64(width), float64(height)
			sheet.Version = exporter.OfficeVersion
			sheet.Objects = []*exporter.OfficeObject{{Node: stage.Node{ID: "page", Kind: "page", Alpha: 1}, Key: fmt.Sprint("page/", i+1), Name: fmt.Sprint("Slide ", i+1), Visual: raw, MapKind: "raster", Box: [4]float64{0, 0, sheet.Width, sheet.Height}, Scale: 1, MediaType: "image/png", Reason: sheet.Fallback, Covers: covers}}
		}
		if d.Options.PPTXVideo {
			if reason := embedClip(ctx, d, i, sheet, w == io.Discard); reason != "" {
				sheet.Warnings = append(sheet.Warnings, reason)
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
		}
		if err = ppt.AppendObjects(d, i, sheet); err != nil {
			return nil, fmt.Errorf("PPTX_PAGE %d: %w", i+1, err)
		}
	}
	if err = ctx.Err(); err != nil {
		return nil, err
	}
	return issues, ppt.Close()
}
func officeReader(ctx context.Context, d *exporter.Delivery) (sheetReader, func(), error) {
	d.Fallback = []any{}
	if d.Options.Target != "web" && d.Options.Target != "html" {
		selection, renderer, err := stage.Offscreen(d.Plan)
		if err != nil {
			return nil, nil, err
		}
		for _, reason := range selection.Reasons {
			d.Fallback = append(d.Fallback, reason)
		}
		if renderer != nil {
			if reader, reason := nativeSheets(ctx, d, renderer); reader != nil {
				d.Renderer = "mygo.offscreen"
				return reader, func() {}, nil
			} else {
				d.Fallback = append(d.Fallback, reason)
			}
		}
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		return nil, nil, fmt.Errorf("PPTX_RENDER_FAILED: %v", d.Fallback)
	}
	d.Renderer = "chromium.headless"
	return browserSheets(ctx, d)
}
func nativeSheets(ctx context.Context, d *exporter.Delivery, r *stage.Renderer) (sheetReader, *stage.Reason) {
	e, err := stage.NewEvaluator(d.Plan)
	if err != nil {
		return nil, &stage.Reason{Code: "stageRuntime"}
	}
	// Probe every stop before opening the writer, retaining no bitmap or scene.
	for _, s := range d.States {
		if ctx.Err() != nil {
			break
		}
		f, err := e.Sample(s.Index, stopTime(d, s), frameOptions(d, s))
		if err != nil {
			return nil, &stage.Reason{Code: "stageRuntime", Scene: s.Scene}
		}
		if reason := r.Check(f); reason != nil {
			return nil, reason
		}
	}
	return func(i int) (officeSource, error) {
		s := d.States[i]
		frame, err := e.Sample(s.Index, stopTime(d, s), frameOptions(d, s))
		if err != nil {
			return officeSource{}, err
		}
		sheet := exporter.NativeOffice(frame, r, d.Options.PPTXText == "layout")
		k, x, y := letterbox(d, sheet)
		_, issues := r.Measure(frame, 0, false)
		return officeSource{page: sheet, issues: issues, layer: func(o *exporter.OfficeObject) ([]byte, [4]float64, error) {
			if ctx.Err() != nil {
				return nil, [4]float64{}, ctx.Err()
			}
			return officeObjectLayer(r, o, d, k, x, y)
		}, full: func() ([]byte, error) {
			return encodePNG(r.Render(&stage.Delta{Frame: *frame}, d.Width, d.Height))
		}}, nil
	}, nil
}

// Child shapes retain their own local transform. Connector control points
// are already projected onto the parent and require only stroke scaling.
func officeObjectLayer(r *stage.Renderer, o *exporter.OfficeObject, d *exporter.Delivery, k, x, y float64) ([]byte, [4]float64, error) {
	m, dx, dy := k, x, y
	n := o.Node
	if o.Clip != nil {
		m *= float64(o.Pose[2])
		dx += float64(o.Pose[0]) * k
		dy += float64(o.Pose[1]) * k
		if n.Kind == "edge" {
			if n.Route != nil {
				q := make([][2]float32, len(n.Route))
				for j, a := range n.Route {
					q[j] = [2]float32{(a[0] - o.Pose[0]) / o.Pose[2], (a[1] - o.Pose[1]) / o.Pose[2]}
				}
				n.Route = q
			}
			for j := 0; j < 6; j += 2 {
				n.Path[j] = (n.Path[j] - o.Pose[0]) / o.Pose[2]
				n.Path[j+1] = (n.Path[j+1] - o.Pose[1]) / o.Pose[2]
			}
		}
	}
	if o.Composite != nil {
		layer := r.RenderComposite(o.Composite, d.Width, d.Height, float32(m), float32(dx), float32(dy))
		if n.Alpha < 1 {
			for j, v := range layer.Pix {
				layer.Pix[j] = byte(float32(v)*n.Alpha + .5)
			}
		}
		data, box, err := officeCrop(layer, o, k, x, y)
		if err == errEmptyOfficeLayer {
			return nil, [4]float64{}, nil
		}
		return data, box, err
	}
	layer := r.RenderLayer(&n, d.Width, d.Height, float32(m), float32(dx), float32(dy))
	return officeCrop(layer, o, k, x, y)
}

func officeCrop(img image.Image, o *exporter.OfficeObject, k, x, y float64) ([]byte, [4]float64, error) {
	if o.Clip == nil {
		return cropAlpha(img, k, x, y)
	}
	l, t, r, b := o.LayerBounds(k, x, y)
	if r <= l || b <= t {
		return nil, [4]float64{}, nil
	}
	region := image.Rect(l, t, r, b).Intersect(img.Bounds())
	raw, box, err := cropAlpha(img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(region), k, x, y)
	if err == errEmptyOfficeLayer {
		return nil, [4]float64{}, nil
	}
	return raw, box, err
}

var errEmptyOfficeLayer = fmt.Errorf("PPTX_EMPTY_LAYER")

func letterbox(d *exporter.Delivery, s *exporter.OfficePage) (k, x, y float64) {
	w, h := float64(d.Width), float64(d.Height)
	k = math.Min(w/s.Width, h/s.Height)
	return k, (w - s.Width*k) / 2, (h - s.Height*k) / 2
}
func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestSpeed}
	err := enc.Encode(&buf, img)
	return buf.Bytes(), err
}
func cropAlpha(img image.Image, k, x, y float64) ([]byte, [4]float64, error) {
	b := img.Bounds()
	l, t, r, bt := b.Max.X, b.Max.Y, b.Min.X, b.Min.Y
	var data []byte
	var stride int
	switch m := img.(type) {
	case *image.RGBA:
		data, stride = m.Pix, m.Stride
	case *image.NRGBA:
		data, stride = m.Pix, m.Stride
	default:
		return nil, [4]float64{}, fmt.Errorf("PPTX_ALPHA_UNAVAILABLE")
	}
	for j := b.Min.Y; j < b.Max.Y; j++ {
		start := (j - b.Min.Y) * stride
		line := data[start : start+b.Dx()*4]
		for a := 3; a < len(line); a += 4 {
			if line[a] == 0 {
				continue
			}
			pos := a/4 + b.Min.X
			l = min(l, pos)
			r = max(r, pos+1)
			t = min(t, j)
			bt = max(bt, j+1)
		}
	}
	if r <= l || bt <= t {
		return nil, [4]float64{}, errEmptyOfficeLayer
	}
	crop := image.Rect(l, t, r, bt).Inset(-1).Intersect(b)
	raw, err := encodePNG(img.(interface {
		SubImage(image.Rectangle) image.Image
	}).SubImage(crop))
	return raw, [4]float64{(float64(crop.Min.X) - x) / k, (float64(crop.Min.Y) - y) / k, float64(crop.Dx()) / k, float64(crop.Dy()) / k}, err
}

// CDP omits an exact zero in its optional alpha field. A positive alpha below
// half a byte rounds to transparent on the 8-bit screenshot surface.
func transparentBrowser(browser context.Context) error {
	_, err := chromedp.Call(browser, emulation.SetDefaultBackgroundColorOverride, emulation.SetDefaultBackgroundColorOverrideParams{Color: &cdp.RGBA{A: 0.00001}})
	return err
}
func browserSheets(ctx context.Context, d *exporter.Delivery) (sheetReader, func(), error) {
	start, err := browserCall("dzsHeadless", O{"plan": d.Plan, "width": d.Width, "height": d.Height, "states": d.States, "format": d.Format, "options": d.Options})
	if err != nil {
		return nil, nil, err
	}
	browser, release, err := openBrowser(ctx, d.Width, d.Height)
	if err != nil {
		return nil, nil, err
	}
	if err = transparentBrowser(browser); err != nil {
		release()
		return nil, nil, err
	}
	isolate := func(id string) error {
		expr, e := browserCall("dzsIsolate", id)
		if e != nil {
			return e
		}
		ok, e := chromedp.Run(browser, chromedp.Evaluate[bool](expr, chromedp.EvalAwaitPromise))
		if e != nil || !ok {
			return fmt.Errorf("PPTX_ISOLATION_FAILED")
		}
		return nil
	}
	return func(i int) (officeSource, error) {
		expr := start
		start = ""
		if i > 0 {
			expr = fmt.Sprintf("window.dzsFrame(%d)", i)
		}
		result, err := chromedp.Run(browser, chromedp.Evaluate[struct {
			Index  int                  `json:"index"`
			Page   *exporter.OfficePage `json:"office"`
			Issues []any                `json:"issues"`
		}](expr, chromedp.EvalAwaitPromise))
		if err != nil || result.Index != i || result.Page == nil {
			return officeSource{}, fmt.Errorf("RENDER_FAILED: %v", err)
		}
		k, x, y := letterbox(d, result.Page)
		return officeSource{page: result.Page, issues: result.Issues, layer: func(o *exporter.OfficeObject) ([]byte, [4]float64, error) {
			if o.Decoration {
				return officeObjectLayer(stage.NewRenderer(), o, d, k, x, y)
			}
			if err := isolate(o.Node.ID); err != nil {
				return nil, [4]float64{}, err
			}
			shot, err := chromedp.Run(browser, chromedp.CaptureScreenshot())
			if err != nil {
				return nil, [4]float64{}, err
			}
			img, err := png.Decode(bytes.NewReader(shot))
			if err != nil {
				return nil, [4]float64{}, err
			}
			return officeCrop(img, o, k, x, y)
		}, full: func() ([]byte, error) {
			if err := isolate(""); err != nil {
				return nil, err
			}
			return chromedp.Run(browser, chromedp.CaptureScreenshot())
		}}, nil
	}, release, nil
}
func preflightOffice(ctx context.Context, d *exporter.Delivery, info O) error {
	if d.Format != "pptx" {
		return nil
	}
	info["pptx"] = d.OfficeForecast()
	if d.Options.Detailed && d.Editable() {
		issues, err := writeEditable(ctx, d, io.Discard)
		if err != nil {
			return err
		}
		info["pptx"] = d.OfficeReport
		info["renderer"], info["fallback"], info["layout"] = d.Renderer, d.Fallback, issues
	}
	return nil
}
