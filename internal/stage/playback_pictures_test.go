package stage

import (
	"bytes"
	"image"
	"image/png"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func testSlidePicture(t *testing.T) store.O {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 340, 93))
	var data bytes.Buffer
	if err := png.Encode(&data, img); err != nil {
		t.Fatal(err)
	}
	obj, err := store.Resource("preview.png", "image/png", "", data.Bytes())
	if err != nil {
		t.Fatal(err)
	}
	a := store.PublicAsset(obj)
	delete(a, "width")
	delete(a, "height")
	return a
}

func TestTransitionPicturePixels(t *testing.T) {
	a := testSlidePicture(t)
	key := resource.Key{Kind: resource.Pixels, ID: pixelKey{store.RenderIdentity(a), 512, store.Orientation(a), "sRGB"}}
	resource.Shared.Drop(key)
	defer resource.Shared.Drop(key)

	n := &Node{Kind: "image", ID: "cover", Asset: "still", Width: 200, Height: 64, Box: [4]float32{0, 0, 200, 64}, Data: store.O{"videoAssetId": "film"}}
	old := *n
	old.Asset = "old"
	q := &transitionRecipe{frame: Frame{Width: 320, Height: 180, Nodes: []*Node{&old, n}}, Rows: []transitionRow{{Alphas: [2]float64{1, 0}}, {Alphas: [2]float64{0, 1}}}}
	e := &Evaluator{live: &playbackPlan{transition: q, transitionAt: 3}}
	ahead := e.IncomingContent(3)
	if ahead == nil || len(ahead.pictures) != 1 || ahead.pictures[0] != n {
		t.Fatal("expected only the incoming static poster")
	}
	r := NewRenderer()
	defer r.Release()
	r.resources = store.O{"still": a}
	r.Media = func(string) *ui.Bitmap { t.Fatal("speculation invoked media playback"); return nil }
	var views [2]PlaybackViewport
	views[0] = PlaybackViewport{bounds: ui.Rect{W: 640, H: 360}, scale: 1}
	if ahead.Prime(r, views) {
		t.Fatal("a single picture should not schedule another UI slice")
	}
	w := r.cache.ahead
	if w == nil {
		t.Fatal("no background decode")
	}
	select {
	case <-w.done:
	case <-time.After(10 * time.Second):
		t.Fatal("stalled pixel worker")
	}
	if len(r.cache.images) != 0 || len(r.failed) != 0 {
		t.Fatal("background work touched device objects")
	}
	hit := resource.Shared.TryLease(key)
	if hit == nil {
		t.Fatal("missing pixels in shared pool")
	}
	defer hit.Release()
	if err := r.ensureSize("still", 512); err != nil {
		t.Fatal(err)
	}
	if hit.Value().(pixels).rgba != r.cache.images["still"].lease.Value().(pixels).rgba {
		t.Fatal("visible frame decoded the same picture twice")
	}
}

func TestTransitionPictureAdmission(t *testing.T) {
	a := testSlidePicture(t)
	q := pictureRequest{asset: a, side: 256}
	key := resource.Key{Kind: resource.Pixels, ID: pixelKey{store.RenderIdentity(a), 256, store.Orientation(a), "sRGB"}}
	resource.Shared.Drop(key)
	defer resource.Shared.Drop(key)
	w := &warmBatch{}
	if w.primePicture(&q, 12) != 0 || resource.Shared.Contains(key) {
		t.Fatal("ignored actual dimensions")
	}
	w.cancel()
	if w.primePicture(&q, 4<<20) != 0 || resource.Shared.Contains(key) {
		t.Fatal("canceled work started a decode")
	}
	r := NewRenderer()
	defer r.Release()
	r.resources = store.O{"vector": store.O{"mediaType": "image/svg+xml", "data": "svg"}}
	r.primePictures([]*Node{{Kind: "image", Asset: "vector"}}, 320, 180, PlaybackViewport{bounds: ui.Rect{W: 640, H: 360}, scale: 1})
	if r.cache.ahead != nil {
		t.Fatal("non-raster resource reached pixel decoder")
	}
}

