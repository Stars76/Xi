package todo

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

func TestRolloverDailyAndSubtasks(t *testing.T) {
	dir := t.TempDir()
	st := store.NewStore(dir, store.NewLogger(filepath.Join(dir, "logs")))
	// Cancel the debounced disk flush before TempDir cleanup runs, otherwise a late write races the removal.
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()

	now := time.Date(2026, 9, 10, 10, 0, 0, 0, time.Local)
	st.SetJSON(store.KeyStateV2, store.FocusState{
		ViewDay: "2026-09-10",
		Days: map[string]*store.DayBucket{
			"2026-09-09": {
				Tasks: []store.Task{
					{ID: "open1", Title: "未完成普通任务", Done: false, Subtasks: []store.Subtask{}},
					{ID: "done1", Title: "已完成普通任务", Done: true, Subtasks: []store.Subtask{}},
					{ID: "daily1", Title: "每日饮水", DailyID: "d1", Done: false, Subtasks: []store.Subtask{}},
				},
				DismissedDaily: map[string]bool{},
			},
			"2026-09-10": {
				Tasks: []store.Task{
					{ID: "today1", Title: "今天任务", Done: false, Subtasks: []store.Subtask{}},
				},
				DismissedDaily: map[string]bool{},
			},
		},
	})
	st.SetJSON(store.KeyDaily, store.DailyConfig{
		Tasks: []store.DailyTemplate{{ID: "d1", Title: "每日饮水"}},
	})

	svc := NewService(st, nil, func() time.Time { return now })
	svc.Init()

	tasks := svc.Tasks()
	if len(tasks) != 3 {
		t.Fatalf("expected 3 tasks (rolled, today, daily), got %+v", tasks)
	}
	if tasks[0].ID != "open1" || tasks[0].RolledFrom != "2026-09-09" {
		t.Fatalf("expected rolled task at top with rolledFrom=2026-09-09, got %+v", tasks[0])
	}
	// Idempotent second rollover
	if svc.RolloverOpenTasks() {
		t.Fatal("second rollover must be idempotent")
	}

	// Delete daily task -> dismissedDaily prevents re-materialization today
	var dailyTaskID string
	for _, tk := range svc.Tasks() {
		if tk.DailyID == "d1" {
			dailyTaskID = tk.ID
		}
	}
	removed, idx, ok := svc.DeleteTask(dailyTaskID)
	if !ok {
		t.Fatal("delete daily task failed")
	}
	if svc.SyncDaily() {
		t.Fatal("dismissed daily task must not reappear today")
	}
	svc.RestoreTask("2026-09-10", removed, idx)

	// Subtask auto-completes parent task and unchecks on revert
	sub := svc.AddSubtask("today1", "第一步")
	if sub == nil {
		t.Fatal("add subtask failed")
	}
	justDone, allDone, _ := svc.ToggleSubtask("today1", sub.ID)
	if !justDone || !allDone {
		t.Fatal("completing last subtask should complete parent task")
	}
	_, allDone2, _ := svc.ToggleSubtask("today1", sub.ID)
	if allDone2 {
		t.Fatal("unchecking subtask should revert parent task")
	}
}

// openDays starts a Service on 2026-09-10 with one unfinished task a day.
func openDays(t *testing.T, now *time.Time, viewDay string, days ...string) (*Service, *store.Store) {
	t.Helper()
	dir := t.TempDir()
	st := store.NewStore(dir, store.NewLogger(filepath.Join(dir, "logs")))
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()
	state := store.FocusState{ViewDay: viewDay, Days: map[string]*store.DayBucket{}}
	for _, d := range days {
		state.Days[d] = &store.DayBucket{
			Tasks:          []store.Task{{ID: "t" + d, Title: "任务 " + d, Subtasks: []store.Subtask{}}},
			DismissedDaily: map[string]bool{},
		}
	}
	st.SetJSON(store.KeyStateV2, state)
	svc := NewService(st, nil, func() time.Time { return *now })
	svc.Init()
	return svc, st
}

func titles(tasks []store.Task) string {
	var out []string
	for _, t := range tasks {
		out = append(out, t.Title)
	}
	return strings.Join(out, ",")
}

