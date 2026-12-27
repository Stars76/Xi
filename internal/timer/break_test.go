package timer

import (
	"slices"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
)

func TestSkipBreak(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	st, eng, events, notes := newTestEnv(t, clk)
	st.SaveTasks("2026-09-09", map[string]*store.DayBucket{"2026-09-09": {Tasks: []store.Task{{ID: "t1", Title: "写方案"}}}})

	// In a plan the next round begins at once.
	eng.Command("applyPlan", CmdPayload{Plan: "deep"})
	eng.StartTask("t1", "2026-09-09", false)
	if s := eng.Command("skipBreak"); s.LastRejection == nil || s.Timer.Phase != "focus" || !s.Timer.Running {
		t.Fatalf("skipped a round of focus: %+v", s)
	}
	clk.advance(45 * time.Minute)
	eng.Tick()
	clk.advance(2 * time.Minute)
	*events, *notes = nil, nil
	s := eng.Command("skipBreak").Timer
	if s.Phase != "focus" || !s.Running || s.LeftSec != 45*60 || s.Plan == nil || s.Plan.Index != 2 || s.Task == nil || s.Task.ID != "t1" {
		t.Fatalf("after the skipped break: %+v", s)
	}
	if h := eng.History(); len(h) != 2 || h[1].Phase != "short" || h[1].PlannedMinutes != 5 || h[1].ActualMinutes != 2 {
		t.Fatalf("history = %+v", h)
	}
	if evs := *events; len(evs) != 1 || evs[0].Type != "plan-advance" || !evs[0].Silent || len(*notes) != 0 {
		t.Fatalf("events %+v and notifications %v for something the user did", evs, *notes)
	}
	if got := eng.Snapshot().Stats; got.Minutes != 45 || got.Rounds != 1 {
		t.Fatalf("stats = %+v", got)
	}

	// The last break of a plan, and one without a plan, leave the clock ready for a round.
	clk.advance(45 * time.Minute)
	eng.Tick()
	for _, name := range []string{"the last break", "a break by itself"} {
		eng.Command("pause")
		s = eng.Command("skipBreak").Timer
		if s.Phase != "focus" || !s.Idle || s.LeftSec != 25*60 || s.Plan != nil {
			t.Fatalf("after skipping %s: %+v", name, s)
		}
		eng.Command("setPhase", CmdPayload{Phase: "short"})
		eng.Command("start")
	}

	// So does a break that ends.
	clk.advance(5 * time.Minute)
	eng.Tick()
	if s = eng.Snapshot().Timer; s.Phase != "focus" || !s.Idle {
		t.Fatalf("after a break: %+v", s)
	}
	if s := eng.Command("skipBreak"); s.LastRejection == nil || s.LastRejection.Command != "skipBreak" {
		t.Fatal("skipped a break without one")
	}
}

func TestExtendBreak(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	st, eng, _, _ := newTestEnv(t, clk)
	more := func() TimerView { return eng.Command("extendBreak", CmdPayload{Sec: 5 * 60}).Timer }

	eng.Command("start")
	if s := more(); s.TotalSec != 25*60 {
		t.Fatalf("a round of focus became longer: %+v", s)
	}
	eng.Command("reset")

	eng.Command("setPhase", CmdPayload{Phase: "short"})
	eng.Command("start")
	clk.advance(3 * time.Minute)
	if s := more(); s.TotalSec != 10*60 || s.LeftSec != 7*60 || !s.Running {
		t.Fatalf("running: %+v", s)
	}
	eng.Command("pause")
	if s := more(); s.TotalSec != 15*60 || s.LeftSec != 12*60 || !s.Paused {
		t.Fatalf("paused: %+v", s)
	}
	eng.Command("start")
	more()
	eng.Flush()

	// A restart knows about the longer break.
	again := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m})
	if s := again.Init().Timer; s.Phase != "short" || s.TotalSec != 20*60 || s.LeftSec != 17*60 {
		t.Fatalf("after a restart: %+v", s)
	}

	clk.advance(17*time.Minute - time.Second)
	eng.Tick()
	if s := eng.Snapshot().Timer; !s.Running || s.LeftSec != 1 {
		t.Fatalf("a second before the end: %+v", s)
	}
	clk.advance(time.Second)
	eng.Tick()
	if h := eng.History(); h[len(h)-1].Phase != "short" || h[len(h)-1].PlannedMinutes != 20 {
		t.Fatalf("history = %+v", h)
	}

	eng.Command("setPhase", CmdPayload{Phase: "long"})
	eng.Command("start")
	for range 60 {
		more()
	}
	if s := eng.Snapshot().Timer; s.TotalSec != 180*60 {
		t.Fatalf("a break can grow to %d minutes", s.TotalSec/60)
	}
}

