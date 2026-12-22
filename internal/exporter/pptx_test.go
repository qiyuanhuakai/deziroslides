package exporter

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io/fs"
	"path"
	"strings"
	"testing"
)

func TestPowerPoint(t *testing.T) {
	var out bytes.Buffer
	if _, err := NewPowerPoint(&out, 6400, 100); err == nil {
		t.Fatal("impossible aspect ratio")
	}
	p, err := NewPowerPoint(&out, 160, 90)
	if err != nil {
		t.Fatal(err)
	}
	if p.Append(0, nil) == nil {
		t.Fatal("accepted empty frame")
	}
	var frames [2]bytes.Buffer
	for i := range frames {
		im := image.NewRGBA(image.Rect(0, 0, 160, 90))
		im.Set(0, 0, color.RGBA{R: uint8(i), A: 255})
		if err = png.Encode(&frames[i], im); err != nil {
			t.Fatal(err)
		}
		if p.Append(i+1, frames[i].Bytes()) == nil {
			t.Fatal("out of order frame")
		}
		if err = p.Append(i, frames[i].Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err = p.Close(); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len()))
	if err != nil {
		t.Fatal(err)
	}
	checkPPTX(t, z, 2)
	for i := range frames {
		data, err := fs.ReadFile(z, fmt.Sprintf("ppt/media/image%d.png", i+1))
		if err != nil || !bytes.Equal(data, frames[i].Bytes()) {
			t.Fatal("wrong embedded image", i, err)
		}
	}
}

func checkPPTX(t *testing.T, z *zip.Reader, count int) {
	t.Helper()
	var slides, images int
	for _, part := range z.File {
		name := part.Name
		if strings.HasPrefix(name, "ppt/slides/slide") {
			slides++
		}
		if strings.HasSuffix(name, ".png") {
			images++
			continue
		}
		data, err := fs.ReadFile(z, name)
		if err != nil || bytes.Contains(data, []byte("SPEAKER_PRIVATE")) || strings.Contains(name, "notesSlides") {
			t.Fatal(name, err)
		}
		var doc struct {
			Links []struct {
				Target string `xml:"Target,attr"`
			} `xml:"Relationship"`
		}
		if err := xml.Unmarshal(data, &doc); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, link := range doc.Links {
			target := path.Join(path.Dir(path.Dir(name)), link.Target)
			if _, err := fs.Stat(z, target); err != nil {
				t.Fatalf("%s: %v", name, err)
			}
		}
	}
	if slides != count || images != count {
		t.Fatalf("expected %d slides, got %d slides and %d images", count, slides, images)
	}
}
