package engine

import (
	"errors"
	"maps"
	"math"
	"slices"
)

// Journey owns one interaction history. It is independent of the wall clock,
// scheduling, the render target and the window that submitted the input.
type Journey struct {
	plan    *Plan
	keep    bool
	history []Object
	gesture string
}

func NewJourney(p *Plan, keep bool) *Journey { return &Journey{plan: p, keep: keep} }

// Each event batch edits a private cursor. Failed guards, deep returns and
// event cycles cannot commit partial variable changes or consume undo.
type transaction struct {
	*Journey
	data, x, in                    Object
	changed, navigated, undo, exit bool
	visited                        map[[2]string]bool
	notice                         string
	locationSerial                 int
}

func unitView() Object { return Object{"zoom": 1., "center": []any{.5, .5}} }
func clockFrame(s Object) Object {
	return Object{
		"stepId": s["stepId"], "durationMs": num(s["durationMs"], 0), "positionMs": num(s["positionMs"], 0),
		"direction": or(s["direction"], "forward"), "status": or(s["status"], "idle"),
		"strokes": or(s["strokes"], []any{}), "view": or(s["view"], unitView()),
		"clipId": str(s["clipId"]), "clipPlaying": truth(s["clipPlaying"]), "clipMs": num(s["clipMs"], 0),
	}
}

func (j *Journey) Run(prev, in Object) (Object, bool) {
	in = Options(in)
	p := j.plan
	old := clockFrame(prev)
	x := obj(prev["explore"])
	typ := str(in["type"])
	if typ == "start" || x == nil {
		x = InitExplore(p, int(num(in["value"], 0)))
	}
	old["explore"] = x
	t := transaction{Journey: j, in: in, data: copyObj(old), visited: map[[2]string]bool{}}
	t.x = obj(t.data["explore"])
	delete(t.x, "problem")
	if err := t.apply(); err != nil {
		failed := copyObj(old)
		obj(failed["explore"])["problem"] = err.Error()
		if typ == "settle" {
			failed["status"] = "paused"
		}
		return failed, false
	}
	t.syncInputs()
	if t.notice != "" {
		t.x["problem"] = t.notice
	}
	if t.undo {
		j.history = slices.Delete(j.history, len(j.history)-1, len(j.history))
	}
	if typ == "start" || typ == "jump" {
		j.history = nil
	}
	gesture := str(obj(in["event"])["gesture"])
	if (typ == "event" || typ == "reset") && t.changed && !t.undo && (gesture == "" || gesture != j.gesture) {
		if len(j.history) >= 32 {
			j.history = slices.Delete(j.history, 0, 1)
		}
		j.history = append(j.history, copyObj(old))
	}
	j.gesture = gesture
	t.x["undoDepth"] = float64(len(j.history))
	t.x["serial"] = num(x["serial"], 0) + 1
	return t.data, t.exit
}

func (t *transaction) apply() error {
	l := t.local()
	if l == nil || obj(t.x["shared"]) == nil {
		return errors.New("INVALID_CURSOR")
	}
	if solo := obj(l["soloClock"]); solo != nil {
		col := obj(obj(l["columns"])[str(solo["viewId"])])
		if col == nil {
			return errors.New("DANGLING_VIEW")
		}
		col["ms"] = t.data["positionMs"]
	}
	if truth(l["followMs"]) {
		loc, err := AtStageTime(t.plan, t.scene(), l, t.ms())
		if err != nil {
			return err
		}
		t.x["local"] = loc
		if loc["mode"] == "single" {
			t.rememberStage()
		}
	}
	switch t.in["type"] {
	case "start", "jump":
		t.x["stack"] = []any{}
		if t.nested() {
			t.enter(str(Meta(t.plan)["x-sceneId"]))
		}
		t.clean()
		n, err := checkedIndex(or(t.in["value"], 0.), len(t.line().Steps))
		if err != nil {
			return err
		}
		return t.position(n, false, false, true)
	case "next", "prev":
		return t.page(t.in["type"] == "next")
	case "settle":
		return t.finish()
	case "reset":
		return t.control(Object{"type": "restore"}, false)
	case "event":
		t.syncInputs()
		e := obj(t.in["event"])
		switch e["type"] {
		case "undo":
			if len(t.history) == 0 {
				return errors.New("NOTHING_TO_UNDO")
			}
			t.data = copyObj(t.history[len(t.history)-1])
			t.x = obj(t.data["explore"])
			t.pause()
			t.undo = true
			return nil
		case "click":
			return t.fire(merge(e, Object{"type": "activate"}))
		case "activate", "key", "hover", "drag":
			return t.fire(e)
		default:
			return t.control(e, true)
		}
	}
	return errors.New("INVALID_ACTION")
}

