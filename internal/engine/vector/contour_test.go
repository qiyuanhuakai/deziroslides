package vector

import (
	"math"
	"strings"
	"testing"
)

func TestContourAlignment(t *testing.T) {
	a := readContours("M0 0 h100 v100H0z M25 25 25 75 75 75 75 25 z")
	b := readContours("M100,100 100,0 0,0 0,100z M75 75 H25 V25 H75z")
	if len(a) != 2 || len(b) != 2 || winding(a[0].pts)*winding(b[0].pts) >= 0 {
		t.Fatal(a, b)
	}
	for i := range a {
		x, y := alignContour(a[i], b[i])
		if len(x) != 96 || len(y) != 96 {
			t.Fatal(x, y)
		}
		for j, v := range x {
			if v.sub(y[j]).length() > .00001 {
				t.Fatal("misaligned", i, j, v, y[j])
			}
		}
	}
	a = readContours("m1.5e1 0 a 5 5 0 0 1 -10 0 a5 5 0 0 1 10 0z")
	if len(a) != 1 || math.Abs(winding(a[0].pts)-50*math.Pi) > 1 {
		t.Fatal("arcs", a)
	}
	b = readContours("M0 20Q30 0 60 20 T120 20 C130 0 170 40 180 20 S230 0 240 20")
	if len(b) != 1 || b[0].closed {
		t.Fatal(b)
	}
	if x, _ := alignContour(a[0], b[0]); x != nil {
		t.Fatal("open/closed topology mismatch")
	}
	for _, d := range []string{"M0 0 Z 1 3", "L9 1", "M3 -x", "M4 4 L +Infinity 3", "M0 0 L1e1000 1", "M0 0 L. .", "M0 0Z,1", "M0 0A5 5 0 2 2 10 0", "M0 0" + strings.Repeat(" c0 1 1 1 2 2", 6000)} {
		if len(readContours(d)) > 0 {
			t.Fatal("accepted invalid path")
		}
	}
}
