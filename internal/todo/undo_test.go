package todo

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

func TestDeletedStepComesBack(t *testing.T) {
	const today, tomorrow = "2026-09-09", "2026-09-10"
	svc, _, next := newListEnv(t)
	id := svc.AddTask("写周报").ID
	for _, title := range []string{"列提纲", "写正文", "发出去"} {
		svc.AddSubtask(id, title)
	}
	steps := func(day string) string {
		var out []string
		for _, tk := range svc.TasksForDay(day) {
			for _, sub := range tk.Subtasks {
				out = append(out, sub.Title)
			}
			if tk.Done {
				out = append(out, "(完成)")
			}
		}
		return strings.Join(out, ",")
	}
	sub := func(i int) string { return svc.TasksForDay(today)[0].Subtasks[i].ID }

	// Without its last open step the task is still to be done.
	svc.ToggleSubtask(id, sub(0))
	svc.ToggleSubtask(id, sub(2))
	undo, ok := svc.DeleteSubtask(id, sub(1))
	if got := steps(today); !ok || got != "列提纲,发出去" {
		t.Fatalf("after deleting: %v, %q", ok, got)
	}
	if !undo() || steps(today) != "列提纲,写正文,发出去" {
		t.Fatalf("after the undo: %q", steps(today))
	}

	// A finished task stays finished, and the undo finds the task where it has gone since.
	svc.ToggleSubtask(id, sub(1))
	svc.DeleteSubtask(id, sub(2))
	if got := steps(today); got != "列提纲,写正文,(完成)" {
		t.Fatalf("a step of a finished task: %q", got)
	}
	svc.ToggleTask(id)
	undo, _ = svc.DeleteSubtask(id, sub(0))
	next()
	if !undo() || steps(tomorrow) != "列提纲,写正文" {
		t.Fatalf("on the next day: %q", steps(tomorrow))
	}
	svc.DeleteTask(id)
	if undo() {
		t.Error("a step came back to a task that is gone")
	}
}

func TestDeletedTaskComesBackToday(t *testing.T) {
	const today, tomorrow = "2026-09-09", "2026-09-10"
	svc, _, next := newListEnv(t)
	open := svc.AddTask("写周报").ID
	done := svc.AddTask("取快递").ID
	svc.ToggleTask(done)
	a, i, _ := svc.DeleteTask(open)
	b, j, _ := svc.DeleteTask(done)
	next() // midnight passes before the undo is clicked
	svc.RestoreTask(today, b, j)
	svc.RestoreTask(today, a, i)
	wantTitles(t, svc, today, "取快递")
	wantTitles(t, svc, tomorrow, "写周报")
}

func TestRemovedRepeatComesBack(t *testing.T) {
	svc, _, _ := newListEnv(t)
	svc.AddDaily("喝水", dateutil.Repeat{})
	id := svc.AddDaily("倒垃圾", dateutil.Repeat{Weekdays: []int{1, 4}}).ID
	svc.AddDaily("读书", dateutil.Repeat{})
	svc.SetDailyAlarm(id, "21:00")
	names := func() string {
		var out []string
		for _, dt := range svc.DailyConfig().Tasks {
			out = append(out, dt.Title+dt.Alarm)
		}
		return strings.Join(out, ",")
	}
	undo, ok := svc.RemoveDaily(id)
	if !ok || names() != "喝水,读书" {
		t.Fatalf("after removing: %v, %q", ok, names())
	}
	undo()
	undo()
	if names() != "喝水,倒垃圾21:00,读书" {
		t.Fatalf("after the undo: %q", names())
	}
}

// TestRepeatWithAlarm: a repeating task rings each time, not only on the day the alarm was set.
func TestRepeatWithAlarm(t *testing.T) {
	const today, tomorrow = "2026-09-09", "2026-09-10"
	svc, _, next := newListEnv(t)
	id := svc.AddDaily("吃药", dateutil.Repeat{}).ID
	alarms := func(day string) string {
		var out []string
		for _, tk := range svc.TasksForDay(day) {
			out = append(out, tk.Title+tk.Alarm)
		}
		return strings.Join(out, ",")
	}
	taskOf := func(day string) string { return svc.TasksForDay(day)[0].ID }

	svc.SetTaskAlarm(today, taskOf(today), "8:30")
	svc.ToggleTask(taskOf(today))
	next()
	if got := alarms(tomorrow); got != "吃药08:30" {
		t.Fatalf("the next day has %q", got)
	}

	// Changed in the settings, the task that is there already follows, unless it has its own time.
	if !svc.SetDailyAlarm(id, "9:00") || alarms(tomorrow) != "吃药09:00" || alarms(today) != "吃药08:30" {
		t.Fatalf("after a change: today %q, tomorrow %q", alarms(today), alarms(tomorrow))
	}
	if svc.SetDailyAlarm(id, "25:00") || svc.SetDailyAlarm("nope", "9:00") {
		t.Error("took a time or a task that is none")
	}
	// A day where it was only left as it came has it go when it doesn't come on that day.
	svc.SetDailyRepeat(id, dateutil.Repeat{Weekdays: []int{1}}, "")
	if got := alarms(tomorrow); got != "" {
		t.Errorf("on a day it doesn't come on: %q", got)
	}
	svc.SetDailyRepeat(id, dateutil.Repeat{}, "")
	svc.SetTaskAlarm(tomorrow, taskOf(tomorrow), "")
	if got := svc.DailyConfig().Tasks[0].Alarm; got != "" {
		t.Errorf("cleared, it still comes with %q", got)
	}
}

