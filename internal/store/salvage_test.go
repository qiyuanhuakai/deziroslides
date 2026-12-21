package store

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
)

func TestRescue(t *testing.T) {
	d := NewPresentation()
	if e := DuplicatePage(d, "p1", "p2", "s2", false, O{}); e != nil {
		t.Fatal(e)
	}
	a, e := Resource("bad.png", "image/png", "", sizedPNG(t, 0))
	if e != nil {
		t.Fatal(e)
	}
	d["assets"] = []any{a}
	Obj(Find(d, "scenes", "s1")["base"])["elements"] = []any{O{"id": "i", "type": "image", "assetId": a["id"], "x": 0, "y": 0, "w": 64, "h": 64}}
	src := filepath.Join(t.TempDir(), "data.dzs")
	pkg := dzs.New(dzs.Presentation)
	pkg.Previews = map[string][]byte{dzs.Cover: {1, 2, 3, 4, 5, 6}}
	if e := WriteProject(t.Context(), dzs.Transaction{Path: src}, d, pkg); e != nil {
		t.Fatal(e)
	}
	original := readDisk(t, src)
	z, e := dzs.Open(src)
	if e != nil {
		t.Fatal(e)
	}
	if e = z.ReadIndex(); e != nil {
		t.Fatal(e)
	}
	media := Str(Obj(List(z.Index["assets"])[0])["path"])
	for _, key := range []string{media, "remove", dzs.Manifest, dzs.Document, "slides/00000001.msgpack", "scenes/00000001.msgpack", dzs.Cover} {
		t.Run(key, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "fault.dzs")
			data := slices.Clone(original)
			if key == "remove" {
				var buf bytes.Buffer
				w := zip.NewWriter(&buf)
				if e := w.Copy(z.Files[dzs.Manifest]); e != nil {
					t.Fatal(e)
				}
				for name, f := range z.Files {
					if name != media && name != dzs.Manifest {
						if e := w.Copy(f); e != nil {
							t.Fatal(e)
						}
					}
				}
				if e := w.Close(); e != nil {
					t.Fatal(e)
				}
				data = buf.Bytes()
			} else {
				f := z.Files[key]
				off, e := f.DataOffset()
				if e != nil {
					t.Fatal(e)
				}
				data[off+int64(f.CompressedSize64)/2] ^= 0xcc
			}
			if e := os.WriteFile(path, data, 0600); e != nil {
				t.Fatal(e)
			}
			_, err := OpenProject(path, true)
			if key == dzs.Cover {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			if err == nil {
				t.Fatal("corruption ignored")
			}
			salvaged, err := Salvage(t.Context(), path, nil)
			if key == dzs.Manifest || key == dzs.Document {
				if err == nil || salvaged != nil {
					t.Fatal("invented global index")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(salvaged.Recovered, []string{"p2"}) || len(salvaged.Issues) != 1 || !slices.Equal(salvaged.Issues[0].Pages, []string{"p1"}) {
				t.Fatal(salvaged)
			}
			s := &Store{}
			s.Adopt(salvaged.Project)
			if e := s.SaveProject(t.Context(), path, SaveOptions{Overwrite: true}); e == nil {
				t.Fatal("original overwritten")
			}
			if e := s.Save(filepath.Join(dir, "rescued.dzs")); e != nil {
				t.Fatal(e)
			}
			if key == media || key == "remove" {
				relink, e := Salvage(t.Context(), path, map[string]O{Str(a["id"]): a})
				if e != nil || len(relink.Recovered) != 2 || !relink.Issues[0].Repaired {
					t.Fatal(relink, e)
				}
				s.Adopt(relink.Project)
				if e := s.Save(filepath.Join(dir, "repaired.dzs")); e != nil {
					t.Fatal(e)
				}
			}
			if !bytes.Equal(data, readDisk(t, path)) {
				t.Fatal("source changed")
			}
		})
	}
}
