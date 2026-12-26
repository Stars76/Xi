package timer

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

const testDay = "2026-09-09"

// taskEnv is newTestEnv at nine in the morning with the tasks t1 写方案 and t2 改稿子 on the list.
func taskEnv(t *testing.T) (*fakeClock, *store.Store, *Engine, *[]Event, *[][2]string) {
	t.Helper()
	clk := newFakeClock(time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local))
	st, eng, events, notes := newTestEnv(t, clk)
	setTasks(st, store.Task{ID: "t1", Title: "写方案"}, store.Task{ID: "t2", Title: "改稿子"})
	return clk, st, eng, events, notes
}

func setTasks(st *store.Store, tasks ...store.Task) {
	st.SaveTasks(testDay, map[string]*store.DayBucket{testDay: {Tasks: tasks}})
}

func boundTo(e *Engine) string {
	if ref := e.Snapshot().Timer.Task; ref != nil {
		return ref.Title
	}
	return ""
}

// TestClockKeepsItsTask: until the user chooses another task or has done this one, the next round is for it.
func TestClockKeepsItsTask(t *testing.T) {
	clk, st, eng, _, _ := taskEnv(t)
	finish := func() {
		clk.advance(time.Duration(eng.Snapshot().Timer.LeftSec) * time.Second)
		eng.Tick()
	}
	again := func(phase string) { // what the button of the card at the end of a round does
		eng.Command("setPhase", CmdPayload{Phase: phase})
		eng.Command("start")
	}
	eng.StartTask("t1", testDay, false)
	finish()
	again("focus")
	finish()
	again("short")
	finish()
	again("focus")
	clk.advance(5 * time.Minute)
	eng.Command("reset")
	eng.Command("start")
	finish()
	for i, h := range eng.History() {
		if h.TaskID != "t1" {
			t.Errorf("round %d is for %q", i+1, h.TaskTitle)
		}
	}

	// It goes by the name it has when the round ends.
	eng.Command("start")
	setTasks(st, store.Task{ID: "t1", Title: "写方案（终稿）"}, store.Task{ID: "t2", Title: "改稿子"})
	if got := boundTo(eng); got != "写方案（终稿）" {
		t.Errorf("the clock shows %q", got)
	}
	finish()
	if h := eng.History(); h[len(h)-1].TaskTitle != "写方案（终稿）" {
		t.Errorf("recorded as %q", h[len(h)-1].TaskTitle)
	}

	// Finished, deleted or chosen no more it is off the clock.
	setTasks(st, store.Task{ID: "t1", Title: "写方案", Done: true}, store.Task{ID: "t2", Title: "改稿子"})
	if got := boundTo(eng); got != "" {
		t.Errorf("a finished task is still on the clock: %q", got)
	}
	eng.Command("start")
	finish()
	if h := eng.History(); h[len(h)-1].TaskID != "" {
		t.Errorf("a round for a finished task: %+v", h[len(h)-1])
	}
	eng.StartTask("t2", testDay, false)
	setTasks(st)
	if got := boundTo(eng); got != "改稿子" { // the round goes on, and has a name to be recorded by
		t.Errorf("the round lost its task: %q", got)
	}
	finish()
	if got := boundTo(eng); got != "" {
		t.Errorf("a deleted task is still on the clock: %q", got)
	}
}

func TestTaskOfAPlanSurvivesARestart(t *testing.T) {
	clk, st, eng, _, _ := taskEnv(t)
	eng.Command("applyPlan", CmdPayload{Plan: "classic"})
	eng.StartTask("t1", testDay, false)
	clk.advance(25 * time.Minute)
	eng.Tick()
	clk.advance(time.Minute) // in the break
	next := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m})
	next.Init()
	for range 2 { // the break, then the next round
		clk.advance(time.Duration(next.Snapshot().Timer.LeftSec) * time.Second)
		next.Tick()
	}
	h := next.History()
	if last := h[len(h)-1]; len(h) != 3 || last.Phase != "focus" || last.TaskID != "t1" {
		t.Errorf("records after the restart: %+v", h)
	}
}

