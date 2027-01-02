package exporter

import (
	"bytes"
	"compress/gzip"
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
	"github.com/qiyuanhuakai/deziroslides/internal/playwire"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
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

// The source ID is common to both web entry points. The template hash also
// distinguishes the standard and interactive builds of a single revision.
var playerSource = regexp.MustCompile(`<meta name="deziroslides-player" content="([^"]+)">`)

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
	template := player
	profile := "standard"
	if meta[reactive.Manifest] != nil {
		manifest, err := reactive.Parse(meta[reactive.Manifest])
		if err != nil || len(manifest) == 0 || opts.Notes || opts.Standard {
			return nil, fail("INVALID_PLAYBACK_PROFILE", "profile")
		}
		template, err = workerTemplate(player)
		if err != nil {
			return nil, err
		}
		profile = "interactive"
	}
	files := map[string][]byte{}
	assets := maps.Clone(store.Obj(meta["x-assets"]))
	delete(meta, "x-assets")
	// Validate the public projection, including nested views, before embedding
	// media. Do not expose the matched string or the local source path.
	// Numerical columns contain only checked numbers and flags. Everything
	// else, including extension keys and non-numeric keyframes, remains in
	// the JSON projection scanned for private paths before compression.
	public := playwire.Project(&out)
	document, e := json.Marshal(public.Plan)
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
	if len(public.Series) > 0 {
		digest.Write([]byte{0})
		digest.Write(public.Series)
	}
	enc := json.NewEncoder(digest)
	sizes := map[string]int{"player": len(template) - len(marker), "document": len(document), "images": 0, "fonts": 0, "video": 0}
	media := []store.O{}
	seen := map[string]bool{}
	owner := map[string]string{}
	scripts := bytes.Buffer{}
	for _, id := range slices.Sorted(maps.Keys(assets)) {
		a := maps.Clone(store.Obj(assets[id]))
		assets[id] = a
		mediaType := store.Str(a["mediaType"])
		if fileReference.MatchString(store.Str(a["alt"])) {
			return nil, fail("PRIVATE_PATH", "assets", id)
		}
		data, release, e := publicMedia(a, id)
		if e != nil {
			return nil, e
		}
		// Inline data stays borrowed only through assembly. A folder owns
		// its files beyond this call, independently of the archive cache.
		if release != nil {
			defer release()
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
					encoded := base64.StdEncoding.EncodeToString(data)
					files[path] = []byte(`(window.__dzsMedia??={})["` + key + `"]="` + encoded + `";`)
					fmt.Fprintf(&scripts, `<script src="%s"></script>`, path)
				}
			} else {
				path := "media/" + key + "." + ext
				a["relative"] = path
				entry["path"] = path
				if _, exists := files[path]; !exists {
					if release != nil {
						data = bytes.Clone(data)
					}
					files[path] = data
				}
			}
			if !seen[key] {
				sizes[category] += len(files[store.Str(entry["path"])])
			}
		} else if previous, exists := owner[key]; exists {
			delete(a, "data")
			a["inlineRef"] = previous
		} else {
			a["data"] = data
			owner[key] = id
			sizes[category] += base64.StdEncoding.EncodedLen(len(data))
		}
		seen[key] = true
		media = append(media, entry)
	}
	if len(assets) > 0 {
		meta["x-assets"] = assets
	}
	info := store.O{
		"revision": opts.Revision, "fingerprint": hex.EncodeToString(digest.Sum(nil)),
		"playerVersion": dzs.Writer, "planVersion": 1, "playerBuild": hash(template)[:16],
		"profile": profile, "notes": opts.Notes, "reading": opts.Reading,
		"folder": opts.Folder, "requiresHTTP": false,
	}
	if m := playerSource.FindSubmatch(template); len(m) == 2 {
		info["playerSource"] = string(m[1])
	}
	if profile == "interactive" {
		info["workerSHA256"] = hash(worker)
		info["workerBytes"] = len(worker)
	}
	if unavailable := store.Obj(meta[reactive.Disabled]); len(unavailable) > 0 {
		info["savedControls"] = unavailable
	}
	container := store.O{"prefs": store.O{"language": opts.Language, "keep": keep, "menuTheme": desktop.Prefs{Material: opts.PlayerTheme, Dark: opts.PlayerDark}.CanvasTheme()}, "delivery": info}
	if len(public.Series) > 0 || len(document) > 2<<20 || !opts.Folder && sizes["video"]+sizes["images"]+sizes["fonts"] > 2<<20 {
		size := 8 + len(document) + len(public.Series)
		if size > playwire.MaxBytes {
			return nil, fail("LIMIT_EXCEEDED", "plan")
		}
		var compressed bytes.Buffer
		w, _ := gzip.NewWriterLevel(&compressed, 3)
		if e = playwire.Write(w, document, public.Series); e != nil {
			return nil, e
		}
		if e = w.Close(); e != nil {
			return nil, e
		}
		container["packedPlan"] = compressed.Bytes()
		container["planBytes"] = size
		container["assets"] = assets
		info["planVersion"] = 2
		info["transport"] = "DZP1+gzip"
		sizes["document"] = base64.StdEncoding.EncodedLen(compressed.Len())
	} else {
		container["plan"] = &out
	}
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
	index, e := assembleIndex(template, container)
	if e != nil {
		return nil, e
	}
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

// Public string assets have already passed projection and SVG sanitization.
// Archive-backed assets use the same validation and sanitization as the
// native renderer without going through a base64 JSON round trip.
func publicMedia(a store.O, id string) ([]byte, func(), error) {
	if s, ok := a["data"].(string); ok {
		if s == "" {
			return nil, nil, fail("MISSING_ASSET", "assets", id)
		}
		b, err := base64.StdEncoding.DecodeString(s)
		if err != nil {
			return nil, nil, fail("CORRUPT_ASSET", "assets", id)
		}
		return b, nil, nil
	}
	if a["data"] == nil {
		return nil, nil, fail("MISSING_ASSET", "assets", id)
	}
	b, done, err := store.RenderBytes(a)
	if err != nil {
		return nil, nil, err
	}
	if len(b) == 0 {
		done()
		return nil, nil, fail("MISSING_ASSET", "assets", id)
	}
	return b, done, nil
}