func checkedIndex(v any, limit int) (int, error) {
	n := num(v, -1)
	if n < 0 || n > float64(limit) || math.Trunc(n) != n {
		return 0, errors.New("OFF_ROUTE")
	}
	return int(n), nil
}
func (t *transaction) local() Object { return obj(t.x["local"]) }
func (t *transaction) scene() Object { return Scene(t.plan, str(t.local()["sceneId"])) }
func (t *transaction) nested() bool  { return LocalTimeline(t.plan, t.x) }
func (t *transaction) line() *Plan {
	if t.nested() {
		return Subplan(t.plan, str(t.local()["sceneId"]))
	}
	return t.plan
}
func (t *transaction) current() int {
	if t.nested() {
		return int(num(t.local()["step"], 0))
	}
	return int(num(t.x["index"], 0))
}
func (t *transaction) stepID() string {
	n := t.current()
	if t.nested() {
		return documentStep(t.line(), n)
	}
	if n >= 0 && n < len(t.plan.Stops) {
		return t.plan.Stops[n].StepID
	}
	return str(t.data["stepId"])
}
func documentStep(p *Plan, n int) string { return str(obj(entry(list(p.Doc["steps"]), n-1))["id"]) }
func (t *transaction) setRoot(n int) {
	t.x["index"] = float64(n)
	t.data["stepId"] = nil
	if id := documentStep(t.plan, n); id != "" {
		t.data["stepId"] = id
	}
}
func (t *transaction) enter(sid string) {
	t.x["local"] = Location(t.plan, sid, obj(t.x["shared"]))
	t.locationSerial++
}
func (t *transaction) ms() float64 { return num(t.data["positionMs"], 0) }
func (t *transaction) clearView() {
	t.data["view"] = unitView()
	t.data["clipId"], t.data["clipPlaying"], t.data["clipMs"] = "", false, 0.
}
func (t *transaction) clean() {
	t.clearView()
	if !t.keep {
		t.data["strokes"] = []any{}
	}
}
func (t *transaction) pause() {
	if t.data["status"] == "playing" {
		t.data["status"] = "paused"
	}
}
func direction(reverse bool) string {
	if reverse {
		return "reverse"
	}
	return "forward"
}

