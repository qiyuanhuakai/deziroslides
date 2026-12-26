package store

import (
	"encoding/binary"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
)

// Narration is private PCM, mono at 16 kHz. The fixed header allows sample
// accurate, lossless edits to one visit without rewriting adjacent audio.
const VoiceRate = 16000
const VoiceType = "audio/wav"

func VoiceHeader(samples int) []byte {
	header := make([]byte, 44)
	copy(header, "RIFF")
	copy(header[8:], "WAVEfmt ")
	put := binary.LittleEndian.PutUint32
	put(header[4:], uint32(samples*2+36))
	put(header[16:], 16)
	put(header[20:], 0x00010001)
	put(header[24:], VoiceRate)
	put(header[28:], VoiceRate*2)
	put(header[32:], 0x00100002)
	copy(header[36:], "data")
	put(header[40:], uint32(samples*2))
	return header
}
func VoiceSamples(ms float64) int { return int(math.Round(ms * VoiceRate / 1000)) }
func VoiceAsset(pcm []byte) (O, error) {
	if len(pcm) == 0 || len(pcm)%2 != 0 || len(pcm)+44 > 128<<20 {
		return nil, issue("VOICE_LENGTH", "/recordings")
	}
	asset, e := Resource("narration.wav", VoiceType, "", append(VoiceHeader(len(pcm)/2), pcm...))
	if e == nil {
		asset["private"] = true
		asset["x-narration"] = true
		asset["durationMs"] = float64(len(pcm)) * 500 / VoiceRate
	}
	return asset, e
}

// Broken references caused by later edits must remain repairable. Structural
// errors are rejected here. The playback resolver reports stale targets and
// unavailable visit media against the specific selected route.
func (b *Book) indexRecordings(d O) error {
	recs, err := indexCollection(List(d["recordings"]), "/recordings")
	if err != nil {
		return err
	}
	b.Collections["recordings"] = recs
	for id, rec := range recs {
		visits := List(rec["visits"])
		path := "/recordings/" + id + "/visits"
		if _, e := indexCollection(visits, path); e != nil {
			return e
		}
		if len(visits) == 0 || len(visits) > 100000 {
			return issue("INVALID_RECORDING", path, id)
		}
		for j, v := range visits {
			row := Obj(v)
			at := fmt.Sprintf("%s/%d", path, j)
			duration := Num(row["durationMs"], -1)
			if Str(row["sceneId"]) == "" || duration <= 0 || duration > 86400000 {
				return issue("INVALID_RECORDING", at, id)
			}
			events := List(row["events"])
			if len(events) == 0 || len(events) > 1000000 {
				return issue("INVALID_RECORDING", at+"/events", id)
			}
			last := -1.
			for k, x := range events {
				event := Obj(x)
				ms := Num(event["atMs"], -1)
				if ms < 0 || ms < last || ms > duration+0.001 || k == 0 && (ms != 0 || Obj(event["pose"]) == nil) {
					return issue("INVALID_RECORDING", fmt.Sprintf("%s/events/%d", at, k), id)
				}
				last = ms
			}
			if key := Str(row["audioAssetId"]); key != "" {
				asset := b.Get("assets", key)
				if asset == nil {
					b.Warnings = append(b.Warnings, Problem{Code: "RECORDING_MEDIA_MISSING", Path: at + "/audioAssetId", IDs: []string{id, Str(row["id"]), key}})
				} else if asset["mediaType"] != VoiceType || !IsPrivate(asset) {
					return issue("INVALID_RECORDING", at+"/audioAssetId", id, key)
				}
			}
		}
	}
	for _, asset := range b.Collections["assets"] {
		if asset["mediaType"] == VoiceType && !IsPrivate(asset) {
			return issue("PRIVATE_RECORDING", "/assets", Str(asset["id"]))
		}
	}
	return nil
}
func RecordingMedia(o O) bool { return o["mediaType"] == VoiceType || o["x-narration"] == true }
func (s *Store) EditRecording(rev uint64, id string, take O, media []O) (uint64, error) {
	if id == "" || strings.ContainsAny(id, "/\\") || take != nil && take["id"] != id {
		return rev, issue("INVALID_RECORDING", "/recordings")
	}
	return s.Change(rev, false, func(d O, p *Plan) error {
		if p.Book == nil {
			return issue("UNSUPPORTED_FORMAT", "/recordings")
		}
		rows := List(d["recordings"])
		at := slices.IndexFunc(rows, func(v any) bool { return Obj(v)["id"] == id })
		if take == nil {
			if at < 0 {
				return issue("NOT_FOUND", "/recordings", id)
			}
			rows = slices.Delete(rows, at, at+1)
		} else {
			entry := Copy(take)
			entry["private"] = true
			if at < 0 {
				rows = append(rows, entry)
			} else {
				rows[at] = entry
			}
		}
		if len(rows) == 0 {
			delete(d, "recordings")
		} else {
			d["recordings"] = rows
		}
		assets := List(d["assets"])
		for _, a := range media {
			if !IsPrivate(a) || a["mediaType"] != VoiceType || checkAsset(a, "/assets") != nil {
				return issue("INVALID_RECORDING", "/assets")
			}
			if !slices.ContainsFunc(assets, func(v any) bool { return Obj(v)["id"] == a["id"] }) {
				assets = append(assets, Copy(a))
			}
		}
		used := map[string]bool{}
		for _, x := range rows {
			for _, v := range List(Obj(x)["visits"]) {
				used[Str(Obj(v)["audioAssetId"])] = true
			}
		}
		assets = slices.DeleteFunc(assets, func(v any) bool { return RecordingMedia(Obj(v)) && !used[Str(Obj(v)["id"])] })
		if len(assets) > 0 || Has(d, "assets") {
			d["assets"] = assets
		}
		return nil
	})
}

// RecordingSummaries is an explicit listing. It never includes narration,
// event variables, camera history, ink, identity metadata or filesystem paths.
func RecordingSummaries(d O) []O {
	result := []O{}
	for _, x := range List(d["recordings"]) {
		rec := Obj(x)
		ms, voice := 0., false
		visits := []O{}
		for _, el := range List(rec["visits"]) {
			v := Obj(el)
			length := Num(v["durationMs"], 0)
			spoken := Str(v["audioAssetId"]) != ""
			visits = append(visits, O{"id": v["id"], "slideId": v["slideId"], "sceneId": v["sceneId"], "startMs": ms, "durationMs": length, "voice": spoken})
			ms += length
			voice = voice || spoken
		}
		result = append(result, O{"id": rec["id"], "title": rec["title"], "routeId": rec["routeId"], "durationMs": ms, "visits": visits, "voice": voice})
	}
	return result
}

func recordingDomain(d O, id string) O {
	var out O
	for i, raw := range List(d["recordings"]) {
		if Obj(raw)["documentId"] == id {
			continue
		}
		if out == nil {
			out = maps.Clone(d)
			out["recordings"] = slices.Clone(List(d["recordings"]))
		}
		row := maps.Clone(Obj(raw))
		row["documentId"] = id
		List(out["recordings"])[i] = row
	}
	if out != nil {
		return out
	}
	return d
}

func WithoutRecordings(d O) O {
	if d == nil {
		return nil
	}
	out := maps.Clone(d)
	delete(out, "recordings")
	if list := List(d["assets"]); len(list) > 0 {
		out["assets"] = slices.DeleteFunc(slices.Clone(list), func(v any) bool { return RecordingMedia(Obj(v)) })
	}
	return out
}
