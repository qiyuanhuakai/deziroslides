package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"github.com/qiyuanhuakai/deziroslides/internal/fontlist"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"path/filepath"
	"reflect"
	"strings"
)

// Resource creates a portable, content-addressed asset. Caller-supplied file
// paths are never stored. Resolve all external references before import.
func Resource(filename, media, alt string, data []byte) (O, error) {
	if media == "image/svg+xml" {
		safe, err := SafeSVG(data)
		if err != nil {
			return nil, err
		}
		data = safe
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	asset := O{"id": "a_" + digest, "mediaType": media, "filename": filepath.Base(strings.ReplaceAll(filename, "\\", "/")), "alt": alt, "digest": digest, "data": base64.StdEncoding.EncodeToString(data)}
	if err := checkAsset(asset, "/assets"); err != nil {
		return nil, err
	}
	if info, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		asset["width"] = info.Width
		asset["height"] = info.Height
	}
	return asset, nil
}

func EmbeddedFont(filename string, data []byte, confirmed bool) (O, error) {
	m, err := fontlist.Inspect(data)
	if err != nil {
		return nil, issue("INVALID_FONT", "/assets")
	}
	if !confirmed || !m.Embeddable {
		return nil, issue("FONT_EMBEDDING", "/assets", m.Family)
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(data))
	return O{"id": "a_" + digest, "mediaType": m.Media, "filename": filepath.Base(strings.ReplaceAll(filename, "\\", "/")), "digest": digest, "data": base64.StdEncoding.EncodeToString(data),
		"embeddingAllowed": true, "family": m.Family, "weight": m.Weight, "italic": m.Italic}, nil
}

