// Command resources creates our icon and Windows version resources during
// packaging. The geometry matches the slide stack on the native toolbar.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"log"
	"math"
	"os"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
	"golang.org/x/image/draw"
)

func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}
func logo() image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 1024, 1024))
	for i := range 1024 {
		for j := range 1024 {
			x, y := (float64(i)+.5)/1024, (float64(j)+.5)/1024
			if math.Hypot(max(0, math.Abs(x-.5)-.25), max(0, math.Abs(y-.5)-.25)) > .224 {
				continue
			}
			c := color.RGBA{uint8(65 + 35*x - 30*y), uint8(109 - 48*y), uint8(245 - 24*y), 255}
			dx := math.Abs(x - .5)
			if dx <= .32 {
				if math.Abs(y-.327)+dx*.464 < .149 {
					c = color.RGBA{255, 255, 255, 255}
				}
				if math.Abs(y-.612+dx*.464) < .038 {
					c = color.RGBA{202, 230, 255, 255}
				}
				if math.Abs(y-.772+dx*.464) < .038 {
					c = color.RGBA{141, 246, 234, 255}
				}
			}
			img.SetRGBA(i, j, c)
		}
	}
	out := image.NewRGBA(image.Rect(0, 0, 256, 256))
	draw.CatmullRom.Scale(out, out.Bounds(), img, img.Bounds(), draw.Src, nil)
	return out
}
func main() {
	art := logo()
	if len(os.Args) == 1 {
		f, e := os.Create("docs/icon.png")
		must(e)
		must(png.Encode(f, art))
		must(f.Close())
		return
	}
	arch, tag := os.Args[1], os.Args[2]
	var n [4]uint16
	_, e := fmt.Sscanf(tag, "%d.%d.%d", &n[0], &n[1], &n[2])
	must(e)
	rs := winres.ResourceSet{}
	icon, e := winres.NewIconFromResizedImage(art, nil)
	must(e)
	must(os.MkdirAll("build", 0755))
	ico, e := os.Create("build/DeziroSlides.ico")
	must(e)
	must(icon.SaveICO(ico))
	must(ico.Close())
	must(rs.SetIcon(winres.ID(1), icon))
	documentIcons(&rs)
	vi := version.Info{FileVersion: n, ProductVersion: n}
	vi.Set(0, version.ProductName, "DeziroSlides")
	vi.Set(0, version.FileDescription, "DeziroSlides")
	vi.Set(0, version.ProductVersion, tag)
	vi.Set(0, version.FileVersion, tag)
	vi.Set(0, version.OriginalFilename, "DeziroSlides.exe")
	rs.SetVersionInfo(vi)
	rs.SetManifest(winres.AppManifest{DPIAwareness: winres.DPIPerMonitorV2, LongPathAware: true, UseCommonControlsV6: true})
	f, e := os.Create("slides_windows_" + arch + ".syso")
	must(e)
	must(rs.WriteObject(f, winres.Arch(arch)))
	must(f.Close())
}
