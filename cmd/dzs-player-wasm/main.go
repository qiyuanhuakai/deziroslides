//go:build js && wasm

// Command dzs-player-wasm hosts the same Go sampler used by the native stage.
// A single synchronous call returns the complete tree for one display tick.
package main

import (
	"encoding/json"
	"errors"
	"maps"
	"runtime"
	"runtime/debug"
	"slices"
	"syscall/js"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/engine/vector"
	"github.com/qiyuanhuakai/deziroslides/internal/formula"
	"github.com/qiyuanhuakai/deziroslides/internal/playwire"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/webplayer"
)

type result struct {
	Value   any            `json:"value,omitempty"`
	Error   string         `json:"error,omitempty"`
	Problem *formula.Error `json:"problem,omitempty"`
}

type opened struct {
	full     *store.Plan
	transfer map[string]any
	Plan     playwire.Plan `json:"plan"`
	Handle   int           `json:"handle"`
}

// detach transfers only the already projected public plan. Never expose the
// input archive, asset paths, private pages or views into growing Go memory.
// Each binary resource is copied once, regardless of how many IDs name it.
// The JS host reconstructs the normal plan for a presenter in another window.
func (file *opened) detach() error {
	copyBytes := func(data []byte) js.Value {
		dst := js.Global().Get("Uint8Array").New(len(data))
		js.CopyBytesToJS(dst, data)
		return dst
	}
	assets := store.Obj(engine.Meta(file.Plan.Plan)["x-assets"])
	var media []any
	indices := map[string]int{}
	for _, id := range slices.Sorted(maps.Keys(assets)) {
		asset := store.Obj(assets[id])
		if _, inline := asset["data"].(string); inline {
			// The self-contained JSON input already has an encoded payload.
			continue
		}
		key := store.RenderIdentity(asset)
		index, found := indices[key]
		if key == "" || !found {
			raw, err := copyMovie(asset)
			if err != nil {
				return err
			}
			if raw.IsUndefined() {
				// Same validation and SVG sanitization as the desktop renderer.
				data, release, err := store.RenderBytes(asset)
				if err != nil {
					return err
				}
				raw = copyBytes(data)
				release()
			}
			index = len(media)
			indices[key] = index
			media = append(media, raw)
		}
		entry := maps.Clone(asset)
		entry["data"] = index
		assets[id] = entry
	}
	if len(media) > 0 || len(file.Plan.Series) > 0 {
		file.transfer = map[string]any{"media": media}
		if len(file.Plan.Series) > 0 {
			file.transfer["series"] = copyBytes(file.Plan.Series)
			file.Plan.Series = nil
		}
	}
	return nil
}

var sessions = map[int]*webplayer.Session{}
var serial int

// One reusable scratch buffer. The JS host owns a copy for the lifetime
// of its draw packet and never retains a view into growing WASM memory.
var effects []byte

// Linear WASM memory can grow but cannot shrink. Separate the peak for
// validating author records from the peak for serializing the public plan.
// Never request a collection in the sampling or interaction path.
func releaseLoadScratch() {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	if m.HeapAlloc > 48<<20 {
		runtime.GC()
	}
}

