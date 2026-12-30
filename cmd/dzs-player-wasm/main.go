//go:build js && wasm

// Command dzs-player-wasm hosts the same Go sampler used by the native stage.
// A single synchronous call returns the complete tree for one display tick.
package main

import (
	"encoding/json"
	"errors"
	"syscall/js"

	"github.com/qiyuanhuakai/deziroslides/internal/engine"
	"github.com/qiyuanhuakai/deziroslides/internal/engine/vector"
	"github.com/qiyuanhuakai/deziroslides/internal/formula"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/webplayer"
)

type result struct {
	Value   any            `json:"value,omitempty"`
	Error   string         `json:"error,omitempty"`
	Problem *formula.Error `json:"problem,omitempty"`
}

type opened struct {
	Plan   *store.Plan `json:"plan"`
	Handle int         `json:"handle"`
}

var sessions = map[int]*webplayer.Session{}
var serial int

// One reusable scratch buffer. The JS host owns a copy for the lifetime
// of its draw packet and never retains a view into growing WASM memory.
var effects []byte

func run(cmd string, id int, data js.Value) (any, error) {
	switch cmd {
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
		raw := make([]byte, int(n))
		if js.CopyBytesToGo(raw, data) != len(raw) {
			return nil, errors.New("TRUNCATED_FILE")
		}
		if len(sessions) >= 128 {
			return nil, errors.New("SESSION_LIMIT")
		}
		plan, err := webplayer.Open(raw)
		if err != nil {
			return nil, err
		}
		serial++
		return &opened{Plan: plan, Handle: serial}, nil
	case "mount":
		if len(sessions) >= 128 {
			return nil, errors.New("SESSION_LIMIT")
		}
		p, err := webplayer.Decode([]byte(data.String()))
		if err != nil {
			return nil, err
		}
		serial++
		sessions[serial] = webplayer.New(p)
		return serial, nil
	case "release":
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
	var req webplayer.Request
	if err := json.Unmarshal([]byte(data.String()), &req); err != nil {
		return nil, err
	}
	return s.Call(cmd, req)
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
		delete(engine.Meta(file.Plan), "x-assets")
		sessions[file.Handle] = webplayer.New(file.Plan)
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
	js.Global().Set("__dzsGo", js.FuncOf(invoke))
	select {}
}
