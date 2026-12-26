package todo

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

// newListEnv is a service on a day of its own: 2026-09-09, a Wednesday, until next is called.
func newListEnv(t *testing.T) (svc *Service, st *store.Store, next func()) {
	t.Helper()
	now := time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)
	st = store.NewStore(t.TempDir(), nil)
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()
	svc = NewService(st, nil, func() time.Time { return now })
	svc.Init()
	return svc, st, func() {
		prev := svc.TodayKey()
		now = now.AddDate(0, 0, 1)
		svc.BeginDay(prev)
	}
}

func wantTitles(t *testing.T, svc *Service, day string, want ...string) {
	t.Helper()
	if got := titles(svc.TasksForDay(day)); got != strings.Join(want, ",") {
		t.Fatalf("%s has %q, want %q", day, got, want)
	}
}

func TestRescheduleTask(t *testing.T) {
	const today, tomorrow, monday = "2026-09-09", "2026-09-10", "2026-09-14"
	svc, _, next := newListEnv(t)
	svc.SetViewDay(tomorrow)
	svc.AddTask("取快递")
	svc.GoToday()
	svc.AddTask("交房租")
	report := *svc.AddTask("写周报")
	svc.AddTask("开会")
	svc.SetTaskAlarm(report.ID, "16:30")
	svc.AddSubtask(report.ID, "列提纲")

	undo, ok := svc.RescheduleTask(report.ID, tomorrow)
	if !ok {
		t.Fatal("the task was not moved")
	}
	wantTitles(t, svc, today, "开会", "交房租")
	wantTitles(t, svc, tomorrow, "写周报", "取快递")
	if moved := svc.TasksForDay(tomorrow)[0]; moved.ID != report.ID || moved.Alarm != "16:30" || len(moved.Subtasks) != 1 {
		t.Fatalf("the task arrived as %+v", moved)
	}

	// What was done to it there comes back with it, to its old place.
	svc.SetViewDay(tomorrow)
	svc.SetTaskTitle(report.ID, "写月报")
	if !undo() {
		t.Fatal("undo found nothing to take back")
	}
	wantTitles(t, svc, today, "开会", "写月报", "交房租")
	wantTitles(t, svc, tomorrow, "取快递")
	if undo() {
		t.Fatal("undo worked twice")
	}

	svc.GoToday()
	done := svc.TasksForDay(today)[0].ID
	svc.ToggleTask(done)
	for _, tc := range []struct{ name, id, day string }{
		{"a finished task", done, tomorrow},
		{"to the day it is on", report.ID, today},
		{"to a past day", report.ID, "2026-09-08"},
		{"to no day", report.ID, "2026-02-30"},
		{"a task of another day", svc.TasksForDay(tomorrow)[0].ID, monday},
	} {
		if _, ok := svc.RescheduleTask(tc.id, tc.day); ok {
			t.Errorf("moved %s", tc.name)
		}
	}

	// Carried over it says since when; on a day chosen for it, it has nothing to catch up with.
	next()
	carried := func() store.Task {
		ts := svc.TasksForDay(tomorrow)
		return ts[slices.IndexFunc(ts, func(t store.Task) bool { return t.ID == report.ID })]
	}
	if got := carried().RolledFrom; got != today {
		t.Fatalf("carried over from %q", got)
	}
	undo, _ = svc.RescheduleTask(report.ID, monday)
	if got := svc.TasksForDay(monday)[0]; got.ID != report.ID || got.RolledFrom != "" {
		t.Fatalf("on Monday the task is %+v", got)
	}
	undo()
	if got := carried().RolledFrom; got != today {
		t.Fatalf("after undo it is carried over from %q", got)
	}
}

func TestRescheduleRepeatingTask(t *testing.T) {
	const today, tomorrow = "2026-09-09", "2026-09-10"
	svc, _, next := newListEnv(t)
	svc.AddDaily("背单词")
	id := svc.Tasks()[0].ID

	undo, _ := svc.RescheduleTask(id, tomorrow)
	svc.SyncDaily()
	wantTitles(t, svc, today) // it doesn't come again today
	undo()
	svc.SyncDaily()
	wantTitles(t, svc, today, "背单词")

	svc.RescheduleTask(id, tomorrow)
	next()
	wantTitles(t, svc, tomorrow, "背单词") // it stands for the one of that day
	if got := svc.Tasks()[0]; got.ID != id || got.DailyID == "" {
		t.Fatalf("tomorrow has %+v", got)
	}

	// Left unfinished it stays behind. Taken along by hand it is a task next to the one of the day.
	next()
	svc.SetViewDay(tomorrow)
	if _, ok := svc.RescheduleTask(id, svc.TodayKey()); !ok {
		t.Fatal("the task was not moved")
	}
	ts := svc.TasksForDay(svc.TodayKey())
	if len(ts) != 2 || ts[0].ID != id || ts[0].DailyID != "" || ts[1].DailyID == "" {
		t.Fatalf("today has %+v", ts)
	}
}

