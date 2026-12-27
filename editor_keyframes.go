package main

import (
	"cmp"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
)

type keyframeCursor struct {
	id string
	t  float64
}

func (c keyframeCursor) locate(plan *store.Plan) (int, float64, bool) {
	if c.id == "" {
		return 0, 0, false
	}
	for i, step := range plan.Steps {
		for _, tr := range step.Motion {
			if recID(tr.Spec) != c.id || tr.Spec["kind"] != "keyframes" {
				continue
			}
			progress := c.t
			if tr.Spec["ease"] != "linear" && progress > 0 && progress < 1 {
				if result, e := stage.AuthorMotion("keyTime", O{"action": tr.Spec, "t": progress}); e == nil {
					progress = store.Num(result["value"], progress)
				}
			}
			// The preview follows the first object if the action is staggered.
			duration := float64(tr.End - tr.Start)
			n := len(store.List(tr.Spec["targets"]))
			if n > 1 {
				duration -= min(duration*.88, store.Num(tr.Spec["staggerMs"], 0)*float64(n-1))
			}
			at := float64(tr.Start) + progress*duration
			return i + 1, at / float64(max(1, step.Duration)), true
		}
	}
	return 0, 0, false
}

func (m *motionStudio) addPropertyTrack() {
	if err := m.save(); err != nil {
		m.report(err)
		return
	}
	ids := m.selection
	if m.panel == "motionAdd" {
		ids = m.targets
	}
	stop := recID(m.currentStep())
	if len(m.list) > 0 && m.panel == "motionList" {
		row := recAt(m.list, m.index)
		if len(ids) == 0 {
			ids = vals(store.List(store.Obj(row["action"])["targets"]))
		}
		if row["fixed"] == true {
			stop = store.Str(row["step"])
		}
	}
	next, err := m.create("keyframes", stop, ids, false, false)
	if err != nil {
		m.report(err)
		return
	}
	m.switchTo("motionList", false, func() {
		m.index = len(m.list)
		m.list = next
		m.seed = store.Unique("effects")
	})
	m.showDraft()
}

func (m *motionStudio) replaceTrack(next O) {
	m.switchTo("motionList", false, func() {
		m.list[m.index] = store.With(recAt(m.list, m.index), O{"action": next})
	})
}
func (m *motionStudio) alignKeys(plan *store.Plan) {
	if err := m.save(); err != nil {
		m.report(err)
		return
	}
	current := recAt(m.list, m.index)
	a := store.Obj(current["action"])
	if a["locked"] == true || a["kind"] != "keyframes" {
		return
	}
	if plan == nil {
		m.err.Set(m.T("kf.noStep"))
		return
	}
	index := plan.Index(store.Str(current["step"]))
	if index <= 0 || plan.At(index).Duration <= 0 {
		m.err.Set(m.T("kf.noStep"))
		return
	}
	// Align the whole track, preserving the distribution of interior keys.
	next := store.With(a, O{"at": 0., "delayMs": 0., "durationMs": float64(plan.At(index).Duration), "speed": 1., "ease": "linear", "staggerMs": 0.})
	m.replaceTrack(next)
}

func (m *motionStudio) convertKeys(restore bool) {
	if e := m.save(); e != nil {
		m.report(e)
		return
	}
	a := actionAt(m.list, m.index)
	if a["locked"] == true {
		return
	}
	if restore {
		source := store.Obj(a["preset"])
		if source["kind"] != "path" {
			return
		}
		next := store.With(a, source)
		for _, k := range []string{"keys", "property", "blend", "preset"} {
			delete(next, k)
		}
		m.replaceTrack(next)
		return
	}
	data, e := stage.AuthorMotion("expandPath", O{"action": a})
	if e != nil {
		m.report(e)
		return
	}
	next := store.Obj(data["action"])
	if next == nil {
		m.err.Set(m.T("kf.cannotExpand"))
		return
	}
	m.replaceTrack(next)
}

var propertyCatalog = store.Obj(motionSchema["x-properties"])

func (m *motionStudio) propertyLabel(name string) string {
	spec := store.Obj(propertyCatalog[name])
	return cmp.Or(store.Str(spec[m.Language]), store.Str(spec["en"]), name)
}

