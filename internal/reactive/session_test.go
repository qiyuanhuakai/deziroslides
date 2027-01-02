package reactive

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/testfixture"
	"github.com/qiyuanhuakai/deziroslides/luahost"
	"github.com/qiyuanhuakai/deziroslides/luaplay"
)

func program(t *testing.T) Program {
	t.Helper()
	p, err := Publish(testfixture.Threshold(), "Sample terms at https://example.org/license")
	if err != nil {
		t.Fatal(err)
	}
	return p
}
func TestDisclosure(t *testing.T) {
	p := program(t)
	c := Catalog{"demo": {p}}
	data, err := c.Public()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := Parse(data); err != nil {
		t.Fatal(err)
	}
	p.Notice = "changed"
	if contract.Code(p.Verify()) != "source_changed" {
		t.Fatal("consent followed a change")
	}
	h := p.Handler
	h.Public = false
	if _, e := Publish(h, "ok"); e == nil {
		t.Fatal("non-public code")
	}
	for _, s := range []string{"C:\\private\\preview", "/Users/user/file", "api_key=private_example", "/home/user/", "file:///data.json", "-----BEGIN PRIV" + "ATE KEY-----"} {
		h := p.Handler
		h.Source = "-- " + s + "\n" + h.Source
		h.SHA256 = contract.Digest([]byte(h.Source))
		if _, e := Publish(h, "ok"); contract.Code(e) != "private_content" {
			t.Errorf("%s: %v", s, e)
		}
	}
	h = p.Handler
	h.Input["secret"] = 1.
	h.InputSchema.Properties["secret"] = contract.Range(0, 10)
	if _, e := Publish(h, "ok"); contract.Code(e) != "private_content" {
		t.Fatal(e)
	}
	if _, e := New("test", Catalog{"demo": {program(t), program(t)}}); contract.Code(e) != "conflict" {
		t.Fatal(e)
	}
}

