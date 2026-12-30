package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"golang.org/x/image/draw"
	"image"
	"image/png"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"time"

	"github.com/chromedp/cdproto/page"
	"github.com/chromedp/chromedp"
	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

// This server exposes only the compiled application. The document travels
// directly to a fresh browser context as JSON, never via a URL or a disk file.
func staticOrigin() (string, func(), error) {
	dist, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		return "", nil, err
	}
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return "", nil, err
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		return "", nil, err
	}
	files := http.FileServerFS(dist)
	server := &http.Server{ReadHeaderTimeout: 5 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'none'; script-src 'self' 'wasm-unsafe-eval'; style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data: blob:; media-src data: blob:; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/" || r.URL.Path == "/index.html" {
			stream, err := exporter.VerifierPage(index)
			if err != nil {
				http.Error(w, "missing player", http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.Copy(w, stream)
			return
		}
		files.ServeHTTP(w, r)
	})}
	go server.Serve(ln)
	return "http://" + ln.Addr().String() + "/?mode=headless", func() { _ = server.Close() }, nil
}

type renderDelivery func(context.Context, *exporter.Delivery, func(int, []byte) error) ([]any, error)

func renderExport(ctx context.Context, d *exporter.Delivery, write func(int, []byte) error) ([]any, error) {
	return runHeadless(ctx, d, 0, write)
}

// A nil writer requests diagnostics only. Reuse the same browser and plan,
// replacing the previous stop's DOM before materialising the next one.
func runBrowser(ctx context.Context, d *exporter.Delivery, minFont float64, write func(int, []byte) error) ([]any, error) {
	browser, closeBrowser, err := openBrowser(ctx, d.Width, d.Height)
	if err != nil {
		return nil, err
	}
	defer closeBrowser()
	start, err := browserCall("dzsHeadless", O{"plan": d.Plan, "width": d.Width, "height": d.Height, "states": d.States, "format": d.Format, "options": d.Options, "minFont": minFont, "diagnose": write == nil})
	if err != nil {
		return nil, err
	}
	expected := 1
	if d.Format == "pdf" {
		expected = len(d.States)
	}
	issues := []any{}
	for i := range d.States {
		if write == nil {
			progressDelivery(ctx, "visualBusy", i, len(d.States))
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		expr := start
		if i > 0 {
			expr = fmt.Sprintf("window.dzsFrame(%d)", i)
		}
		report, err := chromedp.Run(browser, chromedp.Evaluate[struct {
			Observations []stage.Observation `json:"observations"`
			Index        int                 `json:"index"`
			Count        int                 `json:"count"`
			Issues       []any               `json:"issues"`
		}](expr, chromedp.EvalAwaitPromise))
		start = ""
		if err != nil || report.Index != i || report.Count != expected {
			if ctx.Err() != nil {
				return nil, fmt.Errorf("RENDER_TIMEOUT")
			}
			return nil, fmt.Errorf("RENDER_FAILED")
		}
		for _, o := range report.Observations {
			o.Sample = i
			d.Observations = append(d.Observations, o)
		}
		for _, a := range report.Issues {
			if o, ok := a.(map[string]any); ok {
				o["sample"] = i
			}
		}
		issues = append(issues, report.Issues...)
		if write == nil {
			continue
		}
		if d.Format == "pdf" {
			pdf, err := chromedp.Call(browser, page.PrintToPDF, page.PrintToPDFParams{PrintBackground: new(true), PreferCSSPageSize: new(true), MarginTop: new(0.0), MarginBottom: new(0.0), MarginLeft: new(0.0), MarginRight: new(0.0)})
			if err != nil || !bytes.HasPrefix(pdf.Data, []byte("%PDF-")) {
				return nil, fmt.Errorf("EMPTY_PDF")
			}
			return issues, write(0, pdf.Data)
		}
		shot, err := chromedp.Run(browser, chromedp.CaptureScreenshot())
		if err != nil {
			return nil, fmt.Errorf("CAPTURE_UNAVAILABLE")
		}
		image, err := normalizedPNG(shot, d.Width, d.Height)
		if err != nil {
			return nil, err
		}
		if err = write(i, image); err != nil {
			return nil, err
		}
	}
	return issues, nil
}

func openBrowser(ctx context.Context, w, h int) (context.Context, func(), error) {
	if path := os.Getenv("DZS_BROWSER"); path != "" {
		if _, err := exec.LookPath(path); err != nil {
			return nil, nil, fmt.Errorf("BROWSER_UNAVAILABLE")
		}
	}
	// A fresh profile can exit during startup. Retry once before submitting any
	// document data. Never retry a render or a write on a partially used tab.
	for attempt := 0; ; attempt++ {
		tab, closeTab, err := startBrowser(ctx, w, h)
		if err == nil {
			return tab, closeTab, nil
		}
		if ctx.Err() != nil {
			return nil, nil, fmt.Errorf("RENDER_TIMEOUT")
		}
		if attempt == 1 {
			return nil, nil, err
		}
	}
}

func startBrowser(ctx context.Context, w, h int) (context.Context, func(), error) {
	origin, closeOrigin, err := staticOrigin()
	if err != nil {
		return nil, nil, fmt.Errorf("RENDER_UNAVAILABLE")
	}
	opts := append(chromedp.DefaultExecAllocatorOptions[:], chromedp.Flag("no-sandbox", false), chromedp.Flag("no-proxy-server", true))
	if path := os.Getenv("DZS_BROWSER"); path != "" {
		opts = append(opts, chromedp.ExecPath(path))
	}
	allocator, stop := chromedp.NewExecAllocator(ctx, opts...)
	browser, closeBrowser := chromedp.NewContext(allocator)
	closeAll := func() { closeBrowser(); stop(); closeOrigin() }
	if err := chromedp.Do(browser, chromedp.EmulateViewport(int64(w), int64(h)), chromedp.Navigate(origin)); err != nil {
		closeAll()
		return nil, nil, fmt.Errorf("BROWSER_UNAVAILABLE")
	}
	return browser, closeAll, nil
}

// Only fixed application functions are called. Project data is never executable JS.
func browserCall(method string, arg any) (string, error) {
	data, err := json.Marshal(arg)
	if err != nil {
		return "", err
	}
	literal, err := json.Marshal(string(data))
	if err != nil {
		return "", err
	}
	return "window." + method + "(JSON.parse(" + string(literal) + "))", nil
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