func currentKeyValue(name string, o, camera O) any {
	spec := store.Obj(propertyCatalog[name])
	def := spec["default"]
	if spec["type"] == "vector" || spec["type"] == "transform" {
		v := store.Copy(store.Obj(def))
		if name == "camera.focus" {
			o = camera
		}
		if name == "position" || name == "transform" || name == "camera.focus" {
			for k := range v {
				if store.Has(o, k) {
					v[k] = o[k]
				}
			}
		}
		return v
	}
	if k, ok := strings.CutPrefix(name, "style."); ok {
		o = store.Obj(o["style"])
		name = k
		if name == "bg" && o["bg"] == nil && validKeyColor(store.Str(o["fill"])) {
			return o["fill"]
		}
	} else if k, ok := strings.CutPrefix(name, "camera."); ok {
		o = camera
		name = k
	}
	if v := o[name]; v != nil {
		if spec["type"] == "color" && !validKeyColor(store.Str(v)) {
			return def
		}
		return v
	}
	return def
}

func validKeyColor(s string) bool {
	n := len(s)
	if (n != 4 && n != 7 && n != 9) || s[0] != '#' {
		return false
	}
	for _, r := range s[1:] {
		if !strings.ContainsRune("abcdefABCDEF0123456789", r) {
			return false
		}
	}
	return true
}

type keyDraft struct {
	name, blend string
	keys        []any
	point       int
}
type keyEditor struct {
	*motionStudio
	*keyDraft
	action         O
	choices        []desktop.Choice
	drafts         map[string]*keyDraft
	revision       *ui.Signal[int]
	read           func() error
	object, camera O
}

func (m *motionStudio) propertyPanel(a O, inputs *effectInputs) {
	ids := vals(store.List(a["targets"]))
	name := store.Str(a["property"])
	draft := &keyDraft{name: name, blend: store.Str(a["blend"]), keys: store.List(store.Copy(a)["keys"])}
	k := &keyEditor{motionStudio: m, keyDraft: draft, action: a, drafts: map[string]*keyDraft{name: draft}, revision: ui.NewSignal(0)}
	if len(ids) > 0 {
		k.object = lookup(m.objects, ids[0])
	}
	w, h := store.Viewport(m.deck())
	k.camera = store.With(O{"x": w / 2, "y": h / 2}, store.Obj(store.Obj(m.local()["base"])["camera"]))
	for _, v := range store.List(motionProp("action", "property")["enum"]) {
		prop := store.Str(v)
		applicable := len(ids) == 0 && store.PropertyAvailable(prop, nil) || len(ids) > 0 && !slices.ContainsFunc(ids, func(id string) bool { return !store.PropertyAvailable(prop, lookup(m.objects, id)) })
		if applicable || prop == name {
			k.choices = append(k.choices, desktop.Choice{ID: prop, Label: m.propertyLabel(prop)})
		}
	}
	ui.Dynamic(func() {
		k.revision.Get()
		k.buildKeys()
	})
	inputs.input(func(next O) error {
		if err := k.commitKey(); err != nil {
			return err
		}
		next["property"] = k.name
		next["keys"] = slices.Clone(k.keys)
		optString(next, "blend", k.blend)
		if k.name != "position" {
			delete(next, "preset")
		}
		return nil
	})
}

func (k *keyEditor) commitKey() error {
	if k.read != nil {
		return k.read()
	}
	return nil
}
func (k *keyEditor) change(fn func() error) {
	if err := k.commitKey(); err != nil {
		k.report(err)
		return
	}
	if err := fn(); err != nil {
		k.report(err)
		return
	}
	k.report(nil)
	k.read = nil
	k.revision.Set(k.revision.Peek() + 1)
	k.keyCursor.Set(keyframeCursor{recID(k.action), k.at(k.point)})
}
func (k *keyEditor) at(i int) float64 { return store.Num(recAt(k.keys, i)["t"], 0) }
func (k *keyEditor) chooseProperty(prop string) {
	if prop == k.name {
		return
	}
	k.change(func() error {
		draft := k.drafts[prop]
		if draft == nil {
			val := currentKeyValue(prop, k.object, k.camera)
			draft = &keyDraft{name: prop, keys: []any{O{"t": 0., "value": val}, O{"t": 1., "value": val}}, point: 1}
			k.drafts[prop] = draft
		}
		k.keyDraft = draft
		if k.trackLabel != nil {
			k.trackLabel.Set(k.propertyLabel(prop))
		}
		return nil
	})
}

