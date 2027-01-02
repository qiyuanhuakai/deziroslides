package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/fontlist"
	"github.com/qiyuanhuakai/deziroslides/internal/resource"
	_ "golang.org/x/image/webp"
)

// Refuse oversized media before allocating a buffer. Check the opened
// descriptor again so a growing file cannot bypass the import budget.
func ResourceFile(path, media string) (O, error) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return nil, issue("UNSAFE_PATH", "/assets")
	}
	if st.Size() > encodedBudget(media) {
		return nil, issue("LIMIT_EXCEEDED", "/assets")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, issue("OPEN_FAILED", "/assets")
	}
	defer f.Close()
	cur, err := f.Stat()
	if err != nil || !os.SameFile(cur, st) || cur.Size() != st.Size() {
		return nil, issue("CONFLICT", "/assets")
	}
	data := make([]byte, cur.Size())
	if _, err = io.ReadFull(f, data); err != nil {
		return nil, issue("OPEN_FAILED", "/assets")
	}
	var extra [1]byte
	if n, err := f.Read(extra[:]); n != 0 || err != io.EOF {
		return nil, issue("CONFLICT", "/assets")
	}
	return Resource(path, media, "", data)
}

// Resource creates a portable, content-addressed asset. Caller-supplied file
// paths are never stored. Resolve all external references before import.
func Resource(filename, media, alt string, data []byte) (O, error) {
	if int64(len(data)) > encodedBudget(media) {
		return nil, issue("LIMIT_EXCEEDED", "/assets")
	}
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
		if o := imageOrientation(data); o > 1 {
			asset["x-orientation"] = o
			if o >= 5 {
				asset["width"], asset["height"] = info.Height, info.Width
			}
		}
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

// Movies stream up to the container limit. Other decoders need a complete
// buffer, so cap the encoded byte size independently from the pixel budget.
func encodedBudget(media string) int64 {
	switch {
	case media == "video/mp4":
		return dzs.Desktop().Resource
	case media == "image/svg+xml":
		return 16 << 20
	case strings.HasPrefix(media, "font/"):
		return 64 << 20
	default:
		return 128 << 20
	}
}
func checkAsset(a O, path string) error { return inspectAsset(a, path, false) }
func inspectAsset(a O, path string, full bool) error {
	id := Str(a["id"])
	limit := encodedBudget(Str(a["mediaType"]))
	if text, ok := a["data"].(string); ok && int64(len(text)) > (limit+2)/3*4 {
		return issue("LIMIT_EXCEEDED", path, id)
	}
	if blob, ok := a["data"].(*dzs.Blob); ok {
		if blob.Size() > limit {
			return issue("LIMIT_EXCEEDED", path, id)
		}
		if blob.Digest() != strings.ToLower(strings.TrimPrefix(Str(a["digest"]), "sha256:")) {
			return issue("CORRUPT_ASSET", path+"/digest", id)
		}
		if a["mediaType"] == "video/mp4" {
			return checkMovieStream(blob, path, id)
		}
	}
	data, release, err := dzs.AssetBytes(a)
	if err == nil {
		defer release()
	}
	if err != nil || len(data) == 0 {
		return issue("CORRUPT_ASSET", path+"/data", id)
	}
	sum := sha256.Sum256(data)
	if !strings.EqualFold(strings.TrimPrefix(Str(a["digest"]), "sha256:"), hex.EncodeToString(sum[:])) {
		return issue("CORRUPT_ASSET", path+"/digest", id)
	}
	switch typ := Str(a["mediaType"]); typ {
	case VoiceType:
		if len(data) <= 44 || len(data)%2 != 0 || !bytes.Equal(data[:44], VoiceHeader((len(data)-44)/2)) {
			return issue("CORRUPT_ASSET", path, id)
		}
	case "image/png", "image/jpeg", "image/webp", "image/gif":
		size, format, err := image.DecodeConfig(bytes.NewReader(data))
		if err != nil || "image/"+format != typ || size.Width <= 0 || size.Height <= 0 || max(size.Width, size.Height) > 32768 || int64(size.Width) > dzs.Desktop().Pixels/int64(size.Height) {
			return issue("CORRUPT_ASSET", path, id)
		}
		if full {
			if err := verifyRaster(data, sum, int64(size.Width)*int64(size.Height)); err != nil {
				return issue("CORRUPT_ASSET", path, id)
			}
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
// decoder. Codec availability depends on the platform. The original image
// remains the poster whenever a movie cannot play.
func movieContainer(raw []byte) bool {
	return movieBoxes(bytes.NewReader(raw), int64(len(raw)))
}

// A verified stored movie or an in-memory file already has a checked
// length. Read its box headers without copying the media again. A normal
// archive stream still validates every byte through its final EOF.
func movieBoxes(r io.Reader, left int64) bool {
	var header [16]byte
	first, index, media := true, false, false
	for left > 0 {
		if _, e := io.ReadFull(r, header[:8]); e != nil {
			return false
		}
		typ := string(header[4:8])
		if first && typ != "ftyp" {
			return false
		}
		first = false
		size := int64(binary.BigEndian.Uint32(header[:4]))
		offset := int64(8)
		if size == 0 {
			size = left
		} else if size == 1 {
			if _, e := io.ReadFull(r, header[8:]); e != nil {
				return false
			}
			size = int64(binary.BigEndian.Uint64(header[8:]))
			offset = 16
		}
		if size < offset || size > left || typ == "ftyp" && size-offset < 8 {
			return false
		}
		if typ == "moov" && size-offset >= 8 {
			index = true
		}
		if typ == "mdat" && size > offset {
			media = true
		}
		if src, ok := r.(io.Seeker); ok {
			if _, err := src.Seek(size-offset, io.SeekCurrent); err != nil {
				return false
			}
		} else if _, err := io.CopyN(io.Discard, r, size-offset); err != nil {
			return false
		}
		left -= size
	}
	if _, err := r.Read(header[:1]); err != io.EOF || !index || !media {
		return false
	}
	return true
}

func (b *Book) validateResources(d O, old *Plan) error {
	for i, v := range List(d["assets"]) {
		// Validated prior snapshots are immutable. In particular do not
		// decode the entire media library on each text edit.
		if old != nil && old.Book != nil && reflect.DeepEqual(v, old.Book.Get("assets", Str(Obj(v)["id"]))) {
			continue
		}
		if b, ok := Obj(v)["data"].(*dzs.Blob); ok {
			if b.Size() == 0 || b.Digest() != strings.ToLower(strings.TrimPrefix(Str(Obj(v)["digest"]), "sha256:")) {
				return issue("CORRUPT_ASSET", fmt.Sprintf("/assets/%d", i), Str(Obj(v)["id"]))
			}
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
			if (strings.TrimPrefix(key, "x-") == "assetId" || strings.TrimPrefix(key, "x-") == "logoId") && Str(v) == old {
				x[key] = target
				changed = true
			} else if replaceMedia(v, old, target) {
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
	data := a["data"]
	if _, ok := data.(*dzs.Blob); ok {
		data = renderAsset{a}
	} else if a["mediaType"] == "image/svg+xml" {
		raw, _ := base64.StdEncoding.DecodeString(Str(data))
		safe, _ := SafeSVG(raw)
		data = base64.StdEncoding.EncodeToString(safe)
	}
	o := O{"id": a["id"], "alt": Str(a["alt"]), "mediaType": a["mediaType"], "data": data}
	for _, k := range []string{"width", "height", "x-orientation"} {
		if Has(a, k) {
			o[k] = a[k]
		}
	}
	if strings.HasPrefix(Str(a["mediaType"]), "font/") {
		o["family"], o["weight"], o["italic"] = Str(a["family"]), Num(a["weight"], 400), a["italic"] == true
	}
	return o
}

// Validate a stream's box boundaries without allocating an entire movie.
func checkMovieStream(b *dzs.Blob, path, id string) error {
	if src := b.VerifiedReader(); src != nil {
		if !movieBoxes(src, src.Size()) {
			return issue("CORRUPT_ASSET", path, id)
		}
		return nil
	}
	r, w := io.Pipe()
	go func() { _ = w.CloseWithError(b.Stream(w)) }()
	defer r.Close()
	if !movieBoxes(r, b.Size()) {
		return issue("CORRUPT_ASSET", path, id)
	}
	return nil
}

// VerifiedMovie returns only a projected, checked, uncompressed MP4
// section. No pass-through for content such as SVG that needs rewriting.
func VerifiedMovie(a O) (*io.SectionReader, error) {
	wrapped, ok := a["data"].(renderAsset)
	if !ok || a["mediaType"] != "video/mp4" || wrapped.record["mediaType"] != "video/mp4" {
		return nil, nil
	}
	blob, ok := wrapped.record["data"].(*dzs.Blob)
	if !ok {
		return nil, nil
	}
	r := blob.VerifiedReader()
	if r == nil {
		return nil, nil
	}
	if err := checkAsset(wrapped.record, "/assets"); err != nil {
		return nil, err
	}
	return r, nil
}

type renderAsset struct{ record O }

func (a renderAsset) MarshalJSON() ([]byte, error) {
	if err := checkAsset(a.record, "/assets"); err != nil {
		return nil, err
	}
	if a.record["mediaType"] != "image/svg+xml" {
		return json.Marshal(a.record["data"])
	}
	raw, done, e := dzs.AssetBytes(a.record)
	if e != nil {
		return nil, e
	}
	defer done()
	safe, e := SafeSVG(raw)
	if e != nil {
		return nil, e
	}
	return json.Marshal(safe)
}

// CheckRenderedAsset validates a visible raster, font or SVG before it
// becomes accessible to the editor's local resource handler.
func CheckRenderedAsset(a O) error { return inspectAsset(a, "/assets", true) }

// Remember only successful complete decodes, keyed by the bytes actually
// read. Never trust the record's digest alone or keep another image alive.
// The same gate bounds concurrent source decodes during rendering and saving.
type rasterCheck [sha256.Size]byte

var rasterGate sync.Mutex

func rasterKey(sum [sha256.Size]byte) resource.Key {
	return resource.Key{Kind: resource.Codec, ID: rasterCheck(sum)}
}

// DecodeRaster is called after the renderer checks the source dimensions.
func DecodeRaster(raw []byte) (image.Image, error) {
	rasterGate.Lock()
	defer rasterGate.Unlock()
	return decodeRaster(raw, rasterKey(sha256.Sum256(raw)))
}
func decodeRaster(raw []byte, key resource.Key) (image.Image, error) {
	img, _, err := image.Decode(bytes.NewReader(raw))
	if err == nil {
		resource.Shared.Put(key, struct{}{}, 224)
	}
	return img, err
}

func verifyRaster(raw []byte, sum [sha256.Size]byte, pixels int64) error {
	key := rasterKey(sum)
	if _, ok := resource.Shared.Lookup(key); ok {
		return nil
	}
	rasterGate.Lock()
	defer rasterGate.Unlock()
	if resource.Shared.Contains(key) {
		return nil
	}
	release := resource.Shared.Reserve(resource.Codec, pixels*4)
	defer release()
	_, err := decodeRaster(raw, key)
	return err
}

func ValidateMedia(doc O) error {
	for _, v := range List(doc["assets"]) {
		if err := CheckRenderedAsset(Obj(v)); err != nil {
			return err
		}
	}
	return nil
}

func replaceInstance(sc O, id, old, target string) bool {
	el := Definition(sc, id)
	if el == nil {
		return false
	}
	changed := replaceMedia(el, old, target)
	for _, v := range List(sc["steps"]) {
		for _, item := range List(Obj(v)["ops"]) {
			op := Obj(item)
			if op["targetId"] == id && replaceMedia(op["set"], old, target) {
				changed = true
			}
		}
	}
	return changed
}

// AssetUses counts logical locations, including hidden and private pages,
// supplementary scenes, keyframes and design records. No bytes are read.
func AssetUses(d O) map[string][]O {
	result := map[string][]O{}
	type loc struct{ key, id, el, asset string }
	seen := map[loc]bool{}
	collect := func(v any, k, id, el string) {
		walkFields(v, func(o O, prop, kind string) {
			if kind != "assets" || Str(o[prop]) == "" {
				return
			}
			asset := Str(o[prop])
			l := loc{k, id, el, asset}
			if seen[l] {
				return
			}
			seen[l] = true
			loc := O{"collection": k, "id": id}
			if k == "scenes" {
				loc["scene"] = id
				if el != "" {
					loc["element"] = el
				}
			}
			result[asset] = append(result[asset], loc)
		})
	}
	collect(d["meta"], "meta", "", "")
	for _, row := range List(d["recordings"]) {
		collect(row, "recordings", Str(Obj(row)["id"]), "")
	}
	for _, k := range collections {
		if k == "assets" {
			continue
		}
		for _, raw := range List(d[k]) {
			o := Obj(raw)
			id := Str(o["id"])
			if k != "scenes" {
				collect(o, k, id, "")
				continue
			}
			for _, el := range allObjects(o) {
				collect(el, k, id, Str(el["id"]))
			}
			for _, v := range List(o["steps"]) {
				for _, x := range List(Obj(v)["ops"]) {
					op := Obj(x)
					collect(op["set"], k, id, Str(op["targetId"]))
				}
			}
			for key, x := range o {
				if key != "base" && key != "steps" {
					collect(x, k, id, "")
				}
			}
		}
	}
	return result
}

// RenderIdentity is private to the native renderer. PublicAsset strips
// source metadata from HTML. Reuse verified blob identities within one archive
// and compare the actual payload for inline sources, including legacy assets
// where an author may replace the bytes without changing the element ID.
func RenderIdentity(a O) string {
	if wrapped, ok := a["data"].(renderAsset); ok {
		a = wrapped.record
	}
	if blob, ok := a["data"].(*dzs.Blob); ok {
		return fmt.Sprintf("%d/%s/%s", blob.CacheScope(), Str(a["mediaType"]), blob.Digest())
	}
	if data, ok := a["data"].(string); ok && data != "" {
		sum := sha256.Sum256([]byte(data))
		return Str(a["mediaType"]) + "/" + hex.EncodeToString(sum[:])
	}
	return ""
}

// RenderSize bounds speculative reads without opening the source. For an
// inline resource the length of its encoded text is a conservative bound.
func RenderSize(a O) int64 {
	if wrapped, ok := a["data"].(renderAsset); ok {
		a = wrapped.record
	}
	switch v := a["data"].(type) {
	case *dzs.Blob:
		return v.Size()
	case string:
		return int64(len(v))
	}
	return 0
}

// RenderBytes opens the same vetted resource supplied to the public player.
// Keep the backing blob pinned while a decoder is reading the slice.
func RenderBytes(a O) ([]byte, func(), error) {
	if wrapped, ok := a["data"].(renderAsset); ok {
		a = wrapped.record
		if e := checkAsset(a, "/assets"); e != nil {
			return nil, nil, e
		}
	}
	raw, release, e := dzs.AssetBytes(a)
	if e != nil {
		return nil, nil, e
	}
	if a["mediaType"] == "image/svg+xml" {
		defer release()
		safe, e := SafeSVG(raw)
		return safe, func() {}, e
	}
	return raw, release, nil
}
