package uiapp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/stats"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// newClockApp opens the app in dir with clocks the test moves by hand.
func newClockApp(t *testing.T, dir string, c *shotClock) *App {
	t.Helper()
	a := NewApp(AppConfig{
		UserDataDir: dir,
		Now:         func() time.Time { return c.wall },
		Mono:        func() time.Duration { return c.mono },
	})
	t.Cleanup(func() { _ = a.Store.Flush() })
	return a
}

func clickAll(t *testing.T, tt *ui.Tester, targets ...string) {
	t.Helper()
	for _, s := range targets {
		if err := tt.Click(s); err != nil {
			t.Fatalf("%v\non screen: %q", err, tt.Texts())
		}
	}
}

// clickNamed clicks the first control that is called name and nothing more, as others have it in their names.
func clickNamed(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for _, el := range tt.AccessAll() {
		if el.Name == name {
			tt.ClickAt(el.Bounds.X+5, el.Bounds.Y+5)
			tt.Frame()
			return
		}
	}
	t.Fatalf("there is no %q", name)
}

// hover moves the pointer onto what shows s.
func hover(t *testing.T, tt *ui.Tester, s string) {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("%q is not on screen: %q", s, tt.Texts())
	}
	tt.Move(r.X+4, r.Y+r.H/2)
	tt.Frame()
}

func wantTexts(t *testing.T, tt *ui.Tester, want ...string) {
	t.Helper()
	for _, s := range want {
		if !tt.HasText(s) {
			t.Fatalf("%q is not on screen: %q", s, tt.Texts())
		}
	}
}

func taskTitles(tasks []store.Task) string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.Title)
	}
	return strings.Join(out, ",")
}

func TestOpenOverMidnight(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 8, 31, 23, 50, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Todo.AddDaily("喝水", dateutil.Repeat{})
	id := a.Todo.AddTask("写方案").ID
	tt := ui.NewTester(a.MainView, 1060, 780)
	clickAll(t, tt, "日历", "返回任务", "统计", "每日") // both pages now show 31 August
	if res := a.Timer.StartTask(id, "2026-08-31", false); !res.OK {
		t.Fatal(res.Error)
	}

	c.advance(15 * time.Minute)
	a.Timer.Tick()
	tt.Frame()
	if a.Todo.ViewDay() != "2026-09-01" || taskTitles(a.Todo.Tasks()) != "写方案,喝水" {
		t.Fatalf("after midnight the task page shows %s with %q", a.Todo.ViewDay(), taskTitles(a.Todo.Tasks()))
	}
	if a.tlDayKey != "2026-09-01" || a.calMonth.Month() != time.September {
		t.Fatalf("the timeline shows %s and the calendar %s", a.tlDayKey, a.calMonth.Format("2006-01"))
	}
	if task := a.Timer.Snapshot().Timer.Task; task == nil || task.Day != "2026-09-01" {
		t.Fatalf("the round is bound to %+v, want the task under the new day", task)
	}

	// The round ends in the new day, and its task can still be checked off on the card.
	c.advance(10 * time.Minute)
	a.Timer.Tick()
	tt.Frame()
	wantTexts(t, tt, "本轮 25 分钟 · 今天第 1 轮")
	clickAll(t, tt, "完成绑定任务")
	if tasks := a.Todo.Tasks(); !tasks[0].Done {
		t.Fatalf("the task was not checked off: %+v", tasks)
	}
}

func TestComputerAsleepOverMidnight(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 22, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	id := a.Todo.AddTask("写方案").ID
	a.Timer.StartTask(id, "2026-09-09", false)
	tt := ui.NewTester(a.MainView, 1060, 780)

	c.advance(10 * time.Hour)
	a.Timer.Tick()
	tt.Frame()
	wantTexts(t, tt, "本轮 25 分钟 · 计入9月9日")
	clickAll(t, tt, "完成绑定任务")
	if a.Todo.ViewDay() != "2026-09-10" || !a.Todo.Tasks()[0].Done {
		t.Fatalf("on %s the tasks are %+v, want the task moved there and done", a.Todo.ViewDay(), a.Todo.Tasks())
	}
	if got := a.rangeSummaryCached("week"); got.Minutes != 25 || a.Timer.Snapshot().Stats.Minutes != 0 {
		t.Fatalf("week = %d minutes, today = %d, want 25 and 0", got.Minutes, a.Timer.Snapshot().Stats.Minutes)
	}
}

