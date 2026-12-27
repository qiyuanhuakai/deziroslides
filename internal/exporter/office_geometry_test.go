package exporter

import (
	"encoding/xml"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"strings"
	"testing"
)

func TestOfficeGeometry(t *testing.T) {
	n := stage.Node{Kind: "shape", Width: 100, Height: 90, Geometry: &stage.ShapeGeometry{Ports: [][2]float32{{.5, 0}, {1, .43}}, Ops: [][]float32{{0, 0, 0}, {1, 45, 60}, {3, 90, 12, 12, 17, 60, 90}, {2, 27, 30, 100, 90}, {4}}}}
	s := localGeometry(&OfficeObject{Node: n})
	if !strings.Contains(s, "<a:cubicBezTo>") || strings.Count(s, "<a:cxn ") != 2 || !strings.Contains(s, "<a:quadBezTo>") {
		t.Fatal(s)
	}
	if err := xml.Unmarshal([]byte(s), new(any)); err != nil {
		t.Fatal(err)
	}
	n = stage.Node{Kind: "edge", Path: [7]float32{0, 5, 60, 45, 100, 90}, Route: [][2]float32{{60, 5}, {60, 90}}}
	s = wireGeometry(&OfficeObject{Node: n, Box: [4]float64{0, 5, 100, 85}})
	if strings.Count(s, "<a:lnTo>") != 3 || strings.Contains(s, "quadBezTo") {
		t.Fatal(s)
	}
}
