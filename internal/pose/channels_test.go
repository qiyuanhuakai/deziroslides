package pose

import (
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func TestRoundedFillKeepsOnlyTheCurrentSlotMutable(t *testing.T) {
	it := poseItem{base: Node{Style: store.O{"bg": "#0a0102", "border": "#ccc"}}}
	var left, right frameContent
	var w poseSample
	w.w, w.h = 10, 7
	paint := func(slot *frameContent, token string, changing, rounded bool) store.O {
		t.Helper()
		w.restyle = !rounded
		if w.restyle {
			w.styleReady = false
		}
		w.paint = posePaint{background: token, filling: changing}
		out := it.base
		if !w.applyPaint(&out, &it, slot, &ComponentStats{}) || out.Style["bg"] != token || out.Style["border"] != "#ccc" {
			t.Fatal("wrong style", out.Style)
		}
		return out.Style
	}
	a := paint(&left, "#010203ff", true, false)
	b := paint(&right, "#010203ff", true, true)
	if w.styleReady || reflect.ValueOf(a) == reflect.ValueOf(b) {
		t.Fatal("rounded plateau must not publish a borrowed map")
	}
	c := paint(&left, "#010204ff", true, false)
	if reflect.ValueOf(a) != reflect.ValueOf(c) || b["bg"] != "#010203ff" {
		t.Fatal("slot reuse crossed frame boundary")
	}
	held := paint(&left, "#010204ff", false, true)
	if !w.styleReady || reflect.ValueOf(held) == reflect.ValueOf(c) {
		t.Fatal("settled map was not detached")
	}
	paint(&left, "#00000000", true, false)
	if it.base.Style["bg"] != "#0a0102" || held["bg"] != "#010204ff" {
		t.Fatal("reverse seek changed a settled token")
	}
	owned := paint(nil, "#111111ff", true, false)
	if reflect.ValueOf(owned) == reflect.ValueOf(left.style) {
		t.Fatal("owned paint borrowed a slot")
	}
}
func TestRewindingStyleEditRestoresBaseBeforeReapplyingFill(t *testing.T) {
	initial := store.O{"bg": "#100", "border": "#ccc"}
	changes := &poseColors{from: initial, to: store.O{"bg": "#200", "border": "#eee"}}
	it := poseItem{base: Node{Style: initial}, edits: []poseEdit{{colors: changes}}}
	var slot frameContent
	for _, forward := range []bool{true, false, true, false} {
		w := poseSample{w: 20, h: 10, restyle: true, paint: posePaint{background: "#fff", filling: true}}
		want := "#ccc"
		if forward {
			w.colors = changes
			w.colorTime = 1
			want = "#eee"
		}
		out := it.base
		if !w.applyPaint(&out, &it, &slot, &ComponentStats{}) || out.Style["bg"] != "#fff" || out.Style["border"] != want {
			t.Fatal("retained the wrong source", out.Style)
		}
	}
}
