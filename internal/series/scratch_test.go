package series

import (
	"bytes"
	"encoding/json"
	"slices"
	"testing"
)

func TestTransferScratchCannotChangeDecodedTracks(t *testing.T) {
	makeRows := func(n int, x float64) []any {
		pts := make([]any, n)
		for i := range pts {
			pts[i] = obj{"x": x, "y": float64(i) / float64(n)}
		}
		return []any{obj{"points": pts, "t": 0.0}, obj{"points": pts, "t": 1.0, "keepStart": true}}
	}
	var s Scratch
	var decoded []any
	var want [][]byte
	for _, tc := range []struct {
		k Kind
		v any
	}{
		{Contours, makeRows(125, .01235)},
		{Keys, []any{obj{"t": 0.0, "value": 1.0}, obj{"t": 1.0, "value": 0.0}}},
		{Contours, makeRows(512, .4)},
		{Contours, makeRows(60, .412345678912)},
		{Contours, makeRows(12, .8)},
	} {
		raw := slices.Clone(s.Pack(tc.k, tc.v))
		if len(raw) == 0 || !bytes.Equal(raw, Pack(tc.k, tc.v)) {
			t.Fatal("bad encoding")
		}
		for _, packed := range []bool{false, true} {
			budget := 1 << 20
			v, ok := s.Decode(tc.k, raw, packed, 7, &budget)
			if !ok {
				t.Fatal("decode failed")
			}
			data, _ := json.Marshal(tc.v)
			decoded = append(decoded, v)
			want = append(want, data)
			again := s.Pack(tc.k, v)
			if !bytes.Equal(again, raw) {
				t.Fatal("encoding depended on previous track")
			}
			remain := budget
			if _, ok := s.Decode(tc.k, raw[:len(raw)-1], packed, 7, &budget); ok || remain != budget {
				t.Fatal("accepted truncated data or charged it")
			}
		}
	}
	for i, d := range decoded {
		b, err := json.Marshal(d)
		if err != nil || !bytes.Equal(want[i], b) {
			t.Fatalf("track %d changed during further transfers: %v", i, err)
		}
	}
}
