package main

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/egoist/mygo"
	"github.com/qiyuanhuakai/deziroslides/internal/recording"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

func takeReport(r store.Snapshot, pending *takeDraft) O {
	rows := []O{}
	plans := map[string]*store.Plan{}
	report := func(t recording.Take) O {
		plan, ok := plans[t.RouteID]
		if !ok {
			if p, e := r.Route(t.RouteID, false); e == nil {
				plan, _ = p.Playback(false)
			}
			plans[t.RouteID] = plan
		}
		result := recording.Report(plan, t)
		if t.DocumentID != r.DocumentID() {
			result["issue"] = "RECORDING_DOCUMENT_MISMATCH"
		}
		return result
	}
	for _, obj := range store.List(r.Doc["recordings"]) {
		t, e := recording.Read(store.Obj(obj))
		if e != nil {
			rows = append(rows, O{"id": store.Obj(obj)["id"], "issue": "INVALID_RECORDING", "visits": []O{}})
		} else {
			rows = append(rows, report(t))
		}
	}
	data := O{"revision": r.Revision, "takes": rows}
	if pending != nil {
		draft := report(pending.Take)
		draft["retake"] = pending.visit
		draft["prior"] = pending.prior
		draft["voice"] = len(pending.audio) > 0
		draft["warning"] = pending.problem
		if pending.prior != "" {
			original, err := recording.Read(r.Book.Get("recordings", pending.prior))
			if err == nil {
				_, err = recording.Replace(original, pending.visit, pending.Take, false)
			}
			var p *store.Problem
			if errors.As(err, &p) && p.Code == "RECORDING_EXIT_MISMATCH" {
				draft["cut"] = true
				draft["nextVisit"] = p.IDs[1]
			} else if err != nil || pending.Revision != r.Revision {
				draft["issue"] = "RECORDING_CONFLICT"
			}
		}
		data["draft"] = draft
	}
	return data
}

