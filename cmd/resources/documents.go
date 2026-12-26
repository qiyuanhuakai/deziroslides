package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"

	"github.com/tc-hib/winres"
	"golang.org/x/image/draw"
)

// The same three drawings become Windows icon groups and Linux MIME icons.
// Distinct silhouettes inside the page survive small, monochrome previews.
func documentIcon(i int) image.Image {
	ink := []color.RGBA{{53, 47, 122, 255}, {110, 76, 187, 255}, {10, 130, 128, 255}}[i]
	light := color.RGBA{uint8(205 + int(ink.R)/6), uint8(211 + int(ink.G)/7), uint8(217 + int(ink.B)/7), 255}
	paper := color.RGBA{246, 249, 255, 255}
	frame := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	rounded := func(x, y, x0, y0, x1, y1, r float64) bool {
		return math.Hypot(max(x0+r-x, 0, x-x1+r), max(y0+r-y, 0, y-y1+r)) <= r
	}
	for py := range 1024 {
		for px := range 1024 {
			x, y := (float64(px)+.5)/1024, (float64(py)+.5)/1024
			if !rounded(x, y, .12, .035, .88, .965, .087) || x-y > .615 {
				continue
			}
			c := ink
			if rounded(x, y, .155, .07, .845, .93, .058) && x-y < .565 {
				c = paper
			}
			if x > .60 && y < .315 {
				c = ink
				if x > .636 && y < .28 && x-y < .565 {
					c = light
				}
			}
			if rounded(x, y, .22, .19, .50, .229, .019) {
				c = ink
			}
			if rounded(x, y, .22, .272, .43, .307, .016) {
				c = light
			}
			if y > .365 {
				c = ink
			}
			switch i {
			case 0:
				if rounded(x, y, .211, .47, .789, .766, .041) {
					c = paper
				}
				if x > .442 && x < .612 && math.Abs(y-.637) < (.612-x)*.635 {
					c = ink
				}
				if rounded(x, y, .193, .456, .807, .524, .034) {
					c = color.RGBA{119, 223, 207, 255}
				}
				if y >= .766 && y < .883 && math.Abs(math.Abs(x-.5)-(y-.732)*.87) < .036 {
					c = light
				}
			case 1:
				for j := range 4 {
					u, v := float64(j%2)*.277+.24, float64(j/2)*.215+.468
					if rounded(x, y, u, v, u+.24, v+.18, .027) {
						c = paper
						if j == 0 || j == 3 {
							c = light
						}
					}
				}
			case 2:
				r := math.Hypot(x-.5, y-.665)
				if math.Abs(r-.208) < .020 || x > .445 && x < .626 && math.Abs(y-.665) < (.626-x)*.635 {
					c = paper
				}
			}
			frame.SetRGBA(px, py, c)
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, 256, 256))
	draw.CatmullRom.Scale(out, out.Bounds(), frame, frame.Bounds(), draw.Src, nil)
	return out
}
func documentIcons(rs *winres.ResourceSet) {
	for i, ext := range []string{"dzs", "dzst", "dzss"} {
		original := documentIcon(i)
		file, e := os.Create("build/" + ext + ".png")
		must(e)
		must(png.Encode(file, original))
		must(file.Close())
		group, e := winres.NewIconFromResizedImage(original, nil)
		must(e)
		must(rs.SetIcon(winres.ID(i+2), group))
	}
}
