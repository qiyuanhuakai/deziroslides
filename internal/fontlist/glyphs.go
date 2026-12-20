package fontlist

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"strings"
	"sync"
	"unicode"

	"github.com/go-text/typesetting/font"
	ot "github.com/go-text/typesetting/font/opentype"
	"github.com/go-text/typesetting/font/opentype/tables"
)

// Cache Unicode maps, not full outlines or open file handles. Fonts are
// addressed by installed family name, never by a path from a presentation.
type face struct {
	path   string
	index  int
	aspect font.Aspect
	once   sync.Once
	cmap   font.Cmap
}

func (f *face) coverage() font.Cmap {
	f.once.Do(func() {
		if f.cmap != nil || f.path == "" {
			return
		}
		file, err := os.Open(f.path)
		if err != nil {
			return
		}
		defer file.Close()
		loaders, err := ot.NewLoaders(file)
		if err != nil || len(loaders) <= f.index {
			return
		}
		f.cmap, _ = readMap(loaders[f.index])
	})
	return f.cmap
}
func readMap(ld *ot.Loader) (font.Cmap, error) {
	raw, _ := ld.RawTable(ot.MustNewTag("OS/2"))
	os2, _, _ := tables.ParseOs2(raw)
	raw, err := ld.RawTable(ot.MustNewTag("cmap"))
	if err != nil {
		return nil, err
	}
	tab, _, err := tables.ParseCmap(raw)
	if err != nil {
		return nil, err
	}
	cmap, _, err := font.ProcessCmap(tab, os2.FontPage())
	return cmap, err
}

type Metadata struct {
	Family     string
	Weight     int
	Italic     bool
	Embeddable bool
	Media      string
	face       *face
}

// Inspect only accepts a single OpenType face. For an editable document
// accept installable/editable embedding, no bitmap-only data, no subsetting.
// See https://learn.microsoft.com/typography/opentype/spec/os2#fstype
func Inspect(data []byte) (Metadata, error) {
	invalid := errors.New("INVALID_FONT")
	if len(data) < 12 {
		return Metadata{}, invalid
	}
	media := ""
	switch string(data[:4]) {
	case "\x00\x01\x00\x00", "true":
		media = "font/ttf"
	case "OTTO":
		media = "font/otf"
	case "wOFF":
		media = "font/woff"
	default:
		return Metadata{}, invalid
	}
	loader, err := ot.NewLoader(bytes.NewReader(data))
	if err != nil {
		return Metadata{}, invalid
	}
	raw, err := loader.RawTable(ot.MustNewTag("OS/2"))
	if err != nil || len(raw) < 10 {
		return Metadata{}, invalid
	}
	flags := binary.BigEndian.Uint16(raw[8:10])
	desc, _ := font.Describe(loader, nil)
	if desc.Family == "" {
		return Metadata{}, invalid
	}
	fontData, err := font.NewFont(loader)
	if err != nil {
		return Metadata{}, invalid
	}
	desc.Aspect.SetDefaults()
	return Metadata{Family: desc.Family, Weight: int(desc.Aspect.Weight), Italic: desc.Aspect.Style == font.StyleItalic,
		Embeddable: flags&0x0200 == 0 && (flags&15 == 0 || flags&15 == 8), Media: media,
		face: &face{aspect: desc.Aspect, cmap: fontData.Cmap}}, nil
}

type Inspector struct{ extra map[string][]*face }

func (c *Inspector) Add(m Metadata) {
	if m.face == nil {
		return
	}
	if c.extra == nil {
		c.extra = map[string][]*face{}
	}
	key := strings.ToLower(m.Family)
	c.extra[key] = append(c.extra[key], m.face)
}
func generic(name string) bool {
	switch name {
	case "", "sans-serif", "serif", "system-ui", "monospace", "cursive", "math", "fantasy", "emoji", "ui-sans-serif", "ui-serif", "ui-rounded", "ui-monospace":
		return true
	}
	return false
}

// Missing returns the unique absent code points of the requested face.
// A browser may still display these using a fallback family.
func (c *Inspector) Missing(family, text string, weight int, italic bool) (bool, string) {
	key := strings.Trim(strings.ToLower(strings.TrimSpace(family)), "\"'")
	if generic(key) {
		return false, ""
	}
	values := c.extra[key]
	if len(values) == 0 {
		_, system := systemFonts()
		values = system[key]
	}
	var selected *face
	score := math.Inf(1)
	for _, f := range values {
		cost := math.Abs(float64(f.aspect.Weight) - float64(weight))
		if (f.aspect.Style == font.StyleItalic) != italic {
			cost += 2000
		}
		if cost < score {
			score = cost
			selected = f
		}
	}
	if selected == nil {
		return true, ""
	}
	cmap := selected.coverage()
	if cmap == nil {
		return true, ""
	}
	seen := map[rune]bool{}
	var missing strings.Builder
	for _, r := range text {
		if seen[r] || unicode.IsSpace(r) || unicode.IsControl(r) || unicode.In(r, unicode.Cf) || r >= 0xfe00 && r <= 0xfe0f || r >= 0xe0100 && r <= 0xe01ef {
			continue
		}
		seen[r] = true
		if gid, ok := cmap.Lookup(r); !ok || gid == 0 {
			missing.WriteRune(r)
		}
	}
	return false, missing.String()
}
