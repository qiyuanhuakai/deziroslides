package webplayer

import (
	"bytes"
	"encoding/json"
)

// One decoded options snapshot per read-only stream, plus a second buffer
// for parsing the next request without overwriting the comparison key.
type frameOptions struct {
	raw   json.RawMessage
	value Object
	spare json.RawMessage
}

const optionLimit = 8 << 10

// FrameJSON is the browser's synchronous transport. Consume its packet
// read-only via AppendBuffers and JSON serialization before the next call.
// A continuous frame may include highlights from its options. Callers needing
// independent mutable requests use Call. The clock, stream
// sequence and target are always decoded anew. Compare the complete options
// bytes, including unknown keys, before sharing any decoded values.
func (s *Session) FrameJSON(data, scratch []byte) (any, error) {
	var req Request
	last := s.frameOptions
	s.frameOptions = frameOptions{}
	wire := struct {
		*Request
		Options json.RawMessage `json:"options"`
	}{Request: &req, Options: last.spare[:0]}
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, err
	}
	raw := wire.Options
	reuse := req.Stream && req.Retain && req.Subplan == "" && len(raw) > 0 && len(raw) <= optionLimit
	if reuse && bytes.Equal(raw, last.raw) {
		req.Options = last.value
	} else if len(raw) > 0 {
		if err := json.Unmarshal(raw, &req.Options); err != nil {
			return nil, err
		}
	}
	req.Scratch = scratch[:0]
	out, err := s.Call("frame", req)
	if reuse && err == nil {
		if p, ok := out.(*Packet); ok && (p.Sheet != nil || req.Options["continuous"] == true) {
			// Duplicate fields may have grown a small final value into a much
			// larger backing array. Do not keep that capacity in either slot.
			if cap(raw) > optionLimit {
				raw = bytes.Clone(raw)
			}
			s.frameOptions = frameOptions{raw: raw, value: req.Options, spare: last.raw[:0]}
		}
	}
	return out, err
}
