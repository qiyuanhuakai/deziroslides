package exporter

import (
	"cmp"
	"fmt"
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func colorValue(value string, alpha float64) (string, int) {
	v := strings.ToLower(strings.TrimSpace(value))
	switch v {
	case "", "none", "transparent":
		return "", 0
	case "black":
		v = "#000000"
	case "white":
		v = "#ffffff"
	case "red":
		v = "#ff0000"
	case "blue":
		v = "#0000ff"
	case "green":
		v = "#008000"
	}
	if strings.HasPrefix(v, "rgb") {
		parts := strings.FieldsFunc(v, func(r rune) bool { return (r < '0' || r > '9') && r != '.' })
		if len(parts) >= 3 {
			rgb := ""
			for _, part := range parts[:3] {
				n, _ := strconv.ParseFloat(part, 64)
				rgb += fmt.Sprintf("%02X", max(0, min(255, int(math.Round(n)))))
			}
			if len(parts) > 3 {
				a, _ := strconv.ParseFloat(parts[3], 64)
				alpha *= a
			}
			return rgb, max(0, min(100000, int(math.Round(alpha*100000))))
		}
	}
	c, e := s.ParseHex(v)
	if e != nil {
		return "", 0
	}
	return fmt.Sprintf("%02X%02X%02X", c.R, c.G, c.B), max(0, min(100000, int(math.Round(float64(c.A)*alpha*100000/255))))
}
func solid(value string, alpha float64) string {
	color, a := colorValue(value, alpha)
	if color == "" || a == 0 {
		return "<a:noFill/>"
	}
	return fmt.Sprintf(`<a:solidFill><a:srgbClr val="%s"><a:alpha val="%d"/></a:srgbClr></a:solidFill>`, color, a)
}
func (s *officeSlide) line(kind, color string, width, alpha float64, arrow bool) string {
	if width <= 0 || color == "" || color == "transparent" || color == "none" {
		return "<a:" + kind + "><a:noFill/></a:" + kind + ">"
	}
	tip := ""
	if arrow {
		tip = `<a:tailEnd type="triangle" w="med" len="med"/>`
	}
	return fmt.Sprintf(`<a:%s w="%d" cap="rnd">%s<a:prstDash val="solid"/><a:round/>%s</a:%s>`, kind, min(20116800, max(1, s.px(width))), solid(color, alpha), tip, kind)
}
func (s *officeSlide) rect(b [4]float64) (int64, int64, int64, int64) {
	return s.px(b[0] + s.dx), s.px(b[1] + s.dy), max(1, s.px(b[2])), max(1, s.px(b[3]))
}
func (s *officeSlide) xfrm(o *OfficeObject) string {
	x, y, w, h := s.rect(o.Box)
	return fmt.Sprintf(`<a:xfrm rot="%d"><a:off x="%d" y="%d"/><a:ext cx="%d" cy="%d"/></a:xfrm>`, int64(math.Round(o.Rotation*60000)), x, y, w, h)
}
func (s *officeSlide) nv(o *OfficeObject) string {
	name := o.Match
	if name == "" {
		name = readable(o)
	}
	ending := "/>"
	if o.MovieRef != "" {
		ending = `><a:hlinkClick r:id="" action="ppaction://media"/></p:cNvPr>`
	}
	return fmt.Sprintf(`<p:cNvPr id="%d" name="%s" descr="%s"`, o.ShapeID, xmlSafe(name), xmlSafe(o.Alt)) + ending
}
func readable(o *OfficeObject) string {
	raw := strings.TrimLeft(strings.TrimSpace(o.Name), "! ")
	v := []rune(raw)
	if len(v) > 52 {
		v = v[:52]
	}
	return string(v) + " · " + hash([]byte(o.Key))[:10]
}
func preset(o *OfficeObject) string {
	n := &o.Node
	kind := map[string]string{"ellipse": "ellipse", "triangle": "triangle", "diamond": "diamond", "arrow": "rightArrow", "line": "line", "pill": "roundRect"}[n.Shape]
	radius := 0.
	if n.Kind == "shape" {
		radius = 14
	}
	radius = store.Num(n.Style["radius"], radius)
	if kind == "" && radius > 0 {
		kind = "roundRect"
	}
	av := "<a:avLst/>"
	if kind == "roundRect" {
		round := min(50000, math.Round(radius*100000/max(1, float64(min(n.Width, n.Height)))))
		if n.Shape == "pill" {
			round = 50000
		}
		av = fmt.Sprintf(`<a:avLst><a:gd name="adj" fmla="val %d"/></a:avLst>`, int(max(0, round)))
	}
	return `<a:prstGeom prst="` + cmp.Or(kind, "rect") + `">` + av + "</a:prstGeom>"
}
func (s *officeSlide) shape(o *OfficeObject) string {
	n := &o.Node
	tx := ""
	if o.MapKind == "text" {
		tx = ` txBox="1"`
	}
	style := n.Style
	fill := cmp.Or(store.Str(style["bg"]), store.Str(style["fill"]))
	if fill == "" && n.Kind == "shape" {
		fill = "#e6edff"
	}
	geometry := preset(o)
	if o.MapKind == "projected" {
		geometry = projectedGeometry(o)
	}
	alpha := float64(n.Alpha)
	line := s.line("ln", store.Str(style["border"]), store.Num(style["borderWidth"], 2)*o.Scale, alpha, false)
	shadow := ""
	if x := style["shadow"]; x != nil && x != false && x != "" && x != "none" {
		distance, blur, opacity := 5., 12., 10000
		if x == "lg" {
			distance, blur, opacity = 14, 28, 15000
		}
		shadow = fmt.Sprintf(`<a:effectLst><a:outerShdw blurRad="%d" dist="%d" dir="5400000" algn="ctr" rotWithShape="0"><a:srgbClr val="142646"><a:alpha val="%d"/></a:srgbClr></a:outerShdw></a:effectLst>`, s.px(blur*o.Scale), s.px(distance*o.Scale), int(float64(opacity)*alpha))
	}
	s.shapes++
	if o.Text != nil {
		s.texts++
	}
	return "<p:sp><p:nvSpPr>" + s.nv(o) + "<p:cNvSpPr" + tx + "/><p:nvPr/></p:nvSpPr><p:spPr>" + s.xfrm(o) + geometry + solid(fill, alpha) + line + shadow + "</p:spPr>" + s.textBox(o.Text, o.Scale, alpha, false) + "</p:sp>"
}
func (s *officeSlide) picture(o *OfficeObject) string {
	s.pictures++
	alpha := ""
	if o.Node.Alpha < 1 {
		alpha = fmt.Sprintf(`<a:alphaModFix amt="%d"/>`, int(o.Node.Alpha*100000))
	}
	vector := ""
	if o.VectorRef != "" {
		vector = `<a:extLst><a:ext uri="{96DAC541-7B7A-43D3-8B79-37D633B846F1}"><asvg:svgBlip xmlns:asvg="http://schemas.microsoft.com/office/drawing/2016/SVG/main" r:embed="` + o.VectorRef + `"/></a:ext></a:extLst>`
	}
	nv := "<p:nvPr/>"
	if o.MovieRef != "" {
		nv = s.media(o)
	}
	return `<p:pic><p:nvPicPr>` + s.nv(o) + `<p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr>` + nv + `</p:nvPicPr><p:blipFill><a:blip r:embed="` + o.PictureRef + `">` + alpha + vector + `</a:blip><a:stretch><a:fillRect/></a:stretch></p:blipFill><p:spPr>` + s.xfrm(o) + `<a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr></p:pic>`
}
func (s *officeSlide) port(id string, x, y float32, key string) string {
	o := s.nodes[id]
	if o == nil || o.MapKind != "shape" && o.MapKind != "text" || len(o.Parents) != 0 || o.Rotation != 0 {
		return ""
	}
	b := o.Box
	points := [][2]float64{{.5, 0}, {0, .5}, {.5, 1}, {1, .5}}
	best, where := math.Inf(1), 0
	for i, pt := range points {
		d := math.Hypot(b[0]+b[2]*pt[0]-float64(x), b[1]+b[3]*pt[1]-float64(y))
		if d < best {
			best = d
			where = i
		}
	}
	if best > min(12, max(3, min(b[2], b[3])*.3)) {
		return ""
	}
	return fmt.Sprintf(`<a:%sCxn id="%d" idx="%d"/>`, key, o.ShapeID, where)
}
func (s *officeSlide) connector(o *OfficeObject) string {
	p := o.Node.Path
	a, b := s.port(o.From, p[0], p[1], "st"), s.port(o.To, p[4], p[5], "end")
	if a == "" || b == "" || o.From == o.To || len(o.Parents) != 0 {
		a, b = "", ""
		o.Hints = append(o.Hints, "PPTX_STATIC_CONNECTOR")
	}
	st := o.Node.Style
	color := cmp.Or(store.Str(st["color"]), store.Str(st["stroke"]), "#6981ab")
	s.shapes++
	line := s.line("ln", color, store.Num(st["strokeWidth"], 3)*o.Scale, float64(o.Node.Alpha), o.Node.Arrow)
	conn := "<p:cxnSp><p:nvCxnSpPr>" + s.nv(o) + "<p:cNvCxnSpPr>" + a + b + "</p:cNvCxnSpPr><p:nvPr/></p:nvCxnSpPr><p:spPr>" + s.xfrm(o) + wireGeometry(o) + "<a:noFill/>" + line + "</p:spPr></p:cxnSp>"
	if o.Text == nil {
		return conn
	}
	cx, cy := float64(p[0]+2*p[2]+p[4])/4, float64(p[1]+2*p[3]+p[5])/4-12*o.Scale
	label := *o
	label.ShapeID = s.id()
	label.Name += " label"
	label.Match = ""
	label.Key += "/label"
	label.MapKind = "text"
	label.Node.Kind = "text"
	label.Node.Shape = ""
	label.Node.Style = O{}
	w := max(62, float64(len([]rune(o.Node.Text)))*store.Num(st["fontSize"], 19)+20)
	w *= o.Scale
	label.Box = [4]float64{cx - w/2, cy - 18*o.Scale, w, 36 * o.Scale}
	return conn + s.shape(&label)
}
