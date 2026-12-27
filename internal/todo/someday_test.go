package todo

import (
	"testing"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
)

func TestTasksWithoutADay(t *testing.T) {
	const today, someday = "2026-09-09", dateutil.Someday
	svc, _, next := newListEnv(t)
	id := svc.AddTaskOn(today, "学吉他", "16:30").ID
	svc.AddTask("买菜")

	// There it neither rings nor comes back, and one step back has all of it again.
	undo, ok := svc.RescheduleTask(svc.ViewDay(), id, someday)
	if later := svc.TasksForDay(someday); !ok || len(later) != 1 || later[0].Alarm != "" {
		t.Fatalf("put off: %v, %+v", ok, later)
	}
	if !undo() || svc.TasksForDay(today)[1].Alarm != "16:30" {
		t.Fatalf("back again: %+v", svc.TasksForDay(today))
	}
	svc.RepeatTask(today, id, &dateutil.Repeat{})
	undo, _ = svc.RescheduleTask(svc.ViewDay(), id, someday)
	if later := svc.TasksForDay(someday); later[0].DailyID != "" {
		t.Fatalf("it still comes back: %+v", later)
	}
	undo()
	if svc.TasksForDay(today)[1].DailyID == "" {
		t.Fatal("it has forgotten how it comes back")
	}
	svc.RepeatTask(today, id, nil)
	svc.RescheduleTask(svc.ViewDay(), id, someday)

	// It waits there, however many days go by.
	next()
	next()
	wantTitles(t, svc, someday, "学吉他")
	wantTitles(t, svc, "2026-09-11", "买菜")

	// Done, it is a task of the day it was done on.
	svc.SetViewDay(someday)
	if done, ok := svc.ToggleTask(id); !done || !ok {
		t.Fatalf("checked off: %v, %v", done, ok)
	}
	wantTitles(t, svc, someday)
	wantTitles(t, svc, "2026-09-11", "学吉他", "买菜")
	if !svc.TasksForDay("2026-09-11")[0].Done {
		t.Fatal("it is not done there")
	}
	if !svc.NotDone("2026-09-11", id) || svc.NotDone("2026-09-11", id) {
		t.Fatal("taken back other than once")
	}
	wantTitles(t, svc, someday, "学吉他")
	if svc.TasksForDay(someday)[0].Done {
		t.Fatal("it is still done")
	}

	// The last step does it, too.
	svc.AddSteps(someday, id, []string{"买琴", "找老师"})
	steps := svc.TasksForDay(someday)[0].Subtasks
	svc.ToggleSubtask(id, steps[0].ID)
	wantTitles(t, svc, someday, "学吉他")
	if just, _, _ := svc.ToggleSubtask(id, steps[1].ID); !just {
		t.Fatal("the last step does not finish it")
	}
	wantTitles(t, svc, someday)
	wantTitles(t, svc, "2026-09-11", "学吉他", "买菜")
}

// A task that comes back has its note and its steps with it, to be done again.
func TestStepsComeBack(t *testing.T) {
	svc, _, next := newListEnv(t)
	svc.AddDaily("晨间", dateutil.Repeat{})
	id := svc.Tasks()[0].ID
	svc.AddSteps("2026-09-09", id, []string{"喝水", "拉伸"})
	svc.SetTaskNote(id, "\n不看手机 ")
	svc.ToggleSubtask(id, svc.Tasks()[0].Subtasks[0].ID)

	next()
	got := svc.Tasks()
	if len(got) != 1 || got[0].ID == id || got[0].Note != "不看手机" || len(got[0].Subtasks) != 2 {
		t.Fatalf("the next day has %+v", got)
	}
	for i, title := range []string{"喝水", "拉伸"} {
		if s := got[0].Subtasks[i]; s.Title != title || s.Done || s.ID == "" {
			t.Errorf("step %d is %+v", i, s)
		}
	}
	// It is as it came: with other days to come on it is off today's list.
	svc.SetDailyRepeat(got[0].DailyID, dateutil.Repeat{Weekdays: []int{1}}, "")
	wantTitles(t, svc, "2026-09-10")
	svc.SetDailyRepeat(got[0].DailyID, dateutil.Repeat{}, "")
	again := svc.Tasks()
	svc.ToggleSubtask(again[0].ID, again[0].Subtasks[1].ID)
	svc.SetDailyRepeat(got[0].DailyID, dateutil.Repeat{Weekdays: []int{1}}, "")
	wantTitles(t, svc, "2026-09-10", "晨间") // something has been done with it
}

func TestTakeBack(t *testing.T) {
	svc, _, _ := newListEnv(t)
	id := svc.AddTaskOn("2026-09-12", "爬山", "").ID
	svc.AddTaskOn("2026-09-12", "野餐", "")
	svc.TakeBack("2026-09-12", id)
	svc.TakeBack("2026-09-12", id)
	wantTitles(t, svc, "2026-09-12", "野餐")
}

func TestNoteInTheFile(t *testing.T) {
	svc, st, _ := newListEnv(t)
	svc.SetTaskNote(svc.AddTask("开会").ID, "会议号 482\n带电脑")
	if err := st.Flush(); err != nil {
		t.Fatal(err)
	}
	again := store.NewStore(st.Dir(), nil)
	again.Load()
	svc = NewService(again, nil, svc.now)
	svc.Load()
	if got := svc.Tasks(); len(got) != 1 || got[0].Note != "会议号 482\n带电脑" {
		t.Fatalf("read %+v", got)
	}
}
