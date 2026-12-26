package timer

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

func TestAlarmSchedulerDedupeAndReset(t *testing.T) {
	dir := t.TempDir()
	st := store.NewStore(dir, store.NewLogger(filepath.Join(dir, "logs")))
	// Cancel the debounced disk flush before TempDir cleanup runs, otherwise a late write races the removal.
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()

	now := time.Date(2026, 9, 9, 8, 29, 0, 0, time.Local)
	var fired []string
	sched := NewAlarmScheduler(st, nil, func(title, body string, _ []DueAlarm) {
		fired = append(fired, title)
	}, func() time.Time { return now })

	st.SetJSON(store.KeyStateV2, store.FocusState{
		ViewDay: "2026-09-09",
		Days: map[string]*store.DayBucket{
			"2026-09-09": {
				Tasks: []store.Task{
					{ID: "a", Title: "开会", Alarm: "08:30", Done: false, Subtasks: []store.Subtask{}},
					{ID: "b", Title: "已完成", Alarm: "08:30", Done: true, Subtasks: []store.Subtask{}},
				},
				DismissedDaily: map[string]bool{},
			},
		},
	})

	sched.Tick()
	if len(fired) != 0 {
		t.Fatalf("expected no alarm at 08:29, got %v", fired)
	}

	now = time.Date(2026, 9, 9, 8, 30, 10, 0, time.Local)
	sched.Tick()
	sched.Tick() // same minute dedupe
	if len(fired) != 1 || fired[0] != "⏰ 闹钟：开会" {
		t.Fatalf("expected single alarm for 开会, got %v", fired)
	}

	// Next day resets dedupe set
	now = time.Date(2026, 9, 10, 8, 30, 0, 0, time.Local)
	st.SetJSON(store.KeyStateV2, store.FocusState{
		ViewDay: "2026-09-10",
		Days: map[string]*store.DayBucket{
			"2026-09-10": {
				Tasks: []store.Task{
					{ID: "a", Title: "开会", Alarm: "08:30", Done: false, Subtasks: []store.Subtask{}},
				},
				DismissedDaily: map[string]bool{},
			},
		},
	})
	sched.Tick()
	if len(fired) != 2 {
		t.Fatalf("expected alarm to fire again next day, got %v", fired)
	}
}

// alarmRig runs an AlarmScheduler against a clock and tasks the test sets.
type alarmRig struct {
	*AlarmScheduler
	st    *store.Store
	now   time.Time
	notes [][2]string
}

func newAlarmRig(t *testing.T, now time.Time) *alarmRig {
	t.Helper()
	dir := t.TempDir()
	r := &alarmRig{st: store.NewStore(dir, store.NewLogger(filepath.Join(dir, "logs"))), now: now}
	t.Cleanup(func() { _ = r.st.Flush() })
	r.st.Load()
	r.AlarmScheduler = NewAlarmScheduler(r.st, nil, func(title, body string, _ []DueAlarm) {
		r.notes = append(r.notes, [2]string{title, body})
	}, func() time.Time { return r.now })
	return r
}

func (r *alarmRig) setTasks(days map[string][]store.Task) {
	state := store.FocusState{ViewDay: "2026-09-09", Days: map[string]*store.DayBucket{}}
	for day, tasks := range days {
		for i := range tasks {
			tasks[i].ID, tasks[i].Subtasks = tasks[i].Title, []store.Subtask{}
		}
		state.Days[day] = &store.DayBucket{Tasks: tasks, DismissedDaily: map[string]bool{}}
	}
	r.st.SetJSON(store.KeyStateV2, state)
}

// sleepUntil lets the time pass without a scan, then looks for alarms every 15 seconds for a while.
func (r *alarmRig) sleepUntil(now time.Time) {
	r.now = now
	for range 20 {
		r.Tick()
		r.now = r.now.Add(AlarmScanInterval)
	}
}

func (r *alarmRig) want(t *testing.T, notes ...[2]string) {
	t.Helper()
	if !slices.Equal(r.notes, notes) {
		t.Fatalf("notifications = %q, want %q", r.notes, notes)
	}
	r.notes = nil
}