func (k *keyEditor) insertKey() error {
	if len(k.keys) >= 512 {
		return errors.New(k.T("kf.limit"))
	}
	i := min(k.point, len(k.keys)-2)
	t := (k.at(i) + k.at(i+1)) / 2
	if !(t > k.at(i) && t < k.at(i+1)) {
		return errors.New(k.T("MOTION_KEY_TIME"))
	}
	data, err := stage.AuthorMotion("splitKey", O{"keys": k.keys, "property": k.name, "t": t, "action": k.action})
	if err != nil {
		return err
	}
	if data["exact"] != true {
		if data["rounded"] == true {
			k.msg.Set(k.T("seqKeyRounded"))
		} else {
			k.msg.Set(k.T("seqKeyApprox"))
		}
	}
	k.keys = store.List(data["keys"])
	k.point = i + 1
	return nil
}

func (k *keyEditor) selectKey(i int, t float64) {
	if i < 0 || i >= len(k.keys) {
		return
	}
	k.change(func() error {
		if t > 0 && i > 0 && i < len(k.keys)-1 {
			if !(t > k.at(i-1) && t < k.at(i+1)) {
				return errors.New(k.T("MOTION_KEY_TIME"))
			}
			k.keys[i] = store.With(recAt(k.keys, i), O{"t": t})
		}
		k.point = i
		return nil
	})
}

