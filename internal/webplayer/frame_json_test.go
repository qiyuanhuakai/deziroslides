package webplayer

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

func TestFrameJSONKeepsOnlyCurrentReadOnlyOptions(t *testing.T) {
	s, ordinary := New(retainedPlan("fade")), New(retainedPlan("fade"))
	defer ordinary.Close()
	opts := `{"interactive":true,"quality":1,"explore":{"index":1,"local":{"sceneId":"a","active":[],"vars":{}}}}`
	call := func(raw string) *Packet {
		t.Helper()
		input := []byte(raw)
		got, e := s.FrameJSON(input, make([]byte, 0, 16384))
		if e != nil {
			t.Fatal(e)
		}
		var r Request
		if e = json.Unmarshal(input, &r); e != nil {
			t.Fatal(e)
		}
		want, e := ordinary.Call("frame", r)
		if e != nil {
			t.Fatal(e)
		}
		p, q := got.(*Packet), want.(*Packet)
		a, b := p.AppendBuffers(nil), q.AppendBuffers(nil)
		j, _ := json.Marshal(p)
		k, _ := json.Marshal(q)
		if !bytes.Equal(a, b) || !bytes.Equal(j, k) {
			t.Fatalf("transport diverged at %d %.3f", r.Index, r.MS)
		}
		clear(input) // the owned snapshot must not borrow transport memory
		return p
	}
	send := func(ms int, options string) *Packet {
		return call(fmt.Sprintf(`{"retain":true,"stream":true,"index":1,"ms":%d,"options":%s}`, ms, options))
	}
	f := send(102, opts)
	if f.Sheet == nil || string(s.frameOptions.raw) != opts {
		t.Fatal("options not owned")
	}
	first := reflect.ValueOf(s.frameOptions.value)
	send(250, opts)
	if reflect.ValueOf(s.frameOptions.value) != first {
		t.Fatal("identical options decoded again")
	}
	p := send(150, strings.Replace(opts, `"quality":1`, `"quality":2`, 1))
	if p.Quality != 2 || reflect.ValueOf(s.frameOptions.value) == first {
		t.Fatal("stale quality")
	}
	if send(300, strings.Replace(opts, `"vars":{}`, `"viewport":{"zoom":1.5}`, 1)).Sheet != nil || s.frameOptions.value != nil {
		t.Fatal("ignored live viewport")
	}
	// Continuous DOM frames may contain viewport and diagram state. Equality
	// includes those inputs, including changes in nested live parameters.
	live := strings.Replace(opts, `"vars":{}`, `"viewport":{"zoom":1.5},"vars":{"gain":1}`, 1)
	live = strings.Replace(live, `"interactive":true`, `"interactive":true,"continuous":true`, 1)
	if send(302, live).Sheet != nil || s.frameOptions.value == nil {
		t.Fatal("missing DOM snapshot")
	}
	held := reflect.ValueOf(s.frameOptions.value)
	send(304, live)
	if reflect.ValueOf(s.frameOptions.value) != held {
		t.Fatal("parsed unchanged live parameters")
	}
	changed := strings.Replace(live, `"gain":1`, `"gain":2`, 1)
	send(301, changed)
	if reflect.ValueOf(s.frameOptions.value) == held || string(s.frameOptions.raw) != changed {
		t.Fatal("stale live parameter after seeking")
	}
	raw := `{"retain":true,"stream":true,"index":1,"ms":303,"options":{"padding":"` + strings.Repeat("a", 3*optionLimit) + `"},"options":` + live + `}`
	call(raw)
	if cap(s.frameOptions.raw) > optionLimit || cap(s.frameOptions.spare) > optionLimit {
		t.Fatal("retained oversized backing storage")
	}
	send(400, opts)
	call(`{"retain":true,"stream":true,"index":1,"ms":460}`)
	if s.frameOptions.value != nil {
		t.Fatal("omitted options reused")
	}
	send(500, opts)
	send(513, `{"quality":3,"explore":{"index":1,"local":{"sceneId":"a","description":"`+strings.Repeat("x", optionLimit)+`"}}}`)
	if s.frameOptions.raw != nil || s.frameOptions.value != nil {
		t.Fatal("large input retained")
	}
	send(520, opts)
	call(`{"retain":true,"stream":false,"index":1,"ms":530,"options":` + opts + `}`)
	if s.frameOptions.value != nil {
		t.Fatal("kept across stream end")
	}
	for _, bad := range []string{`{"index":1,"options":1}`, `{"index":-1}`, `{"options":`} {
		send(540, opts)
		if _, err := s.FrameJSON([]byte(bad), nil); err == nil || s.frameOptions.raw != nil {
			t.Fatal("invalid frame not rejected or state retained")
		}
	}
	send(620, opts)
	s.Close()
	if s.frameOptions.value != nil {
		t.Fatal("held after close")
	}
}
