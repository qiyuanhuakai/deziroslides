package dzs

import (
	"encoding/hex"
	"maps"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Restrict the editable source tree to inert text. Loading it never imports
// the authoring runtime, resolves packages, or executes the supplied file.
const maxAuthorBytes = 256 << 10

var gitLuaPath = regexp.MustCompile(`^scenes/[a-z0-9_~.-]+/sources/[a-z0-9_~.-]+\.lua$`)

func GitLua(scene, id string) string {
	return "scenes/" + gitKey(scene) + "/sources/" + gitKey(id) + ".lua"
}
func validLuaText(s string) bool {
	return len(s) > 0 && len(s) <= maxAuthorBytes && utf8.ValidString(s) && !strings.ContainsAny(s, "\x00\x1b")
}
func splitSources(sc Object, put func(string, []byte) error) (Object, error) {
	const key = "x-authoring"
	rows := array(sc[key])
	if len(rows) == 0 {
		return sc, nil
	}
	scene := maps.Clone(sc)
	rows = slices.Clone(rows)
	scene[key] = rows
	for i, item := range rows {
		b := obj(item)
		if b["kind"] != "lua" {
			continue
		}
		id, text := str(b["id"]), str(b["source"])
		path := GitLua(str(sc["id"]), id)
		hash := str(b["source_digest"])
		if pending := str(b["pending_digest"]); pending != "" {
			hash = pending
		}
		if id == "" || has(b, "source_path") || !validLuaText(text) {
			return nil, invalid(path)
		}
		if hash != Sum([]byte(text)) {
			return nil, badDigest(path)
		}
		if err := put(path, []byte(text)); err != nil {
			return nil, err
		}
		row := skip(b, "source")
		row["source_path"] = path
		rows[i] = row
	}
	return scene, nil
}
func joinSources(sc Object, read func(string) ([]byte, error)) error {
	for _, item := range array(sc["x-authoring"]) {
		b := obj(item)
		if b["kind"] != "lua" {
			continue
		}
		id := str(b["id"])
		path := GitLua(str(sc["id"]), id)
		if id == "" || b["source_path"] != path || has(b, "source") {
			return invalid(path)
		}
		built := str(b["source_digest"])
		if _, err := hex.DecodeString(built); len(built) != 64 || err != nil {
			return invalid(path)
		}
		raw, err := read(path)
		if err != nil {
			return err
		}
		text := string(raw)
		if !validLuaText(text) {
			return invalid(path)
		}
		delete(b, "source_path")
		b["source"] = text
		// Keep the generated baseline and its actual digest; only an explicit
		// rebuild can accept edits to this sidecar, including reverting an edit.
		if sum := Sum(raw); sum != built {
			b["pending_digest"] = sum
		} else {
			delete(b, "pending_digest")
		}
	}
	return nil
}
