package exporter

import (
	"fmt"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type officeAxis struct {
	name        string
	base, scale float64
	samples     []any
}

// Sampling uses the same interval functions as the standalone player.
// Values are relative to the editable shape, including any letterboxing.
func officeKeySamples(spec O) []any {
	switch spec["property"] {
	case "x", "y", "position":
	default:
		return nil
	}
	if spec["blend"] == "add" {
		return nil
	}
	out, err := stage.AuthorMotion("officeKeys", O{"action": spec})
	if err != nil {
		return nil
	}
	return store.List(out["points"])
}
func (s *officeSlide) propertyEffect(o *OfficeObject, spec O, points []any, e *officeEffect) string {
	if spec["blend"] == "add" {
		return ""
	}
	switch spec["property"] {
	case "position", "x", "y":
		if len(points) < 2 || len(o.Parents) > 0 || o.Rotation != 0 || o.Scale <= 0 {
			return ""
		}
		base := s.writer.delivery.StepAt(s.writer.delivery.States[s.n-1]).S.Elements[o.Node.ID]
		if base == nil || base["parentId"] != nil || o.Node.ID == "" {
			return ""
		}
		for _, axis := range []string{"x", "y"} {
			if !store.Has(store.Obj(points[0]), axis) {
				continue
			}
			span := s.page.Width + 2*s.dx
			if axis == "y" {
				span = s.page.Height + 2*s.dy
			}
			if span <= 0 {
				return ""
			}
			e.axes = append(e.axes, officeAxis{axis, store.Num(base[axis], 0), o.Scale / span, points})
		}
		if len(e.axes) == 0 {
			return ""
		}
		e.kind = "position"
	case "opacity", "style.bg", "style.color":
		keys := store.List(spec["keys"])
		if len(keys) != 2 || store.Obj(keys[0])["ease"] == "hold" {
			return ""
		}
		from, to := store.Obj(keys[0])["value"], store.Obj(keys[1])["value"]
		if spec["property"] == "opacity" {
			if from == 0. && to == 1. {
				e.kind = "fade"
			} else if from == 1. && to == 0. {
				e.kind = "fadeOut"
			} else {
				return ""
			}
		} else {
			if o.MapKind != "text" && o.MapKind != "shape" || len(store.Str(to)) == 9 || len(store.Str(from)) == 9 {
				return ""
			}
			e.kind = "color"
			if spec["property"] == "style.color" {
				e.kind = "fontColor"
			}
			e.spec = store.With(spec, O{"color": to, "hold": true})
		}
	default:
		return ""
	}
	return e.kind
}

// p:anim with a timed value list preserves the clock for each axis. A
// single linear motion path would make a slow start indistinguishable
// from constant velocity over the same displacement.
func (t *officeTimeline) position(e officeEffect, axis officeAxis) {
	attr := "ppt_" + axis.name
	fmt.Fprintf(t, `<p:anim calcmode="lin" valueType="num"><p:cBhvr additive="base"><p:cTn id="%d" dur="%d" fill="hold"/>%s<p:attrNameLst><p:attrName>%s</p:attrName></p:attrNameLst></p:cBhvr><p:tavLst>`, t.id(), e.duration, e.target(), attr)
	for _, v := range axis.samples {
		sample := store.Obj(v)
		delta := (store.Num(sample[axis.name], axis.base) - axis.base) * axis.scale
		value := "#" + attr
		if delta != 0 {
			value += strings.TrimRight(strings.TrimRight(fmt.Sprintf("%+.9f", delta), "0"), ".")
		}
		fmt.Fprintf(t, `<p:tav tm="%d"><p:val><p:strVal val="%s"/></p:val></p:tav>`, int(store.Num(sample["tm"], 0)), value)
	}
	t.WriteString(`</p:tavLst></p:anim>`)
}
