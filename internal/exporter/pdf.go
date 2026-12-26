package exporter

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf16"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
)

// NativePDF uses the actual MyGo page for appearance, with a searchable
// Unicode layer positioned by the same shaped lines. It embeds no client
// fonts, source markup, offstage notes, document metadata or remote URLs.
// Pages are compressed independently so only one bitmap is live at a time.
type NativePDF struct {
	buf      bytes.Buffer
	offsets  []int
	pages    []int
	alphabet map[rune]int
	glyphs   []rune
	faces    []int
}

func NewNativePDF() *NativePDF {
	p := &NativePDF{offsets: make([]int, 3), alphabet: map[rune]int{}}
	p.buf.WriteString("%PDF-1.7\n%\xe2\xe3\xcf\xd3\n")
	p.obj(1, "<< /Type /Catalog /Pages 2 0 R >>")
	return p
}

func (p *NativePDF) reserve() int {
	p.offsets = append(p.offsets, 0)
	return len(p.offsets) - 1
}
func (p *NativePDF) obj(id int, body string) {
	p.offsets[id] = p.buf.Len()
	fmt.Fprintf(&p.buf, "%d 0 obj\n%s\nendobj\n", id, body)
}
func (p *NativePDF) stream(attrs string, data []byte) int {
	n := p.reserve()
	p.offsets[n] = p.buf.Len()
	fmt.Fprintf(&p.buf, "%d 0 obj\n<< %s /Length %d >>\nstream\n", n, attrs, len(data))
	p.buf.Write(data)
	p.buf.WriteString("\nendstream\nendobj\n")
	return n
}

type pdfLine struct {
	x, y, endX, endY, height float32
	text                     []rune
}

func (p *NativePDF) layer(out *bytes.Buffer, l pdfLine, pageH float32) {
	if len(l.text) == 0 || l.height <= 0 {
		return
	}
	dx, dy := (l.endX-l.x)/float32(len(l.text)), (l.y-l.endY)/float32(len(l.text))
	width := float32(math.Hypot(float64(dx), float64(dy)))
	if width < .0001 {
		return
	}
	fmt.Fprintf(out, "BT 3 Tr %.6f %.6f %.6f %.6f %.4f %.4f Tm\n", dx, dy, -dy/width*l.height, dx/width*l.height, l.x, pageH-l.y)
	font := -1
	const hexdigits = "0123456789ABCDEF"
	for _, ch := range l.text {
		n, ok := p.alphabet[ch]
		if !ok {
			n = len(p.glyphs)
			if n%255 == 0 {
				p.faces = append(p.faces, p.reserve())
			}
			p.glyphs = append(p.glyphs, ch)
			p.alphabet[ch] = n
		}
		if next := n / 255; next != font {
			if font >= 0 {
				out.WriteString("> Tj\n")
			}
			font = next
			fmt.Fprintf(out, "/T%d 1 Tf <", font)
		}
		code := byte(n%255 + 1)
		out.WriteByte(hexdigits[code>>4])
		out.WriteByte(hexdigits[code&15])
	}
	out.WriteString("> Tj ET\n")
}

// Text only comes from visible line ranges. A pane's clipping window
// bounds its text just as it bounds the painted child.
func (p *NativePDF) text(out *bytes.Buffer, f *stage.Frame, r *stage.Renderer, x, y, z, pageH float32, clip [4]float32) {
	for _, n := range f.Nodes {
		if n.Alpha <= .01 || n.Kind == "image" || n.Kind == "svg" || n.Kind == "edge" || n.Kind == "chart" || n.Kind == "table" || n.Kind == "equation" || n.Kind == "figure" || n.Text == "" || n.Mask != "" {
			continue
		}
		raw, m, ins := r.MeasuredText(n)
		str := []rune(raw)
		for _, l := range m.Lines {
			if l.Start < 0 || l.End > len(str) || l.End <= l.Start || l.Width <= 0 || l.Height <= 0 {
				continue
			}
			line := str[l.Start:l.End]
			for len(line) > 0 && (line[len(line)-1] == '\n' || line[len(line)-1] == '\r') {
				line = line[:len(line)-1]
			}
			if len(line) == 0 {
				continue
			}
			lx, ly := l.X+float32(ins[0]), l.Baseline+float32(ins[1])
			if n.Style["clip"] == true && (ly < 0 || ly > n.Height || lx+l.Width > n.Width+1) {
				continue
			}
			ax, ay := n.Point(lx, ly)
			bx, by := n.Point(lx+l.Width, ly)
			cx, cy := n.Point(lx, ly-l.Height)
			ah := float32(math.Hypot(float64(cx-ax), float64(cy-ay))) * z * .84
			ax, ay, bx, by = x+z*ax, y+z*ay, x+z*bx, y+z*by
			if min(ax, bx) < clip[0]-1 || max(ax, bx) > clip[0]+clip[2]+1 || min(ay, by) < clip[1] || max(ay, by) > clip[1]+clip[3] {
				continue
			}
			p.layer(out, pdfLine{ax, ay, bx, by, ah, line}, pageH)
		}
	}
	for _, v := range f.Panes {
		if v.Missing || v.Frame == nil || v.Opacity <= .01 || v.Pose[2] <= 0 {
			continue
		}
		c := v.Clip
		left, top := max(clip[0], x+z*c[0]), max(clip[1], y+z*c[1])
		right, bottom := min(clip[0]+clip[2], x+z*(c[0]+c[2])), min(clip[1]+clip[3], y+z*(c[1]+c[3]))
		if right > left && bottom > top {
			p.text(out, v.Frame, r, x+z*v.Pose[0], y+z*v.Pose[1], z*v.Pose[2], pageH, [4]float32{left, top, right - left, bottom - top})
		}
	}
}

