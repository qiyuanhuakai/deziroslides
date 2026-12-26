package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"math"
	"reflect"
	"slices"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/film"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type clipScope struct {
	box     image.Rectangle
	ids     []string
	inFront []string
	index   int
}

func clipBounds(n *stage.Node, k, x, y float64) image.Rectangle {
	b := n.Box
	margin := 3.
	if n.Kind == "edge" {
		margin += math.Max(9, store.Num(n.Style["strokeWidth"], 2))
		if n.Text != "" {
			margin += store.Num(n.Style["fontSize"], 19) * float64(len([]rune(n.Text))) / 2
		}
	}
	if shadow := n.Style["shadow"]; shadow != nil && shadow != false && shadow != "none" {
		margin += 48
	}
	return image.Rect(int(math.Floor((float64(b[0])-margin)*k+x)), int(math.Floor((float64(b[1])-margin)*k+y)), int(math.Ceil((float64(b[0]+b[2])+margin)*k+x)), int(math.Ceil((float64(b[1]+b[3])+margin)*k+y)))
}

// Scan the complete motion envelope, including all sampled positions and the
// resting pose. A bounded video may occlude paper but may never flatten an
// unselected object, leak a cropped original, or replace the full slide.
func scopeClip(ctx context.Context, d *exporter.Delivery, seq int, sheet *exporter.OfficePage) (clipScope, string) {
	var scope clipScope
	s := d.States[seq]
	step := d.StepAt(s)
	if step.Duration <= 0 {
		return scope, "PPTX_CLIP_STATIC"
	}
	if step.Transition != nil || len(step.Span) > 0 || s.Subplan || s.Variant != "" || d.Options.Mode != "" || sheet.Fallback != "" {
		return scope, "PPTX_CLIP_DEPENDENCY"
	}
	for _, obj := range sheet.Objects {
		if obj.Node.Kind == "panel" {
			return scope, "PPTX_CLIP_DEPENDENCY"
		}
	}
	if step.Duration > 180000 {
		return scope, "PPTX_CLIP_BUDGET"
	}
	eval, e := stage.NewEvaluator(d.Plan)
	if e != nil {
		return scope, "PPTX_CLIP_DEPENDENCY"
	}
	movers := map[string]bool{}
	for _, tr := range step.Tracks {
		if tr.ID != "" {
			movers[tr.ID] = true
		}
	}
	for _, track := range step.Motion {
		for _, v := range store.List(track.Spec["targets"]) {
			if id := store.Str(v); id != "" {
				movers[id] = true
			}
		}
	}
	first := map[string]stage.Node{}
	appearances := map[string]int{}
	bounds := map[string]image.Rectangle{}
	layers := map[string]int64{}
	k, x, y := letterbox(d, sheet)
	frames := int(math.Ceil(float64(step.Duration)*30/1000)) + 1
	for i := 0; i < frames; i++ {
		if ctx.Err() != nil {
			return scope, "DELIVERY_CANCELLED"
		}
		pos := min(float64(step.Duration), float64(i)*1000/30)
		f, err := eval.Sample(s.Index, pos, frameOptions(d, s))
		if err != nil {
			return scope, "PPTX_CLIP_DEPENDENCY"
		}
		for _, n := range f.Nodes {
			if n.Alpha <= 0 {
				continue
			}
			id := n.ID
			appearances[id]++
			z := n.Z
			if prev, ok := layers[id]; !ok || z > prev {
				layers[id] = z
			}
			n.Z = 0
			bounds[id] = bounds[id].Union(clipBounds(n, k, x, y))
			if old, seen := first[id]; !seen {
				first[id] = *n
			} else if !movers[id] && !reflect.DeepEqual(old, *n) {
				movers[id] = true
			}
			for _, parent := range n.Parents {
				if movers[parent] {
					movers[id] = true
				}
			}
		}
	}
	frame := image.Rect(0, 0, d.Width, d.Height)
	var highest int64 = math.MinInt64
	for id, rect := range bounds {
		if !movers[id] && appearances[id] == frames {
			continue
		}
		if rect.Intersect(frame).Empty() {
			continue
		}
		movers[id] = true
		scope.ids = append(scope.ids, id)
		scope.box = scope.box.Union(rect)
		highest = max(highest, layers[id])
	}
	if len(scope.ids) == 0 {
		return scope, "PPTX_CLIP_STATIC"
	}
	slices.Sort(scope.ids)
	box := scope.box.Inset(-2).Intersect(frame)
	box.Min.X &= ^1
	box.Min.Y &= ^1
	box.Max.X = min((box.Max.X+1) & ^1, d.Width & ^1)
	box.Max.Y = min((box.Max.Y+1) & ^1, d.Height & ^1)
	if box.Dx() < 2 || box.Dy() < 2 || box.Dx()*box.Dy() > d.Width*d.Height*4/5 {
		return scope, "PPTX_CLIP_DEPENDENCY"
	}
	scope.box = box
	insert := 0
	for _, o := range sheet.Objects {
		id := o.Node.ID
		if movers[id] {
			continue
		}
		touches := clipBounds(&o.Node, k, x, y).Overlaps(box)
		if o.Node.Z <= highest {
			if touches {
				return scope, "PPTX_CLIP_OVERLAP"
			}
			insert++
		} else {
			scope.inFront = append(scope.inFront, id)
		}
	}
	scope.index = insert
	return scope, ""
}

