package exporter

import (
	"bytes"
	"errors"
	"io"
)

// VerifierPage shares the exact module embedded in exported HTML with the
// local headless renderer. It avoids embedding a second copy in each binary
// and streaming the code as executable JavaScript.
func VerifierPage(index []byte) (io.Reader, error) {
	const start = `<script type="application/octet-stream" id="dzs-wasm">`
	const end = "</script>"
	i := bytes.Index(player, []byte(start))
	j := bytes.LastIndex(index, []byte("</body>"))
	if i < 0 || j < 0 {
		return nil, errors.New("invalid player template")
	}
	k := bytes.Index(player[i:], []byte(end))
	if k < len(start) {
		return nil, errors.New("invalid player data")
	}
	return io.MultiReader(bytes.NewReader(index[:j]), bytes.NewReader(player[i:i+k+len(end)]), bytes.NewReader(index[j:])), nil
}
