package timer

import (
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
)

// A round that the user ends early counts for as long as it went on.
func TestFinishEarly(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	st, eng, events, notes := newTestEnv(t, clk)
	st.SaveTasks("2026-09-09", map[string]*store.DayBucket{"2026-09-09": {Tasks: []store.Task{{ID: "t1", Title: "写方案"}}}})
	eng.StartTask("t1", "2026-09-09", false)
	clk.advance(10*time.Minute + 20*time.Second)
	eng.Command("pause")
	clk.advance(3 * time.Minute)
	*events = nil
	s := eng.Command("finish")
	if v := s.Timer; !v.Idle || v.Phase != "focus" || v.LeftSec != 25*60 || v.Task == nil || v.Task.ID != "t1" {
		t.Fatalf("after the round: %+v", v)
	}
	if s.Stats.Minutes != 10 || s.Stats.Rounds != 1 {
		t.Fatalf("stats = %+v", s.Stats)
	}
	h := eng.History()
	if len(h) != 1 || h[0].Result != "done" || h[0].PlannedMinutes != 10 || h[0].ActualMinutes != 10 || h[0].PausedMinutes != 3 || h[0].TaskID != "t1" {
		t.Fatalf("history = %+v", h)
	}
	if evs := *events; len(evs) != 1 || evs[0].Type != "done" || !evs[0].Early || evs[0].Silent || evs[0].PlannedMinutes != 10 || len(*notes) != 0 {
		t.Fatalf("events %+v and notifications %v for something the user did", evs, *notes)
	}

	// Quietly, for something else to begin.
	eng.Command("start")
	clk.advance(2 * time.Minute)
	*events = nil
	eng.Command("finish", CmdPayload{Quiet: true})
	if evs := *events; len(evs) != 1 || !evs[0].Silent || eng.Snapshot().Stats.Minutes != 12 {
		t.Fatalf("events %+v, %+v", evs, eng.Snapshot().Stats)
	}

	// Under a minute there is nothing to count, and what was begun by mistake leaves no record.
	eng.Command("start")
	clk.advance(50 * time.Second)
	if s := eng.Command("finish"); !s.Timer.Running || s.LastRejection == nil || s.LastRejection.Command != "finish" {
		t.Fatalf("finished a round of 50 seconds: %+v", s)
	}
	eng.Command("reset")
	if n := len(eng.History()); n != 2 || !eng.Snapshot().Timer.Idle {
		t.Fatalf("%d records", n)
	}
	eng.Command("setPhase", CmdPayload{Phase: "short"})
	eng.Command("start")
	clk.advance(2 * time.Minute)
	if s := eng.Command("finish"); !s.Timer.Running || s.LastRejection == nil {
		t.Fatalf("a break ended as a round: %+v", s.Timer)
	}
}

func TestFinishEarlyInPlan(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	_, eng, events, notes := newTestEnv(t, clk)
	eng.Command("applyPlan", CmdPayload{Plan: "deep"})
	eng.Command("start")
	clk.advance(30 * time.Minute)
	*events = nil
	s := eng.Command("finish").Timer
	if s.Phase != "short" || !s.Running || s.Plan == nil || s.Plan.Index != 1 {
		t.Fatalf("the plan does not go on: %+v", s)
	}
	if evs := *events; len(evs) != 1 || evs[0].Type != "plan-advance" || !evs[0].Silent || len(*notes) != 0 {
		t.Fatalf("events %+v and notifications %v", evs, *notes)
	}
	clk.advance(5 * time.Minute)
	eng.Tick()
	clk.advance(20 * time.Minute)
	*events, *notes = nil, nil
	s = eng.Command("finishPlan").Timer
	if !s.Idle || s.Plan != nil || s.Phase != "focus" || s.LeftSec != 25*60 {
		t.Fatalf("the plan goes on: %+v", s)
	}
	if evs := *events; len(evs) != 1 || evs[0].Type != "done" || evs[0].PlanDone != "" || evs[0].Silent || len(*notes) != 0 {
		t.Fatalf("events %+v and notifications %v", evs, *notes)
	}
	if got := eng.Snapshot().Stats; got.Minutes != 50 || got.Rounds != 2 {
		t.Fatalf("stats = %+v", got)
	}
}
