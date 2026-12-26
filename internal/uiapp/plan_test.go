package uiapp

import (
	"slices"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

// typeTask types a line into the field for a new task, and adds it.
func typeTask(t *testing.T, tt *ui.Tester, line string) {
	t.Helper()
	clickAll(t, tt, "新任务")
	tt.Type(line)
	tt.Frame()
	tt.Frame()
}

func TestTasksWithADayInThem(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "买菜") // Wednesday, 9 September 2026, at ten
	typeTask(t, tt, "明天下午3点交周报")
	wantTexts(t, tt, "明天 周四 · 15:00 提醒")
	press(tt, 0, ui.KeyEnter)
	next := a.Todo.TasksForDay("2026-09-10")
	if len(next) != 1 || next[0].Title != "交周报" || next[0].Alarm != "15:00" || a.newTaskDraft != "" {
		t.Fatalf("tomorrow has %+v, the field %q", next, a.newTaskDraft)
	}
	wantTasks(t, a, "买菜")
	wantTexts(t, tt, "已加到明天（星期四），15:00 提醒")
	clickAll(t, tt, "去看看")
	if a.Todo.ViewDay() != "2026-09-10" || a.foundTaskID != next[0].ID {
		t.Fatalf("去看看 leads to %s, on %q", a.Todo.ViewDay(), a.foundTaskID)
	}
	// On that day the words for another one still count, and none keep the task there.
	typeTask(t, tt, "周六爬山")
	press(tt, 0, ui.KeyEnter)
	typeTask(t, tt, "开会 9点")
	press(tt, 0, ui.KeyEnter)
	if got, sat := taskTitles(a.Todo.TasksForDay("2026-09-10")), taskTitles(a.Todo.TasksForDay("2026-09-12")); got != "开会,交周报" || sat != "爬山" {
		t.Fatalf("Thursday has %q, Saturday %q", got, sat)
	}

	// Not meant as a time: the line is taken as it is, and the next one is read again.
	a.goDay(a.Todo.TodayKey())
	tt.Frame()
	typeTask(t, tt, "明天日报社采访")
	clickAll(t, tt, "识别出：明天 周四")
	if hasText(tt, "明天 周四") {
		t.Fatal("it still goes by the day")
	}
	tt.Type("提纲")
	press(tt, 0, ui.KeyEnter)
	wantTasks(t, a, "明天日报社采访提纲,买菜")
	typeTask(t, tt, "后天")
	if texts := tt.Texts(); slices.Contains(texts, "后天 周五") {
		t.Fatal("a day alone is no task for a day")
	}
	tt.Type("取快递")
	tt.Frame()
	wantTexts(t, tt, "后天 周五")
}

func TestTasksThatComeBackAsTyped(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "买菜")
	typeTask(t, tt, "每天背单词 21:00")
	wantTexts(t, tt, "每天重复 · 21:00 提醒")
	press(tt, 0, ui.KeyEnter)
	wantTasks(t, a, "背单词,买菜")
	wantTexts(t, tt, "每天", "每次都在 21:00 提醒")

	typeTask(t, tt, "每月15号交房租")
	press(tt, 0, ui.KeyEnter)
	wantTasks(t, a, "背单词,买菜")
	wantTexts(t, tt, "每月15日重复，从9月15日 星期二开始")
	all := a.Todo.DailyConfig().Tasks
	if len(all) != 2 || all[0].Alarm != "21:00" || all[1].MonthDay != 15 || all[1].Title != "交房租" {
		t.Fatalf("what comes back: %+v", all)
	}
	clickAll(t, tt, "去看看")
	tt.Frame()
	if a.activeOverlay != "settings" {
		t.Fatalf("去看看 leads to %q", a.activeOverlay)
	}
	wantFocus(t, tt, "重复任务 交房租")
}