func TestCancelTransitionDoesNotQueueOrWait(t *testing.T) {
	r := NewRenderer()
	defer r.Release()
	// Simulate one admitted decode while the user changes navigation.
	w := &warmBatch{done: make(chan struct{})}
	r.cache.ahead = w
	r.CancelTransition()
	if !w.canceled() {
		t.Fatal("navigation left a batch active")
	}
	r.resources = store.O{"x": testSlidePicture(t)}
	view := PlaybackViewport{bounds: ui.Rect{W: 640, H: 360}, scale: 1}
	r.primePictures([]*Node{{Kind: "image", Asset: "x"}}, 320, 180, view)
	if r.cache.ahead != w {
		t.Fatal("a second batch queued behind a running decode")
	}
	close(w.done)
	r.Bind(&store.Plan{})
	if r.cache.ahead != nil {
		t.Fatal("rebind retained a completed batch")
	}
	w = &warmBatch{done: make(chan struct{})}
	r.cache.ahead = w
	r.Release()
	if !w.canceled() {
		t.Fatal("shutdown left a batch active")
	}
	close(w.done)
	r.CancelTransition()
}

func TestTransitionUploadAdoptsOnlyLiveViews(t *testing.T) {
	a := testSlidePicture(t)
	r := NewRenderer()
	defer r.Release()
	r.resources = store.O{"picture": a}
	n := &Node{Kind: "image", Asset: "picture", Width: 200, Height: 64, Box: [4]float32{0, 0, 200, 64}}
	view := PlaybackViewport{bounds: ui.Rect{W: 640, H: 360}, scale: 1}
	var prepared *ui.Bitmap
	r.PrepareBitmap = func(b *ui.Bitmap) bool {
		prepared = b
		return true
	}
	stage := func() *pictureBatch {
		b := r.primePictures([]*Node{n}, 320, 180, view)
		if b == nil {
			t.Fatal("no picture batch")
		}
		select {
		case <-b.worker.done:
		case <-time.After(10 * time.Second):
			t.Fatal("stalled decode")
		}
		return b
	}
	old := stage()
	r.CancelTransition()
	if old.next(r) || prepared != nil {
		t.Fatal("stale bitmap uploaded")
	}
	ready := stage()
	if ready.next(r) || prepared == nil || len(r.cache.images) != 1 {
		t.Fatal("expected one UI upload")
	}
	// Repaints at rest, another visit to the same stop and the first
	// fully transparent frame should not destroy the texture.
	for range 5 {
		r.frameID++
		r.finishFrame()
	}
	again := stage()
	previous := prepared
	if again.next(r) || prepared != previous || r.cache.images["picture"].bitmap != previous {
		t.Fatal("repeated visit reuploaded a resident texture")
	}
	r.CancelTransition()
	r.frameID++
	r.finishFrame()
	r.frameID++
	if err := r.ensureSize("picture", 512); err != nil || r.cache.images["picture"].bitmap != prepared {
		t.Fatal("first display did not adopt the uploaded view", err)
	}
	r.finishFrame()
	r.frameID++
	r.finishFrame()
	if len(r.cache.images) != 0 {
		t.Fatal("leaked bitmap after navigation")
	}
	ready = stage()
	if ready.next(r) || len(r.cache.images) != 1 {
		t.Fatal("next visit was not prepared")
	}
	r.CancelTransition()
	for range 2 {
		r.frameID++
		r.finishFrame()
	}
	if len(r.cache.images) != 0 {
		t.Fatal("an abandoned target pinned an image")
	}
	ready = stage()
	r.PrepareBitmap = func(*ui.Bitmap) bool { return false }
	if ready.next(r) || len(r.cache.images) != 0 || len(r.failed) != 0 {
		t.Fatal("failed speculation affected visible loading")
	}
}

func TestTransitionWakesOnCompletion(t *testing.T) {
	w := &warmBatch{done: make(chan struct{})}
	ahead := &TransitionAhead{batch: &pictureBatch{worker: w}}
	if ahead.Waiting() != w.done {
		t.Fatal("did not subscribe to the current worker")
	}
	ahead.labels = []*Node{{}}
	if ahead.Waiting() != nil {
		t.Fatal("glyphs must not wait on decoding")
	}
	ahead.labels = nil
	close(w.done)
	if ahead.Waiting() != nil {
		t.Fatal("completed upload should be paced by the UI timer")
	}
}