func (p *NativePDF) Add(ctx context.Context, f *stage.Frame, r *stage.Renderer, w, h int) error {
	if w <= 0 || h <= 0 || f.Width <= 0 || f.Height <= 0 {
		return fmt.Errorf("EMPTY_VIEWPORT")
	}
	if w <= 1920 && h <= 1280 {
		w *= 2
		h *= 2
	}
	img := r.Render(&stage.Delta{Frame: *f}, w, h)
	if img == nil || img.Bounds().Dx() != w || img.Bounds().Dy() != h {
		return fmt.Errorf("STAGE_SURFACE")
	}
	var data bytes.Buffer
	zw, _ := zlib.NewWriterLevel(&data, zlib.BestSpeed)
	row := make([]byte, 3*w+1)
	row[0] = 1 // PNG sub predictor: preserves fine type and flat fills losslessly.
	for j := 0; j < h; j++ {
		if j%128 == 0 {
			if err := ctx.Err(); err != nil {
				return err
			}
		}
		pix := img.Pix[j*img.Stride:][:w*4]
		var red, green, blue byte
		for i := 0; i < w; i++ {
			c := pix[i*4 : i*4+4]
			row[1+i*3], row[2+i*3], row[3+i*3] = c[0]-red, c[1]-green, c[2]-blue
			red, green, blue = c[0], c[1], c[2]
		}
		if _, err := zw.Write(row); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	image := p.stream(fmt.Sprintf("/Type /XObject /Subtype /Image /Width %d /Height %d /ColorSpace /DeviceRGB /BitsPerComponent 8 /Filter /FlateDecode /DecodeParms << /Predictor 15 /Colors 3 /BitsPerComponent 8 /Columns %d >>", w, h, w), data.Bytes())
	var content bytes.Buffer
	// 96 logical pixels to 72 PostScript points, regardless of display DPI.
	fmt.Fprintf(&content, "q .75 0 0 .75 0 0 cm q %.4f 0 0 %.4f 0 0 cm /PageImage Do Q\n", f.Width, f.Height)
	p.text(&content, f, r, 0, 0, 1, f.Height, [4]float32{0, 0, f.Width, f.Height})
	content.WriteString("Q\n")
	contents := p.stream("", content.Bytes())
	var fonts strings.Builder
	for i, id := range p.faces {
		fmt.Fprintf(&fonts, "/T%d %d 0 R ", i, id)
	}
	page := p.reserve()
	p.obj(page, fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 %.4f %.4f] /Resources << /XObject << /PageImage %d 0 R >> /Font << %s >> >> /Contents %d 0 R >>", f.Width*.75, f.Height*.75, image, fonts.String(), contents))
	p.pages = append(p.pages, page)
	return nil
}

func (p *NativePDF) font(id, blank int, glyphs []rune) {
	// A blank Type 3 subset supplies advances and Unicode extraction. Glyph
	// outlines are already painted into the appearance, even in non-Latin
	// scripts or when a viewer lacks the author's system font.
	var cmap bytes.Buffer
	var names, widths, procs strings.Builder
	cmap.WriteString("/CIDInit /ProcSet findresource begin 12 dict begin begincmap\n/CIDSystemInfo << /Registry (Adobe) /Ordering (UCS) /Supplement 0 >> def\n/CMapName /DeziroText def /CMapType 2 def\n1 begincodespacerange\n<01> <FF>\nendcodespacerange\n")
	for i, ch := range glyphs {
		if i%100 == 0 {
			fmt.Fprintf(&cmap, "%d beginbfchar\n", min(100, len(glyphs)-i))
		}
		fmt.Fprintf(&cmap, "<%02X> <", i+1)
		for _, u := range utf16.Encode([]rune{ch}) {
			fmt.Fprintf(&cmap, "%04X", u)
		}
		cmap.WriteString(">\n")
		if (i+1)%100 == 0 || i == len(glyphs)-1 {
			cmap.WriteString("endbfchar\n")
		}
		fmt.Fprintf(&names, "/g%d ", i+1)
		fmt.Fprintf(&procs, "/g%d %d 0 R ", i+1, blank)
		widths.WriteString("1000 ")
	}
	cmap.WriteString("endcmap CMapName currentdict /CMap defineresource pop end end\n")
	c := p.stream("", cmap.Bytes())
	p.obj(id, fmt.Sprintf("<< /Type /Font /Subtype /Type3 /FirstChar 1 /LastChar %d /FontBBox [0 -200 1000 800] /FontMatrix [.001 0 0 .001 0 0] /Encoding << /Type /Encoding /Differences [1 %s] >> /CharProcs << %s >> /Widths [%s] /ToUnicode %d 0 R /Resources << >> >>", len(glyphs), names.String(), procs.String(), widths.String(), c))
}
func (p *NativePDF) Finish() []byte {
	if len(p.faces) > 0 {
		blank := p.stream("", []byte("1000 0 d0\n"))
		for i, id := range p.faces {
			p.font(id, blank, p.glyphs[i*255:min((i+1)*255, len(p.glyphs))])
		}
	}
	var kids strings.Builder
	for _, id := range p.pages {
		fmt.Fprintf(&kids, "%d 0 R ", id)
	}
	p.obj(2, fmt.Sprintf("<< /Type /Pages /Count %d /Kids [%s] >>", len(p.pages), kids.String()))
	xref := p.buf.Len()
	fmt.Fprintf(&p.buf, "xref\n0 %d\n0000000000 65535 f \n", len(p.offsets))
	for _, offset := range p.offsets[1:] {
		fmt.Fprintf(&p.buf, "%010d 00000 n \n", offset)
	}
	fmt.Fprintf(&p.buf, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(p.offsets), xref)
	return p.buf.Bytes()
}
