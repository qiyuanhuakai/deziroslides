package main

import (
	"errors"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

type timeDraftPosition struct {
	address timeAddress
	ms      int
}

// Dialogs also need to resolve each field independently. The last update
// in the source array can belong to a different property or a later frame.
func (d *editDialog) elementAtTime(id string, patch O) (O, error) {
	at := d.sourceTime
	if !d.inTime() || at == nil || at.address != d.clock.address || at.ms != d.clock.ms || d.rev != d.cv.Revision || d.scene != d.cv.Navigator.Scene || d.cv.Index <= 0 {
		return nil, outputProblem("CONFLICT")
	}
	if typ := patch["type"]; typ != nil && typ != store.Definition(d.local(), id)["type"] {
		return nil, errors.New(d.T("timeConvertSource"))
	}
	delete(patch, "type")
	delete(patch, "role")
	if len(patch) == 0 {
		return nil, nil
	}
	if why := d.controlledPatch(id, patch); why != "" {
		return nil, errors.New(d.T(why))
	}
	for k, v := range patch {
		if k == "style" {
			for sub := range store.Obj(v) {
				if d.timeDriver(id, "style."+sub) != nil {
					return nil, errors.New(d.T("timeLayerGuide"))
				}
			}
		} else if d.timeDriver(id, k) != nil {
			return nil, errors.New(d.T("timeLayerGuide"))
		}
	}
	cmd := patchObject(d.scene, id, patch)
	cmd["step_id"], cmd["at_ms"] = at.address.step, at.ms
	switch d.writeMode() {
	case "timeSource":
		cmd["time_target"] = "source"
	case "timeFrom":
		if d.h.scope == "global" {
			return nil, errors.New(d.T("TIME_SCOPE"))
		}
		cmd["time_target"], cmd["scope"] = "from-time", d.h.scope
	case "timeTarget":
		cmd["time_target"] = "end"
	case "timeOrigin":
		cmd["time_target"] = "start"
	default:
		return nil, errors.New(d.T("seqNotKey"))
	}
	return cmd, nil
}