func TestEditedPlans(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	st, eng, _, _ := newTestEnv(t, clk)
	saved := func() []store.PlanDef {
		var p store.TimerPrefs
		st.GetJSON(store.KeyTimerPrefs, &p)
		return p.Plans
	}
	eng.Command("applyPlan", CmdPayload{Plan: "sprint"})

	mine := PlanPreset{Key: "sprint", Name: "晨间冲刺", Rounds: 2, Focus: 20, Short: 4, Long: 0}
	if !eng.SetPlan(mine) {
		t.Fatal("the plan was refused")
	}
	s := eng.Snapshot()
	if s.Timer.Plan.Name != "晨间冲刺" || s.Timer.Plan.Total != 3 || s.Timer.TotalSec != 20*60 {
		t.Fatalf("the plan on the clock is still %+v", s.Timer.Plan)
	}
	if got := saved(); !slices.Equal(got, []store.PlanDef{mine}) {
		t.Fatalf("saved %+v", got)
	}

	// A plan in progress goes on as it began.
	eng.Command("start")
	eng.SetPlan(PlanPreset{Key: "sprint", Name: "晨间冲刺", Rounds: 6, Focus: 30, Short: 4})
	if s := eng.Snapshot().Timer; s.Plan.Total != 3 || s.TotalSec != 20*60 {
		t.Fatalf("a plan in progress changed to %+v", s.Plan)
	}
	if s := eng.Command("applyPlan", CmdPayload{Plan: "sprint"}).Timer; s.Plan.Total != 11 || s.TotalSec != 30*60 {
		t.Fatalf("chosen again it is %+v", s.Plan)
	}

	// The others are as they come, and a changed default is what is saved.
	again := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m})
	plans := again.Init().Prefs.Plans
	if len(plans) != len(DefaultPlans) || plans[0] != DefaultPlans[0] || plans[2].Rounds != 6 {
		t.Fatalf("after a restart the plans are %+v", plans)
	}
	eng.SetPlan(DefaultPlans[2])
	if got := saved(); len(got) != 0 {
		t.Fatalf("still saved: %+v", got)
	}

	for _, bad := range []PlanPreset{{Key: "sprint", Name: " "}, {Key: "mine", Name: "新的"}} {
		if eng.SetPlan(bad) {
			t.Errorf("took %+v", bad)
		}
	}
	eng.SetPlan(PlanPreset{Key: "deep", Name: "一二三四五六七八九十一二三四", Rounds: 99, Focus: 999, Long: 999})
	if got := eng.Prefs().Plans[1]; got != (PlanPreset{Key: "deep", Name: "一二三四五六七八九十一二", Rounds: 12, Focus: 180, Short: 1, Long: 180}) {
		t.Fatalf("limits: %+v", got)
	}
	// The longest plan survives a restart.
	eng.Command("applyPlan", CmdPayload{Plan: "deep"})
	eng.Command("start")
	eng.Flush()
	if s := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m}).Init().Timer; s.Plan == nil || s.Plan.Total != 24 {
		t.Fatalf("after a restart the plan is %+v", s.Plan)
	}
}

func TestSettingsLeaveAChosenPlanAlone(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	_, eng, _, _ := newTestEnv(t, clk)
	on, sec := true, 30*60
	eng.Command("applyPlan", CmdPayload{Plan: "deep"})
	eng.SetPrefs(PrefsPatch{Sound: &on})
	if s := eng.SetPrefs(PrefsPatch{FocusSec: &sec}).Timer; s.TotalSec != 45*60 || s.Plan == nil {
		t.Fatalf("the first round of the plan became %d minutes", s.TotalSec/60)
	}
	eng.Command("reset")
	eng.Command("setPhase", CmdPayload{Phase: "short"})
	eng.Command("setPhase", CmdPayload{Phase: "focus"})
	if s := eng.SetPrefs(PrefsPatch{FocusSec: &sec}).Timer; s.TotalSec != 30*60 {
		t.Fatalf("a round that has not begun takes %d minutes", s.TotalSec/60)
	}
}

func TestWaitingRoundLetsGoOfAPostponedTask(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	st, eng, _, _ := newTestEnv(t, clk)
	st.SaveTasks("2026-09-09", map[string]*store.DayBucket{"2026-09-09": {Tasks: []store.Task{{ID: "t1", Title: "写方案"}}}})
	eng.StartTask("t1", "2026-09-09", true)
	eng.MoveTask("t1", "2026-09-10")
	if s := eng.Snapshot().Timer; s.Task != nil || s.AwaitPlan {
		t.Fatalf("still waiting for %+v", s.Task)
	}

	// A round in progress goes on. It is a record of today, where its task was.
	eng.StartTask("t1", "2026-09-09", false)
	eng.MoveTask("t1", "2026-09-10")
	clk.advance(25 * time.Minute)
	eng.Tick()
	if h := eng.History(); len(h) != 1 || h[0].TaskID != "t1" || h[0].TaskDay != "2026-09-09" {
		t.Fatalf("history = %+v", h)
	}
}