func checkAsset(a O, path string) error {
	id := Str(a["id"])
	data, err := base64.StdEncoding.DecodeString(Str(a["data"]))
	if err != nil || len(data) == 0 {
		return issue("CORRUPT_ASSET", path+"/data", id)
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(strings.TrimPrefix(Str(a["digest"]), "sha256:"), hex.EncodeToString(sum[:])) {
		return issue("CORRUPT_ASSET", path+"/digest", id)
	}
	switch typ := Str(a["mediaType"]); typ {
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		size, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || "image/"+format != typ || size.Width <= 0 || size.Height <= 0 {
			return issue("CORRUPT_ASSET", path, id)
		}
	case "image/svg+xml":
		if _, err := SafeSVG(data); err != nil {
			return issue("INVALID_SVG", path, id)
		}
	case "video/mp4":
		if !movieContainer(data) {
			return issue("CORRUPT_ASSET", path, id)
		}
	case "font/ttf", "font/otf", "font/woff", "font/woff2":
		m, err := fontlist.Inspect(data)
		if err != nil || m.Media != typ || !strings.EqualFold(m.Family, Str(a["family"])) {
			return issue("INVALID_FONT", path, id)
		}
		if a["embeddingAllowed"] != true || !m.Embeddable {
			return issue("FONT_EMBEDDING", path, id)
		}
	default:
		return issue("UNSUPPORTED_MEDIA", path+"/mediaType", typ)
	}
	return nil
}

// Check complete ISO BMFF box boundaries before handing a movie to the
// WebView. Codec availability depends on the platform. The original image
// remains the poster whenever a movie cannot play.
func movieContainer(raw []byte) bool {
	if len(raw) < 16 || string(raw[4:8]) != "ftyp" {
		return false
	}
	index, media := false, false
	for len(raw) > 0 {
		if len(raw) < 8 {
			return false
		}
		size := uint64(binary.BigEndian.Uint32(raw))
		header := uint64(8)
		if size == 0 {
			size = uint64(len(raw))
		} else if size == 1 {
			if len(raw) < 16 {
				return false
			}
			header = 16
			size = binary.BigEndian.Uint64(raw[8:])
		}
		if size < header || size > uint64(len(raw)) {
			return false
		}
		switch string(raw[4:8]) {
		case "ftyp":
			if size-header < 8 {
				return false
			}
		case "moov":
			index = index || size-header >= 8
		case "mdat":
			media = media || size > header
		}
		raw = raw[size:]
	}
	return index && media
}

func (b *Book) validateResources(d O, old *Plan) error {
	for i, v := range List(d["assets"]) {
		// Validated prior snapshots are immutable. In particular do not
		// decode the entire media library on each text edit.
		if old != nil && old.Book != nil && reflect.DeepEqual(v, old.Book.Get("assets", Str(Obj(v)["id"]))) {
			continue
		}
		if err := checkAsset(Obj(v), fmt.Sprintf("/assets/%d", i)); err != nil {
			return err
		}
	}
	return nil
}

// SafeSVG retains geometry, local gradients, groups and text. Embedded script,
// foreign content, external references and CSS imports are never carried over.
func SafeSVG(data []byte) ([]byte, error) {
	dec := xml.NewDecoder(bytes.NewReader(data))
	var buf bytes.Buffer
	enc := xml.NewEncoder(&buf)
	depth, skip, roots := 0, 0, 0
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch el := tok.(type) {
		case xml.StartElement:
			if skip > 0 {
				skip++
				continue
			}
			tag := el.Name.Local
			if depth == 0 {
				if tag != "svg" || roots != 0 {
					return nil, issue("INVALID_SVG", "/svg")
				}
				roots++
			}
			switch tag {
			case "svg", "g", "defs", "clipPath", "mask", "use", "title", "desc", "path", "circle", "rect", "ellipse", "line", "polyline", "polygon", "text", "tspan", "linearGradient", "radialGradient", "stop", "marker", "pattern", "symbol":
			default:
				skip = 1
				continue
			}
			out := xml.StartElement{Name: xml.Name{Local: tag}}
			if depth == 0 {
				out.Attr = []xml.Attr{{Name: xml.Name{Local: "xmlns"}, Value: "http://www.w3.org/2000/svg"}}
			}
			for _, a := range el.Attr {
				k := a.Name.Local
				v := strings.ToLower(strings.Join(strings.Fields(a.Value), ""))
				if strings.ContainsAny(v, "\\@{}") || strings.Contains(v, "javascript:") || strings.Contains(v, "data:") || strings.Contains(v, "//") || strings.Contains(v, "/*") || strings.Contains(strings.ReplaceAll(v, "url(#", ""), "url(") {
					continue
				}
				switch k {
				case "href":
					if !strings.HasPrefix(v, "#") {
						continue
					}
				case "id", "style", "transform", "viewBox", "preserveAspectRatio", "width", "height", "x", "y", "dx", "dy", "x1", "x2", "y1", "y2", "rx", "ry", "r", "cx", "cy", "fx", "fy", "d", "points", "opacity", "fill", "fill-rule", "fill-opacity", "stroke", "stroke-width", "stroke-opacity", "stroke-linecap", "stroke-linejoin", "stroke-dasharray", "stroke-dashoffset", "stroke-miterlimit", "text-anchor", "dominant-baseline", "font-family", "font-size", "font-weight", "font-style", "letter-spacing", "clip-path", "clip-rule", "mask", "gradientUnits", "gradientTransform", "offset", "stop-color", "stop-opacity", "marker-start", "marker-end", "markerWidth", "markerHeight", "refX", "refY", "orient", "patternUnits", "patternTransform", "color", "vector-effect":
				default:
					continue
				}
				out.Attr = append(out.Attr, xml.Attr{Name: xml.Name{Local: k}, Value: a.Value})
			}
			if err := enc.EncodeToken(out); err != nil {
				return nil, err
			}
			depth++
		case xml.EndElement:
			if skip > 0 {
				skip--
				continue
			}
			depth--
			if err := enc.EncodeToken(xml.EndElement{Name: xml.Name{Local: el.Name.Local}}); err != nil {
				return nil, err
			}
		case xml.CharData:
			if skip == 0 && depth > 0 {
				if err := enc.EncodeToken(el); err != nil {
					return nil, err
				}
			}
		}
	}
	if roots != 1 || depth != 0 || enc.Flush() != nil {
		return nil, issue("INVALID_SVG", "/svg")
	}
	return buf.Bytes(), nil
}

func replaceMedia(value any, old, target string) bool {
	changed := false
	switch x := value.(type) {
	case O:
		for key, v := range x {
			if (key == "assetId" || key == "logoId" || key == "x-assetId") && Str(v) == old {
				x[key] = target
				changed = true
			} else if !strings.HasPrefix(key, "x-") && replaceMedia(v, old, target) {
				changed = true
			}
		}
	case []any:
		for _, v := range x {
			if replaceMedia(v, old, target) {
				changed = true
			}
		}
	}
	return changed
}

func PublicAsset(a O) O {
	data := Str(a["data"])
	if a["mediaType"] == "image/svg+xml" {
		raw, _ := base64.StdEncoding.DecodeString(data)
		safe, _ := SafeSVG(raw)
		data = base64.StdEncoding.EncodeToString(safe)
	}
	o := O{"id": a["id"], "alt": Str(a["alt"]), "mediaType": a["mediaType"], "data": data}
	if strings.HasPrefix(Str(a["mediaType"]), "font/") {
		o["family"], o["weight"], o["italic"] = Str(a["family"]), Num(a["weight"], 400), a["italic"] == true
	}
	return o
}
