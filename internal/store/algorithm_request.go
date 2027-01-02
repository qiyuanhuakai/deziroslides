package store

import (
	api "github.com/qiyuanhuakai/deziroslides/core/contract"
)

// TraceComputer is provided by an explicitly authorized host, outside of
// validation or preview. A prepared request is immutable, serializable data.
type TraceComputer func(string, []any) (events []any, origin O, err error)

func PrepareAlgorithm(doc, command O, compute TraceComputer) (O, error) {
	id := Str(command["scene_id"])
	if id == "" && len(List(doc["slides"])) == 1 {
		id = Str(Obj(List(doc["slides"])[0])["sceneId"])
	}
	sc := Find(doc, "scenes", id)
	if sc == nil {
		return nil, issue("NOT_FOUND", "/scene_id", id)
	}
	targets := []O{sc}
	if Obj(sc["algorithmComparison"]) != nil {
		var err error
		targets, err = pairedSources(doc, sc)
		if err != nil {
			return nil, err
		}
	}
	request := Copy(command)
	delete(request, "recorded")
	request["scene_id"] = id
	for _, target := range targets {
		old := Obj(target["algorithm"])
		kind := Str(old["kind"])
		if old == nil {
			kind = "insertion"
		}
		if Has(request, "kind") {
			kind = Str(request["kind"])
		}
		if kind != "insertion" && kind != "bubble" {
			continue
		}
		rows := List(old["input"])
		if Has(command, "input") {
			var err error
			rows, _, err = algorithmInput(List(command["input"]), rows)
			if err != nil {
				return nil, err
			}
		}
		if len(rows) == 0 {
			return nil, issue("INVALID_ARGUMENT", "/input")
		}
		if kind == old["kind"] && Digest(rows) == old["inputDigest"] {
			continue
		}
		if compute == nil {
			return nil, api.Error("permission_denied", "org.deziro.computer-science/trace", "input changes require an authorized generator")
		}
		events, source, err := compute(kind, clone(rows).([]any))
		if err != nil {
			return nil, err
		}
		seen := map[string]int{}
		for _, v := range events {
			event := Obj(v)
			if event == nil {
				return nil, issue("INVALID_ARGUMENT", "/events")
			}
			event["id"] = traceKey(event, seen)
		}
		if err := validateTrace(rows, events); err != nil {
			return nil, err
		}
		if !recordedOrder(rows, events) {
			return nil, issue("ALGORITHM_STALE", "/events")
		}
		Ensure(request, "recorded")[kind] = O{"inputDigest": Digest(rows), "events": events, "origin": source}
	}
	return request, nil
}
