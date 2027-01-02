package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/presenter"
	"github.com/qiyuanhuakai/deziroslides/internal/reactive"
	"github.com/qiyuanhuakai/deziroslides/internal/stage"
	"github.com/qiyuanhuakai/deziroslides/internal/store"
	"github.com/qiyuanhuakai/deziroslides/internal/testbook"
	desktop "github.com/qiyuanhuakai/deziroslides/internal/ui"
	"testing"
	"time"
)

func liveTestSurface(t *testing.T, allow bool) (*audienceSurface, *ui.Tester, func() func()) {
	t.Helper()
	t.Setenv("DZS_DISABLE_PLAYBACK_LUA", "")
	t.Setenv("DZS_DISABLE_LUA", "")
	db, err := store.New(testbook.Threshold(true), "")
	if err != nil {
		t.Fatal(err)
	}
	r := db.Read()
	p, err := r.InteractivePlayback(allow)
	if err != nil {
		t.Fatal(err)
	}
	stage.PreparePlayback(p)
	r.Plan, err = r.Playback(true)
	if err != nil {
		t.Fatal(err)
	}
	h := &host{doc: db, prefs: desktop.Prefs{Material: "flat", Language: "zh"}}
	sh := &show{host: h, public: p, leader: presenter.New(r, 0, false), start: time.Now(), stop: make(chan struct{}), tick: make(chan struct{}, 1), writableBook: true}
	h.show = sh
	a, err := newAudience(sh, h.prefs)
	if err != nil {
		t.Fatal(err)
	}
	sh.surface = a
	if a.live == nil {
		t.Fatal("no reactive host")
	}
	mailbox := make(chan func(), 16)
	a.live.post = func(f func()) { mailbox <- f }
	sh.emit()
	first := a.evaluate(takeSample(t, a))
	first.release()
	if first.err != nil {
		t.Fatal(first.err)
	}
	a.current = first.frame
	a.updatePrivate()
	w := ui.NewTester(a.view, 1280, 720)
	t.Cleanup(func() {
		a.live.close()
		if a.live.pool != nil {
			a.live.pool.Wait()
		}
		w.Close()
		a.renderer.Release()
	})
	w.SetLocale(a.prefs.Locale())
	w.Frame()
	return a, w, func() func() {
		t.Helper()
		select {
		case f := <-mailbox:
			return f
		case <-time.After(10 * time.Second):
			t.Fatal("worker did not return")
		}
		return nil
	}
}
func clickLive(t *testing.T, a *audienceSurface, w *ui.Tester, label string) {
	t.Helper()
	if err := w.Click(a.prefs.T(label)); err != nil {
		t.Fatalf("%s: %s, %v", label, err, w.Texts())
	}
	w.Frame()
}
func checkLiveFrame(t *testing.T, a *audienceSurface, total string, alpha float32) {
	t.Helper()
	j := takeSample(t, a)
	if total != "2" && (j.key.controls == 0 || j.options["reactionLayer"] == nil) {
		t.Fatal("missing revision or shared layer")
	}
	v := a.evaluate(j)
	defer v.release()
	if v.err != nil {
		t.Fatal(v.err)
	}
	a.current = v.frame
	seen := 0
	for _, n := range v.frame.Nodes {
		switch n.ID {
		case "plot/b":
			if n.Alpha != alpha {
				t.Errorf("opacity %.2f want %.2f", n.Alpha, alpha)
			}
			seen++
		case "plot/total":
			if n.Text != total {
				t.Errorf("count %q want %q", n.Text, total)
			}
			seen++
		}
	}
	if seen != 2 {
		for _, n := range v.frame.Nodes {
			t.Log(n.ID, n.Source, n.Alpha, n.Text)
		}
		t.Fatalf("only %d members in the stage frame", seen)
	}
}
func TestNativeInteractivePublicSession(t *testing.T) {
	a, w, next := liveTestSurface(t, true)
	x := a.live
	if len(x.data.Controls) != 1 || x.pool != nil || x.data.Controls[0].Enabled {
		t.Fatalf("unsafe initial view: %+v", x.data)
	}
	clickLive(t, a, w, "playInteractive")
	saveNativeUI(t, w, "s6-consent")
	clickLive(t, a, w, "playEnable")
	saveNativeUI(t, w, "s6-native")
	key := x.data.Controls[0].Key
	if !x.current(key).Enabled || x.pool != nil {
		t.Fatal("explicit input required")
	}
	set := func(v float64) {
		a.liveCommand(reactive.Command{Action: "event", Key: key, Event: &reaction.Event{Name: "threshold.changed", Value: v}}, false)
	}
	w.Drag(ui.Point{X: 1094, Y: 153}, ui.Point{X: 1124, Y: 153})
	w.Frame()
	if v := x.current(key); v.Pending == nil || v.Readout["summary.count"] != 2. || v.Inputs[0].ValueNow != 5. {
		t.Fatal(v)
	}
	next()()
	w.Frame()
	if v := x.current(key); v.Pending != nil || v.Readout["summary.count"] != 1. || store.Num(v.Inputs[0].ValueNow, 0) <= 5. || store.Num(v.Inputs[0].ValueNow, 0) > 8. {
		t.Fatal(v)
	}
	checkLiveFrame(t, a, "1", .2)
	clickLive(t, a, w, "undo")
	checkLiveFrame(t, a, "2", 1)
	set(7)
	next()()
	w.Frame()
	checkLiveFrame(t, a, "1", .2)
	clickLive(t, a, w, "playReset")
	checkLiveFrame(t, a, "2", 1)
	set(0)
	next()()
	checkLiveFrame(t, a, "3", 1)
	set(6)
	delayed := next()
	a.jump(len(a.show.public.Steps), false)
	if x.visible.Peek() || len(x.data.Controls) != 0 || x.core.Layer() != nil {
		t.Fatal("controls survived page exit")
	}
	delayed()
	if len(x.data.Controls) != 0 || x.core.Layer() != nil {
		t.Fatal("late answer crossed page boundary")
	}
	a.jump(0, false)
	w.Frame()
	if !x.opened.Peek() {
		clickLive(t, a, w, "playInteractive")
	}
	pool := x.pool
	clickLive(t, a, w, "playRevoke")
	if x.current(key).Enabled || x.pool != nil || x.core.Layer() != nil {
		t.Fatalf("%+v", x.data)
	}
	pool.Wait()
	if !a.key(ui.KeyEvent{Key: ui.KeyEscape}) || x.opened.Peek() {
		t.Fatal("Esc should close the panel first")
	}
}
func TestNativeInteractiveDisabled(t *testing.T) {
	a, w, _ := liveTestSurface(t, false)
	clickLive(t, a, w, "playSaved")
	if _, ok := w.Find(a.prefs.T("playEnable")); ok || len(a.live.data.Controls) != 0 || a.live.unavailable == "" || a.live.pool != nil {
		t.Fatal("disabled control was executable")
	}
}