// Only the local editor can start a native session or commit a draft.
// Long checks and audio encoding run outside the window thread.
func (b *editorServices) Recordings(rev uint64, action, raw string) (O, error) {
	var q O
	if len(raw) > 16384 || json.Unmarshal([]byte(raw), &q) != nil {
		return nil, errors.New("INVALID_ARGUMENT")
	}
	h := b.h
	var pending *takeDraft
	var db *store.Store
	var route string

	mygo.RunOnMain(func() {

		if h.win != nil && !h.win.IsDestroyed() && !h.readonly {
			db = h.doc
			pending = h.pendingTake
			route = h.routeID
		}
	})
	if db == nil {
		return nil, errors.New("RECORDING_UNAVAILABLE")
	}
	r := db.Read()
	if r.Book == nil || r.Revision != rev {
		return nil, errors.New("CONFLICT")
	}
	if action == "list" {
		return takeReport(r, pending), nil
	}
	id, visit := store.Str(q["id"]), store.Str(q["visit"])
	voice := q["voice"] == true
	title := strings.TrimSpace(store.Str(q["title"]))
	if len([]rune(title)) > 160 {
		return nil, errors.New("INVALID_ARGUMENT")
	}
	var e error
	var launched bool
	start := func(index int, mode presentationMode, prepare func(*show) error) {
		mygo.RunOnMain(func() {
			if db != h.doc || h.doc.Visible().Revision != r.Revision || pending != h.pendingTake || h.readonly || q["bookmark"] != nil && (h.show != nil || store.Str(q["workspace"]) != h.token) {
				e = errors.New("CONFLICT")
				return
			}
			e = h.startSession(index, mode, route, prepare)
			launched = e == nil
		})
	}
	save := func(take O, media []O, clear bool) error {
		if _, err := db.EditRecording(r.Revision, id, take, media); err != nil {
			return err
		}
		mygo.RunOnMain(func() {
			if clear && h.pendingTake == pending {
				h.pendingTake = nil
			}
			if h.doc == db {
				h.refresh()
			}
		})
		return nil
	}
	read := func() (recording.Take, error) {
		t, e := recording.Read(r.Book.Get("recordings", id))
		if e == nil && t.DocumentID != r.DocumentID() {
			return t, errors.New("RECORDING_DOCUMENT_MISMATCH")
		}
		return t, e
	}
	switch action {
	case "discard":
		if pending == nil || id != pending.ID {
			return nil, errors.New("CONFLICT")
		}
		mygo.RunOnMain(func() {
			if h.pendingTake == pending {
				h.pendingTake = nil
			}
		})
	case "save":
		if pending == nil || id != pending.ID || pending.doc != db || pending.DocumentID != r.DocumentID() {
			return nil, errors.New("RECORDING_CONFLICT")
		}
		take := pending.Take
		take.Visits = slices.Clone(take.Visits)
		take.Title = title
		media, err := take.Attach(pending.audio)
		if err != nil {
			return nil, err
		}
		if pending.prior != "" {
			if pending.Revision != r.Revision {
				return nil, errors.New("RECORDING_CONFLICT")
			}
			id = pending.prior
			prior, e := read()
			if e != nil {
				return nil, e
			}
			take, err = recording.Replace(prior, pending.visit, take, q["allowCut"] == true)
			if err != nil {
				return nil, err
			}
		}
		row, err := take.Object()
		if err != nil {
			return nil, err
		}
		e = save(row, media, true)
	case "start", "current":
		if pending != nil {
			return nil, errors.New("RECORDING_CONFLICT")
		}
		at := 0
		if action == "current" {
			at = -1
		}
		start(at, recordShow, func(s *show) error {
			s.take = &liveTake{ready: true, document: r.DocumentID(), route: route, title: title}
			return nil
		})
	case "play", "preview", "retake":
		var t recording.Take
		var pcm []byte
		if action == "preview" {
			if pending == nil || pending.ID != id || pending.doc != db || pending.DocumentID != r.DocumentID() {
				return nil, errors.New("RECORDING_CONFLICT")
			}
			t = pending.Take
			pcm = pending.audio
		} else {
			t, e = read()
			if e != nil {
				return nil, e
			}
		}
		route = t.RouteID
		plan, err := r.Route(route, false)
		if err != nil {
			return nil, err
		}
		public, err := plan.Playback(false)
		if err != nil {
			return nil, err
		}
		if action == "retake" {
			if pending != nil {
				return nil, errors.New("RECORDING_CONFLICT")
			}
			entry, err := recording.Entry(public, t, visit)
			if err != nil {
				return nil, err
			}
			start(entry.Index, recordShow, func(s *show) error {
				if !s.leader.RestoreEntry(entry.Index, entry.State) {
					return errors.New("RECORDING_STOP_MISSING")
				}
				s.take = &liveTake{ready: true, prior: id, visit: visit, title: t.Title, document: r.DocumentID(), route: route}
				return nil
			})
		} else {
			source := replaySource{takeID: id, draft: action == "preview", voice: voice, only: visit, locked: action == "preview" && pending != nil && pending.prior != ""}
			if visit != "" {
				if recording.VisitIndex(t, visit) < 0 || action == "preview" {
					return nil, errors.New("INVALID_VISITS")
				}
				for _, seg := range t.Visits {
					if seg.ID == visit {
						break
					}
					source.start += seg.Duration
					source.before++
				}
				t, e = recording.Select(t, visit)
				if e != nil {
					return nil, e
				}
			}
			replay := recording.Resolve(public, t)
			if len(replay.Issues) > 0 {
				return nil, &replay.Issues[0]
			}
			var position float64
			if q["bookmark"] != nil {
				var mark recording.Bookmark
				if json.Unmarshal([]byte(jsonText(q["bookmark"])), &mark) != nil {
					return nil, errors.New("RECORDING_RETURN_MISSING")
				}
				position, e = replay.ReturnMS(mark)
				if e != nil {
					return nil, e
				}
			}
			var track *recording.SoundTrack
			if voice && len(pcm) == 0 {
				if track, err = replay.Track(r.Book); err != nil {
					return nil, err
				}
			}
			start(replay.Segments[replay.Index(position)].Poses[0].Index, replayShow, func(s *show) error {
				source.workspace = h.token
				s.review = &liveReplay{replay: replay, track: track, book: r.Book, voice: voice, paused: voice || q["bookmark"] != nil, preview: pcm, source: source, pauseTime: position}
				return nil
			})
		}
	case "delete", "clearVisit", "rebind", "rename", "rest":
		if pending != nil {
			return nil, errors.New("RECORDING_CONFLICT")
		}
		var row O
		if action != "delete" {
			t, err := read()
			if err != nil {
				return nil, err
			}
			switch action {
			case "clearVisit":
				i := recording.VisitIndex(t, visit)
				if i < 0 {
					return nil, errors.New("INVALID_VISITS")
				}
				t.Visits = slices.Delete(t.Visits, i, i+1)
			case "rename":
				t.Title = title
			case "rebind", "rest":
				plan, err := r.Route(t.RouteID, false)
				if err != nil {
					return nil, err
				}
				public, err := plan.Playback(false)
				if err != nil {
					return nil, err
				}
				if action == "rest" {
					event := store.Num(q["event"], -1)
					if event < 0 || float64(int(event)) != event {
						return nil, errors.New("RECORDING_REST_MISSING")
					}
					t, err = recording.SetRest(public, r.Book, t, visit, int(event), store.Num(q["durationMs"], -1))
				} else {
					index, event := store.Num(q["index"], -1), store.Num(q["event"], -1)
					if index < 0 || float64(int(index)) != index || event < 0 || float64(int(event)) != event {
						return nil, errors.New("INVALID_ARGUMENT")
					}
					t, err = recording.Repair(public, t, visit, int(event), store.Str(q["stepId"]), int(index), q["all"] == true)
				}
				if err != nil {
					return nil, err
				}
				t.Revision = r.Revision
			}
			if len(t.Visits) > 0 {
				row, err = t.Object()
				if err != nil {
					return nil, err
				}
			}
		}
		e = save(row, nil, false)
	default:
		return nil, errors.New("INVALID_ARGUMENT")
	}
	if e != nil {
		return nil, e
	}
	if launched {
		return O{"launched": true}, nil
	}
	mygo.RunOnMain(func() { pending = h.pendingTake })
	return takeReport(db.Read(), pending), nil
}
