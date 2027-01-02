package engine

import (
	"slices"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
)

var controlSerial atomic.Uint64

// Controls is shared by all three hosts. It resolves only the active
// public scene(s). The host decides whether and how to execute a Job.
type Controls struct {
	mu        sync.Mutex
	plan      *Plan
	session   *reactive.Session
	disabled  Object
	positions []reactive.Position
	closed    bool
}

func NewControls(p *Plan) *Controls {
	meta := Meta(p)
	disabled := obj(meta[reactive.Disabled])
	if meta[reactive.Manifest] == nil && len(disabled) == 0 {
		return nil
	}
	c := &Controls{plan: p, disabled: disabled}
	key := "play" + strconv.FormatUint(controlSerial.Add(1), 36)
	catalog, err := reactive.Parse(meta[reactive.Manifest])
	if err == nil {
		c.session, err = reactive.New(key, catalog)
	}
	if err != nil {
		c.disabled = Object{"*": contract.Code(err)}
	}
	return c
}

func (c *Controls) Close() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.closed = true
	c.session.Close()
	c.positions, c.plan, c.disabled = nil, nil, nil
}

func (c *Controls) Layer() *reactive.Layer {
	if c == nil {
		return nil
	}
	return c.session.Layer()
}

// positions follows the same stage mapping as render.get, including the
// active panels of a focused or paired presentation.
func (c *Controls) locations(i int, ms float64, x Object, seek bool) []reactive.Position {
	p := c.plan
	loc := obj(x["local"])
	if loc == nil {
		loc = obj(InitExplore(p, i)["local"])
	}
	sid := str(loc["sceneId"])
	_, step := Address(p, i)
	step = int(num(loc["step"], float64(step)))
	scene := Scene(p, sid)
	if truth(loc["followMs"]) {
		if q, err := AtStageTime(p, scene, loc, ms); err == nil {
			loc = q
		}
	}
	at := func(s string, i int, t float64) reactive.Position {
		if !seek {
			t = -1
		}
		return reactive.Position{Scene: s, Step: i, MS: t}
	}
	out := []reactive.Position{at(sid, step, ms)}
	columns := obj(loc["columns"])
	for _, key := range list(loc["active"]) {
		col := obj(columns[str(key)])
		if col != nil && col["missing"] != true {
			out = append(out, at(str(col["sceneId"]), int(num(col["step"], 0)), num(col["ms"], ms)))
		}
	}
	return out
}

func (c *Controls) Sample(i int, ms float64, x Object) *reactive.Layer {
	if c == nil {
		return nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return nil
	}
	return c.session.Sample(c.locations(i, ms, x, true))
}

// Command is used on navigation and explicit input only. Never called by
// a normal frame, and never invokes the worker while holding a lock.
func (c *Controls) Command(i int, ms float64, x Object, cmd reactive.Command) reactive.Response {
	if c == nil {
		return reactive.Response{Problem: "execution_disabled"}
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return reactive.Response{Problem: "closed"}
	}
	if i < 0 || i > len(c.plan.Steps) || ms < 0 || !contract.Finite(ms) {
		return reactive.Response{Problem: "invalid_position"}
	}
	pos := c.locations(i, ms, x, false)
	var r reactive.Response
	nav := cmd.Action == "seek" || cmd.Action == "visit" || !slices.Equal(pos, c.positions)
	if nav {
		c.positions = pos
		if cmd.Action == "seek" {
			pos = c.locations(i, ms, x, true)
		}
		r = c.session.Visit(pos)
	}
	if c.session != nil && (!nav || cmd.Action != "" && cmd.Action != "status" && cmd.Action != "visit" && cmd.Action != "seek") {
		a := c.session.Handle(cmd, ms)
		a.Cancel = append(r.Cancel, a.Cancel...)
		a.Changed = a.Changed || r.Changed
		r = a
	}
	r.Unavailable = str(c.disabled["*"])
	for _, v := range pos {
		if why := str(c.disabled[v.Scene]); why != "" {
			r.Unavailable = why
			break
		}
	}
	return r
}

func (c *Controls) Columns() []reactive.Columns {
	if c == nil {
		return nil
	}
	return c.session.Columns()
}
func (c *Controls) Published() reactive.Published {
	if c == nil {
		return reactive.Published{}
	}
	return c.session.Published()
}
