package uiapp

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// rungApp is the list of a Wednesday at 16:30, when the alarms of the tasks titled are due.
func rungApp(t *testing.T, titles ...string) (*App, *shotClock, *ui.Tester) {
	t.Helper()
	c := &shotClock{wall: time.Date(2026, 9, 9, 16, 29, 50, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	for _, s := range titles {
		a.Todo.AddTaskOn(a.Todo.TodayKey(), s, "16:30")
	}
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	a.Alarm.Tick()
	letPass(a, c, tt, 10*time.Second)
	return a, c, tt
}

// letPass lets time pass, with a look at the alarms at its end.
func letPass(a *App, c *shotClock, tt *ui.Tester, d time.Duration) {
	c.advance(d)
	a.Alarm.Tick()
	tt.Advance(time.Second)
	tt.Frame()
}

// wantRung expects the strip to be about title, with what comes before it: "16:30 的提醒：写周报".
func wantRung(t *testing.T, tt *ui.Tester, want string) {
	t.Helper()
	var got string
	for _, el := range tt.AccessAll() {
		if strings.Contains(el.Name, " 的提醒：") {
			got = el.Name
		}
	}
	if got != want {
		t.Fatalf("the strip is %q, want %q", got, want)
	}
}

// named counts what is called name.
func named(tt *ui.Tester, name string) (n int) {
	for _, el := range tt.AccessAll() {
		if el.Name == name {
			n++
		}
	}
	return n
}

func TestAlarmStaysUntilItIsAnswered(t *testing.T) {
	a, c, tt := rungApp(t, "写周报", "买菜")
	wantRung(t, tt, "16:30 的提醒：写周报")
	wantTexts(t, tt, "还有 1 个")
	clickAll(t, tt, "日历")
	letPass(a, c, tt, 3*time.Hour)
	wantRung(t, tt, "16:30 的提醒：写周报") // on every page, for as long as it takes

	clickAll(t, tt, "在列表里看 写周报")
	if a.activeOverlay != "" || a.foundTaskID == "" {
		t.Error("the title does not lead to the task")
	}
	clickAll(t, tt, "知道了")
	wantRung(t, tt, "16:30 的提醒：买菜")
	if hasText(tt, "还有 1 个") {
		t.Error("the one that is left is counted twice")
	}

	clickNamed(t, tt, "完成 买菜")
	wantRung(t, tt, "")
	wantTexts(t, tt, "已完成「买菜」")
	clickAll(t, tt, "撤销")
	if done, all := a.todayCount(); done != 0 || all != 2 {
		t.Errorf("%d of %d tasks are done", done, all)
	}
}

func TestAlarmThatIsSettledElsewhere(t *testing.T) {
	a, _, tt := rungApp(t, "写周报", "买菜", "寄快递")
	day := a.Todo.TodayKey()
	tasks := a.Todo.Tasks()
	a.Todo.ToggleTask(tasks[0].ID)
	a.Todo.SetTaskAlarm(day, tasks[1].ID, "18:00")
	tt.Frame()
	wantRung(t, tt, "16:30 的提醒："+tasks[2].Title)
	a.Todo.DeleteTask(tasks[2].ID)
	tt.Frame()
	wantRung(t, tt, "")
}

func TestAlarmOnceMore(t *testing.T) {
	a, c, tt := rungApp(t, "写周报")
	clickAll(t, tt, "稍后提醒", "10 分钟后，16:40")
	wantRung(t, tt, "")
	wantTexts(t, tt, "16:40 再提醒「写周报」", "16:40", "再提醒")
	if hasText(tt, "16:30") {
		t.Error("the task still shows the time that is over")
	}

	clickAll(t, tt, "撤销")
	wantRung(t, tt, "16:30 的提醒：写周报")
	if a.Todo.Tasks()[0].Snooze != "" {
		t.Error("the task still reminds")
	}
	tt.Advance(time.Second)
	clickAll(t, tt, "稍后提醒", "30 分钟后，17:00")
	letPass(a, c, tt, 29*time.Minute)
	wantRung(t, tt, "")
	letPass(a, c, tt, time.Minute)
	wantRung(t, tt, "17:00 的提醒：写周报")
	letPass(a, c, tt, time.Minute)
	clickAll(t, tt, "知道了")
	letPass(a, c, tt, time.Minute)
	wantRung(t, tt, "") // it reminds once

	if task := a.Todo.Tasks()[0]; task.Alarm != "16:30" {
		t.Errorf("the alarm of the task has become %s", task.Alarm)
	}
}

func TestAlarmPutOffUntilTomorrow(t *testing.T) {
	a, c, tt := rungApp(t, "写周报")
	clickAll(t, tt, "稍后提醒", "推到明天")
	wantRung(t, tt, "")
	clickAll(t, tt, "撤销")
	wantRung(t, tt, "16:30 的提醒：写周报")
	tt.Advance(time.Second)
	clickAll(t, tt, "稍后提醒", "推到明天")
	if tomorrow := a.Todo.TasksForDay("2026-09-10"); len(tomorrow) != 1 || tomorrow[0].Alarm != "16:30" {
		t.Errorf("tomorrow: %+v", tomorrow)
	}
	c.advance(16 * time.Hour) // with the window closed
	a.beginDay("2026-09-09")
	tt.Frame()
	wantRung(t, tt, "")
}

func TestAlarmStartsARound(t *testing.T) {
	a, _, tt := rungApp(t, "写周报", "买菜")
	a.Timer.StartTask(a.Todo.Tasks()[0].ID, a.Todo.TodayKey(), false)
	a.Timer.Command("reset") // which keeps the task
	clickAll(t, tt, "日历")
	clickDay(t, tt, "9月20日")
	clickAll(t, tt, "开始专注")
	if s := a.Timer.Snapshot().Timer; s.Task == nil || s.Task.Title != "写周报" || s.Idle || a.activeOverlay != "focus" {
		t.Fatalf("the round is %+v, on the page %q", s, a.activeOverlay)
	}
	wantRung(t, tt, "16:30 的提醒：买菜")
	press(tt, 0, ui.KeyEscape)
	if got := a.Todo.ViewDay(); a.activeOverlay != "" || got != "2026-09-09" {
		t.Errorf("back from the clock, there is the page %q with the list of %s", a.activeOverlay, got)
	}
}

// A repeating task keeps its time on the days to come.
func TestAlarmOnceMoreForADaily(t *testing.T) {
	a, c, tt := rungApp(t)
	dt := a.Todo.AddDaily("吃药", dateutil.Repeat{})
	a.Todo.SetDailyAlarm(dt.ID, "16:40")
	letPass(a, c, tt, 10*time.Minute)
	clickAll(t, tt, "稍后提醒", "1 小时后，17:40")
	if at := a.Todo.DailyConfig().Tasks[0].Alarm; at != "16:40" {
		t.Errorf("it reminds at %s from now on", at)
	}
	letPass(a, c, tt, time.Hour)
	wantTexts(t, tt, "吃药", "稍后提醒")
}

// While the computer slept the day has changed, and with it the list the task is in.
func TestAlarmOfYesterday(t *testing.T) {
	a, c, tt := rungApp(t, "写周报")
	clickAll(t, tt, "知道了")
	a.Todo.SetTaskAlarm(a.Todo.TodayKey(), a.Todo.Tasks()[0].ID, "22:00")
	c.advance(15 * time.Hour)
	a.Alarm.Tick()
	tt.Frame()
	wantRung(t, tt, "昨天 22:00 的提醒：写周报")
	a.beginDay("2026-09-09")
	tt.Frame()
	wantRung(t, tt, "昨天 22:00 的提醒：写周报")
	clickNamed(t, tt, "完成 写周报")
	wantRung(t, tt, "")
	if !a.Todo.Tasks()[0].Done {
		t.Error("it is not done")
	}
}

// A repeating task stays on its day when the next one comes, and so does what the strip does about it.
func TestAlarmOfYesterdaysDaily(t *testing.T) {
	a, c, tt := rungApp(t)
	a.Todo.SetDailyAlarm(a.Todo.AddDaily("吃药", dateutil.Repeat{}).ID, "22:00")
	letPass(a, c, tt, 6*time.Hour)
	c.advance(9 * time.Hour)
	a.beginDay("2026-09-09")
	tt.Frame()
	wantRung(t, tt, "昨天 22:00 的提醒：吃药")
	if n := named(tt, "开始专注"); n != 1 {
		t.Errorf("there is 开始专注 %d times, want only that of the clock", n)
	}
	clickNamed(t, tt, "完成 吃药")
	wantRung(t, tt, "")
	if a.Todo.TasksForDay("2026-09-10")[0].Done || !a.Todo.TasksForDay("2026-09-09")[0].Done {
		t.Error("not the one of yesterday is done")
	}
}

// The computer wakes up on a new day whose list is not there yet.
func TestAlarmBeforeTheDayBegins(t *testing.T) {
	a, c, tt := rungApp(t)
	a.Todo.SetDailyAlarm(a.Todo.AddDaily("吃药", dateutil.Repeat{}).ID, "08:00")
	c.advance(16 * time.Hour)
	a.Alarm.Tick()
	tt.Frame()
	a.beginDay("2026-09-09")
	tt.Frame()
	wantRung(t, tt, "08:00 的提醒：吃药")
	letPass(a, c, tt, time.Hour)
	letPass(a, c, tt, 23*time.Hour) // the next one takes its place
	a.beginDay("2026-09-10")
	tt.Frame()
	wantRung(t, tt, "08:00 的提醒：吃药")
	if hasText(tt, "还有 1 个") {
		t.Error("yesterday's is still there")
	}
}

func TestAlarmOnceMoreAfterMidnight(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 23, 29, 50, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Todo.SetDailyAlarm(a.Todo.AddDaily("吃药", dateutil.Repeat{}).ID, "23:30")
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	a.Alarm.Tick()
	letPass(a, c, tt, 10*time.Second)
	wantRung(t, tt, "23:30 的提醒：吃药")
	clickAll(t, tt, "稍后提醒", "1 小时后，00:30")
	c.advance(45 * time.Minute)
	a.beginDay("2026-09-09")
	letPass(a, c, tt, 0)
	wantRung(t, tt, "")
	letPass(a, c, tt, 15*time.Minute)
	wantRung(t, tt, "00:30 的提醒：吃药")
}

func TestAlarmInTheFloatingWindow(t *testing.T) {
	a, _, _ := rungApp(t)
	a.Todo.AddTaskOn(a.Todo.TodayKey(), "写周报", "16:30")
	task := a.Todo.Tasks()[0]
	a.alarmDue("⏰ 闹钟：写周报", "", []timer.DueAlarm{{Task: store.Task{ID: task.ID, Alarm: "16:30"}, At: a.now()}})
	if len(a.pending) != 0 {
		t.Error("a message about what the strip shows")
	}
	a.goDay("2026-09-12")
	a.showRung()
	if a.Todo.ViewDay() != a.Todo.TodayKey() || a.foundTaskID != task.ID {
		t.Error("the notification does not lead to the task")
	}
}

func TestFirstTask(t *testing.T) {
	a, tt := listApp(t, 1060, 780)
	wantTexts(t, tt, "从一句话开始", "还没有任务")
	clickAll(t, tt, "明天下午3点交周报")
	wantTexts(t, tt, "明天 周四 · 15:00 提醒")
	press(tt, 0, ui.KeyEnter)
	if tomorrow := a.Todo.TasksForDay("2026-09-10"); len(tomorrow) != 1 || tomorrow[0].Title != "交周报" {
		t.Fatalf("tomorrow: %+v", tomorrow)
	}
	wantTexts(t, tt, "今天还没有任务") // no longer new to it
}
