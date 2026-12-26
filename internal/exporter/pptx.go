package exporter

import (
	"archive/zip"
	"bytes"
	"fmt"
	"hash/crc32"
	"image/png"
	"io"
	"math"
	"strings"
)

// Picture slides preserve the renderer's composition. Stream one frame at a
// time into an OPC package. Notes are included only by explicit request.
type PowerPoint struct {
	office        *officeWriter
	notes         []int
	mediaFiles    map[string]string
	z             *zip.Writer
	width, height int
	cx, cy        int64
	count         int
	err           error
}

const (
	declaration = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`
	ns          = ` xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships" xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main"`
	group       = `<p:nvGrpSpPr><p:cNvPr id="1" name=""/><p:cNvGrpSpPr/><p:nvPr/></p:nvGrpSpPr><p:grpSpPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="0" cy="0"/><a:chOff x="0" y="0"/><a:chExt cx="0" cy="0"/></a:xfrm></p:grpSpPr>`
	mapping     = `<p:clrMapOvr><a:masterClrMapping/></p:clrMapOvr>`
)

func slideExtent(w, h int) (int64, int64, error) {
	const inch = 914400
	// PresentationML restricts both sides to 1..56 inches.
	scale := max(float64(inch)/float64(min(w, h)), min(float64(inch)/96, 56*float64(inch)/float64(max(w, h))))
	cx, cy := int64(math.Round(scale*float64(w))), int64(math.Round(scale*float64(h)))
	if min(cx, cy) < inch || max(cx, cy) > 56*inch {
		return 0, 0, fail("INVALID_SIZE", "viewport")
	}
	return cx, cy, nil
}
func NewPowerPoint(w io.Writer, width, height int) (*PowerPoint, error) {
	cx, cy, err := slideExtent(width, height)
	if err != nil {
		return nil, err
	}
	return &PowerPoint{z: zip.NewWriter(w), width: width, height: height, cx: cx, cy: cy}, nil
}
func (p *PowerPoint) part(path string, data []byte, method uint16) {
	if p.err != nil {
		return
	}
	var w io.Writer
	if method == zip.Store {
		// Some readers probe the first entry before parsing the central
		// directory. Supply the stored size and CRC in its local header.
		w, p.err = p.z.CreateRaw(&zip.FileHeader{Name: path, Method: method, ReaderVersion: 20, CreatorVersion: 20, CRC32: crc32.ChecksumIEEE(data), CompressedSize64: uint64(len(data)), UncompressedSize64: uint64(len(data))})
	} else {
		w, p.err = p.z.CreateHeader(&zip.FileHeader{Name: path, Method: method})
	}
	if p.err == nil {
		_, p.err = w.Write(data)
	}
}
func (p *PowerPoint) xml(path, content string) {
	p.part(path, []byte(declaration+content), zip.Deflate)
}
func (p *PowerPoint) relationships(path string, targets ...string) {
	var b strings.Builder
	b.WriteString(`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`)
	for i, target := range targets {
		kind, file, _ := strings.Cut(target, ":")
		scheme := "http://schemas.openxmlformats.org/officeDocument/2006/relationships/"
		if kind == "media" {
			scheme = "http://schemas.microsoft.com/office/2007/relationships/"
		}
		fmt.Fprintf(&b, `<Relationship Id="rId%d" Type="%s%s" Target="%s"/>`, i+1, scheme, kind, file)
	}
	p.xml(path, b.String()+"</Relationships>")
}
func (p *PowerPoint) Append(index int, frame []byte) error {
	return p.appendImage(index, frame, "")
}
func (p *PowerPoint) appendImage(index int, frame []byte, notes string) error {
	cfg, err := png.DecodeConfig(bytes.NewReader(frame))
	if err != nil || cfg.Width != p.width || cfg.Height != p.height || index != p.count {
		return fmt.Errorf("INVALID_FRAME")
	}
	p.count++
	n := p.count
	name := fmt.Sprintf("slide%d.xml", n)
	image := fmt.Sprintf("media/image%d.png", n)
	p.part("ppt/"+image, frame, zip.Store)
	p.slideRels(n, notes, []string{"slideLayout:../slideLayouts/slideLayout1.xml", "image:../" + image})
	p.xml("ppt/slides/"+name, fmt.Sprintf(`<p:sld%s><p:cSld><p:spTree>%s<p:pic>
 <p:nvPicPr><p:cNvPr id="2" name="DeziroSlides %d"/><p:cNvPicPr><a:picLocks noChangeAspect="1"/></p:cNvPicPr><p:nvPr/></p:nvPicPr>
 <p:blipFill><a:blip r:embed="rId2"/><a:stretch><a:fillRect/></a:stretch></p:blipFill>
 <p:spPr><a:xfrm><a:off x="0" y="0"/><a:ext cx="%d" cy="%d"/></a:xfrm><a:prstGeom prst="rect"><a:avLst/></a:prstGeom></p:spPr>
 </p:pic></p:spTree></p:cSld>%s</p:sld>`, ns, group, n, p.cx, p.cy, mapping))
	return p.err
}
func (p *PowerPoint) Close() error {
	if p.office != nil {
		if err := p.office.finish(); err != nil {
			return err
		}
	}
	if p.count == 0 {
		return fmt.Errorf("EMPTY_ROUTE")
	}
	p.relationships("_rels/.rels", "officeDocument:ppt/presentation.xml")
	p.relationships("ppt/slideMasters/_rels/slideMaster1.xml.rels", "slideLayout:../slideLayouts/slideLayout1.xml", "theme:../theme/theme1.xml")
	p.relationships("ppt/slideLayouts/_rels/slideLayout1.xml.rels", "slideMaster:../slideMasters/slideMaster1.xml")
	p.xml("ppt/slideLayouts/slideLayout1.xml", `<p:sldLayout`+ns+` type="blank" preserve="1"><p:cSld name="Blank"><p:spTree>`+group+`</p:spTree></p:cSld>`+mapping+`</p:sldLayout>`)
	p.xml("ppt/slideMasters/slideMaster1.xml", `<p:sldMaster`+ns+`><p:cSld><p:spTree>`+group+`</p:spTree></p:cSld>
 <p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/>
 <p:sldLayoutIdLst><p:sldLayoutId id="2147483649" r:id="rId1"/></p:sldLayoutIdLst></p:sldMaster>`)
	p.xml("ppt/theme/theme1.xml", pictureTheme())
	var types, ids strings.Builder
	types.WriteString(`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">
 <Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>
 <Default Extension="xml" ContentType="application/xml"/>
 <Default Extension="png" ContentType="image/png"/>
 <Default Extension="jpg" ContentType="image/jpeg"/>
 <Default Extension="svg" ContentType="image/svg+xml"/>
 <Default Extension="mp4" ContentType="video/mp4"/>
 <Override PartName="/ppt/theme/theme1.xml" ContentType="application/vnd.openxmlformats-officedocument.theme+xml"/>`)
	override := func(path, kind string) {
		fmt.Fprintf(&types, `<Override PartName="/ppt/%s" ContentType="application/vnd.openxmlformats-officedocument.presentationml.%s+xml"/>`, path, kind)
	}
	override("presentation.xml", "presentation.main")
	override("slideMasters/slideMaster1.xml", "slideMaster")
	override("slideLayouts/slideLayout1.xml", "slideLayout")
	rels := []string{"slideMaster:slideMasters/slideMaster1.xml"}
	for i := 1; i <= p.count; i++ {
		name := fmt.Sprintf("slides/slide%d.xml", i)
		rels = append(rels, "slide:"+name)
		override(name, "slide")
		fmt.Fprintf(&ids, `<p:sldId id="%d" r:id="rId%d"/>`, 255+i, i+1)
	}
	notesID := ""
	if len(p.notes) > 0 {
		p.notesMaster()
		rels = append(rels, "notesMaster:notesMasters/notesMaster1.xml")
		override("notesMasters/notesMaster1.xml", "notesMaster")
		for _, n := range p.notes {
			override(fmt.Sprintf("notesSlides/notesSlide%d.xml", n), "notesSlide")
		}
		notesID = fmt.Sprintf(`<p:notesMasterIdLst><p:notesMasterId r:id="rId%d"/></p:notesMasterIdLst>`, len(rels))
	}
	p.xml("[Content_Types].xml", types.String()+"</Types>")
	p.relationships("ppt/_rels/presentation.xml.rels", rels...)
	p.xml("ppt/presentation.xml", fmt.Sprintf(`<p:presentation%s><p:sldMasterIdLst><p:sldMasterId id="2147483648" r:id="rId1"/></p:sldMasterIdLst>%s
 <p:sldIdLst>%s</p:sldIdLst><p:sldSz cx="%d" cy="%d" type="custom"/><p:notesSz cx="6858000" cy="9144000"/></p:presentation>`, ns, notesID, ids.String(), p.cx, p.cy))
	if p.err != nil {
		return p.err
	}
	return p.z.Close()
}

func pictureTheme() string {
	const fill = `<a:solidFill><a:schemeClr val="phClr"/></a:solidFill>`
	const font = `<a:latin typeface="Arial"/><a:ea typeface=""/><a:cs typeface=""/>`
	var colors strings.Builder
	for _, pair := range strings.Fields("dk1:111827 lt1:FFFFFF dk2:263448 lt2:E8ECF4 accent1:287AF6 accent2:1CA997 accent3:F6AE33 accent4:9E81DF accent5:EC6C58 accent6:44A0C4 hlink:085ACA folHlink:725AAB") {
		name, color, _ := strings.Cut(pair, ":")
		fmt.Fprintf(&colors, `<a:%s><a:srgbClr val="%s"/></a:%s>`, name, color, name)
	}
	return `<a:theme` + ns + ` name="DeziroSlides"><a:themeElements><a:clrScheme name="DeziroSlides">` + colors.String() + `</a:clrScheme>
 <a:fontScheme name="DeziroSlides"><a:majorFont>` + font + `</a:majorFont><a:minorFont>` + font + `</a:minorFont></a:fontScheme>
 <a:fmtScheme name="DeziroSlides"><a:fillStyleLst>` + strings.Repeat(fill, 3) + `</a:fillStyleLst>
 <a:lnStyleLst>` + strings.Repeat(`<a:ln w="12700">`+fill+`</a:ln>`, 3) + `</a:lnStyleLst>
 <a:effectStyleLst>` + strings.Repeat(`<a:effectStyle><a:effectLst/></a:effectStyle>`, 3) + `</a:effectStyleLst>
 <a:bgFillStyleLst>` + strings.Repeat(fill, 3) + `</a:bgFillStyleLst></a:fmtScheme></a:themeElements></a:theme>`
}