func send(s *Session, key string, n float64) Response {
	return s.Handle(Command{Action: "event", Key: key, Event: &reaction.Event{Name: "threshold.changed", Value: n}}, 15)
}
func answer(t *testing.T, s *Session, key string, j *reaction.Job) Response {
	t.Helper()
	if j == nil {
		t.Fatal("missing job")
	}
	a, _ := luaplay.Run(t.Context(), *j, luahost.Run)
	if a.Failure != "" {
		t.Fatal(a.Failure)
	}
	return s.Handle(Command{Action: "finish", Key: key, Answer: &a}, 0)
}
func TestPublishedStateAndNavigation(t *testing.T) {
	c := Catalog{"demo": {program(t)}, "other": {program(t)}}
	s, err := New("session", c)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	c["demo"][0].Handler.Input["values"].([]any)[2] = 0.
	visit := func(scene string, step int) Response { return s.Visit([]Position{{scene, step, -1}}) }
	at := visit("demo", 0)
	key := at.Controls[0].Key
	ctrl := func(name string) Response { return s.Handle(Command{Action: name, Key: key}, 0) }
	if r := send(s, key, 6); r.Problem != "execution_disabled" || r.Job != nil {
		t.Fatal(r)
	}
	if r := ctrl("enable"); r.Changed || !r.Controls[0].Enabled || r.Job != nil {
		t.Fatal(r)
	}
	if r := send(s, key, 11); r.Problem != "invalid_input" || r.Job != nil {
		t.Fatal(r)
	}
	first := send(s, key, 3)
	if first.Job == nil || first.Controls[0].Readout["summary.count"] != 2. || first.Controls[0].Pending.Value != 3. || s.Layer() != nil {
		t.Fatal(first)
	}
	latest := send(s, key, 6)
	if latest.Job == nil || !slices.Equal(latest.Cancel, []string{key}) {
		t.Fatal(latest)
	}
	if r := answer(t, s, key, first.Job); r.Problem != "stale_result" || r.Changed || s.Layer() != nil {
		t.Fatal(r)
	}
	r := answer(t, s, key, latest.Job)
	if !r.Changed || r.Controls[0].Readout["summary.count"] != 1. || r.Controls[0].Inputs[0].ValueNow != 6. {
		t.Fatal(r)
	}
	b, _ := json.Marshal(r.View)
	if strings.Contains(string(b), "source") || strings.Contains(string(b), "function") || strings.Contains(string(b), "values") {
		t.Fatal("non-public view")
	}
	elems := map[string]Object{"plot/total": {"type": "text", "content": "2"}, "plot/a": {}, "plot/b": {}, "plot/c": {}, "total": {"content": "unrelated"}}
	result := s.Layer().Apply("demo", elems)
	if result["plot/total"]["content"] != "1" || result["plot/b"]["opacity"] != .2 || result["plot/c"]["opacity"] != 1. || elems["plot/total"]["content"] != "2" || result["total"]["content"] != "unrelated" {
		t.Fatal(result)
	}
	if s.Sample([]Position{{"demo", 0, 14}}) != nil || s.Sample([]Position{{"demo", 0, 15}}) == nil {
		t.Fatal("future leakage")
	}
	if r := answer(t, s, key, latest.Job); r.Problem != "stale_result" || r.Changed {
		t.Fatal("duplicate")
	}
	visit("demo", 1)
	answer(t, s, key, send(s, key, 9).Job)
	if r := visit("demo", 0); r.Controls[0].Inputs[0].ValueNow != 6. {
		t.Fatal(r)
	}
	answer(t, s, key, send(s, key, 0).Job)
	if r := visit("demo", 1); r.Controls[0].Readout["summary.count"] != 3. {
		t.Fatal("abandoned future", r)
	}
	late := send(s, key, 9)
	r = visit("other", 1)
	if r.Controls[0].Enabled || r.Controls[0].Key == key || s.Layer() != nil || !slices.Equal(r.Cancel, []string{key}) {
		t.Fatal(r)
	}
	visit("demo", 1)
	if r := answer(t, s, key, late.Job); r.Problem != "stale_result" || r.Controls[0].Readout["summary.count"] != 3. {
		t.Fatal(r)
	}
	if r := ctrl("reset"); !r.Changed || s.Layer() != nil || r.Controls[0].Readout["summary.count"] != 2. {
		t.Fatal(r)
	}
	for range 3 {
		j := send(s, key, 6).Job
		a := reaction.Answer{Ticket: j.Ticket, Failure: "timeout"}
		if r := s.Handle(Command{Action: "finish", Key: key, Answer: &a}, 0); r.Problem != "timeout" || s.Layer() != nil {
			t.Fatal(r)
		}
		visit("demo", 1)
	}
	if r := send(s, key, 7); !r.Controls[0].Blocked || r.Job != nil {
		t.Fatal("failure limit", r)
	}
	ctrl("reset")
	late = send(s, key, 9)
	if r := ctrl("revoke"); r.Controls[0].Enabled || len(r.Cancel) != 1 {
		t.Fatal(r)
	}
	if r := answer(t, s, key, late.Job); r.Problem != "stale_result" {
		t.Fatal(r)
	}
	s.Close()
	if r := ctrl("status"); r.Problem != "closed" {
		t.Fatal(r)
	}
}
func TestIndependentPending(t *testing.T) {
	p := program(t)
	h := testfixture.Threshold()
	h.Instance = "second"
	q, err := Publish(h, p.Notice)
	if err != nil {
		t.Fatal(err)
	}
	s, err := New("session", Catalog{"demo": {p, q}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	init := s.Visit([]Position{{"demo", 0, 0}})
	a, b := init.Controls[0].Key, init.Controls[1].Key
	for _, key := range []string{a, b} {
		s.Handle(Command{Action: "enable", Key: key}, 0)
	}
	x, y := send(s, a, 6), send(s, b, 8.7)
	if r := answer(t, s, b, x.Job); r.Problem != "stale_result" {
		t.Fatal(r)
	}
	answer(t, s, b, y.Job)
	v := answer(t, s, a, x.Job)
	if v.Controls[0].Readout["summary.count"] != 1. || v.Controls[1].Readout["summary.count"] != 0. {
		t.Fatal(v)
	}
}

func TestReadOnlyProjection(t *testing.T) {
	s, err := New("sample", Catalog{"demo": {program(t)}})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	k := s.Visit([]Position{{"demo", 0, 0}}).Controls[0].Key
	s.Handle(Command{Action: "enable", Key: k}, 0)
	answer(t, s, k, send(s, k, 6).Job)
	watch, err := Watch(s.Columns())
	if err != nil {
		t.Fatal(err)
	}
	a := s.Published()
	b, _ := json.Marshal([]any{a, s.Columns()})
	if strings.Contains(string(b), "source") || strings.Contains(string(b), "function") || strings.Contains(string(b), "state") || strings.Contains(string(b), "values") {
		t.Fatal("private projection")
	}
	layer, err := watch.Receive(a)
	if err != nil {
		t.Fatal(err)
	}
	if layer.Apply("demo", map[string]Object{"plot/total": {}})["plot/total"]["content"] != "1" {
		t.Fatal("no value")
	}
	if _, err := watch.Receive(a); contract.Code(err) != "stale_result" {
		t.Fatal(err)
	}
	a.Sequence++
	a.Rows[0].Patch["summary.count"] = "<unknown>"
	if _, err := watch.Receive(a); contract.Code(err) != "invalid_output" {
		t.Fatal(err)
	}
	s.Handle(Command{Action: "reset", Key: k}, 0)
	if l, err := watch.Receive(s.Published()); err != nil || l != nil {
		t.Fatal("reset", err)
	}
}

func TestRevokeAcrossPages(t *testing.T) {
	s, e := New("show", Catalog{"left": {program(t)}, "right": {program(t)}})
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	goTo := func(scene string) Response { return s.Visit([]Position{{Scene: scene, MS: -1}}) }
	enable := func(v Response) Response { return s.Handle(Command{Action: "enable", Key: v.Controls[0].Key}, 0) }
	first := enable(goTo("left"))
	if first.CanRevokeAll || !first.Controls[0].Enabled {
		t.Fatal(first)
	}
	second := goTo("right")
	if !second.CanRevokeAll || second.Controls[0].Enabled {
		t.Fatal("hidden grant")
	}
	v := enable(second)
	if !v.CanRevokeAll || !v.Controls[0].Enabled {
		t.Fatal(v)
	}
	pending := s.Handle(Command{Action: "event", Key: v.Controls[0].Key, Event: &reaction.Event{Name: "threshold.changed", Value: 6.}}, 0)
	if pending.Job == nil {
		t.Fatal(pending)
	}
	r := s.Handle(Command{Action: "revoke"}, 1)
	if len(r.Cancel) != 1 || r.CanRevokeAll || r.Controls[0].Enabled || goTo("left").Controls[0].Enabled || goTo("right").Controls[0].Enabled {
		t.Fatal("cross-page revoke failed")
	}
}
