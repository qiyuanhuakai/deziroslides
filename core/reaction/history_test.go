package reaction_test

import (
	"reflect"
	"testing"

	"github.com/qiyuanhuakai/deziroslides/core/contract"
	"github.com/qiyuanhuakai/deziroslides/core/reaction"
	"github.com/qiyuanhuakai/deziroslides/internal/testfixture"
)

func TestSnapshotOwnershipAndUndo(t *testing.T) {
	d := testfixture.Threshold()
	s, err := reaction.New("p", "s", d)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if err = s.Allow(true); err != nil {
		t.Fatal(err)
	}
	const key = "threshold.changed"
	const column = "points.opacity"
	next := func(x, ms float64) *reaction.Job {
		t.Helper()
		j, e := s.Submit(reaction.Event{Name: key, Value: x}, 0, ms)
		if e != nil || j == nil {
			t.Fatal(j, e)
		}
		return j
	}
	first := next(3, 100)
	first.Definition.Initial.Patch[column].([]any)[1] = 0.
	first.Definition.Input["values"].([]any)[1] = 0.
	*first.Definition.InputSchema.Properties["values"].Items.Maximum = 0
	*first.Definition.Events[key].Value.Minimum = 1
	first.Definition.Outputs[column].Members[1] = "foreign"
	first.State["threshold"] = 99.
	pending := s.Snapshot()
	pending.Current.Values[key] = 99.
	pending.Pending.Value = 99.
	if st := s.Snapshot(); st.Pending.Value != 3. || st.Current.Values[key] != 5. || !st.CanUndo {
		t.Fatal(st)
	}
	if e := s.Undo(); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Finish(reaction.Answer{Ticket: first.Ticket, Result: &d.Initial}); contract.Code(e) != "stale_result" {
		t.Fatal(e)
	}
	j := next(6, 200)
	if !reflect.DeepEqual(j.Definition, d) || !reflect.DeepEqual(j.State, d.Initial.State) {
		t.Fatal("mutable job escaped")
	}
	reply := j.Definition.Initial
	reply.State["threshold"] = 6.
	reply.Patch["summary.count"] = 1.
	if _, e := s.Finish(reaction.Answer{Ticket: j.Ticket, Result: &reply}); e != nil {
		t.Fatal(e)
	}
	reply.State["threshold"] = 0.
	reply.Patch["summary.count"] = 8.
	j = next(0, 400)
	if j.State["threshold"] != 6. {
		t.Fatal(j.State)
	}
	if _, e := s.Finish(reaction.Answer{Ticket: j.Ticket, Result: &d.Initial}); e != nil {
		t.Fatal(e)
	}
	log := s.Log()
	if len(log) != 3 {
		t.Fatal(log)
	}
	for i := range log {
		log[i].Result.State["threshold"] = 9.
	}
	if err = s.Visit(1, -1); err != nil || s.Snapshot().CanUndo || s.Undo() == nil {
		t.Fatal("undid an earlier step")
	}
	if err = s.Visit(0, -1); err != nil || s.Undo() != nil {
		t.Fatal("undo")
	}
	if got := s.Snapshot().Current; got.Result.State["threshold"] != 6. || got.Result.Patch["summary.count"] != 1. {
		t.Fatal(got)
	}
	if e := s.Undo(); e != nil || s.Snapshot().CanUndo || len(s.Log()) != 1 || !reflect.DeepEqual(s.Snapshot().Current.Result, d.Initial) {
		t.Fatal(e)
	}
}

func TestRetryIsTheFailedInput(t *testing.T) {
	d := testfixture.Threshold()
	const key = "threshold.changed"
	tr := d.Events[key]
	tr.Kind = "increment"
	tr.Latest = false
	d.Events[key] = tr
	s, e := reaction.New("p", "s", d)
	if e != nil {
		t.Fatal(e)
	}
	defer s.Close()
	_ = s.Allow(true)
	j, e := s.Submit(reaction.Event{Name: key, Value: 2.}, 1, 0)
	if e != nil || j == nil {
		t.Fatal(e)
	}
	if q, e := s.Submit(reaction.Event{Name: key, Value: 3.}, 1, 1); e != nil || q != nil {
		t.Fatal(e)
	}
	if _, e := s.Finish(reaction.Answer{Ticket: j.Ticket, Failure: "stale_result"}); contract.Code(e) != "execution_failed" {
		t.Fatal(e)
	}
	failed := s.Snapshot()
	if failed.Queued != 0 || failed.Failed == nil || failed.Failed.Value != 2. || failed.CanUndo {
		t.Fatal(failed)
	}
	failed.Failed.Value = 44.
	if s.Snapshot().Failed.Value != 2. {
		t.Fatal("shared failure")
	}
	_ = s.Visit(0, 0)
	if s.Snapshot().Failed != nil {
		t.Fatal("other step must not retry input")
	}
}