func TestOpenedTheNextMorning(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 22, 0, 0, 0, time.Local)}
	dir := t.TempDir()
	a := newClockApp(t, dir, c)
	a.Todo.AddDaily("喝水", dateutil.Repeat{})
	id := a.Todo.AddTask("写方案").ID
	a.Timer.StartTask(id, "2026-09-09", false)
	c.advance(10 * time.Minute)
	a.Timer.Command("pause")
	a.Timer.Flush()

	c.advance(10 * time.Hour)
	b := newClockApp(t, dir, c)
	if b.Todo.ViewDay() != "2026-09-10" || taskTitles(b.Todo.Tasks()) != "写方案,喝水" {
		t.Fatalf("opened on %s with %q", b.Todo.ViewDay(), taskTitles(b.Todo.Tasks()))
	}
	if s := b.Timer.Snapshot().Timer; !s.Paused || s.Task == nil || s.Task.Day != "2026-09-10" {
		t.Fatalf("timer = %+v, want the paused round with its task under today", s)
	}
}

func TestPlanStepUpdatesPages(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	id := a.Todo.AddTask("写方案").ID
	a.Timer.Command("applyPlan", timer.CmdPayload{Plan: "classic"})
	a.Timer.StartTask(id, "2026-09-09", false)
	if a.taskTotals()[id] != 0 || a.rangeSummaryCached("week").Rounds != 0 {
		t.Fatal("there should be nothing to count yet")
	}
	c.advance(25 * time.Minute)
	a.Timer.Tick()
	if s := a.Timer.Snapshot().Timer; s.Plan == nil || s.Plan.Index != 1 {
		t.Fatalf("timer = %+v, want the plan at its second step", s)
	}
	if got := a.taskTotals()[id]; got != 25 {
		t.Fatalf("the task shows %d minutes after the first focus of a plan, want 25", got)
	}
	if got := a.rangeSummaryCached("week"); got.Minutes != 25 || got.Rounds != 1 {
		t.Fatalf("the week shows %+v after the first focus of a plan", got)
	}
}

func TestCalendarAgreesWithStatistics(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 8, 9, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	pass := func(d time.Duration) {
		c.advance(d)
		a.Timer.Tick()
	}

	// The day before: one round finished while the app was closed, one in the usual way.
	a.Store.AddHistory(store.HistoryEntry{Day: "2026-09-07", Phase: "focus", Result: "recovered", PlannedMinutes: 45, ActualMinutes: 600,
		StartedAt: "2026-09-07T01:00:00Z", FinishedAt: "2026-09-07T01:45:00Z"})
	a.Timer.Command("start")
	pass(10 * time.Minute)
	a.Timer.Command("pause")
	pass(90 * time.Minute)
	a.Timer.Command("start")
	pass(15 * time.Minute)
	a.Timer.Command("setPhase", timer.CmdPayload{Phase: "short"})
	a.Timer.Command("start")
	pass(5 * time.Minute)
	a.Timer.Command("setPhase", timer.CmdPayload{Phase: "focus"})
	a.Timer.Command("start")
	pass(12 * time.Minute)
	a.Timer.Command("abandon")
	a.timerDoneVisible = false

	tt := ui.NewTester(a.MainView, 1060, 780)
	clickAll(t, tt, "日历")
	total := 0
	for _, s := range tt.Texts() {
		var mins int
		if n, _ := fmt.Sscanf(s, "%d分", &mins); n == 1 && s == fmt.Sprintf("%d分", mins) {
			total += mins
		}
	}
	wantTexts(t, tt, "45分", "25分")
	month := stats.Summary(a.Store.History(), a.Todo.Days(), "month", c.wall)
	if total != 70 || month.Minutes != total || a.Timer.Snapshot().Stats.Minutes != 25 {
		t.Fatalf("calendar = %d minutes, statistics = %d, today = %d, want 70, 70 and 25", total, month.Minutes, a.Timer.Snapshot().Stats.Minutes)
	}
}