func TestTransitionVectorPixels(t *testing.T) {
	r := NewRenderer()
	defer r.Release()
	const xml = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="48"><rect x="2" y="2" width="30" height="36" fill="currentColor"/><text x="5" y="12">data</text></svg>`
	n := &Node{Kind: "chart", Chart: xml, Width: 120, Height: 48, Style: store.O{"color": "#aa7700"}}
	q := &transitionRecipe{frame: Frame{Width: 320, Height: 180, Nodes: []*Node{n}}, Rows: []transitionRow{{Alphas: [2]float64{0, 1}}}}
	e := &Evaluator{live: &playbackPlan{transition: q, transitionAt: 2}}
	ahead := e.IncomingContent(2)
	if ahead == nil || len(ahead.pictures) != 1 {
		t.Fatal("lost the generated vector")
	}
	var views [2]PlaybackViewport
	views[0] = PlaybackViewport{bounds: ui.Rect{W: 640, H: 360}, scale: 1, hardware: true}
	var uploads int
	r.PrepareBitmap = func(b *ui.Bitmap) bool {
		w, h := b.Size()
		if _, ok := any(b).(interface{ SlideLayerLevel(ui.Rect) *ui.Bitmap }); ok {
			if w != 120 || h != 48 {
				t.Fatalf("wrong mip level %dx%d", w, h)
			}
		} else if w != 240 || h != 96 {
			t.Fatalf("wrong source size %dx%d", w, h)
		}
		uploads++
		return true
	}
	req, ok := r.chartRequest(n)
	if !ok {
		t.Fatal("chart was not admitted")
	}
	k := req.key.ID.(svgKey)
	batch := r.primePictures(ahead.pictures, 320, 180, views[0])
	if batch == nil {
		t.Fatal("no work")
	}
	select {
	case <-batch.worker.done:
	case <-time.After(10 * time.Second):
		t.Fatal("chart worker stalled")
	}
	v, ok := r.rasterized.Get(k)
	if !ok || v.pixels == nil || v.view != nil || uploads != 0 {
		t.Fatal("worker must publish pixels without touching live bitmaps")
	}
	if batch.next(r) || uploads != 1 || v.pixels != nil || v.view == nil {
		t.Fatal("first presentation did not use the primed bitmap")
	}
	if img := loadSVG(r.scope, k, nil); img != v || img.bitmap() != v.view {
		t.Fatal("duplicate vector decode")
	}
	changed := *n
	changed.Style = store.O{"color": "#885511"}
	changedInk, ok := r.chartRequest(&changed)
	if !ok || changedInk.key == req.key {
		t.Fatal("ink change aliased the original")
	}
	changed = *n
	changed.Chart = `<svg xmlns="http://www.w3.org/2000/svg" width="120" height="48"><rect width="60" height="20"/></svg>`
	other, ok := r.chartRequest(&changed)
	if !ok || other.key == req.key {
		t.Fatal("different chart data reused the image")
	}
	batch = r.primePictures([]*Node{&changed}, 320, 180, views[0])
	if batch == nil {
		t.Fatal("second chart not admitted")
	}
	r.CancelTransition()
	<-batch.worker.done
	if batch.next(r) || uploads != 1 {
		t.Fatal("uploaded an abandoned chart")
	}
	changed.Width, changed.Height = 2000, 2000
	if _, ok = r.chartRequest(&changed); ok {
		t.Fatal("oversized speculation")
	}
	changed = *n
	changed.Motion = []store.O{{"kind": "dataMorph"}}
	if _, ok = r.chartRequest(&changed); ok {
		t.Fatal("speculated on an interactive plot")
	}
}

func TestVectorSingleFlightAndScope(t *testing.T) {
	r := NewRenderer()
	n := &Node{Kind: "chart", Width: 128, Height: 64, Chart: `<svg xmlns="http://www.w3.org/2000/svg" width="128" height="64"><text x="8" y="22">A</text></svg>`}
	req, ok := r.chartRequest(n)
	if !ok {
		t.Fatal("no key")
	}
	k := req.key.ID.(svgKey)
	scope := r.scope
	results := make(chan *svgRaster, 8)
	w := &warmBatch{}
	for range cap(results) {
		go func() { results <- loadSVG(scope, k, w) }()
	}
	a := loadSVG(scope, k, nil)
	if a == nil {
		t.Fatal("missing pixels")
	}
	for range cap(results) {
		if v := <-results; v != a {
			t.Fatal("concurrent calls did not share pixels")
		}
	}
	w.cancel()
	r.Release()
	if loadSVG(scope, k, w) != nil || resource.Shared.Contains(req.key) {
		t.Fatal("canceled job recreated the disposed scope")
	}
}
