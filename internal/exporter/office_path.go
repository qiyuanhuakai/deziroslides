package exporter

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const pathStart = `<a:custGeom><a:avLst/><a:gdLst/><a:ahLst/><a:cxnLst/><a:rect l="l" t="t" r="r" b="b"/><a:pathLst>`

func customPath(data string, width, height float64) string {
	return fmt.Sprintf(`%s<a:path w="%d" h="%d">%s</a:path></a:pathLst></a:custGeom>`, pathStart, max(1, int64(math.Round(width*1000))), max(1, int64(math.Round(height*1000))), data)
}
func pt(x, y float64) string {
	return fmt.Sprintf(`<a:pt x="%d" y="%d"/>`, int64(math.Round(x*1000)), int64(math.Round(y*1000)))
}
func projectedGeometry(o *OfficeObject) string {
	b := o.Box
	points := o.Node.Quad
	if o.Node.Shape == "diamond" {
		for i := range points {
			a, c := o.Node.Quad[i], o.Node.Quad[(i+1)%4]
			points[i] = [2]float32{(a[0] + c[0]) / 2, (a[1] + c[1]) / 2}
		}
	}
	shape := ""
	for i, v := range points {
		tag := "lnTo"
		if i == 0 {
			tag = "moveTo"
		}
		shape += "<a:" + tag + ">" + pt(float64(v[0])-b[0], float64(v[1])-b[1]) + "</a:" + tag + ">"
	}
	return customPath(shape+"<a:close/>", b[2], b[3])
}
func wireGeometry(o *OfficeObject) string {
	p, b := o.Node.Path, o.Box
	if len(o.Node.Route) > 0 {
		var body strings.Builder
		body.WriteString("<a:moveTo>" + pt(float64(p[0])-b[0], float64(p[1])-b[1]) + "</a:moveTo>")
		for _, a := range o.Node.Route {
			body.WriteString("<a:lnTo>" + pt(float64(a[0])-b[0], float64(a[1])-b[1]) + "</a:lnTo>")
		}
		body.WriteString("<a:lnTo>" + pt(float64(p[4])-b[0], float64(p[5])-b[1]) + "</a:lnTo>")
		return customPath(body.String(), b[2], b[3])
	}
	dot := func(i int) string { return pt(float64(p[i])-b[0], float64(p[i+1])-b[1]) }
	return customPath("<a:moveTo>"+dot(0)+"</a:moveTo><a:quadBezTo>"+dot(2)+dot(4)+"</a:quadBezTo>", b[2], b[3])
}

// Parse coordinate lists, not arbitrary SVG markup. Unsupported arcs,
// painted masks or transforms use the isolated vector/PNG rendering path.
var pathToken = regexp.MustCompile(`[a-zA-Z]|[+-]?(?:\d*\.\d+|\d+\.?)(?:[eE][+-]?\d+)?`)