func TestTasksOfTheWeek(t *testing.T) {
	svc, _, next := newListEnv(t)
	svc.AddDaily("站会纪要", 5, 3, 1)
	svc.AddDaily("写周报", 5)
	svc.AddDaily("打卡", 1, 2, 3, 4, 5)
	day := func(want ...string) {
		t.Helper()
		wantTitles(t, svc, svc.TodayKey(), want...)
	}
	finish := func(title string) {
		t.Helper()
		i := slices.IndexFunc(svc.Tasks(), func(t store.Task) bool { return t.Title == title })
		if i < 0 {
			t.Fatalf("%s: no %s among %q", svc.TodayKey(), title, titles(svc.Tasks()))
		}
		svc.ToggleTask(svc.Tasks()[i].ID)
	}
	day("站会纪要", "打卡") // Wednesday

	next() // Thursday: the unfinished one waits for Friday, that of a work day has a new one
	day("站会纪要", "打卡")
	if got := svc.Tasks()[0]; got.RolledFrom != "2026-09-09" || got.DailyID == "" {
		t.Fatalf("carried over: %+v", got)
	}

	next() // Friday
	day("站会纪要", "写周报", "打卡")
	wantTitles(t, svc, "2026-09-10", "站会纪要", "打卡") // both have their next one
	finish("站会纪要")

	next() // Saturday
	day("写周报", "打卡")
	next() // Sunday
	day("写周报", "打卡")
	if got := svc.Tasks()[0].RolledFrom; got != "2026-09-11" {
		t.Fatalf("carried over from %q", got)
	}
	finish("写周报")

	next() // Monday
	day("站会纪要", "打卡")
}

func TestChangeWeekdays(t *testing.T) {
	const wednesday, friday = "2026-09-09", "2026-09-11"
	svc, st, next := newListEnv(t)
	dt := svc.AddDaily("写周报")
	id := func() string {
		if ts := svc.TasksForDay(wednesday); len(ts) == 1 {
			return ts[0].ID
		}
		return ""
	}

	svc.SetDailyWeekdays(dt.ID, []int{5}, "")
	wantTitles(t, svc, wednesday) // it was there only because every day was chosen
	svc.SetDailyWeekdays(dt.ID, []int{3, 5}, "")
	wantTitles(t, svc, wednesday, "写周报")

	// A task something has been done with stays.
	for name, touch := range map[string]func() (undo func()){
		"alarm": func() func() { svc.SetTaskAlarm(id(), "09:30"); return func() { svc.SetTaskAlarm(id(), "") } },
		"title": func() func() {
			svc.SetTaskTitle(id(), "写月报")
			return func() { svc.SetTaskTitle(id(), "写周报") }
		},
		"finish": func() func() { svc.ToggleTask(id()); return func() { svc.ToggleTask(id()) } },
		"step": func() func() {
			sub := svc.AddSubtask(id(), "列提纲").ID
			return func() { svc.DeleteSubtask(id(), sub) }
		},
	} {
		undo := touch()
		svc.SetDailyWeekdays(dt.ID, []int{5}, "")
		if id() == "" {
			t.Fatalf("%s: the task has gone", name)
		}
		undo()
		svc.SetDailyWeekdays(dt.ID, []int{3, 5}, "")
	}
	svc.SetDailyWeekdays(dt.ID, []int{5}, id())
	if id() == "" {
		t.Fatal("the task the timer is on has gone")
	}
	svc.SetDailyWeekdays(dt.ID, []int{3, 5}, "")
	st.AddHistory(store.HistoryEntry{Day: wednesday, Phase: "focus", Result: "done", TaskID: id(), PlannedMinutes: 25,
		FinishedAt: "2026-09-09T02:00:00Z"})
	svc.SetDailyWeekdays(dt.ID, []int{5}, "")
	if id() == "" {
		t.Fatal("the task focused on has gone")
	}

	// One the user moved to a day stays there, and is renamed along.
	svc.RescheduleTask(id(), "2026-09-10")
	svc.RenameDaily(dt.ID, "写周报（周五）")
	wantTitles(t, svc, "2026-09-10", "写周报（周五）")
	next()
	svc.SetDailyWeekdays(dt.ID, []int{1}, "")
	wantTitles(t, svc, "2026-09-10", "写周报（周五）")
	next()
	wantTitles(t, svc, friday, "写周报（周五）")
}

// Until now it came every day and was never finished. As a task of the week it comes along, once.
func TestEveryDayBecomesOnceAWeek(t *testing.T) {
	svc, _, next := newListEnv(t)
	dt := svc.AddDaily("整理桌面")
	next()
	next() // Friday
	svc.SetDailyWeekdays(dt.ID, []int{1}, svc.Tasks()[0].ID)
	next()
	wantTitles(t, svc, svc.TodayKey(), "整理桌面")
	if got := svc.Tasks()[0].RolledFrom; got != "2026-09-11" {
		t.Fatalf("carried over from %q", got)
	}
}

func TestSortTasksOfALaterDay(t *testing.T) {
	svc, _, _ := newListEnv(t)
	tomorrow := dateutil.ShiftDay(svc.TodayKey(), 1)
	svc.SetViewDay(tomorrow)
	first := svc.AddTask("取快递").ID
	second := svc.AddTask("写周报").ID
	if !svc.MoveTask(first, second, false) {
		t.Fatal("the task was not moved")
	}
	wantTitles(t, svc, tomorrow, "取快递", "写周报")
}
