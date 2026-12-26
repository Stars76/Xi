package uiapp

import (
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

const rungLine = "16:30 的提醒："

func wantRung(t *testing.T, tt *ui.Tester, title string) {
	t.Helper()
	var got string
	for _, el := range tt.AccessAll() {
		if len(el.Name) > len(rungLine) && el.Name[:len(rungLine)] == rungLine {
			got = el.Name[len(rungLine):]
		}
	}
	if got != title {
		t.Fatalf("the strip is about %q, want %q", got, title)
	}
}

func TestAlarmStaysUntilItIsAnswered(t *testing.T) {
	a, c, tt := rungApp(t, "写周报", "买菜")
	wantRung(t, tt, "写周报")
	wantTexts(t, tt, "还有 1 个")
	clickAll(t, tt, "日历")
	letPass(a, c, tt, 3*time.Hour)
	wantRung(t, tt, "写周报") // on every page, for as long as it takes

	clickAll(t, tt, "在列表里看 写周报")
	if a.activeOverlay != "" || a.foundTaskID == "" {
		t.Error("the title does not lead to the task")
	}
	clickAll(t, tt, "知道了")
	wantRung(t, tt, "买菜")
	if hasText(tt, "还有 1 个") {
		t.Error("the one that is left is counted twice")
	}

	place(t, tt, "完成 买菜")
	for _, el := range tt.AccessAll() {
		if el.Name == "完成 买菜" { // the first is the strip's, above the list
			tt.ClickAt(el.Bounds.X+5, el.Bounds.Y+5)
			break
		}
	}
	tt.Frame()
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
	wantRung(t, tt, tasks[2].Title)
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
	wantRung(t, tt, "写周报")
	if a.Todo.Tasks()[0].Snooze != "" {
		t.Error("the task still reminds")
	}
	tt.Advance(time.Second)
	clickAll(t, tt, "稍后提醒", "30 分钟后，17:00")
	letPass(a, c, tt, 29*time.Minute)
	wantRung(t, tt, "")
	letPass(a, c, tt, time.Minute)
	wantRung(t, tt, "写周报")
	letPass(a, c, tt, time.Minute)
	clickAll(t, tt, "知道了")
	letPass(a, c, tt, time.Minute)
	wantRung(t, tt, "") // it reminds once

	if task := a.Todo.Tasks()[0]; task.Alarm != "16:30" {
		t.Errorf("the alarm of the task has become %s", task.Alarm)
	}
}

func TestAlarmPutOffUntilTomorrow(t *testing.T) {
	a, _, tt := rungApp(t, "写周报")
	clickAll(t, tt, "稍后提醒", "推到明天")
	wantRung(t, tt, "")
	if tomorrow := a.Todo.TasksForDay("2026-09-10"); len(tomorrow) != 1 || tomorrow[0].Alarm != "16:30" {
		t.Errorf("tomorrow: %+v", tomorrow)
	}
}

func TestAlarmStartsARound(t *testing.T) {
	a, _, tt := rungApp(t, "写周报", "买菜")
	clickAll(t, tt, "日历", "开始专注")
	if ref := a.Timer.Snapshot().Timer.Task; ref == nil || ref.Title != "写周报" || a.activeOverlay != "focus" {
		t.Fatalf("the round is about %+v, on the page %q", ref, a.activeOverlay)
	}
	wantRung(t, tt, "买菜")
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
	a.beginDay("2026-09-09")
	tt.Frame()
	wantTexts(t, tt, "昨天 22:00")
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
