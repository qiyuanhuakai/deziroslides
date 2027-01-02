package exporter

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"unicode/utf16"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// A fragment consists of JSON syntax followed optionally by a base64
// value. Only JSON-encoded metadata and IDs enter the text. The standard
// base64 alphabet has no quotes, backslashes or HTML delimiters.
type scriptPart struct {
	text   []byte
	binary []byte
}

// Keep large script nodes single-byte in browsers. Even one non-Latin
// caption can otherwise widen the whole media payload. Escaped Unicode
// must survive JSON.parse exactly, including non-BMP characters.
func narrowJSON(raw []byte) []byte {
	const hex = "0123456789abcdef"
	unit := func(b []byte, r rune) []byte {
		return append(b, '\\', 'u', hex[r>>12], hex[r>>8&15], hex[r>>4&15], hex[r&15])
	}
	start := 0
	var out []byte
	for i, r := range string(raw) {
		if r < 128 {
			continue
		}
		out = append(out, raw[start:i]...)
		if r <= 0xffff {
			out = unit(out, r)
		} else {
			h, l := utf16.EncodeRune(r)
			out = unit(unit(out, h), l)
		}
		start = i + len(string(r))
	}
	if start == 0 {
		return raw
	}
	return append(out, raw[start:]...)
}

// assembleIndex uses exactly the normal JSON data shape. For a packed
// delivery, encode media and trajectory bytes directly into the resulting
// file. No intermediate full-size JSON string or pooled encoder buffer.
func assembleIndex(template []byte, container store.O) ([]byte, error) {
	packed, ok := container["packedPlan"].([]byte)
	if !ok {
		raw, err := json.Marshal(container)
		if err != nil {
			return nil, err
		}
		return bytes.Replace(template, []byte(marker), raw, 1), nil
	}
	before, after, ok := bytes.Cut(template, []byte(marker))
	if !ok {
		return nil, fmt.Errorf("invalid player template")
	}
	assets := store.Obj(container["assets"])
	meta := maps.Clone(container)
	delete(meta, "assets")
	delete(meta, "packedPlan")
	opening, err := json.Marshal(meta)
	if err != nil {
		return nil, err
	}
	opening = opening[:len(opening)-1]
	if len(meta) > 0 {
		opening = append(opening, ',')
	}
	opening = append(opening, `"packedPlan":`...)
	parts := []scriptPart{{narrowJSON(opening), packed}, {[]byte(`,"assets":{`), nil}}
	for i, id := range slices.Sorted(maps.Keys(assets)) {
		a := maps.Clone(store.Obj(assets[id]))
		var data []byte
		if v, exists := a["data"]; exists {
			data, ok = v.([]byte)
			if !ok || len(data) == 0 {
				return nil, fail("CORRUPT_ASSET", "assets", id)
			}
			delete(a, "data")
		}
		obj, e := json.Marshal(a)
		if e != nil {
			return nil, e
		}
		key, _ := json.Marshal(id)
		var first []byte
		if i != 0 {
			first = append(first, ',')
		}
		first = append(append(first, key...), ':')
		if len(data) > 0 {
			first = append(first, obj[:len(obj)-1]...)
			if len(a) > 0 {
				first = append(first, ',')
			}
			first = append(first, `"data":`...)
			parts = append(parts, scriptPart{narrowJSON(first), data}, scriptPart{[]byte("}"), nil})
		} else {
			parts = append(parts, scriptPart{narrowJSON(append(first, obj...)), nil})
		}
	}
	total := len(before) + len(after) + 2
	for _, part := range parts {
		total += len(part.text)
		if part.binary != nil {
			total += 2 + base64.StdEncoding.EncodedLen(len(part.binary))
		}
	}
	result := make([]byte, 0, total)
	result = append(result, before...)
	for _, part := range parts {
		result = append(result, part.text...)
		if part.binary != nil {
			result = append(result, '"')
			result = base64.StdEncoding.AppendEncode(result, part.binary)
			result = append(result, '"')
		}
	}
	return append(append(result, '}', '}'), after...), nil
}
