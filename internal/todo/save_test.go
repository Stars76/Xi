package todo

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

// Only the days that changed are saved, so this does everything the service can do in random order and
// compares what a restart finds with what was on the screen, each time.
func TestEveryChangeIsSaved(t *testing.T) {
	now := time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)
	dir := t.TempDir()
	st := store.NewStore(dir, nil)
	t.Cleanup(func() { _ = st.Flush() }) // no write may be pending when dir goes away
	st.Load()
	svc := NewService(st, nil, func() time.Time { return now })
	svc.Init()
	r := rand.New(rand.NewPCG(7, 9))
	day := func() string {
		if r.IntN(6) == 0 {
			return dateutil.Someday
		}
		return dateutil.ShiftDay(svc.TodayKey(), r.IntN(5)-3)
	}
	task := func(day string) store.Task {
		if ts := svc.TasksForDay(day); len(ts) > 0 {
			return ts[r.IntN(len(ts))]
		}
		return store.Task{}
	}
	step := func(t store.Task) string {
		if len(t.Subtasks) == 0 {
			return ""
		}
		return t.Subtasks[r.IntN(len(t.Subtasks))].ID
	}
	weekdays := func() []int { return [][]int{nil, {1, 2, 3, 4, 5}, {3}, {1, 5}}[r.IntN(4)] }
	var deleted, moved []func()
	ops := map[string]func(){
		"AddTask":    func() { svc.AddTask("写周报") },
		"AddSubtask": func() { svc.AddSubtask(task(svc.ViewDay()).ID, "列提纲") },
		"SetTaskTitle": func() {
			svc.SetTaskTitle(task(svc.ViewDay()).ID, []string{"读书", "跑步", "写信"}[r.IntN(3)])
		},
		"SetTaskNote": func() { svc.SetTaskNote(task(svc.ViewDay()).ID, []string{"", "带上电脑"}[r.IntN(2)]) },
		"AddSteps": func() {
			d := day()
			svc.AddSteps(d, task(d).ID, []string{"买票", "收拾行李"})
		},
		"AddTaskOn": func() {
			d := day()
			if tk := svc.AddTaskOn(d, "订票", ""); r.IntN(3) == 0 {
				svc.TakeBack(d, tk.ID)
			}
		},
		"NotDone": func() { svc.NotDone(svc.TodayKey(), task(svc.TodayKey()).ID) },
		"SetTaskAlarm": func() {
			d := day()
			svc.SetTaskAlarm(d, task(d).ID, []string{"", "09:30", "21:05"}[r.IntN(3)])
		},
		"SetSubTitle": func() {
			tk := task(svc.ViewDay())
			svc.SetSubTitle(tk.ID, step(tk), []string{"查资料", "打草稿"}[r.IntN(2)])
		},
		"ToggleTask":    func() { svc.ToggleTask(task(svc.ViewDay()).ID) },
		"ToggleSubtask": func() { tk := task(svc.ViewDay()); svc.ToggleSubtask(tk.ID, step(tk)) },
		"DeleteSubtask": func() { tk := task(svc.ViewDay()); svc.DeleteSubtask(tk.ID, step(tk)) },
		"ToggleTaskInDay": func() {
			d := day()
			svc.ToggleTaskInDay(d, task(d).ID)
		},
		"ToggleSubtaskInDay": func() {
			d := day()
			tk := task(d)
			svc.ToggleSubtaskInDay(d, tk.ID, step(tk))
		},
		"MoveTask":      func() { svc.MoveTask(task(svc.ViewDay()).ID, task(svc.ViewDay()).ID, r.IntN(2) == 0) },
		"MoveTaskIndex": func() { svc.MoveTaskIndex(r.IntN(4), r.IntN(4)) },
		"DeleteTask": func() {
			d := svc.ViewDay()
			if tk, i, ok := svc.DeleteTask(task(d).ID); ok {
				deleted = append(deleted, func() { svc.RestoreTask(d, tk, i) })
			}
		},
		"RestoreTask": func() {
			if n := len(deleted); n > 0 {
				deleted[n-1]()
				deleted = deleted[:n-1]
			}
		},
		"RescheduleTask": func() {
			from := day()
			if undo, ok := svc.RescheduleTask(from, task(from).ID, day()); ok {
				moved = append(moved, func() { undo() })
			}
		},
		"undo of RescheduleTask": func() {
			if n := len(moved); n > 0 {
				moved[n-1]()
				moved = moved[:n-1]
			}
		},
		"SetViewDay": func() { svc.SetViewDay(day()) },
		"ShiftView": func() {
			if svc.ViewDay() != dateutil.Someday { // which has no day after it
				svc.ShiftView(r.IntN(3) - 1)
			}
		},
		"GoToday":  svc.GoToday,
		"AddDaily": func() { svc.AddDaily("拉伸", dateutil.Repeat{Weekdays: weekdays()}) },
		"SetDailyRepeat": func() {
			if ds := svc.DailyConfig().Tasks; len(ds) > 0 {
				svc.SetDailyRepeat(ds[r.IntN(len(ds))].ID, dateutil.Repeat{Weekdays: weekdays()}, "")
			}
		},
		"RenameDaily": func() {
			if ds := svc.DailyConfig().Tasks; len(ds) > 0 {
				svc.RenameDaily(ds[r.IntN(len(ds))].ID, []string{"冥想", "喝水"}[r.IntN(2)])
			}
		},
		"RemoveDaily": func() {
			if ds := svc.DailyConfig().Tasks; len(ds) > 2 {
				svc.RemoveDaily(ds[r.IntN(len(ds))].ID)
			}
		},
		"RepeatTask": func() {
			on := []*dateutil.Repeat{nil, {Weekdays: weekdays()}, {MonthDay: 1 + r.IntN(31)}}[r.IntN(3)]
			d := day()
			if undo, ok := svc.RepeatTask(d, task(d).ID, on); ok && r.IntN(3) == 0 {
				undo()
			}
		},
		"SyncDaily": func() { svc.SyncDaily() },
		"Load":      svc.Load, // from here on the days are the store's own
		"BeginDay": func() {
			prev := svc.TodayKey()
			now = now.AddDate(0, 0, 1)
			svc.BeginDay(prev)
		},
	}
	names := make([]string, 0, len(ops))
	for name := range ops {
		names = append(names, name)
	}
	slices.Sort(names)

	tasks := func(days map[string]*store.DayBucket) map[string]store.DayBucket {
		out := map[string]store.DayBucket{}
		for k, b := range days {
			if len(b.Tasks)+len(b.DismissedDaily) > 0 {
				out[k] = *b
			}
		}
		return out
	}
	differ := func(a, b map[string]store.DayBucket) string {
		for k := range a {
			if !reflect.DeepEqual(a[k], b[k]) {
				return fmt.Sprintf("on %s\n%#v\n%#v", k, a[k], b[k])
			}
		}
		if len(a) != len(b) {
			return fmt.Sprintf("%d and %d days", len(a), len(b))
		}
		return ""
	}
	total := 0
	for i := range 1500 {
		name := names[r.IntN(len(names))]
		if name == "BeginDay" && r.IntN(4) > 0 {
			name = "AddTask"
		}
		shared := st.Tasks()
		before, _ := json.Marshal(shared)
		ops[name]()
		if after, _ := json.Marshal(shared); !bytes.Equal(before, after) {
			t.Fatalf("step %d, %s changed what others may be reading from the store:\n%s\n%s", i, name, before, after)
		}
		want := tasks(svc.Days())
		if d := differ(tasks(st.Tasks().Days), want); d != "" {
			t.Fatalf("step %d, %s: the store and the list have %s", i, name, d)
		}
		if i%100 > 0 {
			continue
		}
		if err := st.Flush(); err != nil {
			t.Fatal(err)
		}
		again := store.NewStore(dir, nil)
		again.Load()
		if d := differ(tasks(again.Tasks().Days), want); d != "" {
			t.Fatalf("step %d, %s: after a restart, and before, there is %s", i, name, d)
		}
		total = len(want)
	}
	if total < 10 {
		t.Fatalf("only %d days came to have tasks", total)
	}
}

