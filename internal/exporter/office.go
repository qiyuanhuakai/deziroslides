package exporter

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

const OfficeVersion = 1

type O = store.O

func (o *Options) checkOffice(format string) error {
	if format != "pptx" {
		if o.PPTXMode != "" || o.PPTXText != "" || o.PPTXMorph != "" || o.PPTXNative != nil || o.PPTXRaster != nil || o.PPTXVideo || o.PPTXPlay != "" || o.PPTXClips != nil {
			return fail("PPTX_ONLY", "pptx_mode")
		}
		return nil
	}
	o.PPTXMode = cmp.Or(o.PPTXMode, "image")
	if !slices.Contains([]string{"image", "editable", "motion"}, o.PPTXMode) {
		return fail("INVALID_PPTX_MODE", "pptx_mode")
	}
	if o.PPTXMode == "image" {
		if o.PPTXText != "" || o.PPTXMorph != "" || o.PPTXNative != nil || o.PPTXRaster != nil || o.PPTXVideo || o.PPTXPlay != "" || o.PPTXClips != nil {
			return fail("PPTX_OPTION_CONFLICT", "pptx_mode", "image")
		}
		return nil
	}
	if o.PPTXMorph != "" && o.PPTXMode != "motion" {
		return fail("PPTX_OPTION_CONFLICT", "pptx_morph")
	}
	if o.PPTXMode == "motion" {
		if o.States == "" {
			o.States = "all"
		}
		o.PPTXMorph = cmp.Or(o.PPTXMorph, "auto")
		if o.PPTXMorph != "auto" && o.PPTXMorph != "off" {
			return fail("PPTX_OPTION_CONFLICT", "pptx_morph")
		}
	}
	if o.PPTXVideo {
		if o.PPTXMode != "editable" || o.Position != nil || o.Stage != "" || o.Mode != "" {
			return fail("PPTX_OPTION_CONFLICT", "pptx_video")
		}
		o.PPTXPlay = cmp.Or(o.PPTXPlay, "click")
		if o.PPTXPlay != "click" && o.PPTXPlay != "auto" {
			return fail("PPTX_OPTION_CONFLICT", "pptx_play")
		}
	} else if o.PPTXPlay != "" || o.PPTXClips != nil {
		return fail("PPTX_OPTION_CONFLICT", "pptx_video")
	}
	o.PPTXText = cmp.Or(o.PPTXText, "editable")
	if o.PPTXText != "editable" && o.PPTXText != "layout" {
		return fail("PPTX_OPTION_CONFLICT", "pptx_text")
	}
	for _, k := range o.PPTXNative {
		if !slices.Contains([]string{"text", "shape", "group", "table", "connector", "path", "image", "none"}, k) {
			return fail("PPTX_OPTION_CONFLICT", "pptx_native", k)
		}
	}
	if len(o.PPTXNative) > 1 && slices.Contains(o.PPTXNative, "none") {
		return fail("PPTX_OPTION_CONFLICT", "pptx_native")
	}
	return nil
}
func (o Options) Native(k string) bool {
	return o.PPTXNative == nil || slices.Contains(o.PPTXNative, k)
}
func (d *Delivery) Editable() bool {
	return d.Format == "pptx" && (d.Options.PPTXMode == "editable" || d.Options.PPTXMode == "motion")
}

// Per-page transport. Neither the source graph nor unselected data is part
// of the Open XML package. Geometry is in the logical viewport.
type OfficePage struct {
	Clips         []O
	Version       int
	Width, Height float64
	Background    string
	Objects       []*OfficeObject
	SourceCount   int
	Fallback      string
	Warnings      []string
}
type OfficeObject struct {
	Node                        stage.Node
	Parents                     []string
	From, To, Name, Alt, Reason string
	Mask                        string
	Crop                        bool
	Anchor                      O
	Text                        *OfficeText
	Table                       *OfficeTable
	Paths                       []OfficePath
	Parts                       []*OfficeObject
	Visual                      []byte `json:"-"`
	Vector                      []byte `json:"-"`
	MediaType                   string `json:"-"`
	Video                       []byte `json:"-"`
	Autoplay                    bool   `json:"-"`
	Covers                      []string
	Hints                       []string
	// Resolved by the same adapter for native and browser inputs.
	Key, Match, MapKind                       string
	Box                                       [4]float64
	Rotation, Scale                           float64
	PictureRef, VectorRef, MovieRef, MediaRef string
	ShapeID                                   int
}
type OfficeText struct {
	Paragraphs []OfficeParagraph
	Insets     [4]float64 // left top right bottom
	Vertical   string
	NoWrap     bool
}
type OfficeParagraph struct {
	Runs                      []OfficeRun
	Align, Bullet             string
	LineHeight, Before, After float64
	Level                     int
}
type OfficeRun struct {
	Text, Family, Color                    string
	Size, Spacing, Baseline                float64
	Bold, Italic, Underline, Strike, Break bool
}
type OfficeTable struct {
	Widths, Heights []float64
	Cells           []OfficeCell
}
type OfficeCell struct {
	Row, Column, Cols, Rows int
	Text                    OfficeText
	Fill                    string
	Borders                 [4]string
	Weights                 [4]float64
}
type OfficePath struct {
	Matrix             [6]float64
	Data, Fill, Stroke string
	StrokeWidth, Alpha float64
}
type OfficeLayer func(*OfficeObject) ([]byte, [4]float64, error)

