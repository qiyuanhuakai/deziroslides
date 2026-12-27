package main

import (
	"errors"
	"strconv"

	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Flip artwork in local coordinates. Text and captions stay legible. For
// free paths move the actual knots and handles, so later point edits and
// connector ports continue to use the coordinates visible on screen.
func mirrorArtwork(n *stage.Node, axis, attr string) O {
	if n.Kind == "image" || n.Kind == "svg" {
		key := "flipX"
		if axis == "y" {
			key = "flipY"
		}
		return O{"style": O{key: n.Style[key] != true}}
	}
	geometry := store.With(store.Obj(n.Appearance["geometry"]), O{})
	if geometry == nil {
		geometry = O{}
	}
	if pathShape(n.Shape) {
		points := store.List(pathData(n)["points"])
		changed := make([]any, len(points))
		keys := []string{"x", "inX", "outX"}
		if axis == "y" {
			keys = []string{"y", "inY", "outY"}
		}
		for i, item := range points {
			p := store.With(store.Obj(item), O{})
			for _, key := range keys {
				if p[key] != nil {
					p[key] = 1 - store.Num(p[key], 0)
				}
			}
			changed[i] = p
		}
		geometry["points"] = changed
	} else {
		key := "mirrorX"
		if axis == "y" {
			key = "mirrorY"
		}
		geometry[key] = geometry[key] != true
	}
	return O{attr: store.With(n.Appearance, O{"geometry": geometry})}
}
func (t *contextTarget) objectLook(k, v string) error {
	n := t.frame.ByID(t.id)
	if n == nil || len(t.ids) != 1 || t.child != nil {
		return errors.New("CONFLICT")
	}
	patch := O{}
	st := O{}
	switch k {
	case "mirrorObject":
		if v != "x" && v != "y" {
			return errors.New("invalid")
		}
		patch = mirrorArtwork(n, v, t.field("appearance"))
	case "shapeStyle":
		switch v {
		case "tint":
			st = O{"bg": "#d9ebff", "color": "#153959", "border": "#3982d3"}
		case "filled":
			st = O{"bg": "#145ec1", "color": "#ffffff", "border": "#145ec1"}
		case "outline":
			st = O{"bg": "transparent", "color": "#1559a4", "border": "#2673c8"}
		case "quiet":
			st = O{"bg": "#edf1f6", "color": "#233649", "border": "#8b9bb1"}
		}
	case "linePattern":
		width := store.Num(n.Style["borderWidth"], 2)
		if n.Kind == "edge" {
			width = store.Num(n.Style["strokeWidth"], 3)
		}
		dash := 0.
		if v == "dash" {
			dash = min(500, max(6, 3*width))
		} else if v == "dot" {
			dash = max(1, min(3, width))
		}
		if n.Kind == "edge" {
			patch[t.field("appearance")] = store.With(n.Appearance, O{"dash": dash})
		} else {
			st["borderDash"] = dash
			if n.Style["border"] == nil || n.Style["border"] == "transparent" {
				st["border"] = "#3982d3"
			}
		}
	case "shadowLevel":
		switch v {
		case "none":
			st["shadow"] = false
		case "sm", "lg":
			st["shadow"] = v
		}
	case "opacityMenu":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || f > 100 {
			return errors.New("invalid")
		}
		patch["opacity"] = f / 100
	case "borderWidth":
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < 0 || f > 100 {
			return errors.New("invalid")
		}
		st["borderWidth"] = f
		if n.Style["border"] == nil || n.Style["border"] == "transparent" {
			st["border"] = "#3982d3"
		}
	}
	if len(st) > 0 {
		patch["style"] = st
	}
	if len(patch) == 0 {
		return errors.New("invalid")
	}
	return t.patchAll(map[string]O{t.id: patch})
}