func editablePath(p OfficePath) (string, bool) {
	if len(p.Data) > 512<<10 {
		return "", false
	}
	tokens := pathToken.FindAllString(p.Data, 32769)
	if len(tokens) == 0 || len(tokens) > 32768 || tokens[0] != "M" && tokens[0] != "m" {
		return "", false
	}
	m := p.Matrix
	if m == [6]float64{} {
		m = [6]float64{1, 0, 0, 1, 0, 0}
	}
	encode := func(x, y float64) string { return pt(m[0]*x+m[2]*y+m[4], m[1]*x+m[3]*y+m[5]) }
	var x, y, startX, startY, lastX, lastY float64
	op, prior := "", ""
	var b strings.Builder
	for i := 0; i < len(tokens); {
		if len(tokens[i]) == 1 && strings.ContainsAny(tokens[i], "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") {
			op = tokens[i]
			i++
		}
		code := strings.ToUpper(op)
		if code == "Z" {
			b.WriteString("<a:close/>")
			x, y = startX, startY
			op = ""
			prior = "Z"
			continue
		}
		count := map[string]int{"M": 2, "L": 2, "H": 1, "V": 1, "C": 6, "S": 4, "Q": 4, "T": 2}[code]
		if count == 0 || i+count > len(tokens) {
			return "", false
		}
		var args [6]float64
		for j := 0; j < count; j++ {
			v, e := strconv.ParseFloat(tokens[i], 64)
			if e != nil || math.Abs(v) > 1e8 {
				return "", false
			}
			i++
			if code != op {
				if j%2 == 1 || code == "V" {
					v += y
				} else {
					v += x
				}
			}
			args[j] = v
		}
		destX, destY := x, y
		if count > 1 {
			destX, destY = args[count-2], args[count-1]
		}
		if code == "V" {
			destY = args[0]
		}
		if code == "H" {
			destX = args[0]
		}
		tag, points := "lnTo", ""
		switch code {
		case "M":
			tag = "moveTo"
			startX, startY = destX, destY
			if op == "m" {
				op = "l"
			} else {
				op = "L"
			}
		case "C", "S":
			tag = "cubicBezTo"
			if code == "S" {
				cx, cy := x, y
				if prior == "C" || prior == "S" {
					cx, cy = 2*x-lastX, 2*y-lastY
				}
				points = encode(cx, cy)
			} else {
				points = encode(args[0], args[1])
			}
			lastX, lastY = args[count-4], args[count-3]
			points += encode(lastX, lastY)
		case "Q", "T":
			tag = "quadBezTo"
			cx, cy := args[0], args[1]
			if code == "T" {
				cx, cy = x, y
				if prior == "Q" || prior == "T" {
					cx, cy = 2*x-lastX, 2*y-lastY
				}
			}
			lastX, lastY = cx, cy
			points = encode(cx, cy)
		}
		x, y = destX, destY
		b.WriteString("<a:" + tag + ">" + points + encode(x, y) + "</a:" + tag + ">")
		prior = code
	}
	return b.String(), true
}
func validPaths(paths []OfficePath) bool {
	if len(paths) > 300 {
		return false
	}
	for _, v := range paths {
		if _, ok := editablePath(v); !ok {
			return false
		}
	}
	return len(paths) > 0
}
func (s *officeSlide) paths(o *OfficeObject) string {
	var items strings.Builder
	for i, v := range o.Paths {
		data, _ := editablePath(v)
		ref := *o
		if len(o.Paths) > 1 {
			ref.ShapeID = s.id()
			ref.Key += fmt.Sprint("/", i)
			ref.Name += fmt.Sprint(" ", i+1)
			ref.Match = ""
		}
		alpha := float64(o.Node.Alpha) * v.Alpha
		geometry := customPath(data, float64(o.Node.Width), float64(o.Node.Height))
		line := s.line("ln", v.Stroke, v.StrokeWidth*o.Scale, alpha, false)
		items.WriteString("<p:sp><p:nvSpPr>" + s.nv(&ref) + "<p:cNvSpPr/><p:nvPr/></p:nvSpPr><p:spPr>" + s.xfrm(o) + geometry + solid(v.Fill, alpha) + line + "</p:spPr></p:sp>")
		s.shapes++
	}
	if len(o.Paths) > 1 {
		return s.group(o, items.String())
	}
	return items.String()
}

// Build a normal editable DrawingML freeform, including connection sites.
// X/Y guides use the actual shape extent, independent of path coordinates.
func localGeometry(o *OfficeObject) string {
	g := o.Node.Geometry
	var data, defs, sites strings.Builder
	for i, q := range g.Ports {
		x, y := float64(q[0]), float64(q[1])
		angle := math.Mod(math.Atan2(y-.5, x-.5)*180/math.Pi+360, 360)
		fmt.Fprintf(&defs, `<a:gd name="sx%d" fmla="*/ w %d 100000"/><a:gd name="sy%d" fmla="*/ h %d 100000"/>`, i, int(math.Round(x*1e5)), i, int(math.Round(y*1e5)))
		fmt.Fprintf(&sites, `<a:cxn ang="%d"><a:pos x="sx%d" y="sy%d"/></a:cxn>`, int(angle*60000), i, i)
	}
	for _, op := range g.Ops {
		if op[0] == 4 {
			data.WriteString("<a:close/>")
			continue
		}
		tag := [...]string{"moveTo", "lnTo", "quadBezTo", "cubicBezTo"}[int(op[0])]
		data.WriteString("<a:" + tag + ">")
		for i := 1; i < len(op); i += 2 {
			data.WriteString(pt(float64(op[i]), float64(op[i+1])))
		}
		data.WriteString("</a:" + tag + ">")
	}
	out := customPath(data.String(), float64(o.Node.Width), float64(o.Node.Height))
	out = strings.Replace(out, "<a:gdLst/>", "<a:gdLst>"+defs.String()+"</a:gdLst>", 1)
	return strings.Replace(out, "<a:cxnLst/>", "<a:cxnLst>"+sites.String()+"</a:cxnLst>", 1)
}
