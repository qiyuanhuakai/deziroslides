package dzs

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestJSONExtensionRoundTrip(t *testing.T) {
	p := New(Presentation)
	const ext = "extensions/lab/value.bin"
	p.Meta = Object{"optionalFeatures": []any{"lab"}, "x-vendor": "custom", "entries": Object{ext: Object{"x-revision": 3}}}
	p.Index = Object{"x-index": "custom", "slides": []any{Object{"id": "a/甲", "path": "slides/00000042.msgpack", "x-note": "extra"}}}
	p.Entry = Object{"slideId": "b", "x-mode": "other"}
	p.Extensions = map[string][]byte{ext: {0, 255, 123, 10}}
	d := sample()
	d[packageKey] = Object{"custom": "kept"}
	raw := makeZIP(t, p, d)
	a := openZip(t, raw)
	model, err := a.Materialize()
	if err != nil {
		t.Fatal(err)
	}
	out, err := a.Package().JSONDocument(t.Context(), model)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(out)
	if err != nil {
		t.Fatal(err)
	}
	decode := func() Object {
		d, err := ReadJSON(data)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	doc := decode()
	restored, err := SplitJSON(doc)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, makeZIP(t, restored, doc)) {
		t.Fatal("lost extension or record metadata")
	}
	for _, mutate := range []func(Object){
		func(o Object) { obj(o["files"])["../../file"] = "YQ==" },
		func(o Object) { obj(o["files"])[ext] = "invalid" },
		func(o Object) { obj(o["manifest"])["requiredFeatures"] = []any{"unavailable"} },
		func(o Object) { obj(o["manifest"])["optionalFeatures"] = []any{} },
		func(o Object) { obj(o["manifest"])["documentId"] = "not a uuid" },
		func(o Object) { obj(array(obj(o["index"])["slides"])[0])["path"] = "../danger" },
		func(o Object) { o["version"] = 2 },
	} {
		doc := decode()
		mutate(obj(doc[packageKey]))
		if _, err := SplitJSON(doc); err == nil {
			t.Fatal("accepted malformed metadata")
		}
	}
}
