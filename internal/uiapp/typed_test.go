package uiapp

import (
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// noteOf returns the note of the task titled, on whatever day it is.
func noteOf(a *App, title string) string {
	for _, day := range a.Todo.Days() {
		for _, task := range day.Tasks {
			if task.Title == title {
				return task.Note
			}
		}
	}
	return "nothing: the task is gone"
}

// Whatever happens to a task, and to the app, what is being typed about it is kept, and does not stand in the way
// of the shortcuts once it is out of sight.
func TestTypedIsKept(t *testing.T) {
	later := func(t *testing.T, tt *ui.Tester) { tt.Advance(time.Second) }
	for _, tc := range []struct {
		name, day string
		do        func(t *testing.T, a *App, tt *ui.Tester)
	}{
		{"put off", "2026-09-09", func(t *testing.T, a *App, tt *ui.Tester) { chooseMenu(t, tt, "开周会", "推到明天") }},
		{"put aside", "2026-09-09", func(t *testing.T, a *App, tt *ui.Tester) { chooseMenu(t, tt, "开周会", "放到以后再说") }},
		{"for today", dateutil.Someday, func(t *testing.T, a *App, tt *ui.Tester) { clickAll(t, tt, "今天做 开周会") }},
		{"done", "2026-09-09", func(t *testing.T, a *App, tt *ui.Tester) { clickAll(t, tt, "完成 开周会") }},
		{"done with its last step", "2026-09-09", func(t *testing.T, a *App, tt *ui.Tester) { clickAll(t, tt, "步骤 第一步") }},
		{"folded", "2026-09-09", func(t *testing.T, a *App, tt *ui.Tester) { clickAll(t, tt, "开周会") }},
		{"deleted, and taken back", "2026-09-09", func(t *testing.T, a *App, tt *ui.Tester) {
			chooseMenu(t, tt, "开周会", "删除任务")
			undoLatest(t, tt)
		}},
		{"the app ends", "2026-09-09", func(t *testing.T, a *App, tt *ui.Tester) { a.savedForQuit(false) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, tt := listApp(t, 1060, 780)
			id := a.Todo.AddTaskOn(tc.day, "开周会", "").ID
			a.Todo.AddSteps(tc.day, id, []string{"第一步"})
			a.goDay(tc.day)
			tt.Frame()
			chooseMenu(t, tt, "开周会", "写备注")
			tt.Type("会议号 482")
			tt.Frame()
			tc.do(t, a, tt)
			later(t, tt)
			if press(tt, ui.Ctrl, ui.Key2); a.activeOverlay != "focus" {
				t.Error("Ctrl+2 does nothing")
			}
			if got := noteOf(a, "开周会"); got != "会议号 482" {
				t.Errorf("the note is %q", got)
			}
		})
	}
}

// At midnight one goes on writing about a task that comes along, and what was written about another is kept.
func TestTypingOverMidnight(t *testing.T) {
	for _, done := range []bool{false, true} {
		c := &shotClock{wall: time.Date(2026, 9, 9, 23, 59, 0, 0, time.Local)}
		a := newClockApp(t, t.TempDir(), c)
		tt := ui.NewTester(a.MainView, 1060, 780)
		id := a.Todo.AddTask("复盘").ID
		if done {
			a.Todo.ToggleTask(id)
			a.doneGroupOpen = true
		}
		tt.Frame()
		chooseMenu(t, tt, "复盘", "写备注")
		tt.Type("今天")
		tt.Frame()
		c.advance(2 * time.Minute)
		a.beginDay("2026-09-09")
		tt.Frame()
		if done {
			if got := noteOf(a, "复盘"); got != "今天" || a.noteTaskID != "" {
				t.Errorf("the note of the one that is done is %q", got)
			}
			continue
		}
		tt.Type("很顺利")
		press(tt, ui.Ctrl, ui.KeyEnter)
		if got := a.Todo.Tasks(); len(got) != 1 || got[0].Note != "今天很顺利" {
			t.Errorf("the new day has %+v", got)
		}
	}
}

// Nine o'clock on another day is in the morning, however late it is now.
func TestHoursOfAnotherDay(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 20, 0, 0, 0, time.Local)} // a Wednesday
	a := newClockApp(t, t.TempDir(), c)
	tt := ui.NewTester(a.MainView, 1060, 780)
	alarm := func(tasks []store.Task) string {
		if len(tasks) == 0 {
			return "nothing"
		}
		return tasks[0].Alarm
	}
	tt.Frame()
	for _, tc := range []struct{ day, line, on, want string }{
		{"2026-09-09", "9点开会", "2026-09-09", "21:00"},
		{"2026-09-09", "明天9点开会", "2026-09-10", "09:00"},
		{"2026-09-11", "9点开会", "2026-09-11", "09:00"},
		{dateutil.Someday, "9点开会", "2026-09-09", "21:00"},
	} {
		a.goDay(tc.day)
		tt.Frame()
		typeTask(t, tt, tc.line)
		press(tt, 0, ui.KeyEnter)
		if got := alarm(a.Todo.TasksForDay(tc.on)); got != tc.want {
			t.Errorf("%s on the list of %s is at %s, want %s", tc.line, tc.day, got, tc.want)
		}
	}

	// In the popover it goes by the day that is chosen there, and by none for what comes back.
	for _, tc := range []struct{ choose, on, want string }{
		{"明天", "2026-09-10", "09:00"}, {"完成", "2026-09-09", "21:00"}, {"每天", "2026-09-09", "09:00"},
	} {
		a.goDay("2026-09-09")
		id := a.Todo.AddTask("复诊").ID
		tt.Frame()
		tt.Advance(time.Second) // for the lines below to make room
		chooseMenu(t, tt, "复诊", "日期、闹钟与重复…")
		tt.Frame()
		clickAll(t, tt, "闹钟时间")
		tt.Type("9点")
		tt.Frame()
		if clickNamed(t, tt, tc.choose); a.plan.task != "" {
			clickNamed(t, tt, "完成")
		}
		if day, task, _ := a.Todo.Find(id); day != tc.on || task.Alarm != tc.want {
			t.Errorf("with %s it is on %s at %q, want %s at %s", tc.choose, day, task.Alarm, tc.on, tc.want)
		}
		tt.Advance(time.Second)
		a.Todo.DeleteTask(id)
		tt.Frame()
	}

	openSettings(a, setDailies)
	tt.Frame()
	clickAll(t, tt, "新重复任务")
	tt.Type("吃药 9点")
	press(tt, 0, ui.KeyEnter)
	if got := a.Todo.DailyConfig().Tasks; len(got) == 0 || got[len(got)-1].Alarm != "09:00" {
		t.Errorf("the repeating task is %+v", got)
	}
}

// The word that is no date is a part of the title, but not of another line.
func TestNotADate(t *testing.T) {
	a, tt := listApp(t, 1060, 780)
	typeTask(t, tt, "明天日报社采访")
	clickAll(t, tt, "识别出：明天 周四")
	tt.Type("稿")
	tt.Frame()
	if tt.HasText("明天 周四") {
		t.Error("it is a date again")
	}
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("后天交周报")
	tt.Frame()
	wantTexts(t, tt, "后天 周五")
	press(tt, 0, ui.KeyEnter)
	if got := onDay(a, "2026-09-11"); got != "交周报" {
		t.Errorf("the day after tomorrow has %q", got)
	}
	typeTask(t, tt, "明天日报社采访")
	wantTexts(t, tt, "明天 周四") // not of the next one
	clickAll(t, tt, "识别出：明天 周四")
	press(tt, 0, ui.KeyEnter)
	wantTasks(t, a, "明天日报社采访")
}
