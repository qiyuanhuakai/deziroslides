package exporter

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

// The data script is JSON, never executable user-authored markup. Folder
// resources use ordinary relative paths and work without fetch or a server.
type HTMLPackage struct {
	Index  []byte
	Files  map[string][]byte
	Report store.O
}

var fileReference = regexp.MustCompile(`(?i)(?:file://|(?:^|[ "'(])[a-z]:[\\/][^"\\/\s]+|(?:^|[ "'(])/(?:users|home|private/var|mnt/[a-z])/[^/\s]+/|(?:^|[ "'(])(?:\\\\|//)[a-z0-9_.-]+[/\\][^ "\\/:\s]+)`)

func hash(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}
func assetPayload(a store.O) (string, error) {
	if s, ok := a["data"].(string); ok {
		return s, nil
	}
	b, e := json.Marshal(a["data"])
	if e != nil {
		return "", e
	}
	var s string
	e = json.Unmarshal(b, &s)
	return s, e
}
func BuildHTML(d *Delivery, keep bool) (*HTMLPackage, error) {
	if bytes.Count(player, []byte(marker)) != 1 {
		return nil, fmt.Errorf("invalid player template")
	}
	out := *d.Plan
	opts := d.Options
	out.Doc = maps.Clone(out.Doc)
	meta := maps.Clone(store.Obj(out.Doc["meta"]))
	out.Doc["meta"] = meta
	files := map[string][]byte{}
	assets := maps.Clone(store.Obj(meta["x-assets"]))
	delete(meta, "x-assets")
	// Validate the public projection, including nested views, before embedding
	// media. Do not expose the matched string or the local source path.
	document, e := json.Marshal(&out)
	if e != nil {
		return nil, e
	}
	if fileReference.Match(bytes.ReplaceAll(document, []byte(`\\`), []byte(`/`))) {
		return nil, fail("PRIVATE_PATH", "document")
	}
	// The public revision includes media metadata and each content digest.
	// Avoid hashing base64 again or including transport-specific filenames.
	digest := sha256.New()
	digest.Write(document)
	enc := json.NewEncoder(digest)
	sizes := map[string]int{"player": len(player) - len(marker), "document": len(document), "images": 0, "fonts": 0, "video": 0}
	media := []store.O{}
	seen := map[string]bool{}
	scripts := bytes.Buffer{}
	for _, id := range slices.Sorted(maps.Keys(assets)) {
		a := maps.Clone(store.Obj(assets[id]))
		assets[id] = a
		mediaType := store.Str(a["mediaType"])
		if fileReference.MatchString(store.Str(a["alt"])) {
			return nil, fail("PRIVATE_PATH", "assets", id)
		}
		encoded, e := assetPayload(a)
		if e != nil {
			return nil, e
		}
		if len(encoded) == 0 {
			return nil, fail("MISSING_ASSET", "assets", id)
		}
		data, e := base64.StdEncoding.DecodeString(encoded)
		if e != nil {
			return nil, fail("CORRUPT_ASSET", "assets", id)
		}
		key := hash(data)
		identity := maps.Clone(a)
		delete(identity, "data")
		if e := enc.Encode([]any{id, identity, key}); e != nil {
			return nil, e
		}
		category, ext := "images", map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/webp": "webp", "video/mp4": "mp4"}[mediaType]
		if mediaType == "video/mp4" {
			category = "video"
		}
		if strings.HasPrefix(mediaType, "font/") {
			category = "fonts"
		}
		entry := store.O{"id": id, "mediaType": mediaType, "bytes": len(data), "sha256": key}
		if category == "fonts" {
			entry["family"] = a["family"]
			entry["embeddingAllowed"] = true
		}
		if opts.Folder {
			delete(a, "data")
			// SVG path morphing and FontFace on file:// need the bytes in memory.
			// Classic script payloads contain only base64 and a generated digest.
			if ext == "" {
				path := "media/" + key + ".js"
				a["packed"] = key
				entry["path"] = path
				if _, ok := files[path]; !ok {
					files[path] = []byte(`(window.__dzsMedia??={})["` + key + `"]="` + encoded + `";`)
					fmt.Fprintf(&scripts, `<script src="%s"></script>`, path)
				}
			} else {
				path := "media/" + key + "." + ext
				a["relative"] = path
				entry["path"] = path
				files[path] = data
			}
			if !seen[key] {
				sizes[category] += len(files[store.Str(entry["path"])])
			}
		} else {
			a["data"] = encoded
			sizes[category] += len(encoded)
		}
		seen[key] = true
		media = append(media, entry)
	}
	if len(assets) > 0 {
		meta["x-assets"] = assets
	}
	info := store.O{"revision": opts.Revision, "fingerprint": hex.EncodeToString(digest.Sum(nil)), "playerVersion": dzs.Writer, "planVersion": 1, "playerBuild": hash(player)[:16], "notes": opts.Notes, "reading": opts.Reading, "folder": opts.Folder, "requiresHTTP": false}
	raw, e := json.Marshal(store.O{"plan": &out, "prefs": store.O{"language": opts.Language, "keep": keep, "menuTheme": desktop.Prefs{Material: opts.PlayerTheme, Dark: opts.PlayerDark}.CanvasTheme()}, "delivery": info})
	if e != nil {
		return nil, e
	}
	template := player
	if opts.Folder {
		for _, src := range []string{"img-src", "media-src"} {
			template = bytes.Replace(template, []byte(src+" data:"), []byte(src+" data: 'self'"), 1)
		}
		if scripts.Len() != 0 {
			template = bytes.Replace(template, []byte("script-src 'unsafe-inline'"), []byte("script-src 'unsafe-inline' 'self'"), 1)
			const point = "<title>DeziroSlides</title>"
			if bytes.Count(template, []byte(point)) != 1 {
				return nil, fmt.Errorf("invalid player template")
			}
			template = bytes.Replace(template, []byte(point), append(scripts.Bytes(), []byte(point)...), 1)
		}
	}
	index := bytes.Replace(template, []byte(marker), raw, 1)
	report := maps.Clone(info)
	report["privacy"] = "public-dependencies"
	if opts.Notes {
		report["privacy"] = "notes-included"
	}
	report["scope"] = d.Disclosure()
	report["media"] = media
	report["sizes"] = sizes
	report["uniqueMedia"] = len(seen)
	report["indexBytes"] = len(index)
	report["readingUnits"] = lenFromReading(meta["x-reading"])
	report["unembedded"] = []string{}
	report["resourcePolicy"] = "offline"
	report["differences"] = []string{"browser-fullscreen", "speaker-popup", "system-fonts", "media-codecs", "native-window-controls"}
	fonts := []store.O{}
	replacements := []string{}
	checked := map[string]bool{}
	for _, u := range d.Plan.FontReport() {
		if checked[u.Family] {
			continue
		}
		checked[u.Family] = true
		row := store.O{"family": u.Family, "embedded": u.Embedded}
		if !u.Embedded {
			replacements = append(replacements, u.Family)
			row["policy"] = "system-or-fallback"
		} else {
			row["policy"] = "embedding-allowed"
		}
		if u.Code != "" {
			row["warning"] = u.Code
		}
		fonts = append(fonts, row)
	}
	report["unembedded"] = replacements
	report["fonts"] = fonts
	if opts.Folder {
		manifest := maps.Clone(report)
		manifest["entry"] = "index.html"
		manifest["indexSHA256"] = hash(index)
		manifest["format"] = "deziroslides.html/1"
		files["manifest.json"], e = json.MarshalIndent(manifest, "", "  ")
		if e != nil {
			return nil, e
		}
	}
	total := len(index)
	for _, data := range files {
		total += len(data)
	}
	report["bytes"] = total
	return &HTMLPackage{Index: index, Files: files, Report: report}, nil
}
func lenFromReading(a any) int {
	if l, ok := a.([]store.O); ok {
		return len(l)
	}
	return len(store.List(a))
}
