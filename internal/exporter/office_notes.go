package exporter

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Resolve notes locally after selecting the public route. Speaker text never
// needs to travel to a browser, rasterizer or animation conversion report.
func (d *Delivery) officeNotes(index int) string {
	if !d.Options.Notes || index < 0 || index >= len(d.States) {
		return ""
	}
	s := d.States[index]
	if d.SourceBook == nil {
		if s.Step == 0 {
			return store.Str(store.Obj(d.Plan.Doc["meta"])["x-baseNote"])
		}
		steps := store.List(d.Plan.Doc["steps"])
		if s.Step > len(steps) {
			return ""
		}
		return store.Str(store.Obj(steps[s.Step-1])["note"])
	}
	scene := d.SourceBook.Get("scenes", s.Scene)
	lead := cmp.Or(store.Str(d.SourceBook.Roots[s.Scene]["note"]), store.Str(scene["note"]))
	var notes []string
	add := func(v string) {
		if text := strings.TrimSpace(v); text != "" && !slices.Contains(notes, text) {
			notes = append(notes, text)
		}
	}
	if s.ViewStep != nil && s.ViewScene != "" {
		child := d.SourceBook.Get("scenes", s.ViewScene)
		local := store.List(child["steps"])
		if *s.ViewStep == 0 || index == 0 || !slices.Equal(d.States[index-1].ViewIDs, s.ViewIDs) {
			add(store.Str(child["note"]))
		}
		if *s.ViewStep > 0 && *s.ViewStep <= len(local) {
			add(store.Str(store.Obj(local[*s.ViewStep-1])["note"]))
		}
		if len(notes) > 0 {
			return strings.Join(notes, "\n\n")
		}
	}
	steps := store.List(scene["steps"])
	// Preserve the slide note for a one-slide build. A demonstration has
	// its own prompt per stop; use the slide note if a prompt is absent.
	if s.Build || s.Step == 0 || index == 0 || d.States[index-1].Scene != s.Scene {
		add(lead)
	}
	start := s.Step - 1
	if s.Build {
		start = 0
	}
	for i := max(0, start); i < min(s.Step, len(steps)); i++ {
		add(store.Str(store.Obj(steps[i])["note"]))
	}
	if len(notes) == 0 {
		add(lead)
	}
	return strings.Join(notes, "\n\n")
}

// AppendStill writes a picture slide with the same opt-in notes semantics as
// the editable exporter. Append remains a standalone image-only API.
func (p *PowerPoint) AppendStill(d *Delivery, index int, frame []byte) error {
	return p.appendImage(index, frame, d.officeNotes(index))
}

func (p *PowerPoint) slideRels(n int, notes string, targets []string) {
	name := fmt.Sprintf("slide%d.xml", n)
	if notes != "" {
		p.notes = append(p.notes, n)
		noteName := fmt.Sprintf("notesSlide%d.xml", n)
		targets = append(targets, "notesSlide:../notesSlides/"+noteName)
		p.relationships("ppt/notesSlides/_rels/"+noteName+".rels", "notesMaster:../notesMasters/notesMaster1.xml", "slide:../slides/"+name)
		var text strings.Builder
		for line := range strings.SplitSeq(strings.ReplaceAll(notes, "\r\n", "\n"), "\n") {
			text.WriteString(`<a:p><a:r><a:rPr lang="en-US" altLang="zh-CN"/><a:t>` + xmlSafe(line) + `</a:t></a:r></a:p>`)
		}
		p.xml("ppt/notesSlides/"+noteName, `<p:notes`+ns+`><p:cSld><p:spTree>`+group+notesShapes(text.String(), false)+`</p:spTree></p:cSld>`+mapping+`</p:notes>`)
	}
	p.relationships("ppt/slides/_rels/"+name+".rels", targets...)
}

func notesShapes(body string, master bool) string {
	frame, area := "", ""
	if master {
		frame = `<a:xfrm><a:off x="457200" y="457200"/><a:ext cx="5943600" cy="3343275"/></a:xfrm>`
		area = `<a:xfrm><a:off x="457200" y="4114800"/><a:ext cx="5943600" cy="4572000"/></a:xfrm>`
	}
	return `<p:sp><p:nvSpPr><p:cNvPr id="2" name="Slide"/><p:cNvSpPr/><p:nvPr><p:ph type="sldImg"/></p:nvPr></p:nvSpPr><p:spPr>` + frame + `</p:spPr></p:sp>` +
		`<p:sp><p:nvSpPr><p:cNvPr id="3" name="Notes"/><p:cNvSpPr/><p:nvPr><p:ph type="body" idx="1"/></p:nvPr></p:nvSpPr><p:spPr>` + area + `</p:spPr><p:txBody><a:bodyPr/><a:lstStyle/>` + body + `</p:txBody></p:sp>`
}

func (p *PowerPoint) notesMaster() {
	p.relationships("ppt/notesMasters/_rels/notesMaster1.xml.rels", "theme:../theme/theme1.xml")
	p.xml("ppt/notesMasters/notesMaster1.xml", `<p:notesMaster`+ns+`><p:cSld><p:spTree>`+group+notesShapes("<a:p/>", true)+`</p:spTree></p:cSld><p:clrMap bg1="lt1" tx1="dk1" bg2="lt2" tx2="dk2" accent1="accent1" accent2="accent2" accent3="accent3" accent4="accent4" accent5="accent5" accent6="accent6" hlink="hlink" folHlink="folHlink"/><p:notesStyle><a:lvl1pPr><a:defRPr sz="1200"/></a:lvl1pPr></p:notesStyle></p:notesMaster>`)
}