func TestReplacingARunningRoundAsks(t *testing.T) {
	for _, pip := range []bool{false, true} {
		t.Run(map[bool]string{false: "main window", true: "floating window"}[pip], func(t *testing.T) {
			c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
			a := newClockApp(t, t.TempDir(), c)
			id := a.Todo.AddTask("写方案").ID
			a.activeOverlay = "focus"
			tt := ui.NewTester(a.MainView, 1060, 780)
			if pip {
				tt = ui.NewTester(a.TimerView, 320, 640) // tall enough for every choice
			}
			pick := func(choices ...string) {
				t.Helper()
				a.openClockDialog(&a.timerShowSetup, pip)
				tt.Frame()
				clickAll(t, tt, choices...)
			}
			a.Timer.StartTask(id, "2026-09-09", false)
			c.advance(8 * time.Minute)
			a.Timer.Tick()
			tt.Frame()

			// Going on with the round changes nothing, neither does Escape.
			pick("深专注")
			wantTexts(t, tt, "先结束这一轮？", "已经专注了 8 分钟，可以照实计入，也可以放弃。")
			clickAll(t, tt, "继续本轮")
			pick("短休息 5 分钟")
			wantTexts(t, tt, "先结束这一轮？")
			tt.Key(0, ui.KeyEscape)
			if s := a.Timer.Snapshot().Timer; tt.HasText("先结束这一轮？") || !s.Running || s.Plan != nil || s.LeftSec != 17*60 || len(a.Timer.History()) != 0 {
				t.Fatalf("the round changed without consent: %+v", s)
			}

			// A round that ends while the question is open answers it.
			pick("深专注")
			c.advance(17 * time.Minute)
			a.Timer.Tick()
			tt.Frame()
			if s := a.Timer.Snapshot().Timer; tt.HasText("先结束这一轮？") || a.askingRound(pip) || s.Plan != nil || !s.Idle {
				t.Fatalf("the question outlived its round: %+v", s)
			}
			a.timerDoneVisible = false

			// The round can count, or be given up. The task stays either way.
			for _, answer := range []string{"计入 8 分钟并更换", "放弃并更换"} {
				a.Timer.Command("setDuration", timer.CmdPayload{Sec: 25 * 60})
				a.Timer.StartTask(id, "2026-09-09", false)
				c.advance(8 * time.Minute)
				a.Timer.Tick()
				tt.Frame()
				pick("深专注", answer)
				s := a.Timer.Snapshot().Timer
				if s.Plan == nil || s.Plan.Key != "deep" || s.Task == nil || s.Task.ID != id || a.timerDoneVisible {
					t.Fatalf("timer = %+v, want the new plan with the same task", s)
				}
			}
			if h := a.Timer.History(); len(h) != 3 || h[1].Result != "done" || h[1].PlannedMinutes != 8 || h[2].Result != "abandoned" || h[2].ActualMinutes != 8 {
				t.Fatalf("history = %+v", h)
			}

			// Without a round there is nothing to ask, and a break may simply end.
			pick("短休息 5 分钟")
			a.Timer.Command("start")
			c.advance(time.Minute)
			a.Timer.Tick()
			tt.Frame()
			pick("45 分钟")
			if s := a.Timer.Snapshot().Timer; tt.HasText("先结束这一轮？") || s.Phase != "focus" || s.TotalSec != 45*60 {
				t.Fatalf("timer = %+v, want 45 minutes of focus without a question", s)
			}
		})
	}
}

// The card of a finished round offers what comes next. It has nothing to say once another round is on.
func TestDoneCardGoesAsAnotherRoundBegins(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	tt := ui.NewTester(a.MainView, 1060, 780)
	a.Timer.Command("start")
	c.advance(25 * time.Minute)
	a.Timer.Tick()
	tt.Frame()
	wantTexts(t, tt, "专注完成！", "休息 5 分钟")
	// It is started from the tray.
	a.Timer.Command("start")
	c.advance(3 * time.Minute)
	a.Timer.Tick()
	tt.Frame()
	if tt.HasText("专注完成！") || a.timerDoneVisible {
		t.Fatal("the card of the round before is in the way")
	}
	c.advance(22 * time.Minute)
	a.Timer.Tick()
	tt.Frame()
	clickAll(t, tt, "休息 5 分钟")
	if s := a.Timer.Snapshot().Timer; !s.Running || s.Phase != "short" {
		t.Fatalf("timer = %+v, want the break", s)
	}
}

func TestUndoPutsTaskBackOnItsDay(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Todo.AddTask("今天的事")
	a.Todo.ShiftView(1)
	a.Todo.AddTask("明天的事")
	tt := ui.NewTester(a.MainView, 1060, 780)
	if err := tt.RightClick("明天的事"); err != nil {
		t.Fatal(err)
	}
	item := slices.IndexFunc(tt.Menu(), func(s string) bool { return strings.Contains(s, "删除") })
	if item < 0 {
		t.Fatalf("no 删除 in the menu %q", tt.Menu())
	}
	if err := tt.ChooseMenuItem(tt.Menu()[item]); err != nil {
		t.Fatal(err)
	}
	if n := len(a.Todo.TasksForDay("2026-09-10")); n != 0 {
		t.Fatalf("%d tasks left tomorrow after deleting the only one", n)
	}
	clickAll(t, tt, "回今天", "撤销")
	if today, tomorrow := taskTitles(a.Todo.TasksForDay("2026-09-09")), taskTitles(a.Todo.TasksForDay("2026-09-10")); today != "今天的事" || tomorrow != "明天的事" {
		t.Fatalf("today = %q, tomorrow = %q", today, tomorrow)
	}
}

