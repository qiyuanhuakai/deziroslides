package main

import "slices"

type editorPosition struct {
	page, scene, group, key, scope string
	selected                       []string
	when                           editMoment
	pan                            editorZoom
	index                          int
}

func (e *nativeEditor) capturePosition(workspace bool) {
	if !workspace && e.cv != nil && e.cv.Revision == e.h.doc.Visible().Revision {
		return
	}
	stamp := e.h.doc.HistoryStamp()
	if workspace || e.viewRecords == nil {
		e.viewRecords = map[uint64]editorPosition{}
		e.restoring = nil
	} else if e.viewStamp != 0 && e.viewStamp != stamp {
		v := e.cv
		e.viewRecords[e.viewStamp] = editorPosition{v.Navigator.Current, v.Navigator.Scene, e.group.Peek(), e.keyObject, v.Scope, slices.Clone(e.selection), e.clock.clone(), e.pan, v.Index}
		if len(e.viewRecords) > 100 {
			kept := e.h.doc.HistoryStamps()
			for id := range e.viewRecords {
				if !kept[id] {
					delete(e.viewRecords, id)
				}
			}
		}
	}
	e.viewStamp = stamp
}
func (e *nativeEditor) restorePosition(stamp uint64) {
	pos, ok := e.viewRecords[stamp]
	if !ok {
		return
	}
	e.restoring = &pos
	e.h.slideID = pos.page
	e.h.sceneID = pos.scene
	e.h.selection = slices.Clone(pos.selected)
	e.h.scope = pos.scope
	e.h.index = pos.index
}
func (e *nativeEditor) finishPosition() {
	pos := e.restoring
	if pos == nil {
		return
	}
	e.restoring = nil
	if e.cv.Navigator.Scene != pos.scene {
		return
	}
	e.group.Set(pos.group)
	e.keyObject = pos.key
	e.pan = pos.pan
	e.display.Set(e.pan)
}
