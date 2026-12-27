package timer

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
)

type fakeClock struct {
	wall time.Time
	mono time.Duration
}

func newFakeClock(start time.Time) *fakeClock {
	return &fakeClock{wall: start, mono: 0}
}

func (c *fakeClock) now() time.Time        { return c.wall }
func (c *fakeClock) m() time.Duration      { return c.mono }
func (c *fakeClock) advance(d time.Duration) { c.wall = c.wall.Add(d); c.mono += d }
func (c *fakeClock) jumpWall(d time.Duration) { c.wall = c.wall.Add(d) }

func newTestEnv(t *testing.T, clk *fakeClock) (*store.Store, *Engine, *[]Event, *[][2]string) {
	t.Helper()
	dir := t.TempDir()
	st := store.NewStore(dir, store.NewLogger(filepath.Join(dir, "logs")))
	// Cancel the debounced disk flush before TempDir cleanup runs, otherwise a late write races the removal.
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()
	var events []Event
	var notifs [][2]string
	eng := NewEngine(Options{
		Store: st,
		Now:   clk.now,
		Mono:  clk.m,
		OnEvent: func(ev Event) {
			events = append(events, ev)
		},
		Notify: func(title, body string) {
			notifs = append(notifs, [2]string{title, body})
		},
	})
	eng.Init()
	return st, eng, &events, &notifs
}

func TestStateTransitionsAndSingleCompletion(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local))
	_, eng, events, notifs := newTestEnv(t, clk)

	// Idle pause & abandon rejected
	s := eng.Command("pause")
	if s.SMState != "idle" || s.LastRejection == nil || s.LastRejection.Command != "pause" {
		t.Fatalf("expected pause rejection in idle, got %+v", s)
	}
	s = eng.Command("abandon")
	if s.LastRejection == nil || s.LastRejection.Command != "abandon" || len(eng.History()) != 0 {
		t.Fatalf("expected abandon rejection without history")
	}

	// Start -> pause 30s -> resume -> finish once
	eng.Command("start")
	clk.advance(10 * time.Minute)
	eng.Command("pause")
	clk.advance(30 * time.Second)
	eng.Command("start")
	clk.advance(15 * time.Minute)
	eng.Tick()
	eng.Command("refresh")

	s = eng.Snapshot()
	if s.Stats.Rounds != 1 || s.Stats.Minutes != 25 {
		t.Fatalf("expected 1 round / 25 min, got %+v", s.Stats)
	}
	doneCount := 0
	for _, ev := range *events {
		if ev.Type == "done" {
			doneCount++
			if ev.PausedMs < 29000 || ev.PausedMs > 31000 {
				t.Fatalf("expected ~30s pausedMs, got %d", ev.PausedMs)
			}
		}
	}
	if doneCount != 1 || len(*notifs) != 1 || len(eng.History()) != 1 {
		t.Fatalf("completion must happen exactly once: done=%d notif=%d hist=%d", doneCount, len(*notifs), len(eng.History()))
	}
}

func TestClockJumpMidnightAndRestartRecovery(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 23, 50, 0, 0, time.Local))
	st, eng, _, notifs := newTestEnv(t, clk)

	eng.Command("start")
	// System clock jumps back 2 hours; monotonic keeps real progress
	clk.jumpWall(-2 * time.Hour)
	eng.Tick()
	if eng.Snapshot().ClockJumpAt == 0 {
		t.Fatal("expected clock jump detection")
	}
	if eng.Snapshot().Timer.LeftSec < 24*60 {
		t.Fatalf("leftSec should be preserved around 25m, got %d", eng.Snapshot().Timer.LeftSec)
	}

	// Reset wall clock forward across midnight and finish
	clk.jumpWall(2 * time.Hour)
	clk.advance(25 * time.Minute)
	eng.Tick()
	if eng.Snapshot().Stats.Day != "2026-09-10" || eng.Snapshot().Stats.Rounds != 1 {
		t.Fatalf("cross-midnight stats should belong to completion day 2026-09-10, got %+v", eng.Snapshot().Stats)
	}

	// Restart recovery: overdue round silent completion
	eng.Command("start")
	eng.Flush()
	clk.advance(30 * time.Minute)

	st2 := store.NewStore(st.Dir(), nil)
	t.Cleanup(func() { _ = st2.Flush() })
	st2.Load()
	var events2 []Event
	notifsBefore := len(*notifs)
	eng2 := NewEngine(Options{
		Store: st2,
		Now:   clk.now,
		Mono:  clk.m,
		OnEvent: func(ev Event) {
			events2 = append(events2, ev)
		},
		Notify: func(title, body string) {
			*notifs = append(*notifs, [2]string{title, body})
		},
	})
	eng2.Init()
	if len(*notifs) != notifsBefore {
		t.Fatal("silent overdue recovery must not notify")
	}
	hist := eng2.History()
	if len(hist) != 2 || hist[1].Result != "recovered" {
		t.Fatalf("expected recovered history entry, got %+v", hist)
	}
}

