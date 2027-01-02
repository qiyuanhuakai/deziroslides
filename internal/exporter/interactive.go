package exporter

import (
	"bytes"
	_ "embed"
	"fmt"

	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Same inert, version-matched worker as the standalone player. Standard
// exports do not carry this blob or add a worker permission to their CSP.
//
//go:embed worker.bundle
var worker []byte

func publicHTML(route *store.Plan, standard, notes bool) (*store.Plan, error) {
	if !notes {
		return route.InteractivePlayback(!standard && pkgmanager.Enabled("playback"))
	}
	// A notes export is explicitly a private, presenter-facing copy. Never
	// combine access to notes with an executable presentation payload.
	p, err := route.Playback(true)
	if err != nil || route.Book == nil {
		return p, err
	}
	meta := store.Obj(p.Doc["meta"])
	for id := range store.Obj(meta["x-scenes"]) {
		if len(store.List(route.Book.Get("scenes", id)[reactive.Field])) != 0 {
			store.Ensure(meta, reactive.Disabled)[id] = "notes_included"
		}
	}
	return p, nil
}

func workerTemplate(base []byte) ([]byte, error) {
	const anchor = "object-src 'none'"
	if !bytes.HasPrefix(worker, []byte(`<script type="application/octet-stream" id="dzs-lua">`)) || !bytes.HasSuffix(worker, []byte("</script>")) || !bytes.Contains(base, []byte(anchor)) {
		return nil, fmt.Errorf("invalid interactive player template")
	}
	base = bytes.Replace(base, []byte(anchor), []byte("worker-src blob:; "+anchor), 1)
	i := bytes.LastIndex(base, []byte("</body>"))
	if i < 0 {
		return nil, fmt.Errorf("invalid interactive player body")
	}
	out := make([]byte, 0, len(base)+len(worker))
	out = append(out, base[:i]...)
	out = append(out, worker...)
	return append(out, base[i:]...), nil
}
