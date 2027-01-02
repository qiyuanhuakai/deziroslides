package testbook_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/dzsp"
	"github.com/qiyuanhuakai/deziroslides/internal/compose"
	"github.com/qiyuanhuakai/deziroslides/internal/dzs"
	"github.com/qiyuanhuakai/deziroslides/internal/pkgmanager"
	"github.com/qiyuanhuakai/deziroslides/internal/playwire"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/webplayer"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
	"github.com/qiyuanhuakai/deziroslides/player"
)

type O = store.O

func check(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func load(t *testing.T, name string) []byte {
	t.Helper()
	b, e := os.ReadFile(name)
	check(t, e)
	return b
}

// Make one real authoring candidate, insert two unrelated exports and a
// Core simulation, remove the packages, then run all readers on those bytes.
// This command is test-only. No fixture or source tree ships in the app.
func mixed(t *testing.T) O {
	t.Helper()
	ctx := t.Context()
	for _, flag := range []string{"DZS_DISABLE_LUA", "DZS_DISABLE_GENERATORS", "DZS_DISABLE_AUTHORING", "DZS_DISABLE_PLAYBACK_LUA"} {
		t.Setenv(flag, "")
	}
	m := pkgmanager.Manager{Dir: t.TempDir(), Capabilities: pkgmanager.HostCapabilities()}
	o := compose.Options{Manager: m, Runner: luahost.Run}
	var packages []string
	for _, dir := range []string{"leaf", "data-visualization"} {
		b, err := dzsp.PackFS(ctx, os.DirFS("../../examples/extensions/"+dir))
		check(t, err)
		r, err := m.Install(ctx, b)
		check(t, err)
		packages = append(packages, r.Package.ID)
	}
	preview := func(c *compose.Candidate, err error) O {
		t.Helper()
		check(t, err)
		if c.Review {
			t.Fatal("unexpected conflict")
		}
		p, err := c.Preview(store.Task{})
		check(t, err)
		return store.Copy(p.Doc)
	}
	doc := preview(compose.Run(ctx, store.Snapshot{}, compose.Request{Source: string(load(t, "../../examples/lua/figure.lua"))}, o))
	curve := store.Find(doc, "scenes", "harmonics")
	store.Obj(store.Definition(curve, "orbit")["style"])["border"] = "#9256C5"
	store.Find(store.Obj(store.List(curve["steps"])[0]), "motion", "trace")["durationMs"] = 1234.
	// This is a pending editor draft. It must never reach either player.
	binding := store.Find(curve, compose.Bindings, "script")
	const broken = "PRIVATE_AUTHOR_SYNTAX_ERROR ("
	binding["source"] = broken
	binding["pending_digest"] = contract.Digest([]byte(broken))
	store.Obj(store.List(doc["slides"])[0])["note"] = "PRIVATE_SPEAKER_NOTE"
	store.Obj(store.List(doc["slides"])[0])["title"] = "Edited curve"
	store.Obj(doc["meta"])["title"] = "Offline interaction"
	add := func(scene O, title string) {
		doc["scenes"] = append(store.List(doc["scenes"]), scene)
		id := "p-" + store.Str(scene["id"])
		doc["slides"] = append(store.List(doc["slides"]), O{"id": id, "sceneId": scene["id"], "title": title})
		group := store.Obj(store.List(doc["sections"])[0])
		group["slideIds"] = append(store.List(group["slideIds"]), id)
	}
	h, err := compose.NewDocument("orchard")
	check(t, err)
	labels, err := store.Parse(load(t, "../../examples/extensions/leaf-input.json"))
	check(t, err)
	raw := O{"type": "insert_package_item", "scene_id": "orchard", "id": "tree", "ref": packages[0] + "/leaf-reveal", "input": labels, "x": 580., "y": 246., "scale": 2.}
	tree := preview(compose.Package(ctx, h, raw, o, true))
	scene := store.Find(tree, "scenes", "orchard")
	scene["x-user"] = O{"generator": "PRIVATE_GENERATOR_ERROR ("}
	add(scene, "Reveal labels")
	sim, err := store.Parse(load(t, "../engine/testdata/particle.deziro.json"))
	check(t, err)
	add(store.Find(sim, "scenes", "lab"), "Acceleration")
	o.Playback = compose.IncludePlayback
	points := preview(compose.PackageDocument(ctx, packages[1]+"/threshold", nil, o, false))
	q := store.Find(points, "scenes", "lesson")
	// This empty stop exercises same-instance historical restoration.
	q["steps"] = append(store.List(q["steps"]), O{"id": "inspect", "title": "Inspect", "ops": []any{}})
	add(q, "Threshold")
	for _, pkg := range packages {
		_, err := m.Remove(ctx, pkg)
		check(t, err)
	}
	t.Setenv("DZS_DISABLE_GENERATORS", "1")
	t.Setenv("DZS_DISABLE_AUTHORING", "1")
	_, err = store.New(doc, "")
	check(t, err)
	return doc
}

func TestMixedDelivery(t *testing.T) {
	doc := mixed(t)
	for _, live := range []bool{true, false} {
		name := "interactive"
		if !live {
			name = "standard"
			delete(store.Find(doc, "scenes", "lesson"), reactive.Field)
		}
		t.Run(name, func(t *testing.T) {
			var b bytes.Buffer
			pkg := dzs.New(dzs.Presentation)
			pkg.ID = "00000000-0000-4000-9000-000000000005"
			check(t, pkg.Write(t.Context(), &b, doc))
			data := b.Bytes()
			p, e := player.Open(data)
			check(t, e)
			defer p.Close()
			public, e := webplayer.Open(data)
			check(t, e)
			encoded, e := json.Marshal(playwire.Project(public))
			check(t, e)
			if bytes.Contains(encoded, []byte("PRIVATE_")) || bytes.Contains(encoded, []byte("local function generate")) || bytes.Contains(encoded, []byte("local function update")) != live {
				t.Fatal("unexpected public content")
			}
			mounted, e := webplayer.Decode(encoded)
			check(t, e)
			web := webplayer.New(mounted)
			defer web.Close()
			base := map[string]int{}
			for i := 0; i <= p.Steps(); i++ {
				sid, step := public.Stops[i].SceneID, public.Stops[i].Index
				if _, ok := base[sid]; !ok {
					base[sid] = i
				}
				check(t, p.Jump(i))
				ms := p.Position().Duration
				f, e := p.Sample(i, ms)
				check(t, e)
				val, e := web.Call("frame", webplayer.Request{Index: i, MS: ms})
				check(t, e)
				w := val.(*webplayer.Packet)
				t.Logf("index %d %s.%d ms %.0f", i, sid, step, ms)
				if sid == "harmonics" && step > 0 && (ms != 1234 || store.Obj(w.State.Elements["orbit"]["style"])["border"] != "#9256C5") {
					t.Error("hand edits not projected")
				}
				if sid == "orchard" {
					for j, k := range []string{"tree/leaf/A", "tree/leaf/B", "tree/leaf/C"} {
						visible := step >= 1+j/2
						if (w.State.Elements[k]["visible"] != false) != visible || (f.Sample.State.Elements[k]["visible"] != false) != visible {
							t.Errorf("wrong reveal %d %s", step, k)
						}
					}
				}
			}
			if len(base) != 4 {
				t.Fatalf("lost sections %v", base)
			}
			check(t, p.Jump(base["lab"]+1))
			check(t, p.Seek(400))
			check(t, p.SetParameter("accel", 1500.))
			f, e := p.Evaluate()
			check(t, e)
			if f.Variables["accel"] != 1500. {
				t.Fatal("Core slider inactive", f.Variables)
			}
			start := base["lesson"]
			check(t, p.Jump(start))
			response := p.Control(reactive.Command{Action: "status"})
			if (len(response.Controls) == 1) != live {
				t.Fatal("wrong capabilities")
			}
			if live {
				key := response.Controls[0].Key
				run := func(i int, c reactive.Command) reactive.Response {
					t.Helper()
					v, e := web.Call("controls", webplayer.Request{Index: i, Control: c})
					check(t, e)
					return v.(reactive.Response)
				}
				c := reactive.Command{Action: "enable", Key: key}
				run(start, c)
				p.Control(c)
				for _, it := range []struct {
					i     int
					value float64
					want  string
				}{{start, 6, "1"}, {start + 1, 0, "3"}, {start, -1, "1"}, {start, 10, "0"}, {start + 1, -1, "0"}} {
					check(t, p.Jump(it.i))
					run(it.i, reactive.Command{Action: "visit"})
					if it.value >= 0 {
						c := reactive.Command{Action: "event", Key: key, Event: &reaction.Event{Name: "threshold.changed", Value: it.value}}
						a, b := p.Control(c), run(it.i, c)
						if a.Job == nil || b.Job == nil {
							t.Fatalf("not scheduled %s %s", a.Problem, b.Problem)
						}
						aa, _ := luaplay.Run(t.Context(), *a.Job, luahost.Run)
						bb, _ := luaplay.Run(t.Context(), *b.Job, luahost.Run)
						p.Control(reactive.Command{Action: "finish", Key: key, Answer: &aa})
						run(it.i, reactive.Command{Action: "finish", Key: key, Answer: &bb})
					}
					f, e := p.Evaluate()
					check(t, e)
					v, e := web.Call("frame", webplayer.Request{Index: it.i})
					check(t, e)
					left, right := f.Sample.State.Elements["unit/total"]["content"], v.(*webplayer.Packet).State.Elements["unit/total"]["content"]
					if left != it.want || right != it.want {
						t.Fatalf("step %d native %v web %v want %s", it.i, left, right, it.want)
					}
				}
			}
			if dir := os.Getenv("DZS_TEST_MIXED"); dir != "" {
				check(t, os.MkdirAll(dir, 0700))
				check(t, os.WriteFile(filepath.Join(dir, name+".dzs"), data, 0600))
			}
		})
	}
}
