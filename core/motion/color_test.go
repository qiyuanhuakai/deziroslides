package motion

import "testing"

func TestColorRampKeepsExactQuantizedChannels(t *testing.T) {
	for _, v := range []struct {
		a, b     string
		time     float64
		expected string
	}{
		{"#f00", "#0000ff00", .5, "#ff000080"},
		{"#00ff0000", "#ffeeff00", .5, "#00000000"},
		{"#000000", "#fff", .5, "#808080ff"},
		{"#abc", "#abcdef", 0, "#aabbccff"},
		{"#0099ff", "#789", 1, "#778899ff"},
	} {
		c, ok := NewColorRamp(v.a, v.b)
		if !ok {
			t.Fatal(v)
		}
		for _, last := range []string{"", v.expected, "#12345678", "#aaaaaaaa"} {
			if got := c.At(v.time, last); got != v.expected {
				t.Errorf("%v prev=%q got=%q", v, last, got)
			}
		}
		if ColorMix(v.a, v.b, 0) != v.a || ColorMix(v.a, v.b, 1) != v.b {
			t.Fatal("rewrote key tokens")
		}
	}
	if _, ok := NewColorRamp("currentColor", "#00f"); ok {
		t.Fatal("invalid endpoint")
	}
	if ColorMix("blue", "#fff", .4) != "blue" || ColorMix("blue", "#fff", .7) != "#fff" {
		t.Fatal("lost discrete color fallback")
	}
}