func TestUndoRestoresOldFocusRecord(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 30, 20, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	// Three rounds of focus on the first of the month, then so many breaks that those are archived.
	var all []store.HistoryEntry
	st := time.Date(2026, 9, 1, 8, 0, 0, 0, time.Local)
	for i := range 3 + store.HistoryMax {
		h := store.HistoryEntry{Phase: "focus", Result: "done", PlannedMinutes: 25, ActualMinutes: 25}
		if i >= 3 {
			h.Phase, h.PlannedMinutes, h.ActualMinutes = "short", 5, 5
		}
		h.Day = st.Format("2006-01-02")
		h.StartedAt = st.UTC().Format(time.RFC3339Nano)
		h.FinishedAt = st.Add(time.Duration(h.PlannedMinutes) * time.Minute).UTC().Format(time.RFC3339Nano)
		all = append(all, h)
		st = st.Add(2 * time.Hour)
	}
	a.Timer.RestoreHistoryEntries(all)
	a.activeOverlay = "stats"
	a.statsTab = 2 // 每月
	tt := ui.NewTester(a.MainView, 1140, 1000)
	wantTexts(t, tt, "专注记录明细（3 条）")
	hover(t, tt, "2026-09-01 08:00")
	clickAll(t, tt, "删除专注 2026-09-01 08:00 未定任务的专注")
	wantTexts(t, tt, "专注记录明细（2 条）")
	if got := a.Store.History(); !slices.Equal(got, all[1:]) || a.rangeSummaryCached("month").Rounds != 2 {
		t.Fatalf("%d records left, want all but the first", len(got))
	}
	clickAll(t, tt, "撤销")
	wantTexts(t, tt, "专注记录明细（3 条）")
	if got := a.Store.History(); !slices.Equal(got, all) || a.rangeSummaryCached("month").Rounds != 3 {
		t.Fatalf("%d records after undoing, want the %d there were", len(got), len(all))
	}
}

func TestUnreadableDataFile(t *testing.T) {
	// A folder in place of the file can't be read, whoever runs the test.
	prepare := func(t *testing.T) (dir, file string) {
		t.Helper()
		dir = t.TempDir()
		c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
		a := newClockApp(t, dir, c)
		a.Todo.AddTask("备份里的")
		_ = a.Store.Flush()
		if res := a.Store.Backup("test"); !res.OK {
			t.Fatal(res.Error)
		}
		a.Todo.AddTask("最新的")
		_ = a.Store.Flush()
		file = a.Store.File()
		if err := os.Rename(file, file+".hidden"); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(file, 0o755); err != nil {
			t.Fatal(err)
		}
		return dir, file
	}
	open := func(t *testing.T, dir string, ask func(error) UnreadableChoice) *App {
		t.Helper()
		now := time.Date(2026, 9, 9, 11, 0, 0, 0, time.Local)
		a := NewApp(AppConfig{UserDataDir: dir, Now: func() time.Time { return now }, OnUnreadable: ask})
		if a != nil {
			t.Cleanup(func() { _ = a.Store.Flush() })
		}
		return a
	}

	if msg := unreadableMessage(fmt.Errorf("%w：X:\\汐", store.ErrAway)); !strings.Contains(msg, "移动硬盘") || strings.Contains(msg, "继续：") {
		t.Errorf("without the drive the app says %q", msg)
	}
	t.Run("quit", func(t *testing.T) {
		t.Parallel()
		dir, file := prepare(t)
		a := open(t, dir, func(err error) UnreadableChoice {
			if msg := unreadableMessage(err); !strings.Contains(msg, "重试") || !strings.Contains(msg, err.Error()) {
				t.Errorf("message = %q", msg)
			}
			return QuitApp
		})
		if info, err := os.Stat(file); a != nil || err != nil || !info.IsDir() {
			t.Fatalf("app = %v, file = %v %v, want no app and everything as it was", a, info, err)
		}
	})
	t.Run("retry", func(t *testing.T) {
		t.Parallel()
		dir, file := prepare(t)
		a := open(t, dir, func(error) UnreadableChoice {
			if err := errors.Join(os.Remove(file), os.Rename(file+".hidden", file)); err != nil {
				t.Error(err)
			}
			return RetryRead
		})
		if a == nil || taskTitles(a.Todo.Tasks()) != "最新的,备份里的" {
			t.Fatalf("app = %v, want it with the latest tasks", a)
		}
	})
	t.Run("backup", func(t *testing.T) {
		t.Parallel()
		dir, _ := prepare(t)
		a := open(t, dir, func(error) UnreadableChoice { return OpenBackup })
		if a == nil || taskTitles(a.Todo.Tasks()) != "备份里的" {
			t.Fatalf("app = %v, want it with the tasks of the backup", a)
		}
		if kept, _ := filepath.Glob(filepath.Join(dir, "sisy-store.unreadable-*.json")); len(kept) != 1 {
			t.Fatalf("kept = %v, want the unreadable file under another name", kept)
		}
	})
}