func TestAlarmMissedDuringSleep(t *testing.T) {
	at := func(day, h, m, s int) time.Time { return time.Date(2026, 9, day, h, m, s, 0, time.Local) }
	r := newAlarmRig(t, at(9, 16, 29, 0))
	r.setTasks(map[string][]store.Task{"2026-09-09": {
		{Title: "交周报", Alarm: "16:30"}, {Title: "已完成", Alarm: "16:30", Done: true}, {Title: "很晚", Alarm: "23:00"},
	}})
	r.Tick()
	r.want(t)

	// Awake again a minute late the alarm is still on time, later it says when it was due.
	r.sleepUntil(at(9, 16, 31, 10))
	r.want(t, [2]string{"⏰ 闹钟：交周报", "到点了，该做「交周报」了。点开可以稍后再提醒"})

	r.setTasks(map[string][]store.Task{"2026-09-09": {{Title: "打电话", Alarm: "17:00"}}})
	r.sleepUntil(at(9, 17, 20, 0))
	r.want(t, [2]string{"⏰ 错过的闹钟：打电话", "原定 17:00，该做「打电话」了"})

	// Several at once make one notification, in the order of their times.
	r.setTasks(map[string][]store.Task{"2026-09-09": {
		{Title: "丁", Alarm: "18:40"}, {Title: "乙", Alarm: "18:20"}, {Title: "甲", Alarm: "18:10"}, {Title: "丙", Alarm: "18:30"},
	}})
	r.sleepUntil(at(9, 20, 0, 0))
	r.want(t, [2]string{"⏰ 错过了 4 个闹钟", "18:10 甲\n18:20 乙\n18:30 丙\n还有 1 个"})
}

func TestAlarmsAtTheSameTime(t *testing.T) {
	r := newAlarmRig(t, time.Date(2026, 9, 9, 8, 0, 0, 0, time.Local))
	r.setTasks(map[string][]store.Task{"2026-09-09": {{Title: "吃药", Alarm: "09:00"}, {Title: "开会", Alarm: "09:00"}, {Title: "喝水", Alarm: "08:30"}}})
	r.Tick()
	r.sleepUntil(time.Date(2026, 9, 9, 9, 0, 5, 0, time.Local))
	r.want(t,
		[2]string{"⏰ 错过的闹钟：喝水", "原定 08:30，该做「喝水」了"},
		[2]string{"⏰ 2 个闹钟到点了", "09:00 吃药\n09:00 开会"})
}

func TestAlarmMissedOvernight(t *testing.T) {
	at := func(day, h, m int) time.Time { return time.Date(2026, 9, day, h, m, 0, 0, time.Local) }
	missed := [2]string{"⏰ 错过的闹钟：交周报", "原定昨天 18:30，该做「交周报」了"}
	tasks := func(rolledFrom string) []store.Task {
		return []store.Task{{Title: "交周报", Alarm: "18:30", RolledFrom: rolledFrom}, {Title: "每日", Alarm: "18:30", DailyID: "d1"}}
	}

	// The alarm is found whether or not the task has been moved to the new day yet.
	for _, moved := range []bool{false, true} {
		r := newAlarmRig(t, at(9, 18, 0))
		r.setTasks(map[string][]store.Task{"2026-09-09": tasks("")})
		r.Tick()
		if moved {
			r.setTasks(map[string][]store.Task{"2026-09-10": tasks("2026-09-09")[:1]})
		}
		r.sleepUntil(at(10, 8, 0))
		r.want(t, missed)

		// It is still set for today.
		r.sleepUntil(at(10, 18, 30))
		r.want(t, [2]string{"⏰ 闹钟：交周报", "到点了，该做「交周报」了。点开可以稍后再提醒"})
	}

	// A task made in the morning has no alarm of yesterday.
	r := newAlarmRig(t, at(9, 18, 0))
	r.Tick()
	r.setTasks(map[string][]store.Task{"2026-09-10": tasks("")[:1]})
	r.sleepUntil(at(10, 8, 0))
	r.want(t)
}

func TestAlarmsNotReplayed(t *testing.T) {
	at := func(h, m int) time.Time { return time.Date(2026, 9, 9, h, m, 0, 0, time.Local) }
	r := newAlarmRig(t, at(12, 0))
	r.setTasks(map[string][]store.Task{"2026-09-09": {{Title: "早会", Alarm: "09:30"}, {Title: "午休", Alarm: "12:30"}}})

	// What was due before the app was opened stays silent,
	r.Tick()
	r.want(t)
	r.sleepUntil(at(12, 30))
	r.want(t, [2]string{"⏰ 闹钟：午休", "到点了，该做「午休」了。点开可以稍后再提醒"})

	// and setting the clock back and forth doesn't repeat what has been reported.
	r.sleepUntil(at(12, 0))
	r.sleepUntil(at(12, 30))
	r.sleepUntil(at(15, 0))
	r.want(t)
}