// An untitled task can come from an imported file. Without its last step nothing would be left of it,
// which the store refuses together with all that is saved at the same time.
func TestUntitledTaskWithoutSteps(t *testing.T) {
	st := store.NewStore(t.TempDir(), nil)
	t.Cleanup(func() { _ = st.Flush() })
	st.Load()
	svc := NewService(st, nil, func() time.Time { return time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local) })
	st.SetJSON(store.KeyStateV2, store.FocusState{ViewDay: "2026-09-09", Days: map[string]*store.DayBucket{
		"2026-09-09": {Tasks: []store.Task{{ID: "a", Subtasks: []store.Subtask{{ID: "s", Title: "一步"}}}}},
	}})
	svc.Init()
	svc.DeleteSubtask("a", "s")
	svc.AddTask("新任务")
	if got := st.Tasks().Days["2026-09-09"].Tasks; len(got) != 2 || got[1].Title == "" {
		t.Fatalf("stored tasks: %+v", got)
	}
}

// A change for a task that is not there makes no day for it, which the store would not take.
func TestChangeOfNoTask(t *testing.T) {
	svc, st, _ := newListEnv(t)
	id := svc.AddTask("写周报").ID
	svc.AddSteps("", id, []string{"列提纲"})
	svc.AddSteps("2026-09-20", id, []string{"列提纲"})
	if n := len(svc.Days()); n != 1 {
		t.Errorf("there are %d days, want 1", n)
	}
	svc.AddTask("买菜")
	if got := titles(st.Tasks().Days["2026-09-09"].Tasks); got != "买菜,写周报" {
		t.Errorf("saved are %q", got)
	}
}

// What is typed about a task goes to it, though it has moved on by then.
func TestTypedForATaskThatMoved(t *testing.T) {
	const today, tomorrow = "2026-09-09", "2026-09-10"
	svc, _, _ := newListEnv(t)
	id := svc.AddTask("写周报").ID
	step := svc.AddSubtask(id, "列提纲").ID
	svc.RescheduleTask(today, id, tomorrow)
	if !svc.SetTaskTitle(id, "写月报") || !svc.SetTaskNote(id, "要点") || !svc.SetSubTitle(id, step, "列大纲") || svc.AddSubtask(id, "发出去") == nil {
		t.Error("not all of it was taken")
	}
	task := svc.TasksForDay(tomorrow)[0]
	if len(task.Subtasks) != 2 || task.Title+task.Note+task.Subtasks[0].Title+task.Subtasks[1].Title != "写月报要点列大纲发出去" {
		t.Errorf("tomorrow has %+v", task)
	}
	if svc.SetTaskTitle("gone", "写月报") || svc.SetTaskNote("gone", "要点") || svc.SetSubTitle(id, "gone", "列大纲") || svc.AddSubtask("gone", "发出去") != nil {
		t.Error("something was taken for what is not there")
	}
}