func (k *keyEditor) buildKeys() {
	if len(k.keys) < 2 {
		return
	}
	spec := store.Obj(propertyCatalog[k.name])
	var blend *inputValue
	k.pair(func() {
		k.header("kf.property")
		reset := ui.NewSignal(0)
		ui.Dynamic(func() {
			reset.Get()
			k.Select(k.T("kf.property"), k.name, k.choices, func(id string) {
				k.chooseProperty(id)
				if k.name != id {
					reset.Set(reset.Peek() + 1)
				}
			}).Style(s.Width(s.Fill))
		})
	}, func() {
		modes := []desktop.Choice{{ID: "", Label: k.T("kf.exclusive")}, {ID: "replace", Label: k.T("kf.replace")}}
		if spec["add"] == true {
			modes = append(modes, desktop.Choice{ID: "add", Label: k.T("kf.add")})
		}
		blend = k.pick("kf.blend", k.blend, modes)
	})
	row := recAt(k.keys, k.point)
	k.rail()
	first, last := k.point == 0, k.point == len(k.keys)-1
	ui.Row().Style(centeredRow, s.Wrap(true)).Children(func() {
		k.Button("‹", false, first, func() { k.selectKey(k.point-1, 0) }).Label(k.T("kf.prev")).Tooltip(k.T("kf.prev"))
		ui.Text(fmt.Sprintf("%d / %d", k.point+1, len(k.keys))).Style(s.SingleLine(true), s.FontSize(13))
		k.Button("›", false, last, func() { k.selectKey(k.point+1, 0) }).Label(k.T("kf.next")).Tooltip(k.T("kf.next"))
		k.Button(k.T("kf.insert"), false, len(k.keys) >= 512, func() { k.change(k.insertKey) })
		k.Button(k.T("kf.remove"), false, first || last, func() {
			k.change(func() error { k.keys = slices.Delete(k.keys, k.point, k.point+1); return nil })
		})
	})
	var at *inputValue
	value := row["value"]
	var get func() (any, error)
	timeField := func() {
		if first || last {
			key := "kf.start"
			if last {
				key = "kf.end"
			}
			k.header("fx.t")
			k.hint(k.T(key))
		} else {
			at = k.num("fx.t", k.at(k.point))
		}
	}
	switch spec["type"] {
	case "vector", "transform":
		unit := store.Str(spec["unit"])
		k.pair(timeField, func() { k.header("kf.value"); k.hint(unit) })
		values := map[string]*inputValue{}
		names := vals(store.List(spec["components"]))
		for pair := range slices.Chunk(names, 2) {
			create := func(n int) func() {
				return func() {
					name := pair[n]
					label := k.propertyLabel(name)
					if name == "x" || name == "y" {
						label = strings.ToUpper(name)
					}
					values[name] = k.valueField(label, valText(store.Obj(value)[name]))
				}
			}
			k.pair(create(0), create(1))
		}
		get = func() (any, error) {
			o := O{}
			for _, key := range names {
				v, e := k.componentValue(key, values[key], blend.Peek() == "add")
				if e != nil {
					return nil, e
				}
				o[key] = v
			}
			return o, nil
		}
	case "discrete":
		var toggle *ui.Signal[bool]
		k.pair(timeField, func() { toggle = k.flag("visible", value == true) })
		get = func() (any, error) { return toggle.Peek(), nil }
	case "color":
		var col *inputValue
		k.pair(timeField, func() {
			col = k.valueField(k.T("kf.color"), store.Str(value))
			ui.Dynamic(func() {
				v := strings.TrimSpace(col.Get())
				if validKeyColor(v) {
					if len(v) == 4 {
						v = "#" + v[1:2] + v[1:2] + v[2:3] + v[2:3] + v[3:4] + v[3:4]
					}
					ui.Box().Style(s.Height(8), s.Radius(4), s.Background(s.Hex(v[:7])))
				}
			})
		})
		get = func() (any, error) {
			v := strings.TrimSpace(col.Peek())
			if !validKeyColor(v) {
				return nil, errors.New(k.T("kf.badColor"))
			}
			return v, nil
		}
	default:
		var number *inputValue
		k.pair(timeField, func() { number = k.valueField(k.T("kf.value")+"   "+store.Str(spec["unit"]), valText(value)) })
		get = func() (any, error) { return k.componentValue(k.name, number, blend.Peek() == "add") }
	}
	var interval func(O) error
	if !last && spec["type"] != "discrete" {
		interval = k.intervalFields(row)
	}
	k.read = func() error {
		next := store.With(row, O{})
		if at != nil {
			t, err := numberField(at, 0, 1)
			if err != nil || t <= k.at(k.point-1) || t >= k.at(k.point+1) {
				return errors.New(k.T("MOTION_KEY_TIME"))
			}
			next["t"] = t
		}
		val, err := get()
		if err != nil {
			return err
		}
		next["value"] = val
		if interval != nil {
			if err := interval(next); err != nil {
				return err
			}
		}
		k.keys[k.point] = next
		k.blend = blend.Peek()
		return nil
	}
	if store.Obj(k.action["preset"])["kind"] == "path" && k.name == "position" {
		k.hint(k.T("kf.source"))
		k.Button(k.T("kf.restore"), false, k.action["locked"] == true, func() { k.convertKeys(true) })
	}
	k.hint(k.T("kf.hint"))
}
func (k *keyEditor) valueField(label, value string) *inputValue {
	sig := ui.NewSignal(value)
	ui.Text(label).Style(s.FontSize(14), s.FontWeight(s.Bold))
	k.Field(label, sig).Style(s.Width(s.Fill))
	return sig
}
func (k *keyEditor) componentValue(name string, field *inputValue, add bool) (float64, error) {
	spec := store.Obj(propertyCatalog[name])
	lo, hi := store.Num(spec["min"], 0), store.Num(spec["max"], 0)
	if add {
		lo = -hi
	}
	n, e := numberField(field, lo, hi)
	if e != nil {
		return 0, fmt.Errorf("%s · %s … %s", k.propertyLabel(name), numStr(lo), numStr(hi))
	}
	return n, nil
}