func f32box(b [4]float32) [4]float64 {
	return [4]float64{float64(b[0]), float64(b[1]), float64(b[2]), float64(b[3])}
}
func (o *OfficeObject) place() bool {
	n := &o.Node
	o.Box = f32box(n.Box)
	o.Scale = 1
	if n.Kind == "edge" || n.Kind == "panel" {
		return true
	}
	a, b, c, e := n.Quad[0], n.Quad[1], n.Quad[2], n.Quad[3]
	ux, uy := float64(b[0]-a[0]), float64(b[1]-a[1])
	vx, vy := float64(e[0]-a[0]), float64(e[1]-a[1])
	w, h := math.Hypot(ux, uy), math.Hypot(vx, vy)
	if w < .001 || h < .001 || n.Width <= 0 || n.Height <= 0 {
		return false
	}
	if math.Hypot(float64(a[0]+c[0]-b[0]-e[0]), float64(a[1]+c[1]-b[1]-e[1])) > .03 || math.Abs(ux*vx+uy*vy) > w*h*.0002 || ux*vy-uy*vx < 0 {
		return false
	}
	o.Scale = h / float64(n.Height)
	o.Rotation = math.Atan2(uy, ux) * 180 / math.Pi
	o.Box = [4]float64{float64(a[0]) + (ux+vx-w)/2, float64(a[1]) + (uy+vy-h)/2, w, h}
	return true
}
func (d *Delivery) OfficeForecast() O {
	pages := []O{}
	for _, s := range d.States {
		hits := []O{}
		st := d.StepAt(s)
		for _, id := range st.S.Order {
			x := st.S.Elements[id]
			if !st.S.Shown(id) || x["type"] == "group" {
				continue
			}
			kind := cmp.Or(store.Str(x["x-kind"]), store.Str(x["type"]))
			loss := ""
			switch kind {
			case "text", "shape", "image", "edge", "table", "svg":
			default:
				loss = "PPTX_NEEDS_MEASUREMENT"
			}
			if d.Options.PPTXMode == "image" {
				loss = "PPTX_IMAGE_MODE"
			}
			if slices.Contains(d.Options.PPTXRaster, s.Scene+"/"+id) {
				loss = "PPTX_KEEP_APPEARANCE"
			}
			hits = append(hits, O{"id": id, "kind": kind, "reason": loss})
		}
		pages = append(pages, O{"scene": s.Scene, "page": s.Page, "step": s.Step, "visible": len(hits), "objects": hits, "animationMs": st.Duration})
	}
	return O{"version": OfficeVersion, "estimated": true, "mode": d.Options.PPTXMode, "text": d.Options.PPTXText, "morph": d.Options.PPTXMorph, "pages": pages, "verified": false, "video": d.Options.PPTXVideo}
}
func (d *Delivery) officeKey(i int, id string) string {
	s := d.States[i]
	scene := s.Scene
	if scene == "" {
		scene = "main"
	}
	return scene + "/" + id
}
func (d *Delivery) CheckOfficeSelection() error {
	if !d.Editable() {
		return nil
	}
	selected := map[string]bool{}
	for i, s := range d.States {
		for id := range d.StepAt(s).S.Elements {
			selected[d.officeKey(i, id)] = true
		}
	}
	for _, k := range d.Options.PPTXRaster {
		if !selected[k] {
			return fail("NOT_FOUND", "pptx_raster", k)
		}
	}
	for _, k := range d.Options.PPTXClips {
		if strings.TrimSpace(k) == "" || !slices.ContainsFunc(d.States, func(s Still) bool { return fmt.Sprintf("%d.%d", s.Page, s.Step) == k }) {
			return fail("INVALID_STATES", "pptx_clips", k)
		}
	}
	return nil
}