func (t *transaction) position(n int, playing, reverse, reset bool) error {
	sub, line := t.nested(), t.line()
	if n < 0 || n > len(line.Steps) {
		return errors.New("OFF_ROUTE")
	}
	sid, step := Address(t.plan, n)
	if sub {
		sid, step = str(t.local()["sceneId"]), n
	}
	enter := reset || t.local()["sceneId"] != sid
	if enter {
		t.enter(sid)
	}
	if !sub {
		t.setRoot(n)
	}
	l := t.local()
	l["step"] = float64(step)
	length := Duration(line, n)
	d := t.data
	d["durationMs"], d["positionMs"], d["direction"], d["status"] = length, length, direction(reverse), "idle"
	if playing && !reverse {
		d["positionMs"] = 0.
	}
	if playing && length > 0 {
		d["status"] = "playing"
	}
	if enter && truth(t.x["sharedTrack"]) {
		l["tracking"], l["highlights"] = true, t.x["sharedTrack"]
	}
	if err := t.syncStage(); err != nil {
		return err
	}
	if enter {
		if err := t.fire(Object{"type": "enter"}); err != nil {
			return err
		}
	}
	// An automatic entrance is part of changing the page.
	if !reverse && !truth(t.in["static"]) && !t.navigated && d["status"] == "idle" && num(t.local()["step"], 0) == 0 && t.current() == n && n < len(line.Steps) && line.Steps[n].Enter {
		switch t.in["type"] {
		case "start", "next", "settle":
			return t.position(n+1, true, false, false)
		}
	}
	if d["status"] == "idle" && t.local()["sceneId"] == sid && t.current() == n {
		return t.fire(Object{"type": "stop"})
	}
	return nil
}
func (t *transaction) finish() error {
	l := t.local()
	if truth(l["soloClock"]) {
		return t.finishColumn()
	}
	version := t.locationSerial
	focus := obj(l["beforeSolo"])
	if l["mode"] != "single" || !truth(l["followMs"]) {
		focus = nil
	}
	n := t.current()
	reverse := t.data["direction"] == "reverse"
	if reverse && n > 1 && !t.nested() && n <= len(t.plan.Steps) && t.plan.Steps[n-1].Enter {
		if err := t.position(n-1, true, true, false); err != nil {
			return err
		}
		if num(t.data["durationMs"], 0) == 0 {
			return t.position(n-2, false, true, false)
		}
		return nil
	}
	if reverse {
		n--
	}
	if err := t.position(n, false, reverse, false); err != nil {
		return err
	}
	if focus != nil && version == t.locationSerial && t.local()["mode"] == "single" {
		t.local()["beforeSolo"] = focus
		t.rememberStage()
	}
	return nil
}
func (t *transaction) page(forward bool) error {
	l, d := t.local(), t.data
	if l["mode"] == "single" && (truth(l["beforeSolo"]) || truth(l["soloClock"])) {
		return t.playColumn(str(entry(list(l["active"]), 0)), forward)
	}
	t.clearView()
	for _, c := range obj(l["columns"]) {
		delete(obj(c), "viewport")
	}
	dir := direction(!forward)
	if d["status"] == "paused" || d["status"] == "playing" && d["direction"] != dir {
		d["status"], d["direction"] = "playing", dir
		return nil
	}
	if d["status"] == "playing" {
		if err := t.finish(); err != nil || t.navigated {
			return err
		}
	}
	if d["status"] == "ended" && forward {
		t.exit = true
		return nil
	}
	n := t.current()
	if !forward && n == 0 {
		return nil
	}
	if forward && n == len(t.line().Steps) {
		if len(list(t.x["stack"])) > 0 {
			return t.back(false)
		}
		d["status"] = "ended"
		return nil
	}
	t.clean()
	if !forward && Duration(t.line(), n) == 0 {
		return t.position(n-1, false, true, false)
	}
	if forward {
		n++
	}
	return t.position(n, true, !forward, false)
}
func (t *transaction) back(home bool) error {
	stack := list(t.x["stack"])
	if len(stack) == 0 {
		return errors.New("NO_RETURN")
	}
	i := len(stack) - 1
	if home {
		i = 0
	}
	saved := obj(stack[i])
	t.x["stack"] = stack[:i:i]
	l := obj(saved["local"])
	if l == nil {
		return errors.New("INVALID_CURSOR")
	}
	t.x["local"], t.x["index"] = l, saved["index"]
	t.locationSerial++
	if truth(t.x["sharedTrack"]) {
		l["highlights"], l["tracking"] = t.x["sharedTrack"], len(list(t.x["sharedTrack"])) > 0
	}
	maps.Copy(t.data, clockFrame(saved))
	t.pause()
	return nil
}
func (t *transaction) push(route bool) {
	frame := clockFrame(t.data)
	frame["index"], frame["local"] = t.x["index"], t.local()
	if route {
		frame["route"] = true
	}
	t.x["stack"] = append(list(t.x["stack"]), frame)
	t.clean()
	t.data["strokes"] = []any{}
}
func (t *transaction) navigate(a Object) error {
	if t.navigated {
		return errors.New("MULTIPLE_NAVIGATION")
	}
	t.navigated = true
	p := t.plan
	switch a["type"] {
	case "return", "home":
		return t.back(a["type"] == "home")
	case "jump":
		if dest := str(obj(Meta(p)["x-previewTargets"])[str(a["slideId"])]); len(p.Stops) == 0 && dest != "" {
			n := stepIndex(Subplan(p, dest), str(a["stepId"]))
			if n < 0 {
				return errors.New("DANGLING_STEP")
			}
			t.x["stack"] = []any{}
			t.clean()
			t.enter(dest)
			return t.position(n, false, false, true)
		}
		for i, q := range p.Stops {
			if q.SlideID == a["slideId"] && q.StepID == str(a["stepId"]) {
				t.x["stack"] = []any{}
				t.clean()
				return t.position(i, false, false, true)
			}
		}
		return errors.New("OFF_ROUTE")
	}
	stack := list(t.x["stack"])
	if len(stack) >= 8 {
		return errors.New("SCENE_DEPTH")
	}
	sid := str(a["sceneId"])
	if obj(Meta(p)["x-subplans"])[sid] == nil {
		return errors.New("DANGLING_SCENE")
	}
	if sid == t.local()["sceneId"] {
		return errors.New("SCENE_CYCLE")
	}
	for _, frame := range stack {
		if obj(obj(frame)["local"])["sceneId"] == sid {
			return errors.New("SCENE_CYCLE")
		}
	}
	t.push(false)
	t.enter(sid)
	return t.position(0, false, false, true)
}