func (k *keyEditor) intervalFields(row O) func(O) error {
	options := []desktop.Choice{}
	for _, v := range store.List(motionProp("key", "ease")["enum"]) {
		name := store.Str(v)
		label := k.T("fx." + name)
		if name == "hold" {
			label = k.T("kf.hold")
		}
		options = append(options, desktop.Choice{ID: name, Label: label})
	}
	mode := k.pick("kf.interval", cmp.Or(store.Str(row["ease"]), "linear"), options)
	type param struct {
		mode, key   string
		lo, hi, def float64
		field       *inputValue
	}
	params := []param{{"spring", "stiffness", 1, 2000, 145, nil}, {"spring", "damping", .1, 300, 14, nil}, {"inertia", "inertia", .1, 50, 6, nil}}
	for i, q := range params {
		params[i].field = ui.NewSignal(numStr(store.Num(row[q.key], q.def)))
	}
	coords := [4]*inputValue{}
	initial := store.List(row["bezier"])
	for i, v := range []float64{.33, 0, .67, 1} {
		if len(initial) == 4 {
			v = store.Num(initial[i], v)
		}
		coords[i] = ui.NewSignal(numStr(v))
	}
	ui.Dynamic(func() {
		if mode.Get() != "bezier" {
			for _, q := range params {
				if q.mode == mode.Get() {
					label := k.T("fx." + q.key)
					ui.Row().Style(centeredRow).Children(func() { ui.Text(label).Style(s.FontSize(13)); k.Field(label, q.field).Style(fillRest) })
				}
			}
			return
		}
		k.hint(k.T("kf.tangents"))
		k.tangentGraph(coords)
		for i := 0; i < 4; i += 2 {
			field := func(n int) func() {
				return func() {
					label := []string{"X₁", "Y₁", "X₂", "Y₂"}[n]
					ui.Row().Style(centeredRow).Children(func() { ui.Text(label).Style(s.FontSize(13)); k.Field(label, coords[n]).Style(fillRest) })
				}
			}
			k.pair(field(i), field(i+1))
		}
	})
	return func(out O) error {
		name := mode.Peek()
		if name != "linear" || row["ease"] != nil {
			out["ease"] = name
		}
		for _, q := range params {
			delete(out, q.key)
			if q.mode == name {
				n, err := numberField(q.field, q.lo, q.hi)
				if err != nil {
					return fmt.Errorf("%s · %g … %g", k.T("fx."+q.key), q.lo, q.hi)
				}
				if store.Has(row, q.key) || n != q.def {
					out[q.key] = n
				}
			}
		}
		if name != "bezier" {
			delete(out, "bezier")
			return nil
		}
		points := []any{}
		for i, c := range coords {
			lo, hi := -8., 8.
			if i%2 == 0 {
				lo = 0
				hi = 1
			}
			value, err := numberField(c, lo, hi)
			if err != nil {
				return errors.New(k.T("MOTION_CURVE"))
			}
			points = append(points, value)
		}
		out["bezier"] = points
		return nil
	}
}

// The time strip has a single focus target. Arrow keys visit dense tracks
// without a pixel-precise click. Dragging cannot cross either adjacent key.
func (k *keyEditor) rail() {
	const inset float32 = 12
	var strip ui.Element
	dragging := -1
	var down float32
	ghost := -1.
	palette := k.CanvasTheme()
	ink, accent, muted := s.Hex(palette.Text), s.Hex(palette.Accent), s.Hex(palette.Border)
	strip = ui.Box().Focusable().FocusRing(true).Label(k.T("kf.rail")).Tooltip(k.T("kf.railHint")).Style(s.Height(48), s.NoShrink(true), s.Width(s.Fill), s.Radius(7), s.Cursor(s.CursorPointer)).Draw(func(p *ui.Painter, r ui.Rect) {
		width := max(1, r.W-2*inset)
		x0, y := r.X+inset, r.Y+15
		p.Line(x0, y, x0+width, y, 2, muted)
		for i := 0; i <= 4; i++ {
			x := x0 + width*float32(i)/4
			p.Line(x, y-7, x, y+7, 1, muted)
			k.renderer.Label(p, ui.Rect{X: min(r.X+r.W-38, max(r.X, x-19)), Y: y + 9, W: 38, H: 17}, fmt.Sprintf("%d%%", i*25), 11, 500, ink, "center")
		}
		draw := func(i int, active bool) {
			t := k.at(i)
			if ghost >= 0 && dragging == i {
				t = ghost
			}
			x := x0 + width*float32(t)
			color, half := ink, float32(4)
			if active {
				color = accent
				half = 7
			}
			p.Fill(ui.Rect{X: x - half, Y: y - half, W: 2 * half, H: 2 * half}, color, half)
		}
		selected := k.point
		if dragging >= 0 {
			selected = dragging
		}
		for i := range k.keys {
			if i != selected {
				draw(i, false)
			}
		}
		draw(selected, true)
	}).OnPointer(func(e ui.PointerEvent) {
		width := max(1, strip.Bounds().W-2*inset)
		t := max(0., min(1., float64((e.X-inset)/width)))
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			down = e.X
			strip.Focus()
			dragging = 0
			for i := range k.keys {
				if math.Abs(t-k.at(i)) < math.Abs(t-k.at(dragging)) {
					dragging = i
				}
			}
			strip.Repaint()
		case ui.PointerMove:
			if dragging <= 0 || dragging >= len(k.keys)-1 || math.Abs(float64(e.X-down)) < 3 {
				return
			}
			lo, hi := k.at(dragging-1), k.at(dragging+1)
			if math.Abs(t-math.Round(t*4)/4)*float64(width) < 5 {
				t = math.Round(t*4) / 4
			}
			t = math.Round(t*10000) / 10000
			if t > lo && t < hi {
				ghost = t
				strip.Repaint()
			}
		case ui.PointerCancel:
			dragging = -1
			ghost = -1
			strip.Repaint()
		case ui.PointerRelease:
			if dragging >= 0 {
				i, t := dragging, ghost
				dragging = -1
				ghost = -1
				k.selectKey(i, t)
			}
		}
	}).OnKey(func(e ui.KeyEvent) bool {
		switch e.Key {
		case ui.KeyLeft:
			k.selectKey(max(0, k.point-1), 0)
		case ui.KeyRight:
			k.selectKey(min(len(k.keys)-1, k.point+1), 0)
		default:
			return false
		}
		return true
	})
}

