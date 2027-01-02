package compose

import (
	"bytes"
	"encoding/json"
	"os"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestPlaybackIsSeparateFromGeneration(t *testing.T) {
	t.Setenv("DZS_DISABLE_LUA", "")
	t.Setenv("DZS_DISABLE_PLAYBACK_LUA", "")
	raw, err := dzsp.PackFS(t.Context(), os.DirFS("../../examples/extensions/data-visualization"))
	if err != nil {
		t.Fatal(err)
	}
	o := Local()
	o.Manager = pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	r, err := o.Manager.Install(t.Context(), raw)
	if err != nil {
		t.Fatal(err)
	}
	ref := r.Package.ID + "/threshold"
	for _, live := range []bool{false, true} {
		if live {
			o.Playback = IncludePlayback
		}
		c, err := PackageDocument(t.Context(), ref, nil, o, false)
		if err != nil {
			t.Fatal(err)
		}
		p, err := c.Preview(store.Task{})
		if err != nil {
			t.Fatal(err)
		}
		if live != HasPlayback(store.Find(p.Doc, "scenes", "lesson"), "unit") {
			t.Fatal("grant ignored")
		}
		q, err := p.InteractivePlayback(true)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(q)
		if bytes.Contains(b, []byte("local function update")) != live || bytes.Contains(b, []byte(Bindings)) {
			t.Fatal("incorrect content", store.Obj(q.Doc["meta"])[reactive.Disabled])
		}
		if !live {
			continue
		}
		st, err := store.New(p.Doc, "")
		if err != nil {
			t.Fatal(err)
		}
		cmd := O{"type": "refresh_package_item", "scene_id": "lesson", "id": "unit", "source_digest": c.Reports[0].Digest}
		o.Playback = KeepPlayback
		if _, err := Package(t.Context(), st.Read(), cmd, o, false); err != nil {
			t.Fatal(err)
		}
		cmd["x"] = 2.
		if _, err := Package(t.Context(), st.Read(), cmd, o, false); err == nil {
			t.Fatal("implicit approval after changes")
		}
		o.Playback = RemovePlayback
		next, err := Package(t.Context(), st.Read(), cmd, o, false)
		if err != nil {
			t.Fatal(err)
		}
		p, err = next.Preview(store.Task{})
		if err != nil {
			t.Fatal(err)
		}
		if HasPlayback(store.Find(p.Doc, "scenes", "lesson"), "unit") {
			t.Fatal("removal failed")
		}
	}
	t.Setenv("DZS_DISABLE_PLAYBACK_LUA", "1")
	o.Playback = IncludePlayback
	if _, err := PackageDocument(t.Context(), ref, nil, o, false); err == nil {
		t.Fatal("policy ignored")
	}
}