func embedClip(ctx context.Context, d *exporter.Delivery, i int, sheet *exporter.OfficePage, preflight bool) string {
	s := d.States[i]
	if len(d.Options.PPTXClips) > 0 && !slices.Contains(d.Options.PPTXClips, fmt.Sprintf("%d.%d", s.Page, s.Step)) {
		return ""
	}
	scope, why := scopeClip(ctx, d, i, sheet)
	if why != "" {
		return why
	}
	if film.Available(ctx, false) != nil {
		return "PPTX_CLIP_ENCODER"
	}
	b := scope.box
	k, x, y := letterbox(d, sheet)
	rect := [4]float64{(float64(b.Min.X) - x) / k, (float64(b.Min.Y) - y) / k, float64(b.Dx()) / k, float64(b.Dy()) / k}
	if preflight {
		sheet.Clips = append(sheet.Clips, O{"includes": scope.ids, "region": rect, "durationMs": d.StepAt(s).Duration, "play": d.Options.PPTXPlay})
		return ""
	}
	// Use the structured page's chosen backend, the exact same plan, and
	// the continuous exporter. Never run Morph and a video for one action.
	clip := *d
	clip.Format = "mp4"
	clip.States = []exporter.Still{s}
	clip.Options.PPTXMode = ""
	clip.Options.Target = "mygo"
	if d.Renderer == "chromium.headless" {
		clip.Options.Target = "web"
	}
	duration := float64(d.StepAt(s).Duration)
	total := max(1, int(math.Ceil(duration*30/1000)))
	clip.Timeline = &exporter.Timeline{FPS: 30, Width: d.Width, Height: d.Height, Duration: duration, Frames: total, Segments: []exporter.Interval{{Still: s, First: 1, Last: total, Motion: duration, End: duration}}}
	engine, err := newMovieEngine(ctx, &clip, false)
	if err != nil {
		return "PPTX_CLIP_DEPENDENCY"
	}
	defer engine.close()
	if clip.Renderer != d.Renderer {
		return "PPTX_CLIP_DEPENDENCY"
	}
	engine.omit = scope.inFront
	encoder, err := film.Start(ctx, film.Spec{Width: b.Dx(), Height: b.Dy(), FPS: 30, Frames: total})
	if err != nil {
		return "PPTX_CLIP_ENCODER"
	}
	defer encoder.Discard()
	var poster []byte
	err = engine.each(ctx, func(j int, img image.Image) error {
		picture, ok := img.(interface {
			SubImage(image.Rectangle) image.Image
		})
		if !ok {
			return errSurface
		}
		local := picture.SubImage(b)
		if j == 0 {
			var err error
			poster, err = encodePNG(local)
			if err != nil {
				return err
			}
		}
		return encoder.Frame(ctx, j, local)
	})
	var movie bytes.Buffer
	if err != nil || len(poster) == 0 || encoder.Finish(ctx, &movie) != nil {
		return "PPTX_CLIP_ENCODER"
	}
	id := "clip/" + fmt.Sprint(i+1)
	for slices.ContainsFunc(sheet.Objects, func(o *exporter.OfficeObject) bool { return o.Node.ID == id }) {
		id += "_"
	}
	media := &exporter.OfficeObject{Node: stage.Node{ID: id, Kind: "video", Alpha: 1, Box: [4]float32{float32(rect[0]), float32(rect[1]), float32(rect[2]), float32(rect[3])}}, Key: s.Scene + "/" + id, Scale: 1, Box: rect, Name: fmt.Sprintf("Motion %d.%d", s.Page, s.Step), MapKind: "video", Video: movie.Bytes(), Visual: poster, MediaType: "image/png", Covers: scope.ids, Autoplay: d.Options.PPTXPlay == "auto"}
	left := slices.DeleteFunc(sheet.Objects, func(o *exporter.OfficeObject) bool { return slices.Contains(scope.ids, o.Node.ID) })
	sheet.Objects = slices.Insert(left, min(scope.index, len(left)), media)
	sheet.Clips = append(sheet.Clips, O{"includes": scope.ids, "region": rect, "durationMs": duration, "play": d.Options.PPTXPlay})
	return ""
}