// TestDateGoesBack: the computer's date was a month ahead for a while.
func TestDateGoesBack(t *testing.T) {
	now := time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)
	st := store.NewStore(t.TempDir(), nil)
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()
	svc := NewService(st, nil, func() time.Time { return now })
	svc.Load()
	svc.SetViewDay("2026-09-07")
	svc.AddTask("旧任务")
	svc.Init()
	svc.AddTask("今天的")
	planned := svc.AddTask("约好的").ID
	svc.RescheduleTask(svc.ViewDay(), planned, "2026-10-09")

	now = now.AddDate(0, 1, 0)
	svc.Init()
	wantTitles(t, svc, "2026-10-09", "今天的", "旧任务", "约好的")
	svc.SetViewDay("2026-10-09")
	svc.AddTask("那天加的")

	now = now.AddDate(0, -1, 0)
	svc.BeginDay("2026-10-09")
	wantTitles(t, svc, "2026-09-09", "今天的", "旧任务")
	wantTitles(t, svc, "2026-10-09", "那天加的", "约好的")
	if got := svc.TasksForDay("2026-09-09"); got[0].RolledFrom != "" || got[1].RolledFrom != "2026-09-07" {
		t.Errorf("carried over from %q and %q", got[0].RolledFrom, got[1].RolledFrom)
	}
}

// A change can be taken back after another one, or after midnight: the task may be on another day by then.
func TestTakenBackLater(t *testing.T) {
	const today, tomorrow = "2026-09-09", "2026-09-10" // a Wednesday
	everyDay := &dateutil.Repeat{}
	plain := func(t *testing.T, svc *Service, day string) {
		t.Helper()
		for _, task := range svc.TasksForDay(day) {
			if task.DailyID != "" {
				t.Errorf("%s of %s still is one of %s", task.Title, day, task.DailyID)
			}
		}
	}

	t.Run("a repeat, after the task was moved", func(t *testing.T) {
		svc, _, _ := newListEnv(t)
		id := svc.AddTask("倒垃圾").ID
		undo, _ := svc.RepeatTask(today, id, &dateutil.Repeat{Weekdays: []int{3}})
		svc.RescheduleTask(today, id, tomorrow)
		undo()
		wantTitles(t, svc, today)
		wantTitles(t, svc, tomorrow, "倒垃圾")
		plain(t, svc, tomorrow)
	})
	t.Run("a repeat, after midnight", func(t *testing.T) {
		svc, _, next := newListEnv(t)
		id := svc.AddTask("倒垃圾").ID
		svc.AddSubtask(id, "厨房")
		undo, _ := svc.RepeatTask(today, id, everyDay)
		next() // brings another one, with the step
		undo()
		wantTitles(t, svc, today)
		wantTitles(t, svc, tomorrow, "倒垃圾")
		plain(t, svc, tomorrow)
		if got := svc.TasksForDay(tomorrow)[0]; got.ID != id || got.RolledFrom != today || len(svc.DailyConfig().Tasks) != 0 {
			t.Errorf("tomorrow has %+v", got)
		}
	})
	t.Run("a repeat, after something was done with the next one", func(t *testing.T) {
		svc, _, next := newListEnv(t)
		id := svc.AddTask("倒垃圾").ID
		undo, _ := svc.RepeatTask(today, id, everyDay)
		svc.ToggleTask(id)
		next()
		svc.GoToday()
		svc.SetTaskNote(svc.Tasks()[0].ID, "先分类")
		undo()
		wantTitles(t, svc, today, "倒垃圾")
		wantTitles(t, svc, tomorrow, "倒垃圾")
		plain(t, svc, today)
		plain(t, svc, tomorrow)
	})
	t.Run("the end of a repeat, after midnight", func(t *testing.T) {
		svc, _, next := newListEnv(t)
		svc.AddDaily("背单词", dateutil.Repeat{})
		undo, _ := svc.RepeatTask(today, svc.Tasks()[0].ID, nil)
		next()
		undo()
		wantTitles(t, svc, tomorrow, "背单词")
	})
	t.Run("a move, after midnight", func(t *testing.T) {
		svc, _, next := newListEnv(t)
		svc.AddDaily("背单词", dateutil.Repeat{})
		back, _ := svc.RescheduleTask(today, svc.AddTask("写周报").ID, "2026-09-11")
		again, _ := svc.RescheduleTask(today, svc.Tasks()[0].ID, "2026-09-11")
		next()
		if !back() || !again() {
			t.Error("not taken back")
		}
		wantTitles(t, svc, "2026-09-11")
		if got := titles(svc.TasksForDay(tomorrow)); got != "写周报,背单词" {
			t.Errorf("tomorrow has %q", got)
		}
	})
}
