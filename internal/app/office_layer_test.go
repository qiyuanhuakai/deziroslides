package app

import (
	"archive/zip"
	"bytes"
	"io/fs"
	"slices"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/exporter"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestOfficeLayerPreservesText(t *testing.T) {
	doc, err := store.NewExample("layers", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := exporter.PlanDelivery(p, "pptx", exporter.Options{PPTXMode: "editable", PPTXText: "editable", States: "final"})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	if _, err = writeEditable(t.Context(), d, &b); err != nil {
		t.Fatal(err)
	}
	slides := d.OfficeReport["pages"].([]O)
	if len(slides) != 1 || slides[0]["wholePage"] != false {
		t.Fatal("expected one editable page", d.OfficeReport["mode"])
	}
	var sources []string
	for _, object := range slides[0]["objects"].([]O) {
		if object["reason"] == "PPTX_COMPOSITE" {
			sources = append(sources, object["includes"].([]string)...)
		}
	}
	slices.Sort(sources)
	if strings.Join(sources, ",") != "cursor,end,panel,start,wave" {
		t.Fatal("layer coverage", sources, slides[0]["objects"])
	}
	zipFile, err := zip.NewReader(bytes.NewReader(b.Bytes()), int64(b.Len()))
	if err != nil {
		t.Fatal(err)
	}
	body, err := fs.ReadFile(zipFile, "ppt/slides/slide1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(body, []byte("遮罩只限制光晕")) || bytes.Count(body, []byte("<p:pic>")) != 3 || bytes.Count(body, []byte("<p:sp>")) < 8 {
		t.Fatal("missing native text or wrong fallback count", bytes.Count(body, []byte("<p:pic>")), bytes.Count(body, []byte("<p:sp>")))
	}
}