// The handles represent the outgoing and incoming normalized tangents.
// Numeric inputs also allow intentional overshoot beyond the drawing area.
func (k *keyEditor) tangentGraph(coords [4]*inputValue) {
	var canvas ui.Element
	handle := -1
	colors := k.CanvasTheme()
	line, dot := s.Hex(colors.Accent), s.Hex(colors.Border)
	handles := func() [4]float64 {
		values := [4]float64{}
		for i, c := range coords {
			v, _ := numberField(c, -8, 8)
			values[i] = v
		}
		return values
	}
	const pad float32 = 12
	canvas = ui.Box().Label(k.T("kf.curve")).Style(s.Width(s.Fill), s.Height(112), s.NoShrink(true), s.Radius(6), s.Overflow(s.Clip), s.Cursor(s.CursorPointer)).Draw(func(p *ui.Painter, r ui.Rect) {
		v := handles()
		w, h := r.W-2*pad, r.H-2*pad
		at := func(x, y float64) ui.Point {
			return ui.Point{X: r.X + pad + w*float32(x), Y: r.Y + pad + h*(1-float32(y))}
		}
		segment := func(a, b ui.Point) { drawSegment(p, a.X, a.Y, b.X, b.Y, 1.5, dot) }
		p0, p1, p2, p3 := at(0, 0), at(v[0], v[1]), at(v[2], v[3]), at(1, 1)
		segment(p0, p1)
		segment(p3, p2)
		for _, pt := range []ui.Point{p1, p2} {
			p.Fill(ui.Rect{X: pt.X - 6, Y: pt.Y - 6, W: 12, H: 12}, line, 6)
		}
		prev := p0
		for i := 1; i <= 64; i++ {
			t := float64(i) / 64
			f := func(a, b float64) float64 { return 3*t*(1-t)*(1-t)*a + 3*t*t*(1-t)*b + t*t*t }
			pt := at(f(v[0], v[2]), f(v[1], v[3]))
			drawSegment(p, prev.X, prev.Y, pt.X, pt.Y, 2, line)
			prev = pt
		}
	}).OnPointer(func(e ui.PointerEvent) {
		dims := canvas.Bounds()
		w, h := max(1., float64(dims.W-2*pad)), max(1., float64(dims.H-2*pad))
		x, y := float64(e.X-pad)/w, 1-float64(e.Y-pad)/h
		switch e.Kind {
		case ui.PointerPress:
			if e.Button != 0 {
				return
			}
			v := handles()
			score := func(i int) float64 { return math.Hypot((x-v[i])*w, (y-v[i+1])*h) }
			handle = 0
			if score(2) < score(0) {
				handle = 2
			}
		case ui.PointerMove:
			if handle >= 0 {
				coords[handle].Set(numStr(math.Round(max(0., min(1., x))*1000) / 1000))
				coords[handle+1].Set(numStr(math.Round(max(-8., min(8., y))*1000) / 1000))
				canvas.Repaint()
			}
		case ui.PointerRelease, ui.PointerCancel:
			handle = -1
		}
	})
	ui.Dynamic(func() {
		for _, c := range coords {
			c.Get()
		}
		canvas.Repaint()
	})
}

func (m *motionStudio) initialCursor() keyframeCursor {
	if a := actionAt(m.list, m.index); m.panel == "motionList" && a["kind"] == "keyframes" {
		return keyframeCursor{recID(a), 0}
	}
	return keyframeCursor{}
}