func TestPlanningATask(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)} // a Wednesday
	a := newClockApp(t, t.TempDir(), c)
	a.Todo.AddTask("买菜")
	id := a.Todo.AddTask("倒垃圾").ID
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.SetLocale("zh-Hans")
	open := func() {
		t.Helper()
		hover(t, tt, "倒垃圾")
		clickAll(t, tt, "安排 倒垃圾")
		wantTexts(t, tt, "2026年9月", "哪一天")
	}
	task := func(day string) (alarm string, on *dateutil.Repeat) {
		for _, tk := range a.Todo.TasksForDay(day) {
			if tk.ID == id {
				return tk.Alarm, a.repeatOf(tk)
			}
		}
		t.Fatalf("%s does not have the task", day)
		return "", nil
	}

	// A time, days of the week and another day, in one go and with one step back.
	open()
	clickAll(t, tt, "闹钟时间")
	tt.Type("晚上9点")
	clickAll(t, tt, "每周", "每周日", "明天")
	wantTexts(t, tt, "已推到明天，每周三、日重复，21:00 提醒")
	if alarm, on := task("2026-09-10"); alarm != "21:00" || on == nil || !slices.Equal(on.Weekdays, []int{3, 7}) {
		t.Fatalf("the alarm is %q, it comes back on %+v", alarm, on)
	}
	wantTasks(t, a, "买菜")
	clickAll(t, tt, "撤销")
	if alarm, on := task("2026-09-09"); alarm != "" || on != nil || len(a.Todo.DailyConfig().Tasks) != 0 {
		t.Fatalf("after one step back the alarm is %q, it comes back on %+v", alarm, on)
	}

	// Without a choice of its own the day of the week is that of the new day.
	open()
	clickAll(t, tt, "每周", "下周一")
	if _, on := task("2026-09-14"); on == nil || !slices.Equal(on.Weekdays, []int{1}) {
		t.Fatalf("moved to a Monday it comes back on %+v", on)
	}
	if a.Todo.SyncDaily(); taskTitles(a.Todo.TasksForDay("2026-09-09")) != "买菜" {
		t.Fatal("it comes before the day it was moved to")
	}
	clickAll(t, tt, "撤销")

	// Escape leaves all as it was; a press elsewhere takes it over, but for a time that says nothing.
	open()
	clickAll(t, tt, "每天")
	press(tt, 0, ui.KeyEscape)
	if _, on := task("2026-09-09"); on != nil || a.plan.task != "" {
		t.Fatalf("after Escape it comes back on %+v, asking for %q", on, a.plan.task)
	}
	open()
	clickAll(t, tt, "闹钟时间")
	tt.Type("九点左右")
	clickAll(t, tt, "每月")
	tt.ClickAt(1000, 760)
	tt.Frame()
	if alarm, on := task("2026-09-09"); alarm != "" || on == nil || on.MonthDay != 9 || a.plan.task != "" {
		t.Fatalf("after a press elsewhere the alarm is %q, it comes back on %+v, asking for %q", alarm, on, a.plan.task)
	}
	wantTexts(t, tt, "没认出“九点左右”是几点，闹钟没有改", "每月9日重复")

	// The badges lead here as well, also once the task is done: it moves no more, but still comes back.
	a.Todo.ToggleTask(id)
	a.doneGroupOpen = true
	tt.Frame()
	clickAll(t, tt, "每月9日")
	if hasText(tt, "哪一天") || hasText(tt, "2026年9月") {
		t.Fatal("a finished task can be moved")
	}
	clickAll(t, tt, "不重复", "完成")
	if _, on := task("2026-09-09"); on != nil || len(a.Todo.DailyConfig().Tasks) != 0 {
		t.Fatalf("it still comes back on %+v", on)
	}
	wantTexts(t, tt, "以后不再重复")
	clickAll(t, tt, "撤销")
	if _, on := task("2026-09-09"); on == nil || on.MonthDay != 9 {
		t.Fatalf("after the step back it comes back on %+v", on)
	}
}

// What cannot be planned any more opens nothing, which would keep the shortcuts from working.
func TestNothingToPlan(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Todo.AddDaily("背单词", dateutil.Repeat{})
	a.Todo.ToggleTask(a.Todo.Tasks()[0].ID)
	c.advance(24 * time.Hour)
	a.beginDay("2026-09-09")
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	clickAll(t, tt, "前一天", "已完成")
	tt.Advance(time.Second)
	clickAll(t, tt, "每天")
	tt.Frame()
	if a.plan.task != "" {
		t.Error("it is being planned")
	}
	if press(tt, ui.Ctrl, ui.Key2); a.activeOverlay != "focus" {
		t.Error("Ctrl+2 does nothing")
	}

	// Nor does the popover come back with the task.
	a.navigate("")
	a.Todo.AddTask("写周报")
	tt.Frame()
	tt.Advance(time.Second)
	hover(t, tt, "写周报")
	clickAll(t, tt, "安排 写周报")
	tt.Advance(time.Second)
	tabTo(t, tt, "更多 写周报")
	press(tt, 0, ui.KeyDelete)
	press(tt, ui.Ctrl, ui.KeyZ)
	wantTasks(t, a, "写周报,背单词")
	if tt.HasText("哪一天") {
		t.Error("it is asked for again")
	}
}

func TestNewTimeOfASnoozedTask(t *testing.T) {
	a, _, tt := rungApp(t, "写周报")
	clickAll(t, tt, "稍后提醒", "30 分钟后，17:00")
	hover(t, tt, "写周报")
	clickAll(t, tt, "安排 写周报", "闹钟时间")
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("18:00")
	press(tt, 0, ui.KeyEnter)
	tt.Frame()
	wantTexts(t, tt, "今天 18:00 提醒")
	if got := a.Todo.Tasks()[0]; got.Alarm != "18:00" || got.Snooze != "" {
		t.Errorf("the task is %+v", got)
	}
}

func TestMoreButton(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "买菜", "写方案")
	hover(t, tt, "写方案")
	clickAll(t, tt, "更多 写方案")
	r, ok := tt.Find("推到明天")
	if !ok {
		t.Fatalf("there is no menu: %q", tt.Texts())
	}
	// The line keeps its buttons while the pointer is on the menu.
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	clickAll(t, tt, "推到明天")
	wantTasks(t, a, "买菜")
	if a.moreTaskID != "" {
		t.Errorf("the menu of %q still counts as open", a.moreTaskID)
	}
}
