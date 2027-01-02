package exporter

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

func TestReadingPrivacyAndScope(t *testing.T) {
	doc, e := store.NewExample("flow", "en", "")
	if e != nil {
		t.Fatal(e)
	}
	s := store.Find(doc, "scenes", "scene")
	store.Find(doc, "slides", "page")["note"] = "secret-note"
	doc["variables"] = []any{store.O{"id": "ignored", "type": "string", "initial": "secret-unused-value"}}
	el := store.Definition(s, "title")
	el["x-prompt"] = "secret-prompt"
	el["x-credentials"] = "secret-api-key"
	el["x-draftRevision"] = store.O{"source": "secret-extension"}
	store.Obj(store.List(s["beats"])[0])["publicText"] = "safe-word"
	p, e := store.Compile(doc)
	if e != nil {
		t.Fatal(e)
	}
	before := store.Digest(p.Doc)
	for _, include := range []bool{false, true} {
		d, e := PlanDelivery(p, "html", Options{Notes: include, Folder: true, Reading: true, Revision: 7})
		if e != nil {
			t.Fatal(e)
		}
		packet, e := BuildHTML(d, false)
		if e != nil {
			t.Fatal(e)
		}
		source := store.Str(packet.Report["playerSource"])
		if !strings.HasPrefix(source, store.Str(packet.Report["playerVersion"])+"/") || !bytes.Contains(packet.Index, []byte(`name="deziroslides-player" content="`+source+`"`)) {
			t.Fatal("delivery source ID does not identify the embedded player", source)
		}
		if packet.Report["readingUnits"] != 1 || packet.Report["requiresHTTP"] != false {
			t.Fatal(packet.Report)
		}
		if bytes.Contains(packet.Index, []byte("secret-note")) != include || bytes.Contains(packet.Index, []byte("secret-unused")) || bytes.Contains(packet.Index, []byte("secret-prompt")) || bytes.Contains(packet.Index, []byte("secret-api-key")) || bytes.Contains(packet.Index, []byte("secret-extension")) || packet.Report["playerBuild"] == nil {
			t.Fatal("unexpected data in delivery")
		}
		if !bytes.Contains(packet.Index, []byte("safe-word")) || !json.Valid(packet.Files["manifest.json"]) {
			t.Fatal("missing public reading")
		}
		units, _ := json.Marshal(store.Obj(d.Plan.Doc["meta"])["x-reading"])
		if bytes.Contains(units, []byte("secret-")) {
			t.Fatal("reading leaked private notes")
		}
	}
	if before != store.Digest(p.Doc) {
		t.Fatal("export mutated source")
	}
	for _, path := range []string{"file:///C:/Users/demo/photo.jpg", "/home/demo/figure.png", `C:\notes.txt`, `\\server\share\item`, `C:\Users\someone\work\note`} {
		store.Obj(p.Doc["meta"])["title"] = path
		d, err := PlanDelivery(p, "html", Options{})
		if err != nil {
			t.Fatal(err)
		}
		if _, err = BuildHTML(d, false); err == nil || !strings.Contains(err.Error(), "PRIVATE_PATH") {
			t.Fatal(path, err)
		}
	}
}

func TestAudienceFingerprintTracksAssets(t *testing.T) {
	doc, err := store.NewExample("flow", "en", "")
	if err != nil {
		t.Fatal(err)
	}
	p, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	d, err := PlanDelivery(p, "html", Options{})
	if err != nil {
		t.Fatal(err)
	}
	a := store.O{"mediaType": "image/png", "data": "AQ==", "alt": "Demo"}
	store.Obj(d.Plan.Doc["meta"])["x-assets"] = store.O{"sample": a}
	read := func() string {
		t.Helper()
		packet, err := BuildHTML(d, false)
		if err != nil {
			t.Fatal(err)
		}
		return store.Str(packet.Report["fingerprint"])
	}
	first := read()
	d.Options.Folder = true
	if first == "" || first != read() {
		t.Fatal("transport affected fingerprint")
	}
	a["data"] = "Ag=="
	second := read()
	if first == second {
		t.Fatal("media change missed")
	}
	a["alt"] = "A second example"
	if second == read() {
		t.Fatal("alt text change missed")
	}
}

func TestHTMLPlayerSkins(t *testing.T) {
	doc, err := store.NewExample("flow", "zh", "")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := store.Compile(doc)
	if err != nil {
		t.Fatal(err)
	}
	before := store.Digest(plan.Doc)
	for _, key := range []string{"", "flat", "glass", "scifi", "cove", "folio"} {
		for _, dark := range []bool{true, false} {
			d, err := PlanDelivery(plan, "html", Options{PlayerTheme: key, PlayerDark: dark, Folder: dark})
			if err != nil {
				t.Fatal(err)
			}
			pack, err := BuildHTML(d, false)
			if err != nil {
				t.Fatal(err)
			}
			opts := desktop.Prefs{Material: key, Dark: dark}
			encoded, _ := json.Marshal(opts.CanvasTheme())
			if !bytes.Contains(pack.Index, encoded) || bytes.Contains(pack.Index, []byte(`"updateChannel"`)) || store.Digest(plan.Doc) != before {
				t.Fatalf("%s dark=%v: player palette mismatch, settings leaked or document changed", key, dark)
			}
		}
	}
	if _, err := PlanDelivery(plan, "html", Options{PlayerTheme: "custom.css"}); err == nil {
		t.Fatal("accepted unknown theme")
	}
	if _, err := PlanDelivery(plan, "pdf", Options{PlayerDark: true}); err == nil {
		t.Fatal("accepted HTML option for PDF")
	}
}
