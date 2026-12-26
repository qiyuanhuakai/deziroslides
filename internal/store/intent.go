package store

import "slices"

// Only author-reviewed visual exceptions can hide a layout finding. A
// changed object, occluder, viewport, camera or action changes this key.
func IntentSignature(p *Plan, sid, id, other string, step int) string {
	local := p
	if p.Book != nil {
		local = p.Book.Scenes[sid]
	}
	if local == nil || step < 0 || step > len(local.Steps) || id == "" {
		return ""
	}
	at := local.At(step)
	value := at.S.Elements[id]
	if value == nil {
		value = Definition(local.Doc, id)
	}
	if value == nil {
		return ""
	}
	w, h := Viewport(p.Doc)
	var prior []any
	if step > 0 {
		before := local.At(step - 1).S
		prior = []any{before.Elements[id], before.Elements[other], before.Camera}
	}
	return Digest([]any{"visual/1", sid, id, step, w, h, value, at.S.Elements[other], at.S.Camera, at.Tracks, at.Motion, prior})
}
func VisualIntent(code string) bool {
	return slices.Contains([]string{"OUTSIDE_PAGE", "TEXT_OVERLAP", "LOW_CONTRAST", "PARTIAL_OCCLUSION", "PROJECTED_SMALL", "MOTION_COLLISION", "READING_ORDER", "LABEL_JUMP", "CAPTION_GAP", "CONNECTOR_GAP"}, code)
}
func recordIntent(d, c O) error {
	scene, id, code := Str(c["scene_id"]), Str(c["element_id"]), Str(c["code"])
	if !VisualIntent(code) || scene == "" || id == "" {
		return issue("INVALID_COMMAND", "/visual")
	}
	key := Str(c["signature"])
	p, err := Compile(d)
	if err != nil {
		return err
	}
	if key == "" || IntentSignature(p, scene, id, Str(c["other"]), int(Num(c["step"], -1))) != key {
		return issue("CONFLICT", "/signature")
	}
	rules := slices.DeleteFunc(List(d["x-visualIntent"]), func(v any) bool {
		r := Obj(v)
		return r["sceneId"] == scene && r["elementId"] == id && r["code"] == code && r["other"] == c["other"] && Num(r["step"], -1) == Num(c["step"], -1)
	})
	if c["clear"] != true {
		rules = append(rules, O{"id": Unique("intent"), "sceneId": scene, "elementId": id, "step": c["step"], "code": code, "other": c["other"], "signature": key})
	}
	if len(rules) == 0 {
		delete(d, "x-visualIntent")
	} else {
		d["x-visualIntent"] = rules
	}
	return nil
}
