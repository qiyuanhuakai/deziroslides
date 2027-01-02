package integration

import (
	"bytes"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestInstalledHeadless(t *testing.T) {
	if os.Getenv("DZS_TEST_GUI") != "" {
		t.Skip("console only")
	}
	t.Setenv("DISPLAY", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DZS_BROWSER", filepath.Join(t.TempDir(), "no-browser"))
	s := start(t, "examples/dzs/geometry.dzs")
	input := fixture("examples/dzs/geometry.dzs")
	help := string(s.run("", false, "--help"))
	check(t, !strings.Contains(help, "mcpServers") && !strings.Contains(help, "--mcp"), "top level MCP details")
	mcp := string(s.run("", false, "mcp", "--help"))
	check(t, strings.Contains(mcp, "mcpServers") && strings.Contains(mcp, "--allow-lua"), "missing mcp help")
	same(t, string(s.run("", false, "--mcp", "--help")), mcp)
	check(t, bytes.Contains(s.run("", false, "help", "apply"), []byte("--commands")), "missing batch help")
	cli := func(stdin string, fail bool, args ...string) obj {
		return parse(t, s.run(stdin, fail, append(args, "--json")...))
	}
	same(t, cli("", false, "validate", input)["ok"], true)
	same(t, get(cli("", false, "validate", input, "--layout"), "layout", "renderer"), "mygo.offscreen")
	same(t, cli("", true, "validate", input, "--layout", "--target", "html")["code"], "BROWSER_UNAVAILABLE")
	visual := cli("", false, "validate", input, "--visual", "--pages", "1")
	same(t, get(visual, "layout", "renderer"), "mygo.offscreen")
	same(t, get(visual, "layout", "sampled"), true)
	edit := obj{"type": "update_base_element", "slide_id": "threshold", "element_id": "title", "patch": obj{"w": 55, "h": 15, "style": obj{"fontFamily": "NotInstalledDzsTestFont", "fontSize": 26}, "content": `Large <span style="font-size:9px">small text</span> with more text to overflow.`}}
	original := readFile(t, input)
	dest := filepath.Join(s.out, "edited.dzs")
	var builder strings.Builder
	for i := 0; i < 2000; i++ {
		fmt.Fprintf(&builder, "{\"type\":\"update_slide\",\"slide_id\":\"threshold\",\"patch\":{\"title\":\"Slide %d\"}}\n", i)
	}
	cmd := []string{"apply", input, dest, "--commands", "-"}
	done := cli(builder.String(), false, cmd...)
	same(t, done["applied"], 2000.)
	same(t, done["written"], true)
	first := readFile(t, dest)
	bad := cli(builder.String()+`{"type":"NOT_A_COMMAND"}`, true, append(cmd, "--overwrite")...)
	same(t, bad["command_index"], 2000.)
	same(t, readFile(t, dest), first)
	failure := cli(raw([]obj{edit}), true, append(cmd, "--overwrite", "--pages", "4", "--min-font-size", "12pt")...)
	same(t, failure["written"], false)
	same(t, failure["ok"], false)
	same(t, readFile(t, dest), first)
	same(t, readFile(t, input), original)
	verify := func(report obj) {
		t.Helper()
		same(t, report["code"], "LAYOUT_FAILED")
		same(t, get(report, "layout", "minFontPx"), 16.)
		same(t, get(report, "layout", "statesChecked"), 1.)
		codes := map[any]bool{}
		for _, it := range list(get(report, "layout", "issues")) {
			if get(it, "page") == 4. && get(it, "step") == 0. && get(it, "id") == "title" {
				code := get(it, "code")
				if code != "FONT_TOO_SMALL" || get(it, "sizePx") == 9. {
					codes[code] = true
				}
			}
		}
		for _, c := range []string{"CONTENT_OVERFLOW", "FONT_MISSING", "FONT_TOO_SMALL"} {
			check(t, codes[c], "missing finding", c)
		}
	}
	verify(failure)
	rev := s.call("get_document_index")["revision"]
	rev = s.call("mutate_scene", obj{"expected_revision": rev, "commands": []obj{edit}})["revision"]
	verify(s.call("validate_layout", obj{"expected_revision": rev, "pages": "4", "min_font_px": 16}))
	p := s.frame(obj{"slide_id": "threshold"})
	same(t, p["automation_window"], nil)
	path := filepath.Join(s.out, "fresh.png")
	result := cli("", false, "export", dest, path, "--pages", "4", "--headless")
	same(t, result["renderer"], "mygo.offscreen")
	img, err := png.DecodeConfig(bytes.NewReader(readFile(t, path)))
	check(t, err == nil && img.Width == 1280, "png failed")

}
