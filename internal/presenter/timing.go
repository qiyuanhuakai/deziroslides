package presenter

import (
	"math"

	"github.com/qiyuanhuakai/deziroslides/internal/store"
)

// Timing is private rehearsal data. Only the opt-in dwell time is written
// to the document. Repeated visits are accumulated so the report can show
// total time and propose the mean dwell per visit.
type Timing struct {
	Slide  string  `json:"slideId"`
	Step   string  `json:"stepId"`
	Visits int     `json:"visits"`
	Total  float64 `json:"elapsedMs"`
	Motion float64 `json:"motionMs"`
}

type pace struct {
	delays  []float64
	enabled bool
	carry   float64
	last    int
	visits  []Timing
}

func (l *Leader) TimingsEnabled() bool { return l.pace.enabled && !l.Rehearsing }
func (l *Leader) Timings() []Timing    { return l.pace.visits }

// BeginTiming is called on first audience sync. Neither application startup
// nor time spent waiting for an offline viewer to press Start is charged.
func (l *Leader) BeginTiming(rehearse bool, now float64) {
	l.published = false
	if l.pace.delays != nil || len(l.Plan.Stops) == 0 {
		return
	}
	p := &l.pace
	p.delays = make([]float64, len(l.Plan.Stops))
	if rehearse {
		p.visits = make([]Timing, len(l.Plan.Stops))
	}
	steps := store.List(l.Plan.Doc["steps"])
	for n, stop := range l.Plan.Stops {
		var ms float64
		if n == 0 {
			ms = store.Num(store.Obj(l.Plan.Doc["meta"])["x-advanceMs"], 0)
		} else if n <= len(steps) {
			ms = store.Num(store.Obj(steps[n-1])["advanceMs"], 0)
		}
		if ms > 0 {
			p.enabled = true
			p.delays[n] = ms
		}
		if rehearse {
			p.visits[n] = Timing{Slide: stop.SlideID, Step: stop.StepID}
		}
	}
	l.Sent = now
	l.Rehearsing = rehearse
	l.Automatic = !rehearse && p.enabled
	p.last = -1
	l.syncTiming()
}

func (l *Leader) syncTiming() {
	p := &l.pace
	if p.last == l.index || l.index < 0 || l.index >= len(p.delays) {
		return
	}
	p.last = l.index
	if l.Rehearsing {
		p.visits[l.index].Visits++
	}
	l.Remaining = p.delays[l.index]
}

func (l *Leader) waiting() bool {
	return l.Automatic && l.Status == "idle" && l.Blackout == "none" && !l.ClipPlaying &&
		(l.Tool == "pointer" || l.Tool == "laser") && len(store.List(l.Explore["stack"])) == 0 &&
		l.index < len(l.pace.delays) && l.pace.delays[l.index] > 0
}
func (l *Leader) chargeTime(dt float64) {
	if l.Status == "ended" {
		return
	}
	if l.Rehearsing && l.index < len(l.pace.visits) {
		v := &l.pace.visits[l.index]
		v.Total += dt
		// Explorations are part of the explanation at the parent stop.
		if l.Status == "playing" && len(store.List(l.Explore["stack"])) == 0 {
			left := l.Duration - l.Position
			if l.Direction == "reverse" {
				left = l.Position
			}
			v.Motion += math.Min(dt, math.Max(0, left))
		}
	}
	l.pace.carry = 0
	if l.waiting() {
		l.pace.carry = math.Min(100, math.Max(0, dt-l.Remaining))
		l.Remaining = math.Max(0, l.Remaining-dt)
	}
}

func (l *Leader) autoAdvance() {
	if !l.waiting() || l.Remaining > 0 {
		return
	}
	// Advance at most once per heartbeat. Never step through the end prompt.
	n := l.index
	if l.journey != nil {
		l.apply(Input{Type: "next"})
	} else {
		l.page(true)
	}
	l.syncTiming()
	if l.Status == "playing" {
		l.Position = math.Min(l.Duration, l.pace.carry)
	}
	l.pace.carry = 0
	if n == l.index && l.Status != "ended" {
		l.Automatic = false
	}
}
