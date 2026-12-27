package graphics

import "testing"

func TestGraphicsPolicy(t *testing.T) {
	a := []Adapter{
		{Name: "software", Software: true},
		{Name: "fast", Budget: 4 << 30},
		{Name: "display", Primary: true, Attached: true, Budget: 2 << 30, DesktopPixels: 2073600},
	}
	for _, tc := range []struct {
		mode             string
		override, ranked bool
		want             int
	}{
		{Auto, true, true, -1}, {High, true, true, -1}, {System, false, true, -1}, {Auto, false, true, 1}, {High, false, true, 1}, {Auto, false, false, 2}, {"", false, true, 1},
	} {
		ids, c := Order(Config{Mode: tc.mode}, a, tc.override, tc.ranked)
		if tc.want == -1 {
			if len(ids) != 0 {
				t.Fatal(tc, c, ids)
			}
			continue
		}
		if len(ids) != 2 || ids[0] != tc.want || ids[1] == 0 {
			t.Fatal(tc, c, ids)
		}
	}
	// A hardware card remains eligible even under pressure.
	a[1].Used = 4 << 30
	ids, c := Order(Config{}, a, false, true)
	if len(ids) != 2 || ids[0] != 2 || c.Reason != "memory-pressure" {
		t.Fatal(ids, c)
	}
	ids, c = Order(Config{Mode: High}, a, false, true)
	if ids[0] != 1 {
		t.Fatal(ids, c)
	}
	a[1].Used = 0
	cfg := Config{Recent: []Cost{{"fast", 2073600, 45, 34000}, {"display", 2073600, 60, 12000}}}
	if ids, c = Order(cfg, a, false, true); ids[0] != 2 || c.Reason != "measured" {
		t.Fatal(ids, c)
	}
	cfg.Recent[0].Pixels++
	if ids, c = Order(cfg, a, false, true); ids[0] != 1 {
		t.Fatal("mixed monitors", ids, c)
	}
	if ids, c = Order(cfg, a[:1], false, true); len(ids) > 0 || c.Reason != "no-hardware" {
		t.Fatal("counted software", ids, c)
	}
}
