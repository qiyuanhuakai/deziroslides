package compose

import (
	"cmp"
	"encoding/base64"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/core"
	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func (x *builder) assets(m core.Snapshot) error {
	for _, key := range contract.Sorted(m.Resources) {
		r := m.Resources[key]
		id := "a_" + key
		if r.NoRedistribution {
			return contract.Error("not_portable", key, "an asset cannot be redistributed")
		}
		if prev := store.Find(x.head.Doc, "assets", id); prev != nil {
			if prev["mediaType"] != r.MIME || strings.TrimPrefix(store.Str(prev["digest"]), "sha256:") != key {
				return invalid(key, "asset identity conflict")
			}
			continue
		}
		if x.assetIDs == nil {
			x.assetIDs = map[string]bool{}
		}
		if x.assetIDs[id] {
			continue
		}
		x.assetIDs[id] = true
		rec := O{"id": id, "mediaType": r.MIME, "digest": "sha256:" + key, "data": base64.StdEncoding.EncodeToString(r.Data)}
		if r.License != "" {
			rec["x-license"] = r.License
		}
		if r.Credit != "" {
			rec["x-credit"] = r.Credit
		}
		if err := store.CheckRenderedAsset(rec); err != nil {
			return err
		}
		x.commands = append(x.commands, O{"type": "upsert_record", "collection": "assets", "record": rec, "required": true})
	}
	return nil
}

func edge(i Instance, r core.Relation) O {
	el := O{"type": "edge", "id": i.name(r.ID), "from": i.name(r.From), "to": i.name(r.To), "label": r.Label,
		"curve": r.Curve * i.Scale, "style": O{"color": cmp.Or(r.Stroke, "#78a4c9"), "strokeWidth": cmp.Or(r.Width, 3.) * i.Scale},
		"x-component": i.ID, "x-semanticKey": r.ID}
	if r.Role != "" {
		el["role"] = r.Role
	}
	return el
}
func (x *builder) insertEdge(i Instance, r core.Relation, when string, at float64) error {
	if x.byID[i.name(r.From)] == nil || x.byID[i.name(r.To)] == nil {
		return unsupported(r.ID)
	}
	return x.putAt(edge(i, r), when, at)
}

func (x *builder) insertImage(i Instance, p core.Pose, e *core.Entity) (O, error) {
	if p.Width <= 0 || p.Height <= 0 {
		return nil, invalid(p.ID, "image box required")
	}
	el := O{"type": "image", "id": i.name(p.ID), "assetId": "a_" + p.Resource, "x": i.X + p.X*i.Scale, "y": i.Y + p.Y*i.Scale, "w": p.Width * i.Scale, "h": p.Height * i.Scale, "fit": "contain", "opacity": p.Opacity, "visible": p.Visible}
	if p.Rotation != 0 {
		el["rotateZ"] = p.Rotation
	}
	if p.Role != "" {
		el["role"] = p.Role
	}
	if e.Text != "" {
		el["alt"] = e.Text
	}
	if c := e.Crop; c != nil {
		el["crop"] = O{"space": "source", "x": c.X, "y": c.Y, "width": c.Width, "height": c.Height}
	}
	return el, nil
}

// Convert normalized core keys to native, editable property tracks. A
// terminal write carries the settled value to all later milestones. It
// starts at the exact end, leaving the open interval to the keyframes.
func (x *builder) tracks(i Instance, tracks []core.Track, durations map[string]float64, defs map[string]*core.Entity) error {
	for _, tr := range tracks {
		target := tr.Target
		sid := i.name(tr.Milestone)
		id := i.name(target.Entity)
		el := defs[target.Entity]
		duration := durations[sid]
		if target.Key != "" || target.Row != "" || el == nil || duration <= 0 {
			return unsupported(id)
		}
		p := target.Field
		scale, offset := 1., 0.
		switch p {
		case "x", "y":
			scale = i.Scale
			offset = i.X
			if p == "y" {
				offset = i.Y
			}
			if el.Kind == "circle" {
				offset -= cmp.Or(el.Radius, 4.) * scale
			}
			if el.Kind == "path" || el.Kind == "line" {
				return unsupported(id)
			}
		case "width", "height":
			if el.Kind == "circle" {
				return unsupported(id)
			}
			if p == "width" {
				p = "w"
			} else {
				p = "h"
			}
			scale = i.Scale
		case "rotation":
			p = "rotateZ"
		case "opacity", "visible":
		case "fontSize":
			p = "style.fontSize"
			scale = i.Scale
		case "fill":
			p = "style.bg"
			if el.Kind == "" || el.Kind == "text" {
				p = "style.color"
			}
		default:
			return unsupported(id + "." + p)
		}
		keys := make([]any, len(tr.Keys))
		var end any
		for j, k := range tr.Keys {
			end = k.Value
			if n, ok := contract.Number(end); ok {
				end = n*scale + offset
			}
			key := O{"t": k.T, "value": end}
			if k.Ease != "" {
				key["ease"] = k.Ease
			}
			keys[j] = key
		}
		key := "track/" + sid + "/" + target.Entity + "/" + target.Field
		if err := x.add("motion/"+sid, O{"version": 1., "id": key, "targets": []any{id}, "kind": "keyframes", "property": p, "durationMs": duration, "at": 0., "ease": "linear", "keys": keys}); err != nil {
			return err
		}
		fields := O{p: end}
		if strings.HasPrefix(p, "style.") {
			fields = O{"style": O{p[6:]: end}}
		}
		if err := x.add("ops/"+sid, O{"op_id": key + "/end", "action": "update", "targetId": id, "set": fields, "at": duration, "anim": O{"type": "morph", "duration": 0.}}); err != nil {
			return err
		}
	}
	return nil
}