func TestOpensOnToday(t *testing.T) {
	now := time.Date(2026, 9, 10, 8, 0, 0, 0, time.Local)
	svc, _ := openDays(t, &now, "2026-09-09", "2026-09-09")
	if !svc.IsToday() || titles(svc.Tasks()) != "任务 2026-09-09" {
		t.Fatalf("opened on %s with %q, want today with yesterday's unfinished task", svc.ViewDay(), titles(svc.Tasks()))
	}
}

func TestBeginDay(t *testing.T) {
	now := time.Date(2026, 9, 10, 23, 59, 0, 0, time.Local)
	svc, _ := openDays(t, &now, "2026-09-10", "2026-09-10")
	svc.AddDaily("喝水", dateutil.Repeat{})

	now = now.Add(2 * time.Minute)
	svc.BeginDay("2026-09-10")
	if svc.ViewDay() != "2026-09-11" || titles(svc.Tasks()) != "任务 2026-09-10,喝水" {
		t.Fatalf("the new day shows %s with %q", svc.ViewDay(), titles(svc.Tasks()))
	}
	if left := titles(svc.TasksForDay("2026-09-10")); left != "喝水" {
		t.Fatalf("yesterday is left with %q, want only its daily task", left)
	}

	// Whoever is looking at another day stays there.
	svc.SetViewDay("2026-09-20")
	now = now.AddDate(0, 0, 1)
	svc.BeginDay("2026-09-11")
	if svc.ViewDay() != "2026-09-20" || titles(svc.TasksForDay("2026-09-12")) != "任务 2026-09-10,喝水" {
		t.Fatalf("view = %s, today = %q", svc.ViewDay(), titles(svc.TasksForDay("2026-09-12")))
	}
}

func TestRestoreTaskReturnsToItsDay(t *testing.T) {
	now := time.Date(2026, 9, 10, 8, 0, 0, 0, time.Local)
	svc, _ := openDays(t, &now, "2026-09-10", "2026-09-10", "2026-09-11")
	svc.SetViewDay("2026-09-11")
	svc.AddTask("明天第二件") // goes to the top
	removed, idx, ok := svc.DeleteTask("t2026-09-11")
	if !ok || idx != 1 {
		t.Fatalf("DeleteTask = %v at %d", ok, idx)
	}
	svc.GoToday()
	svc.RestoreTask("2026-09-11", removed, idx)
	if got := titles(svc.Tasks()); got != "任务 2026-09-10" {
		t.Fatalf("today = %q, the restored task does not belong there", got)
	}
	if got := titles(svc.TasksForDay("2026-09-11")); got != "明天第二件,任务 2026-09-11" {
		t.Fatalf("its day = %q, want the task back at its place", got)
	}
}

func TestSnoozeTask(t *testing.T) {
	svc, _, _ := newListEnv(t)
	today := svc.TodayKey()
	id := svc.AddTaskOn(today, "交周报", "16:30").ID
	at := time.Date(2026, 9, 9, 16, 40, 0, 0, time.Local)
	want := func(day, alarm, snooze string) {
		t.Helper()
		if task, ok := svc.taskOf(day, id); !ok || task.Alarm != alarm || task.Snooze != snooze {
			t.Fatalf("on %s: %+v", day, task)
		}
	}
	undo, _ := svc.SnoozeTask(today, id, at)
	want(today, "16:30", "2026-09-09 16:40")
	undo()
	want(today, "16:30", "")

	// Another time, or another day, is instead of it.
	svc.SnoozeTask(today, id, at)
	undo, _ = svc.SetTaskAlarm(today, id, "18:00")
	want(today, "18:00", "")
	undo()
	want(today, "16:30", "2026-09-09 16:40")
	tomorrow := dateutil.ShiftDay(today, 1)
	back, _ := svc.RescheduleTask(today, id, tomorrow)
	want(tomorrow, "16:30", "")
	back()
	want(today, "16:30", "2026-09-09 16:40")

	svc.ToggleTask(id)
	if _, ok := svc.SnoozeTask(today, id, at); ok {
		t.Error("a task that is done reminds")
	}
}