func TestStartTaskDuringARound(t *testing.T) {
	clk, _, eng, _, _ := taskEnv(t)

	// A round that was started without a task gets it, and neither stops nor begins anew.
	eng.Command("start")
	clk.advance(10 * time.Minute)
	eng.Tick()
	if r := eng.StartTask("t1", testDay, false); !r.OK || boundTo(eng) != "写方案" || r.Snapshot.Timer.LeftSec != 15*60 || !r.Snapshot.Timer.Running {
		t.Fatalf("binding a round in progress: ok %v (%s), %+v", r.OK, r.Error, r.Snapshot.Timer)
	}
	// One for another task has to be given up first.
	if r := eng.StartTask("t2", testDay, false); r.OK || r.Code != "timer-busy" || boundTo(eng) != "写方案" {
		t.Fatalf("took over a round: %+v", r)
	}
	eng.Command("pause")
	if r := eng.StartTask("t1", testDay, false); !r.OK || !r.Snapshot.Timer.Running {
		t.Fatalf("a paused round goes on: %+v", r)
	}
	clk.advance(15 * time.Minute)
	eng.Tick()
	if h := eng.History(); len(h) != 1 || h[0].TaskID != "t1" || h[0].ActualMinutes != 25 {
		t.Fatalf("records: %+v", h)
	}

	// A break is over when the user starts on a task.
	eng.Command("setPhase", CmdPayload{Phase: "short"})
	eng.Command("start")
	clk.advance(2 * time.Minute)
	if r := eng.StartTask("t2", testDay, false); !r.OK || r.Snapshot.Timer.Phase != "focus" || !r.Snapshot.Timer.Running || boundTo(eng) != "改稿子" {
		t.Fatalf("a task during a break: %+v", r)
	}
	if h := eng.History(); len(h) != 2 || h[1].Result != "done" || h[1].ActualMinutes != 2 {
		t.Fatalf("the break was recorded as %+v", h)
	}
	// In a plan, that goes on with its next round for this task.
	eng.Command("applyPlan", CmdPayload{Plan: "classic"})
	eng.Command("start")
	clk.advance(25 * time.Minute)
	eng.Tick()
	r := eng.StartTask("t1", testDay, false)
	if s := r.Snapshot.Timer; !r.OK || s.Plan == nil || s.Plan.Index != 2 || s.Phase != "focus" || !s.Running || boundTo(eng) != "写方案" {
		t.Fatalf("a task during the break of a plan: %+v", r)
	}
}

func TestResetOfABreak(t *testing.T) {
	clk, _, eng, _, _ := taskEnv(t)
	eng.Command("applyPlan", CmdPayload{Plan: "deep"})
	eng.StartTask("t1", testDay, false)
	clk.advance(45 * time.Minute)
	eng.Tick()
	clk.advance(time.Minute)
	if s := eng.Command("reset").Timer; !s.Idle || s.Phase != "focus" || s.TotalSec != 25*60 || s.Plan != nil || s.Task == nil {
		t.Errorf("after the reset: %+v", s)
	}
	eng.Command("setPhase", CmdPayload{Phase: "long"})
	if s := eng.Command("reset").Timer; s.Phase != "long" {
		t.Errorf("a break that has not begun has nothing to reset: %+v", s)
	}
}

// TestPauseAtTheVeryEnd: between the last tick and the end of a round there is no time left to pause.
func TestPauseAtTheVeryEnd(t *testing.T) {
	for _, cmd := range []string{"pause", "toggle", "reset"} {
		clk, _, eng, _, _ := taskEnv(t)
		eng.Command("start")
		clk.advance(25*time.Minute - 100*time.Millisecond)
		eng.Tick()
		clk.advance(110 * time.Millisecond)
		s := eng.Command(cmd)
		if h := eng.History(); len(h) != 1 || h[0].Result != "done" || !s.Timer.Idle || s.Stats.Rounds != 1 {
			t.Errorf("%s: %+v, %+v", cmd, h, s.Timer)
		}
	}
}

// TestPlanWaits: after the computer has slept, or the app was closed, nobody may be there for the next step.
func TestPlanWaits(t *testing.T) {
	clk, st, eng, events, notes := taskEnv(t)
	eng.Command("applyPlan", CmdPayload{Plan: "classic"})
	eng.StartTask("t1", testDay, false)
	clk.advance(3 * time.Hour)
	eng.Tick()
	s := eng.Snapshot().Timer
	if !s.Idle || s.Plan == nil || s.Plan.Index != 1 || s.Phase != "short" || s.Task == nil {
		t.Fatalf("after the sleep: %+v", s)
	}
	last := (*events)[len(*events)-1]
	note := (*notes)[len(*notes)-1]
	if last.Type != "plan-advance" || !last.Waiting || !strings.Contains(note[0], "在等你") {
		t.Errorf("event %+v, notification %q", last, note)
	}
	if h := eng.History(); len(h) != 1 || h[0].Result != "done" {
		t.Fatalf("records: %+v", h)
	}

	// The break that waits can be left out, which leaves no record of it.
	if s := eng.Command("skipBreak").Timer; !s.Running || s.Plan.Index != 2 || len(eng.History()) != 1 {
		t.Fatalf("after leaving the break out: %+v, %+v", s, eng.History())
	}

	// The same when the app was closed in the evening.
	eng.Flush()
	clk.advance(12 * time.Hour)
	next := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m})
	next.Init()
	if s := next.Snapshot().Timer; !s.Idle || s.Plan == nil || s.Plan.Index != 3 || s.Phase != "short" {
		t.Fatalf("after a restart: %+v", s)
	}
	if h := next.History(); len(h) != 2 || h[1].Result != "recovered" {
		t.Fatalf("records after a restart: %+v", h)
	}
	// A plan that has come this far stays where it is when it is changed.
	p := next.Prefs().Plans[0]
	p.Focus = 30
	next.SetPlan(p)
	if s := next.Snapshot().Timer; s.Plan == nil || s.Plan.Index != 3 {
		t.Errorf("changing the plan: %+v", s)
	}
}

