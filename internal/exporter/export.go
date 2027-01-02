// Package exporter serializes a validated rendering plan into a self-contained
// player. The player never needs the author's edit history or original ops.
package exporter

import (
	"bytes"
	_ "embed"
	"encoding/base64"
	"fmt"
	"strings"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"golang.org/x/net/html"
)

//go:generate node ../../scripts/player-assets.mjs ensure
//go:embed player.html
var player []byte

const marker = "DEZIRO_DATA_GOES_HERE"

func Export(p *store.Plan, strip bool, language string, keep bool) ([]byte, error) {
	if bytes.Count(player, []byte(marker)) != 1 {
		return nil, fmt.Errorf("invalid player template")
	}
	out, err := publicHTML(p, false, !strip)
	if err != nil {
		return nil, err
	}
	if err := checkResources(p, out); err != nil {
		return nil, err
	}
	store.Obj(out.Doc["meta"])["x-reading"] = readingUnits(p, "")
	pack, e := BuildHTML(&Delivery{Plan: out, Format: "html", Options: Options{Language: language, Notes: !strip}}, keep)
	if e != nil {
		return nil, e
	}
	return pack.Index, nil
}
func checkResources(p, out *store.Plan) error {
	if p.Book == nil {
		if e := check(p.Doc, ""); e != nil {
			return e
		}
	} else {
		for _, v := range store.Obj(store.Obj(out.Doc["meta"])["x-scenes"]) {
			if e := check(p.Book.Scenes[store.Str(store.Obj(v)["id"])].Doc, ""); e != nil {
				return e
			}
		}
	}
	return nil
}
func HTML(out *store.Plan, language string, keep bool) ([]byte, error) {
	pack, e := BuildHTML(&Delivery{Plan: out, Format: "html", Options: Options{Language: language}}, keep)
	if e != nil {
		return nil, e
	}
	return pack.Index, nil
}
func check(v any, path string) error {
	switch x := v.(type) {
	case store.O:
		for k, o := range x {
			if k == "note" {
				continue
			}
			if e := check(o, path+"/"+k); e != nil {
				return e
			}
		}
	case []any:
		for i, o := range x {
			if e := check(o, fmt.Sprintf("%s/%d", path, i)); e != nil {
				return e
			}
		}
	case string:
		if !strings.Contains(strings.ToLower(x), "<img") {
			return nil
		}
		z := html.NewTokenizer(strings.NewReader(x))
		for {
			tt := z.Next()
			if tt == html.ErrorToken {
				break
			}
			if tt != html.StartTagToken && tt != html.SelfClosingTagToken {
				continue
			}
			tag := z.Token()
			if tag.Data != "img" {
				continue
			}
			src := ""
			for _, a := range tag.Attr {
				if a.Key == "src" {
					src = a.Val
				}
			}
			prefix, data, _ := strings.Cut(src, ",")
			raw, e := base64.StdEncoding.DecodeString(data)
			valid := false
			if e == nil {
				switch strings.ToLower(prefix) {
				case "data:image/png;base64":
					valid = bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n"))
				case "data:image/jpeg;base64":
					valid = bytes.HasPrefix(raw, []byte("\xff\xd8\xff"))
				case "data:image/webp;base64":
					valid = len(raw) > 12 && string(raw[:4]) == "RIFF" && string(raw[8:12]) == "WEBP"
				}
			}
			if !valid {
				return fmt.Errorf("IMAGE_NOT_INLINE %s", path)
			}
		}
	}
	return nil
}
