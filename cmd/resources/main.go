// Command resources creates our icon and Windows version resources during
// packaging. The same artwork is used on the native toolbar.
package main

import (
	"fmt"
	"image"
	"image/png"
	"log"
	"os"
	"strings"

	"github.com/tc-hib/winres"
	"github.com/tc-hib/winres/version"
)

func must(e error) {
	if e != nil {
		log.Fatal(e)
	}
}

// Keep the file version in sync with the installer comparison key.
func versionNumbers(tag string) [4]uint16 {
	base, rc, candidate := strings.Cut(tag, "-rc.")
	n := [4]uint16{3: 65535}
	_, err := fmt.Sscanf(base, "%d.%d.%d", &n[0], &n[1], &n[2])
	must(err)
	if candidate {
		_, err = fmt.Sscanf(rc, "%d", &n[3])
		must(err)
	}
	return n
}

func main() {
	art := logo(256)
	if len(os.Args) == 1 {
		f, e := os.Create("docs/icon.png")
		must(e)
		must(png.Encode(f, art))
		must(f.Close())
		return
	}
	arch, tag := os.Args[1], os.Args[2]
	n := versionNumbers(tag)
	rs := winres.ResourceSet{}
	must(os.MkdirAll("build", 0755))
	var images []image.Image
	for _, size := range logoSizes {
		im := art
		if size != 256 {
			im = logo(size)
		}
		images = append(images, im)
		f, err := os.Create(fmt.Sprintf("build/icon-%d.png", size))
		must(err)
		must(png.Encode(f, im))
		must(f.Close())
	}
	icon, e := winres.NewIconFromImages(images)
	must(e)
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
