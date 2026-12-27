package exporter

import (
	"archive/zip"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type officeWriter struct {
	file     *PowerPoint
	delivery *Delivery
	prior    *officeSlide
	pages    []O
	n        int
}
type officeSlide struct {
	fieldID                                              int
	writer                                               *officeWriter
	page                                                 *OfficePage
	n                                                    int
	nodes                                                map[string]*OfficeObject
	splitGroups                                          map[string][]string
	ratio, dx, dy                                        float64
	next, shapes, texts, pictures, tables, groups, films int
	targets                                              []string
	matched                                              int
	morph, fade                                          int
	movies                                               []*OfficeObject
	build                                                officeAnimationReport
}

func (s *officeSlide) id() int { s.next++; return s.next }
func (s *officeSlide) reference(kind, mediaType string, data []byte) string {
	p := s.writer.file
	key := hash(data)
	if p.mediaFiles == nil {
		p.mediaFiles = map[string]string{}
	}
	name := p.mediaFiles[key]
	if name == "" {
		ext := map[string]string{"video/mp4": "mp4", "image/png": "png", "image/svg+xml": "svg", "image/jpeg": "jpg"}[mediaType]
		if ext == "" {
			p.err = fail("UNSUPPORTED_MEDIA", "pptx")
			return ""
		}
		name = "media/item" + fmt.Sprint(len(p.mediaFiles)+1) + "." + ext
		p.mediaFiles[key] = name
		p.part("ppt/"+name, data, zip.Store)
	}
	target := kind + ":../" + name
	index := slices.Index(s.targets, target)
	if index < 0 {
		index = len(s.targets)
		s.targets = append(s.targets, target)
	}
	return "rId" + fmt.Sprint(index+1)
}

// AppendObjects is independent from the backwards compatible PNG callback.
// Only the immediately previous page's lightweight shape metadata is kept
// pending so reliable adjacent pairs can be named before XML is finalized.
func (p *PowerPoint) AppendObjects(d *Delivery, index int, page *OfficePage) error {
	if p.office == nil {
		if p.count != 0 {
			return fail("INVALID_FRAME", "pptx")
		}
		p.office = &officeWriter{file: p, delivery: d}
	}
	w := p.office
	if d != w.delivery || index != w.n || index >= len(d.States) || page == nil || page.Version != OfficeVersion || page.Width <= 0 || page.Height <= 0 {
		return fail("INVALID_FRAME", "pptx")
	}
	slide := &officeSlide{writer: w, n: index + 1, page: page, next: 1, nodes: map[string]*OfficeObject{}, targets: []string{"slideLayout:../slideLayouts/slideLayout1.xml"}}
	slide.ratio = math.Min(float64(p.cx)/page.Width, float64(p.cy)/page.Height)
	slide.dx = (float64(p.cx)/slide.ratio - page.Width) / 2
	slide.dy = (float64(p.cy)/slide.ratio - page.Height) / 2
	for _, o := range page.Objects {
		if o == nil || o.Key == "" || o.Node.ID == "" || slide.nodes[o.Node.ID] != nil {
			return fail("INVALID_FRAME", "objects")
		}
		o.ShapeID = slide.id()
		slide.nodes[o.Node.ID] = o
		if o.MapKind == "raster" || o.MapKind == "vectorImage" || o.MapKind == "image" || o.MapKind == "video" {
			if len(o.Visual) == 0 {
				return fail("INVALID_FRAME", "image", o.Key)
			}
			o.PictureRef = slide.reference("image", o.MediaType, o.Visual)
			o.Visual = nil
		}
		if len(o.Vector) > 0 {
			o.VectorRef = slide.reference("image", "image/svg+xml", o.Vector)
			o.Vector = nil
		}
		if len(o.Video) > 0 {
			o.MovieRef = slide.reference("video", "video/mp4", o.Video)
			o.MediaRef = slide.reference("media", "video/mp4", o.Video)
			o.Video = nil
		}
		if p.err != nil {
			return p.err
		}
	}
	slide.checkGroupOrder()
	if w.prior != nil {
		slide.matchPrior(w.prior)
		if slide.morph == 0 {
			slide.fade = slide.pageFade(w.prior)
		}
		if e := w.prior.write(); e != nil {
			return e
		}
	}
	w.n++
	w.prior = slide
	return nil
}
func (w *officeWriter) finish() error {
	if w.prior == nil || w.n != len(w.delivery.States) {
		return fail("MISSING_OUTPUT", "pptx")
	}
	e := w.prior.write()
	w.prior = nil
	d := w.delivery
	d.OfficeReport = O{"version": OfficeVersion, "estimated": false, "mode": d.Options.PPTXMode, "views": d.Options.PPTXViews, "text": d.Options.PPTXText, "morph": d.Options.PPTXMorph, "pages": w.pages, "renderer": d.Renderer, "media": len(w.file.mediaFiles), "verified": false, "officeLayoutTested": false}
	return e
}
func (s *officeSlide) checkGroupOrder() {
	// PowerPoint silently drops effects addressed to a child of a group.
	// Only lift independently animated objects and groups to the top level.
	animated := map[string]bool{}
	for _, step := range s.buildSteps() {
		for _, part := range buildSpan(step) {
			for _, cue := range part.Motion {
				for _, id := range officeTargets(cue.Spec) {
					animated[store.Str(id)] = true
				}
			}
		}
	}
	last, split := map[string]int{}, map[string]string{}
	for i, o := range s.page.Objects {
		lift := animated[o.Node.ID] || o.MapKind == "video"
		for j := len(o.Parents) - 1; j >= 0; j-- {
			parent := o.Parents[j]
			if lift {
				split[parent] = "PPTX_GROUP_ANIMATION"
			}
			lift = lift || animated[parent]
			// Never collect non-contiguous members across other shapes.
			if prev, ok := last[parent]; ok && prev != i-1 {
				split[parent] = "PPTX_GROUP_ORDER"
			}
			last[parent] = i
		}
	}
	if len(split) == 0 {
		return
	}
	s.splitGroups = map[string][]string{}
	for _, o := range s.page.Objects {
		var parents []string
		for _, k := range o.Parents {
			if hint := split[k]; hint != "" {
				if !slices.Contains(o.Hints, hint) {
					o.Hints = append(o.Hints, hint)
				}
			} else {
				parents = append(parents, k)
			}
		}
		for _, k := range o.Parents {
			if split[k] == "" || !animated[k] {
				continue
			}
			id := o.Node.ID
			if len(parents) != 0 {
				id = parents[0]
			}
			if ids := s.splitGroups[k]; len(ids) == 0 || ids[len(ids)-1] != id {
				s.splitGroups[k] = append(ids, id)
			}
		}
		o.Parents = parents
	}
}
func (s *officeSlide) group(ref *OfficeObject, inner string) string {
	x, y, w, h := s.rect(ref.Box)
	s.groups++
	return fmt.Sprintf(`<p:grpSp><p:nvGrpSpPr>%s<p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/><a:chOff x="%d" y="%d"/><a:chExt cx="%d" cy="%d"/></a:xfrm></p:grpSpPr>%s</p:grpSp>`, s.nv(ref), x, y, w, h, x, y, w, h, inner)
}
func (s *officeSlide) tree(objects []*OfficeObject, depth int) string {
	var b strings.Builder
	for i := 0; i < len(objects); {
		o := objects[i]
		if len(o.Parents) > depth {
			parent := o.Parents[depth]
			j := i
			left, top, right, bottom := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
			for ; j < len(objects); j++ {
				k := objects[j]
				if len(k.Parents) <= depth || k.Parents[depth] != parent {
					break
				}
				box := f32box(k.Node.Box)
				left = min(left, box[0])
				top = min(top, box[1])
				right = max(right, box[0]+box[2])
				bottom = max(bottom, box[1]+box[3])
			}
			ref := &OfficeObject{ShapeID: s.id(), Key: s.writer.delivery.officeKey(s.n-1, parent), Name: parent, Box: [4]float64{left, top, right - left, bottom - top}}
			s.nodes[parent] = ref
			b.WriteString(s.group(ref, s.tree(objects[i:j], depth+1)))
			i = j
			continue
		}
		b.WriteString(s.writeObject(o))
		i++
	}
	return b.String()
}
func (s *officeSlide) writeObject(o *OfficeObject) string {
	switch o.MapKind {
	case "image", "raster", "video", "vectorImage":
		return s.picture(o)
	case "connector":
		return s.connector(o)
	case "path":
		return s.paths(o)
	case "table":
		return s.table(o)
	case "parts":
		var content strings.Builder
		for j, part := range o.Parts {
			part.ShapeID = s.id()
			part.Key = fmt.Sprint(o.Key, "/", j)
			part.Name = o.Name + fmt.Sprint(" ", j+1)
			if part.Scale == 0 {
				part.Scale = o.Scale
			}
			if part.Node.Alpha <= 0 {
				part.Node.Alpha = o.Node.Alpha
			}
			content.WriteString(s.writeObject(part))
		}
		return s.group(o, content.String())
	}
	return s.shape(o)
}
func (s *officeSlide) write() error {
	p := s.writer.file
	if s.n != p.count+1 {
		return fail("INVALID_FRAME", "pptx")
	}
	tree := s.tree(s.page.Objects, 0)
	name := fmt.Sprintf("slide%d.xml", s.n)
	bg := s.page.Background
	if bg == "" || bg == "transparent" {
		bg = "#ffffff"
	}
	paper := "<p:bg><p:bgPr>" + solid(bg, 1) + "<a:effectLst/></p:bgPr></p:bg>"
	p.slideRels(s.n, s.writer.delivery.officeNotes(s.n-1), s.targets)
	p.xml("ppt/slides/"+name, "<p:sld"+ns+"><p:cSld>"+paper+"<p:spTree>"+group+tree+"</p:spTree></p:cSld>"+mapping+s.transition()+s.timing()+"</p:sld>")
	if p.err != nil {
		return p.err
	}
	p.count++
	s.writer.pages = append(s.writer.pages, s.report())
	return nil
}
func (s *officeSlide) report() O {
	d := s.writer.delivery
	v := d.States[s.n-1]
	objects := []O{}
	native, approx, raster, video, vector := 0, 0, 0, 0, 0
	for _, o := range s.page.Objects {
		switch o.MapKind {
		case "vectorImage":
			vector++
		case "video":
			video++
		case "raster":
			raster++
		default:
			native++
		}
		if len(o.Hints) > 0 {
			approx++
		}
		line := O{"id": o.Node.ID, "sourceKey": o.Key, "kind": o.Node.Kind, "output": o.MapKind, "shapeId": o.ShapeID, "name": o.Name}
		if o.ViewID != "" {
			line["viewId"] = o.ViewID
			line["viewScene"] = o.ViewScene
			if o.LocalID != "" {
				line["localKey"] = o.viewKey()
			}
		}
		if o.Reason != "" {
			line["reason"] = o.Reason
		}
		if len(o.Hints) > 0 {
			line["warnings"] = o.Hints
		}
		if o.Match != "" {
			line["morphName"] = o.Match
		}
		if len(o.Covers) > 0 {
			line["includes"] = o.Covers
		}
		objects = append(objects, line)
	}
	ignored := []string{}
	for _, warn := range d.Warnings {
		if len(warn.IDs) > 0 && warn.IDs[0] == v.Scene && warn.Code == "STATIC_INTERACTION" {
			ignored = append(ignored, warn.Code)
		}
	}
	count := s.page.SourceCount
	if count == 0 {
		count = len(objects)
	}
	return O{"panes": s.page.ViewInfo, "animations": s.build, "clips": s.page.Clips, "slide": s.n, "page": v.Page, "scene": v.Scene, "step": v.Step, "source": v, "visible": count, "nativeSources": native, "nativeText": s.texts, "nativeShapes": s.shapes, "groups": s.groups, "vectorImages": vector, "pictures": s.pictures, "tables": s.tables, "approximate": approx, "rasterized": raster, "embeddedVideos": video, "wholePage": s.page.Fallback != "", "reason": s.page.Fallback, "ignored": ignored, "warnings": s.page.Warnings, "fadeMs": s.fade, "morph": s.morph > 0, "matched": s.matched, "objects": objects}
}