func TestEndOfAPlan(t *testing.T) {
	clk, _, eng, events, notes := taskEnv(t)
	eng.Command("applyPlan", CmdPayload{Plan: "deep"})
	eng.Command("start")
	for !eng.Snapshot().Timer.Idle {
		clk.advance(time.Second)
		eng.Tick()
	}
	last := (*events)[len(*events)-1]
	note := (*notes)[len(*notes)-1]
	if last.Type != "done" || last.PlanDone != "深专注" || note[0] != "🎉 计划完成" || !strings.Contains(note[1], "90 分钟") {
		t.Errorf("event %+v, notification %q", last, note)
	}
}

// TestDatePutRight: the date was wrong for a while. Today's count is that of the records.
func TestDatePutRight(t *testing.T) {
	clk, st, eng, _, _ := taskEnv(t)
	for range 3 {
		eng.Command("start")
		clk.advance(25 * time.Minute)
		eng.Tick()
	}
	clk.jumpWall(24 * time.Hour)
	eng.Tick()
	if s := eng.Snapshot().Stats; s.Rounds != 0 || s.Day != "2026-09-10" {
		t.Fatalf("on the next day: %+v", s)
	}
	clk.jumpWall(-24 * time.Hour)
	eng.Tick()
	if s := eng.Snapshot().Stats; s.Rounds != 3 || s.Minutes != 75 {
		t.Errorf("back on the right day: %+v", s)
	}
	clk.jumpWall(24 * time.Hour)
	eng.Tick()
	eng.Flush()
	clk.jumpWall(-24 * time.Hour)
	next := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m})
	next.Init()
	if s := next.Snapshot().Stats; s.Rounds != 3 || s.Minutes != 75 {
		t.Errorf("started on the right day: %+v", s)
	}
}

func TestTimeEnteredByHandCounts(t *testing.T) {
	clk, st, eng, _, notes := taskEnv(t)
	st.SetJSON(store.KeyTimelineOverrides, store.TimelineOverrides{Edits: []store.TimelineEdit{}, Manual: []store.ManualBlock{
		{ID: "m1", Day: testDay, Start: "07:00", End: "08:00"}, {ID: "m2", Day: "2026-09-08", Start: "07:00", End: "08:00"},
	}})
	eng.Recount()
	eng.Command("start")
	clk.advance(25 * time.Minute)
	eng.Tick()
	if s := eng.Snapshot().Stats; s.Minutes != 85 || s.Rounds != 1 {
		t.Errorf("today: %+v", s)
	}
	if n := (*notes)[0][1]; n != "本轮 25 分钟 · 今日第 1 轮 · 累计 85 分钟" {
		t.Errorf("notification %q", n)
	}
}

func TestSettingsAreKeptFromTheFirstStart(t *testing.T) {
	st := store.NewStore(t.TempDir(), nil)
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()
	first := NewEngine(Options{Store: st})
	first.Init()
	day := dateutil.TodayKey(time.Now())
	st.SaveTasks(day, map[string]*store.DayBucket{day: {Tasks: []store.Task{{ID: "t1", Title: "写方案"}}}})
	next := NewEngine(Options{Store: st})
	next.Init()
	if a, b := first.Prefs().Theme, next.Prefs().Theme; a != "system" || b != a {
		t.Errorf("the theme is %q at the first start and %q at the next", a, b)
	}
}

func TestImportWhileARoundRuns(t *testing.T) {
	clk, st, eng, _, _ := taskEnv(t)
	eng.StartTask("t1", testDay, false)
	clk.advance(10 * time.Minute)
	eng.Tick()
	st.AddHistory(store.HistoryEntry{Day: testDay, Phase: "focus", StartedAt: "2026-09-08T23:00:00Z", FinishedAt: "2026-09-08T23:25:00Z", PlannedMinutes: 25, ActualMinutes: 25, Result: "done"})
	if s := eng.Recount(); s.Stats.Minutes != 25 || !s.Timer.Running || s.Timer.LeftSec != 15*60 {
		t.Errorf("after records came in: %+v, %+v", s.Stats, s.Timer)
	}
}