func TestPomodoroPlanAndTaskBinding(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local))
	st, eng, events, _ := newTestEnv(t, clk)

	st.SetJSON(store.KeyStateV2, store.FocusState{
		ViewDay: "2026-09-09",
		Days: map[string]*store.DayBucket{
			"2026-09-09": {
				Tasks: []store.Task{
					{ID: "t1", Title: "写核心逻辑", Subtasks: []store.Subtask{}},
					{ID: "t2", Title: "其他任务", Subtasks: []store.Subtask{}},
				},
				DismissedDaily: map[string]bool{},
			},
		},
	})

	// Bind with noStart, then applyPlan keeps binding
	r1 := eng.StartTask("t1", "2026-09-09", true)
	if !r1.OK || !r1.Snapshot.Timer.AwaitPlan || r1.Snapshot.Timer.Task == nil || r1.Snapshot.Timer.Task.ID != "t1" {
		t.Fatalf("expected task bound awaiting plan, got %+v", r1)
	}
	eng.Command("applyPlan", CmdPayload{Plan: "sprint"})
	s := eng.Snapshot()
	if s.Timer.Plan == nil || s.Timer.Plan.Key != "sprint" || s.Timer.Task == nil || s.Timer.Task.ID != "t1" {
		t.Fatalf("applyPlan must preserve bound task, got %+v", s.Timer)
	}
	eng.Command("start")
	// Busy check against another task
	busy := eng.StartTask("t2", "2026-09-09", false)
	if busy.OK || busy.Code != "timer-busy" {
		t.Fatalf("expected timer-busy for second task, got %+v", busy)
	}

	// Finish first 15m focus segment -> advances to short break with plan-advance
	clk.advance(15 * time.Minute)
	eng.Tick()
	s = eng.Snapshot()
	if !s.Timer.Running || s.Timer.Phase != "short" || s.Timer.Plan == nil || s.Timer.Plan.Index != 1 {
		t.Fatalf("expected plan auto-advanced to short break step 1, got %+v", s.Timer)
	}
	advCount := 0
	for _, ev := range *events {
		if ev.Type == "plan-advance" && ev.PrevPhase == "focus" {
			advCount++
		}
	}
	if advCount != 1 {
		t.Fatalf("expected 1 plan-advance event with prevPhase=focus, got %d", advCount)
	}
}

func TestPausedTimeIsNotFocusTime(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local))
	_, eng, _, _ := newTestEnv(t, clk)
	pass := func(d time.Duration) {
		clk.advance(d)
		eng.Tick()
	}

	eng.Command("start")
	pass(10 * time.Minute)
	eng.Command("pause")
	pass(90 * time.Minute)
	eng.Command("start")
	pass(15 * time.Minute)
	if h := eng.History(); len(h) != 1 || h[0].Result != "done" || h[0].ActualMinutes != 25 || h[0].PausedMinutes != 90 {
		t.Fatalf("25 minutes of focus around a 90-minute pause were recorded as %+v", h)
	}

	// An interrupted round counts what was really done, also when it is given up during the pause.
	eng.Command("start")
	pass(7 * time.Minute)
	eng.Command("pause")
	pass(time.Hour)
	eng.Command("abandon")
	if h := eng.History(); len(h) != 2 || h[1].Result != "abandoned" || h[1].ActualMinutes != 7 || h[1].PausedMinutes != 60 {
		t.Fatalf("7 minutes before an hour's pause were recorded as %+v", h)
	}
}

