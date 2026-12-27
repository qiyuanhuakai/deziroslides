package exporter

import (
	"cmp"
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

// A measured pane is still in the child scene's coordinates. Both adapters
// send these records through the same clipping, naming and placement pass.
type OfficePane struct {
	Pane       stage.Pane
	Background string
	Step       int
	Objects    []*OfficeObject
}

func (v *OfficePane) prefix() string { return "view/" + v.Pane.ID + "/" }
func (v *OfficePane) id(id string) string {
	if id == "" {
		return ""
	}
	return v.prefix() + "object/" + id
}

func (v *OfficePane) place(o *OfficeObject) {
	pane := &v.Pane
	dx, dy, k := pane.Pose[0], pane.Pose[1], pane.Pose[2]
	n := &o.Node
	o.ViewID, o.ViewScene, o.LocalID = pane.ID, pane.SceneID, n.ID
	n.Alpha *= pane.Opacity
	// Keep the local transform for isolated rasterization. Projected
	// geometry and connections are written in the parent coordinate space.
	n.ID, n.From, n.To = v.id(n.ID), v.id(n.From), v.id(n.To)
	o.Name = cmp.Or(n.Name, o.Name, o.LocalID)
	o.Parents = make([]string, len(n.Parents))
	for i, parent := range n.Parents {
		o.Parents[i] = v.id(parent)
	}
	b := n.Box
	n.Box = [4]float32{dx + k*b[0], dy + k*b[1], k * b[2], k * b[3]}
	for j, q := range n.Quad {
		n.Quad[j] = [2]float32{dx + k*q[0], dy + k*q[1]}
	}
	if n.Kind == "edge" {
		if n.Route != nil {
			q := make([][2]float32, len(n.Route))
			for j, a := range n.Route {
				q[j] = [2]float32{dx + k*a[0], dy + k*a[1]}
			}
			n.Route = q
		}
		for j := 0; j < 6; j += 2 {
			n.Path[j], n.Path[j+1] = dx+k*n.Path[j], dy+k*n.Path[j+1]
		}
	}
	for _, part := range o.Parts {
		p := part.Box
		part.Box = [4]float64{float64(dx) + float64(k)*p[0], float64(dy) + float64(k)*p[1], float64(k) * p[2], float64(k) * p[3]}
		part.Scale *= float64(k)
		part.Node.Alpha *= pane.Opacity
	}
}

func officeColor(c s.Color) string {
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}

func (v *OfficePane) decoration(id string, b ui.Rect, style O) *OfficeObject {
	x, y, w, h := b.X, b.Y, b.W, b.H
	name := cmp.Or(v.Pane.Title, v.Pane.ID)
	n := stage.Node{ID: v.prefix() + id, Name: name + " · " + id, Kind: "shape", Shape: "rect", Alpha: 1, Box: [4]float32{x, y, w, h}, Width: w, Height: h, Style: style,
		Quad: [4][2]float32{{x, y}, {x + w, y}, {x + w, y + h}, {x, y + h}}, Transform: [8]float32{1, 0, 0, 1, x, y}}
	return &OfficeObject{Node: n, ViewID: v.Pane.ID, ViewScene: v.Pane.SceneID, Decoration: true}
}

// Generated labels are plain text. They never inherit a hidden HTML body
// or the unscaled content of a clipped child.
func (v *OfficePane) label(l stage.PaneLabel) *OfficeObject {
	color := officeColor(l.Ink)
	size := float64(l.Size)
	if l.Kind == "title" || l.Kind == "caption" {
		var units float64
		for _, r := range l.Text {
			if r > 255 {
				units += 1.04
			} else {
				units += .61
			}
		}
		size = min(size, float64(l.Box.W)/max(1, units), float64(l.Box.H)/1.25)
	}
	obj := v.decoration(l.Kind, l.Box, O{"fontSize": size, "fontWeight": float64(l.Weight), "textAlign": l.Align, "verticalAlign": "center", "color": color})
	obj.Node.Kind, obj.Node.Text = "text", l.Text
	obj.Node.Shape = ""
	obj.Text = &OfficeText{Vertical: "center"}
	for _, line := range strings.Split(l.Text, "\n") {
		obj.Text.Paragraphs = append(obj.Text.Paragraphs, OfficeParagraph{Align: l.Align, LineHeight: 1.1, Runs: []OfficeRun{{Text: line, Size: size, Color: color, Family: "Segoe UI", Bold: l.Weight >= 600}}})
	}
	return obj
}

// Camera projection can put an otherwise empty text margin a fraction of
// a pixel outside a pane. Only allow this rounding error when the measured
// text itself is completely inside the selected viewport.
func (o *OfficeObject) insetText(clip [4]float32) bool {
	n, t := &o.Node, o.TextBounds
	b := n.Box
	if n.Kind != "text" || t == nil || o.Text == nil || n.Width <= 0 || n.Height <= 0 || n.Crop || n.Back {
		return false
	}
	if n.Mask != "" && n.Mask != "none" || n.Style["shadow"] != nil && n.Style["shadow"] != false {
		return false
	}
	for _, key := range []string{"bg", "fill", "border"} {
		if v, ok := n.Style[key].(string); ok {
			if _, a := colorValue(v, 1); a > 0 {
				return false
			}
		}
	}
	if math.Abs(float64(n.Quad[1][1]-n.Quad[0][1])) > .001 || math.Abs(float64(n.Quad[3][0]-n.Quad[0][0])) > .001 || n.Quad[1][0] <= n.Quad[0][0] || n.Quad[3][1] <= n.Quad[0][1] {
		return false
	}
	if b[0] < clip[0]-.25 || b[1] < clip[1]-.25 || b[0]+b[2] > clip[0]+clip[2]+.25 || b[1]+b[3] > clip[1]+clip[3]+.25 {
		return false
	}
	x, y := float64(b[0]), float64(b[1])
	sx, sy := float64(b[2]/n.Width), float64(b[3]/n.Height)
	return t[2] > t[0] && t[3] > t[1] && x+t[0]*sx >= float64(clip[0]) && y+t[1]*sy >= float64(clip[1]) && x+t[2]*sx <= float64(clip[0]+clip[2]) && y+t[3]*sy <= float64(clip[1]+clip[3])
}

func (page *OfficePage) expandPanes(language string) {
	for i := range page.Panes {
		v := &page.Panes[i]
		a := &v.Pane
		if a.Opacity <= .0001 || a.Box[2] <= 0 || a.Box[3] <= 0 {
			continue
		}
		page.ViewInfo = append(page.ViewInfo, O{"id": a.ID, "scene": a.SceneID, "step": v.Step, "missing": a.Missing})
		if a.Frame == nil {
			a.Frame = &stage.Frame{Background: v.Background}
		}
		none := "No matching step"
		if language == "zh" {
			none = "无对应步骤"
		}
		chrome := a.Chrome(1, none)
		cell := ui.Rect{X: a.Box[0], Y: a.Box[1], W: a.Box[2], H: a.Box[3]}
		bg := v.decoration("background", cell, O{"fill": officeColor(chrome.Fill), "border": officeColor(chrome.Border), "borderWidth": .85, "radius": float64(chrome.Radius)})
		page.Objects = append(page.Objects, bg)
		clip := a.Clip
		clip[0], clip[1] = max(0, clip[0], a.Box[0]), max(0, clip[1], a.Box[1])
		clip[2] = min(float32(page.Width), a.Clip[0]+a.Clip[2], a.Box[0]+a.Box[2]) - clip[0]
		clip[3] = min(float32(page.Height), a.Clip[1]+a.Clip[3], a.Box[1]+a.Box[3]) - clip[1]
		if !a.Missing && clip[2] > 0 && clip[3] > 0 && a.Pose[2] > 0 {
			for _, obj := range v.Objects {
				if obj == nil || obj.Node.ComparisonOnly || obj.Node.Alpha < .0001 {
					continue
				}
				v.place(obj)
				b := obj.Node.Box
				if b[0] >= clip[0]+clip[2] || b[1] >= clip[1]+clip[3] || b[0]+b[2] <= clip[0] || b[1]+b[3] <= clip[1] {
					continue
				}
				obj.Clip = &clip
				obj.Pose = a.Pose
				// Never embed the unseen portion of an image or text box.
				if (b[0] < clip[0]-.01 || b[1] < clip[1]-.01 || b[0]+b[2] > clip[0]+clip[2]+.01 || b[1]+b[3] > clip[1]+clip[3]+.01) && !obj.insetText(clip) {
					obj.Reason = "PPTX_CLIPPED"
					obj.Node.Name, obj.Node.Alt = "", ""
					obj.Name = obj.LocalID
				}
				page.Objects = append(page.Objects, obj)
			}
		}
		for _, label := range chrome.Labels {
			page.Objects = append(page.Objects, v.label(label))
		}
		if line := chrome.Divider; line.W > 0 {
			page.Objects = append(page.Objects, v.decoration("rule", line, O{"fill": officeColor(chrome.Rule), "radius": 0.}))
		}
	}
	page.Panes = nil
}

// Layer coordinates are rounded inward at viewport boundaries to prevent
// adjacent panes or off-viewport data from appearing in a picture layer.
func (o *OfficeObject) LayerBounds(k, x, y float64) (l, t, right, bottom int) {
	b := o.Clip
	return int(math.Ceil(x + float64(b[0])*k)), int(math.Ceil(y + float64(b[1])*k)), int(math.Floor(x + float64(b[0]+b[2])*k)), int(math.Floor(y + float64(b[1]+b[3])*k))
}

// Keep slide, view and scene namespaces separate, including when several
// views deliberately show the same scene at different steps.
func (o *OfficeObject) viewKey() string {
	if o.LocalID == "" {
		return ""
	}
	return o.ViewScene + "/" + o.LocalID
}
