package exporter

import (
	"bytes"
	"encoding/json"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"reflect"
	"testing"
)

func TestPackedScriptIsNarrowAndFaithful(t *testing.T) {
	id := "片段\"</script>\\\u2028"
	asset := store.O{"alt": "中国🙂，🙃 𠮷 <x> \n </script> e\u0301 \\u1234", "mediaType": "video/mp4", "data": []byte{1, 2, 3, 255, 254, 253, 57}}
	source := store.O{"delivery": store.O{"字": "放映🎦\u2029"}, "prefs": store.O{"language": "zh-CN"}, "packedPlan": []byte{255, 2, 23, 185}, "planBytes": 572}
	for _, assets := range []store.O{nil, {}, {id: asset, "copy": store.O{"inlineRef": id, "alt": "複製"}, "media": store.O{"relative": "media/a.jpg"}, "zero": store.O{"data": []byte{0}}}} {
		if assets == nil {
			delete(source, "assets")
		} else {
			source["assets"] = assets
		}
		original, err := json.Marshal(source)
		if err != nil {
			t.Fatal(err)
		}
		result, err := assembleIndex([]byte("BEGIN"+marker+"END"), source)
		if err != nil || !bytes.HasPrefix(result, []byte("BEGIN")) || !bytes.HasSuffix(result, []byte("END")) {
			t.Fatal("assembly", err)
		}
		raw := result[len("BEGIN") : len(result)-len("END")]
		for _, b := range raw {
			if b > 127 || b == '<' {
				t.Fatalf("unsafe or wide payload: %q", raw)
			}
		}
		var want, got map[string]any
		if err = json.Unmarshal(original, &want); err != nil {
			t.Fatal(err)
		}
		if assets == nil {
			want["assets"] = map[string]any{}
		}
		if err = json.Unmarshal(raw, &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("changed metadata: %s != %s (%v)", raw, original, err)
		}
		after, _ := json.Marshal(source)
		if !bytes.Equal(original, after) {
			t.Fatal("mutated caller")
		}
	}
}

func TestPackedScriptDoesNotInterpolateMediaStrings(t *testing.T) {
	body := store.O{"packedPlan": []byte("pack"), "assets": store.O{"a": store.O{"data": `"</script>`}}}
	if _, err := assembleIndex([]byte(marker), body); err == nil {
		t.Fatal("accepted unencoded data")
	}
}