func TestRoundCountsForTheDayItEnded(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 22, 0, 0, 0, time.Local))
	st, eng, events, notifs := newTestEnv(t, clk)

	// The computer sleeps from 22:00 on; the round is over at 22:25.
	eng.Command("start")
	clk.advance(10 * time.Hour)
	eng.Tick()
	h := eng.History()
	ended := time.Date(2026, 9, 9, 22, 25, 0, 0, time.Local)
	if len(h) != 1 || h[0].Day != "2026-09-09" || h[0].FinishedAt != ended.UTC().Format(time.RFC3339Nano) {
		t.Fatalf("round recorded as %+v, want it on 2026-09-09 until 22:25", h)
	}
	if s := eng.Snapshot().Stats; s.Day != "2026-09-10" || s.Rounds != 0 || s.Minutes != 0 {
		t.Fatalf("today's counters = %+v, want none: the round was yesterday's", s)
	}
	last := (*events)[len(*events)-1]
	if last.Type != "done" || last.Day != "2026-09-09" {
		t.Fatalf("last event = %+v, want the round done on 2026-09-09", last)
	}
	if n := *notifs; len(n) != 1 || !strings.Contains(n[0][1], "计入9月9日") {
		t.Fatalf("notifications = %v, want one that names the day it counts for", n)
	}

	// The same when the app was closed in the evening and is opened the next morning.
	clk.advance(14 * time.Hour) // 22:00 again
	eng.Tick()
	eng.Command("start")
	eng.Flush()
	clk.advance(10 * time.Hour)
	next := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m})
	next.Init()
	h = next.History()
	if len(h) != 2 || h[1].Day != "2026-09-10" || h[1].Result != "recovered" {
		t.Fatalf("round recorded as %+v, want it recovered on 2026-09-10", h)
	}
	if s := next.Snapshot().Stats; s.Day != "2026-09-11" || s.Rounds != 0 {
		t.Fatalf("today's counters = %+v, want none", s)
	}
}

func TestImportedBackupOfARunningRound(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local))
	st, eng, _, _ := newTestEnv(t, clk)
	finish := func() {
		clk.advance(25 * time.Minute)
		eng.Tick()
	}
	eng.Command("start")
	finish()
	eng.Command("start")
	eng.Flush()
	backup, err := json.Marshal(st.ExportAll())
	if err != nil {
		t.Fatal(err)
	}
	finish()
	eng.Command("start")
	finish()

	if res := st.ImportAll(backup, "merge"); !res.OK {
		t.Fatal(res.Error)
	}
	s := eng.ReloadFromStore()
	if n := len(eng.History()); n != 3 || s.Stats.Rounds != 3 || s.Stats.Minutes != 75 {
		t.Fatalf("%d records and counters %+v after merging an older backup, want 3 rounds and 75 minutes", n, s.Stats)
	}
	if s.SMState != "idle" {
		t.Fatalf("state = %s, want idle: the round in the backup is long over", s.SMState)
	}
}

func TestRunningRoundIsSavedOnlyOnce(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local))
	st, eng, _, _ := newTestEnv(t, clk)
	saved := func() string {
		var ps store.PersistedTimerState
		st.GetJSON(store.KeyTimerState, &ps)
		return ps.UpdatedAt
	}
	pass := func(d time.Duration) {
		for ; d > 0; d -= time.Second {
			clk.advance(time.Second)
			eng.Tick()
		}
	}

	eng.Command("start")
	first := saved()
	pass(10 * time.Minute)
	if saved() != first {
		t.Fatal("the round was saved again although nothing about it changed")
	}
	restarted := NewEngine(Options{Store: st, Now: clk.now, Mono: clk.m})
	restarted.Init()
	if s := restarted.Snapshot(); !s.Timer.Running || s.Timer.LeftSec != 15*60 {
		t.Fatalf("after a restart the timer is %+v, want 15 minutes left and running", s.Timer)
	}

	// Setting the clock moves the end of the round, which has to be saved.
	clk.jumpWall(time.Hour)
	pass(time.Second)
	if saved() == first {
		t.Fatal("the new end of the round was not saved")
	}
	restarted.Init()
	if s := restarted.Snapshot(); s.Timer.LeftSec != 15*60-1 {
		t.Fatalf("after the clock was set and a restart %d s are left, want %d", s.Timer.LeftSec, 15*60-1)
	}
}