func run(cmd string, id int, data js.Value) (any, error) {
	switch cmd {
	case "loaded":
		// The previous JS call has copied the returned JSON. Neither the archive
		// nor its temporary compiled/serialized forms need survive the load.
		if sessions[id] != nil {
			releaseLoadScratch()
		}
		return nil, nil
	case "memory":
		// Aggregate counters only. Reading these synchronizes with the runtime,
		// so collect on explicit diagnostic requests, never on a playback tick.
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return map[string]any{"heap": m.HeapAlloc, "objects": m.HeapObjects, "allocated": m.TotalAlloc, "next": m.NextGC, "collections": m.NumGC, "pauseNs": m.PauseTotalNs, "reserved": m.Sys}, nil
	case "open":
		if !allowOpen {
			return nil, errors.New("COMPILED_PLAN_ONLY")
		}
		if !data.InstanceOf(js.Global().Get("Uint8Array")) {
			return nil, errors.New("INVALID_FILE")
		}
		n := data.Get("byteLength").Float()
		if n <= 0 || n > webplayer.MaxFileBytes {
			return nil, errors.New("LIMIT_EXCEEDED")
		}
		if len(sessions) >= 128 {
			return nil, errors.New("SESSION_LIMIT")
		}
		// A large import has two transient working sets, validation and
		// projection. Limit additional headroom during that call only, on
		// top of any existing sessions. Keep a stricter caller limit intact.
		if n > 4<<20 {
			var m runtime.MemStats
			runtime.ReadMemStats(&m)
			prior := debug.SetMemoryLimit(-1)
			if goal := int64(m.HeapAlloc) + max(96<<20, 2*int64(n)); goal < prior {
				debug.SetMemoryLimit(goal)
				defer debug.SetMemoryLimit(prior)
			}
		}
		plan, err := openLocal(data, int(n))
		if n > 4<<20 {
			releaseLoadScratch()
		}
		if err != nil {
			return nil, err
		}
		serial++
		file := &opened{full: plan, Plan: playwire.Project(plan), Handle: serial}
		if err = file.detach(); err != nil {
			return nil, err
		}
		return file, nil
	case "mount":
		if len(sessions) >= 128 {
			return nil, errors.New("SESSION_LIMIT")
		}
		var raw []byte
		if data.Type() == js.TypeString {
			raw = []byte(data.String())
		} else if data.InstanceOf(js.Global().Get("Uint8Array")) {
			n := data.Get("byteLength").Float()
			if n < 8 || n > playwire.MaxBytes {
				return nil, playwire.ErrInvalid
			}
			raw = make([]byte, int(n))
			if js.CopyBytesToGo(raw, data) != len(raw) {
				return nil, playwire.ErrInvalid
			}
		} else {
			return nil, playwire.ErrInvalid
		}
		p, err := webplayer.Decode(raw)
		if err != nil {
			return nil, err
		}
		serial++
		engine.CompactPlayback(p)
		sessions[serial] = webplayer.New(p)
		return serial, nil
	case "release":
		sessions[id].Close()
		delete(sessions, id)
		return nil, nil
	case "vector":
		// Called once per SVG resource pair. Per-frame calls carry only the
		// motion progress and never copy media into the playback session.
		var q struct {
			Source, Target []byte
			Pairs          []any
		}
		if err := json.Unmarshal([]byte(data.String()), &q); err != nil {
			return nil, err
		}
		return vector.Compile(q.Source, q.Target, store.O{"pairs": q.Pairs}), nil
	case "parts":
		var queries []engine.PartRequest
		if err := json.Unmarshal([]byte(data.String()), &queries); err != nil {
			return nil, err
		}
		masks := make([][]float64, len(queries))
		for i, q := range queries {
			masks[i] = q.Mask()
		}
		return masks, nil
	case "math":
		var q struct {
			Source         string
			Display, Typst bool
		}
		if err := json.Unmarshal([]byte(data.String()), &q); err != nil {
			return nil, err
		}
		b, err := formula.MathML(q.Source, q.Display, q.Typst)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	}
	s := sessions[id]
	if s == nil {
		return nil, errors.New("INVALID_SESSION")
	}
	if cmd == "frame" {
		return s.FrameJSON([]byte(data.String()), effects)
	}
	var req webplayer.Request
	if err := json.Unmarshal([]byte(data.String()), &req); err != nil {
		return nil, err
	}
	req.Scratch = effects[:0]
	value, err := s.Call(cmd, req)
	if err == nil && cmd == "prepare" && value == true {
		// Go on js/wasm must scan its live heap on the calling thread.
		// A large, recently used deck may have less than one long step's
		// allocation margin left. Limit this check to a new idle boundary
		// acknowledged by the current view. A DOM / live-parameter page
		// has no vector sheet but can leave just as much transient data.
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		if m.NextGC >= 48<<20 && m.HeapAlloc > m.NextGC*2/3 {
			runtime.GC()
		}
	}
	return value, err
}

func invoke(_ js.Value, args []js.Value) (out any) {
	// Malformed host messages should not take down every open view. Never
	// return JS exceptions or document contents from a recovered panic.
	defer func() {
		if recover() != nil {
			out = `{"error":"INVALID_PLAYER_REQUEST"}`
		}
	}()
	if len(args) != 3 {
		return `{"error":"INVALID_PLAYER_REQUEST"}`
	}
	v, err := run(args[0].String(), args[1].Int(), args[2])
	r := result{Value: v}
	if err != nil {
		r.Error = err.Error()
		errors.As(err, &r.Problem)
	}
	effects = effects[:0]
	if packet, ok := v.(*webplayer.Packet); ok && packet != nil && err == nil {
		effects = packet.AppendBuffers(effects)
	}
	raw, err := json.Marshal(r)
	if err != nil {
		return `{"error":"INVALID_PLAYER_RESULT"}`
	}
	if file, ok := v.(*opened); ok {
		// The browser already owns a serialized copy of the public media.
		// Drop lazy references to the archive and retain the native plan so
		// a local file is never parsed or compiled twice.
		delete(engine.Meta(file.full), "x-assets")
		engine.CompactPlayback(file.full)
		sessions[file.Handle] = webplayer.New(file.full)
		if file.transfer != nil {
			file.transfer["json"] = string(raw)
			return file.transfer
		}
	}
	if len(effects) > 0 {
		dst := js.Global().Get("Uint8Array").New(len(effects))
		js.CopyBytesToJS(dst, effects)
		if cap(effects) > engine.ParticleBudget*9*4*2 {
			effects = nil
		}
		return map[string]any{"json": string(raw), "bytes": dst}
	}
	return string(raw)
}

func main() {
	registerProbe()
	js.Global().Set("__dzsGo", js.FuncOf(invoke))
	select {}
}