// An unfinished task of the week is on the list until the next one comes, and its alarm with it.
func TestAlarmOfARepeatingTask(t *testing.T) {
	at := func(day, h int) time.Time { return time.Date(2026, 9, day, h, 0, 0, 0, time.Local) }
	r := newAlarmRig(t, at(9, 12)) // Wednesday
	r.store.SetJSON(store.KeyDaily, store.DailyConfig{Tasks: []store.DailyTemplate{
		{ID: "d1", Title: "站会纪要", Repeat: dateutil.Repeat{Weekdays: []int{1, 3}}}, {ID: "d2", Title: "打卡"},
	}})
	r.setTasks(map[string][]store.Task{"2026-09-09": {
		{Title: "站会纪要", Alarm: "18:00", DailyID: "d1"}, {Title: "打卡", Alarm: "18:00", DailyID: "d2"},
		{Title: "没有模板了", Alarm: "18:00", DailyID: "d3"},
	}})
	r.Tick()
	r.sleepUntil(at(10, 18))
	r.want(t, [2]string{"⏰ 闹钟：站会纪要", "到点了，该做「站会纪要」了。点开可以稍后再提醒"})
	r.sleepUntil(at(14, 18)) // Monday has its own
	r.want(t)
}

// TestAlarmOnANewDay: the computer wakes up on a new day, whose repeating tasks aren't there yet.
func TestAlarmOnANewDay(t *testing.T) {
	at := func(day, h, m, s int) time.Time { return time.Date(2026, 9, day, h, m, s, 0, time.Local) }
	r := newAlarmRig(t, at(9, 23, 0, 0))
	daily := store.DailyConfig{Tasks: []store.DailyTemplate{
		{ID: "d1", Title: "吃药", Alarm: "08:30"}, {ID: "d2", Title: "周一的", Repeat: dateutil.Repeat{Weekdays: []int{1}}, Alarm: "08:30"}, {ID: "d3", Title: "没有闹钟"},
	}}
	r.st.SetJSON(store.KeyDaily, daily)
	r.Tick()
	r.want(t)

	r.now = at(10, 8, 30, 20)
	r.Tick()
	r.want(t, [2]string{"⏰ 闹钟：吃药", "到点了，该做「吃药」了。点开可以稍后再提醒"})
	r.setTasks(map[string][]store.Task{"2026-09-10": {{Title: "吃药", DailyID: "d1", Alarm: "08:30"}}})
	r.sleepUntil(at(10, 8, 30, 35))
	r.want(t)

	// Done or taken off the list, it is quiet.
	r.sleepUntil(at(10, 23, 0, 0))
	r.setTasks(map[string][]store.Task{"2026-09-11": {{Title: "吃药", DailyID: "d1", Alarm: "08:30", Done: true}}})
	r.sleepUntil(at(11, 8, 31, 0))
	r.want(t)
}

func TestAlarmOnceMore(t *testing.T) {
	at := func(h, m, s int) time.Time { return time.Date(2026, 9, 9, h, m, s, 0, time.Local) }
	r := newAlarmRig(t, at(16, 39, 0))
	r.setTasks(map[string][]store.Task{"2026-09-09": {
		{Title: "交周报", Alarm: "16:30", Snooze: "2026-09-09 16:40"}, {Title: "买菜", Alarm: "18:00", Snooze: "2026-09-09 16:40", Done: true},
	}})
	r.Tick()
	r.want(t)
	r.sleepUntil(at(16, 40, 5))
	r.want(t, [2]string{"⏰ 闹钟：交周报", "到点了，该做「交周报」了。点开可以稍后再提醒"})

	// Past midnight the task has gone on to the new day.
	r.now = at(23, 58, 0)
	r.setTasks(map[string][]store.Task{"2026-09-09": {{Title: "交周报", Alarm: "16:30", Snooze: "2026-09-10 00:05"}}})
	r.Tick()
	r.want(t)
	r.setTasks(map[string][]store.Task{"2026-09-10": {{Title: "交周报", Alarm: "16:30", Snooze: "2026-09-10 00:05", RolledFrom: "2026-09-09"}}})
	r.sleepUntil(at(24, 5, 5))
	r.want(t, [2]string{"⏰ 闹钟：交周报", "到点了，该做「交周报」了。点开可以稍后再提醒"})

	// Two reminders of a task that both passed are one.
	r.now = at(24, 10, 0)
	r.setTasks(map[string][]store.Task{"2026-09-10": {{Title: "开会", Alarm: "09:00", Snooze: "2026-09-10 08:50"}}})
	r.Tick()
	r.sleepUntil(at(34, 0, 0))
	r.want(t, [2]string{"⏰ 错过的闹钟：开会", "原定 09:00，该做「开会」了"})
}