func TestReplacingARoundKeepsItsTask(t *testing.T) {
	for _, change := range []struct {
		cmd string
		p   CmdPayload
	}{
		{"applyPlan", CmdPayload{Plan: "sprint"}},
		{"setDuration", CmdPayload{Sec: 50 * 60}},
	} {
		clk := newFakeClock(time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local))
		st, eng, _, _ := newTestEnv(t, clk)
		st.SetJSON(store.KeyStateV2, store.FocusState{ViewDay: "2026-09-09", Days: map[string]*store.DayBucket{
			"2026-09-09": {Tasks: []store.Task{{ID: "t1", Title: "写方案", Subtasks: []store.Subtask{}}}, DismissedDaily: map[string]bool{}},
		}})
		eng.StartTask("t1", "2026-09-09", false)
		clk.advance(8 * time.Minute)
		s := eng.Command(change.cmd, change.p)
		if s.Timer.Task == nil || s.Timer.Task.ID != "t1" {
			t.Fatalf("%s dropped the task of the round", change.cmd)
		}
		if h := eng.History(); len(h) != 1 || h[0].Result != "abandoned" || h[0].TaskID != "t1" || h[0].ActualMinutes != 8 {
			t.Fatalf("%s recorded the round it replaced as %+v", change.cmd, h)
		}
	}
}

func TestRoundFollowsItsTaskToAnotherDay(t *testing.T) {
	clk := newFakeClock(time.Date(2026, 9, 9, 23, 50, 0, 0, time.Local))
	st, eng, _, _ := newTestEnv(t, clk)
	st.SetJSON(store.KeyStateV2, store.FocusState{ViewDay: "2026-09-09", Days: map[string]*store.DayBucket{
		"2026-09-09": {Tasks: []store.Task{{ID: "t1", Title: "写方案", Subtasks: []store.Subtask{}}}, DismissedDaily: map[string]bool{}},
	}})
	eng.StartTask("t1", "2026-09-09", false)
	clk.advance(15 * time.Minute)
	eng.Tick()
	eng.MoveTask("other", "2026-09-11")
	eng.MoveTask("t1", "2026-09-10")
	clk.advance(10 * time.Minute)
	eng.Tick()
	if h := eng.History(); len(h) != 1 || h[0].Day != "2026-09-10" || h[0].TaskDay != "2026-09-10" {
		t.Fatalf("round recorded as %+v, want the task under 2026-09-10", h)
	}
}

func TestThemeFollowsTheSystemForNewUsersOnly(t *testing.T) {
	open := func(fill func(*store.Store)) string {
		st := store.NewStore(t.TempDir(), nil)
		st.Load()
		t.Cleanup(func() { _ = st.Flush() })
		fill(st)
		e := NewEngine(Options{Store: st})
		return e.Init().Prefs.Theme
	}
	if got := open(func(*store.Store) {}); got != "system" {
		t.Errorf("at the first start the theme is %q", got)
	}
	if got := open(func(st *store.Store) {
		st.SaveTasks("2026-09-09", map[string]*store.DayBucket{"2026-09-09": {Tasks: []store.Task{{ID: "a", Title: "写周报"}}}})
	}); got != "light" {
		t.Errorf("someone with tasks and no settings, who had a light app, gets %q", got)
	}
	if got := open(func(st *store.Store) { st.SetJSON(store.KeyTimerPrefs, store.TimerPrefs{Theme: "dark"}) }); got != "dark" {
		t.Errorf("someone who chose dark gets %q", got)
	}
}
