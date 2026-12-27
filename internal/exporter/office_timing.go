package exporter

import (
	"fmt"
	"math"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Time node IDs are slide-local and share a namespace with embedded videos.
// Shape IDs are assigned when the object tree (including groups) is written.
type officeTimeline struct {
	strings.Builder
	next int
}

func (t *officeTimeline) id() int { t.next++; return t.next }

func (s *officeSlide) timing() string {
	groups := s.builds()
	if len(groups)+len(s.movies) == 0 {
		return ""
	}
	t := officeTimeline{next: 1}
	t.WriteString(`<p:timing><p:tnLst><p:par><p:cTn id="1" dur="indefinite" restart="never" nodeType="tmRoot"><p:childTnLst>`)
	if len(groups) > 0 {
		t.sequence(groups)
	}
	for _, o := range s.movies {
		delay := "indefinite"
		if o.Autoplay {
			delay = "0"
		}
		fmt.Fprintf(&t, `<p:video><p:cMediaNode vol="80000"><p:cTn id="%d" fill="hold" display="0"><p:stCondLst><p:cond delay="%s"/></p:stCondLst></p:cTn><p:tgtEl><p:spTgt spid="%d"/></p:tgtEl></p:cMediaNode></p:video>`, t.id(), delay, o.ShapeID)
	}
	t.WriteString(`</p:childTnLst></p:cTn></p:par></p:tnLst>`)
	if len(groups) > 0 {
		t.WriteString(`<p:bldLst>`)
		seen := map[int]bool{}
		for _, g := range groups {
			for _, e := range g.effects {
				if seen[e.shape] {
					continue
				}
				seen[e.shape] = true
				anim := `animBg="1"`
				if e.paragraph > 0 {
					anim = `build="p"`
				}
				fmt.Fprintf(&t, `<p:bldP spid="%d" grpId="0" %s/>`, e.shape, anim)
			}
		}
		t.WriteString(`</p:bldLst>`)
	}
	t.WriteString(`</p:timing>`)
	return t.String()
}

const endParallel = `</p:childTnLst></p:cTn></p:par>`

func (t *officeTimeline) sequence(groups []officeBuild) {
	main := t.id()
	fmt.Fprintf(t, `<p:seq concurrent="1" nextAc="seek"><p:cTn id="%d" dur="indefinite" nodeType="mainSeq"><p:childTnLst>`, main)
	for _, g := range groups {
		fmt.Fprintf(t, `<p:par><p:cTn id="%d" fill="hold"><p:stCondLst><p:cond delay="indefinite"/>`, t.id())
		if g.auto {
			fmt.Fprintf(t, `<p:cond evt="onBegin" delay="0"><p:tn val="%d"/></p:cond>`, main)
		}
		fmt.Fprintf(t, `</p:stCondLst><p:childTnLst><p:par><p:cTn id="%d" fill="hold"><p:stCondLst><p:cond delay="0"/></p:stCondLst><p:childTnLst>`, t.id())
		for i, e := range g.effects {
			t.effect(e, !g.auto && i == 0)
		}
		t.WriteString(endParallel + endParallel)
	}
	t.WriteString(`</p:childTnLst></p:cTn><p:prevCondLst><p:cond evt="onPrev" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:prevCondLst><p:nextCondLst><p:cond evt="onNext" delay="0"><p:tgtEl><p:sldTgt/></p:tgtEl></p:cond></p:nextCondLst></p:seq>`)
}

func (e officeEffect) target() string {
	if e.paragraph == 0 {
		return fmt.Sprintf(`<p:tgtEl><p:spTgt spid="%d"/></p:tgtEl>`, e.shape)
	}
	return fmt.Sprintf(`<p:tgtEl><p:spTgt spid="%d"><p:txEl><p:pRg st="%d" end="%d"/></p:txEl></p:spTgt></p:tgtEl>`, e.shape, e.paragraph-1, e.paragraph-1)
}

func (t *officeTimeline) visibility(e officeEffect, visible bool) {
	value, delay, dur := "visible", 0, e.duration
	if !visible {
		value, delay, dur = "hidden", e.duration, 1
	}
	fmt.Fprintf(t, `<p:set><p:cBhvr><p:cTn id="%d" dur="%d" fill="hold"><p:stCondLst><p:cond delay="%d"/></p:stCondLst></p:cTn>%s<p:attrNameLst><p:attrName>style.visibility</p:attrName></p:attrNameLst></p:cBhvr><p:to><p:strVal val="%s"/></p:to></p:set>`, t.id(), dur, delay, e.target(), value)
}

func (t *officeTimeline) effect(e officeEffect, click bool) {
	action := "withEffect"
	if click {
		action = "clickEffect"
	}
	class, preset, subtype, filter := "entr", 10, 0, "fade"
	switch e.kind {
	case "fadeOut":
		class = "exit"
	case "wipe", "reveal":
		// DZS names the starting edge, Office the direction of travel.
		preset = 22
		switch e.spec["direction"] {
		case "right":
			subtype, filter = 8, "wipe(left)"
		case "down":
			subtype, filter = 1, "wipe(up)"
		case "up":
			subtype, filter = 4, "wipe(down)"
		default:
			subtype, filter = 2, "wipe(right)"
		}
		if e.spec["kind"] == "rows" {
			subtype, filter = 4, "wipe(down)"
		}
	case "pulse":
		class, preset = "emph", 6
	case "color":
		class, preset, subtype = "emph", 1, 2
	case "fontColor":
		class, preset, subtype = "emph", 3, 2
	case "path", "position":
		class, preset = "path", 0
	}
	extra := ""
	if class == "emph" && (e.spec["hold"] != true || e.kind == "pulse" && e.spec["kind"] != "pulse") {
		extra = ` autoRev="1"`
		e.duration = max(1, (e.duration+1)/2)
	}
	fmt.Fprintf(t, `<p:par><p:cTn id="%d" presetID="%d" presetClass="%s" presetSubtype="%d"%s fill="hold" grpId="0" nodeType="%s"><p:stCondLst><p:cond delay="%d"/></p:stCondLst><p:childTnLst>`, t.id(), preset, class, subtype, extra, action, e.start)
	if class == "entr" {
		t.visibility(e, true)
	}
	switch class {
	case "entr", "exit":
		direction := "in"
		if class == "exit" {
			direction = "out"
		}
		fmt.Fprintf(t, `<p:animEffect transition="%s" filter="%s"><p:cBhvr><p:cTn id="%d" dur="%d"/>%s</p:cBhvr></p:animEffect>`, direction, filter, t.id(), e.duration, e.target())
	case "emph":
		if e.kind == "pulse" {
			amount := .05
			if e.spec["kind"] == "pulse" {
				amount = store.Num(e.spec["intensity"], .075)
			}
			scale := int(math.Round(100000 * (1 + max(-.95, min(amount, 8)))))
			fmt.Fprintf(t, `<p:animScale><p:cBhvr><p:cTn id="%d" dur="%d" fill="hold"/>%s</p:cBhvr><p:by x="%d" y="%d"/></p:animScale>`, t.id(), e.duration, e.target(), scale, scale)
		} else {
			attr := "fillcolor"
			if e.kind == "fontColor" {
				attr = "style.color"
			}
			color, _ := colorValue(store.Str(e.spec["color"]), 1)
			if color == "" {
				color = "1BA890"
			}
			fmt.Fprintf(t, `<p:animClr clrSpc="rgb" dir="cw"><p:cBhvr><p:cTn id="%d" dur="%d" fill="hold"/>%s<p:attrNameLst><p:attrName>%s</p:attrName></p:attrNameLst></p:cBhvr><p:to><a:srgbClr val="%s"/></p:to></p:animClr>`, t.id(), e.duration, e.target(), attr, color)
		}
	}
	for _, axis := range e.axes {
		t.position(e, axis)
	}
	if e.path != "" {
		fmt.Fprintf(t, `<p:animMotion origin="layout" path="%s" pathEditMode="relative"><p:cBhvr><p:cTn id="%d" dur="%d" fill="hold"/>%s<p:attrNameLst><p:attrName>ppt_x</p:attrName><p:attrName>ppt_y</p:attrName></p:attrNameLst></p:cBhvr></p:animMotion>`, e.path, t.id(), e.duration, e.target())
	}
	if class == "exit" {
		t.visibility(e, false)
	}
	t.WriteString(endParallel)
}
