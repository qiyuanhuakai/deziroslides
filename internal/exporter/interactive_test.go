package exporter

import (
	"bytes"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/testbook"
	"testing"
)

func TestDeliveryChoosesOnlyReachableControls(t *testing.T) {
	t.Setenv("DZS_DISABLE_LUA", "")
	t.Setenv("DZS_DISABLE_PLAYBACK_LUA", "")
	for _, c := range []struct {
		name         string
		authored, on bool
		opt          Options
	}{
		{"none", false, false, Options{}}, {"live", true, true, Options{}}, {"standard", true, false, Options{Standard: true}}, {"notes", true, false, Options{Notes: true}}, {"folder", true, true, Options{Folder: true}}, {"disabled", true, false, Options{}}, {"excluded", true, false, Options{Pages: "2"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.name == "disabled" {
				t.Setenv("DZS_DISABLE_PLAYBACK_LUA", "1")
			}
			p, err := store.Compile(testbook.Threshold(c.authored))
			if err != nil {
				t.Fatal(err)
			}
			d, err := PlanDelivery(p, "html", c.opt)
			if err != nil {
				t.Fatal(err)
			}
			pkg, err := BuildHTML(d, false)
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range []string{`id="dzs-lua"`, "worker-src blob:", "local function update", "lua.playback.v1"} {
				if bytes.Contains(pkg.Index, []byte(s)) != c.on {
					t.Errorf("profile did not match %q", s)
				}
			}
			if (pkg.Report["profile"] == "interactive") != c.on {
				t.Fatal("profile")
			}
			if bytes.Contains(pkg.Index, []byte("PRIVATE_AUTHOR")) || bytes.Contains(pkg.Index, []byte("PRIVATE_GENERATOR")) || bytes.Contains(pkg.Index, []byte("PRIVATE_PRESENTER_NOTE")) != c.opt.Notes {
				t.Fatal("privacy")
			}
		})
	}
}
