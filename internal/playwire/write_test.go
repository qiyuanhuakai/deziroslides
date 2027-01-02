package playwire

import (
	"bytes"
	"io"
	"testing"
)

type short struct{}

func (short) Write(b []byte) (int, error) { return len(b) - 1, nil }

func TestWriteMatchesJoin(t *testing.T) {
	for _, tc := range []struct{ a, b string }{{"a", ""}, {"{}", "\xff\x00a"}, {`{"题":"字"}`, "abcdefgh"}} {
		var buf bytes.Buffer
		a, b := []byte(tc.a), []byte(tc.b)
		if err := Write(&buf, a, b); err != nil || !bytes.Equal(buf.Bytes(), Join(a, b)) {
			t.Fatal(err)
		}
		if err := Write(short{}, a, b); err != io.ErrShortWrite {
			t.Fatal("ignored truncated transfer", err)
		}
	}
}
