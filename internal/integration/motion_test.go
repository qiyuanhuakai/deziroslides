package integration

import (
	"slices"
	"testing"
)

func TestInstalledMotion(t *testing.T) {
	s := start(t, "examples/route.deziro.json")
	catalog := s.call("get_motion_catalog")
	same(t, catalog["version"], 1.)
	same(t, get(catalog, "catalog", "x-catalog", "shapePath", "channel"), "shape")
	same(t, get(catalog, "catalog", "x-properties", "camera.focus", "type"), "vector")
	check(t, len(get(catalog, "catalog", "x-catalog").(obj)) >= 52, "motion catalog incomplete")
	for _, k := range []string{"motion.timeline.v1", "motion.contours.v1", "motion.keyframes.v1", "motion.sequence.v1"} {
		check(t, slices.Contains(list(catalog["features"]), any(k)), k)
	}
	cap := s.call("get_capabilities")
	for _, feature := range []string{"motion.contours.v1", "science.diagrams.v1", "science.events.v1", "authoring.parameters.v2"} {
		check(t, slices.Contains(list(cap["content_features"]), any(feature)), feature)
	}
	for _, k := range []string{"rebuild_algorithm", "pair_terms", "set_parameter", "edit_text_range", "edit_part", "edit_grid", "edit_timeline"} {
		check(t, slices.Contains(list(cap["command_names"]), any(k)), k)
	}
	targets := func() obj { return s.call("get_motion_targets", obj{"scene_id": "sceneA", "step_index": 0}) }
	before := targets()
	same(t, len(list(before["steps"])), 0)
	found := false
	for _, item := range list(before["targets"]) {
		if get(item, "id") == "orb" {
			found = true
			same(t, get(item, "key"), "common")
			same(t, get(item, "path"), []any{"sceneA", "orb"})
		}
	}
	check(t, found, "missing motion target")
	load := func() obj {
		return obj{"expected_revision": before["revision"], "plan": parse(t, readFile(t, fixture("examples/motion-plan.json")))}
	}
	action := obj{"kind": "keyframes", "id": "trackOpacity", "version": 1, "targets": []string{"orb"}, "property": "opacity"}
	track := load()
	mid := obj{"t": .6, "value": .4, "ease": "smooth"}
	get(track, "plan", "steps", 0).(obj)["actions"] = []obj{update(action, obj{"keys": []obj{{"t": 0, "value": 1}, mid, {"t": 1, "value": 1}}})}
	probe := s.call("preflight_motion", track)
	check(t, slices.Contains(list(probe["requiredFeatures"]), any("motion.keyframes.v1")), "no keyframe flag")
	mid["value"] = 5
	s.request("preflight_motion", track, "KEYFRAME_VALUE")
	same(t, targets(), before)
	dry := s.call("preflight_motion", load())
	same(t, dry["durationMs"], 1080.)
	same(t, len(list(dry["stops"])), 2)
	for i, end := range []float64{800, 800, 300, 280} {
		same(t, get(dry, "order", i, "start"), 0.)
		same(t, get(dry, "order", i, "end"), end)
	}
	bad := load()
	get(bad, "plan", "steps", 1, "actions", 0).(obj)["targets"] = []string{"absent"}
	s.request("apply_motion", update(bad, obj{"request_id": "invalid"}), "MOTION_TARGET")
	same(t, targets(), before)
	req := update(load(), obj{"request_id": "demo-v1"})
	saved := s.call("apply_motion", req)
	same(t, s.call("apply_motion", req)["replayed"], true)
	s.request("apply_motion", update(bad, obj{"request_id": "demo-v1"}), "REQUEST_ID_REUSED")
	s.request("apply_motion", update(req, obj{"request_id": "new"}), "CONFLICT")
	after := targets()
	same(t, len(list(after["steps"])), 2)
	same(t, get(after, "steps", 0, "motion", 0, "style"), "Technical")
	images := map[any]bool{}
	for _, ms := range []int{0, 400, 800} {
		frame := s.frame(obj{"expected_revision": saved["revision"], "slide_id": "A", "step_index": 1, "position_ms": ms})
		check(t, len(list(frame["layers"])) > 0 && len(list(frame["renderers"])) > 0, "missing layers")
		images[frame["content_digest"]] = true
	}
	same(t, len(images), 3)
	undone := s.call("history", obj{"expected_revision": saved["revision"], "direction": "undo"})
	same(t, targets(), update(before, obj{"revision": undone["revision"]}))
	text := func(slide string) any {
		return get(s.call("get_step_state", obj{"slide_id": slide, "step_index": 0}), "S", "elements", "title", "content")
	}
	title := obj{"type": "edit_text_range", "element_id": "title", "start": 0, "end": 6, "expected": "Origin", "replacement": "Start"}
	key := obj{"type": "edit_timeline", "operation": "insert_key", "step_id": "alpha", "action_id": action["id"], "key_time": .5, "patch": obj{"value": .75}}
	action["keys"] = []obj{{"t": 0, "value": 1}, {"t": 1, "value": 0}}
	step := obj{"type": "insert_step", "after_step_id": nil, "step": obj{"id": "alpha", "ops": []obj{}, "motion": []obj{action}}}
	changes := obj{"expected_revision": undone["revision"], "scene_id": "sceneA", "commands": []obj{title, step, key}}
	s.call("validate_commands", changes)
	same(t, text("A"), "Origin")
	edited := s.call("mutate_scene", changes)
	same(t, edited["applied"], 3.)
	same(t, get(targets(), "steps", 0, "motion", 0, "keys", 1, "value"), .75)
	same(t, text("A"), "Start")
	same(t, text("B"), "Motion")
	stale := []obj{update(key, obj{"operation": "patch_key", "expected": .75, "patch": obj{"value": .9}}), update(title, obj{"end": 5, "expected": "stale"})}
	s.request("mutate_scene", update(changes, obj{"expected_revision": edited["revision"], "commands": stale}), "CONFLICT")
	same(t, get(targets(), "steps", 0, "motion", 0, "keys", 1, "value"), .75)
	s.call("history", obj{"direction": "undo", "expected_revision": edited["revision"]})
	same(t, text("A"), "Origin")
	same(t, len(list(targets()["steps"])), 0)
}
