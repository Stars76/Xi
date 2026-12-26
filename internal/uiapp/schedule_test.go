package uiapp

import (
	"slices"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

// chooseMenu chooses item in the menu of the task shown as title.
func chooseMenu(t *testing.T, tt *ui.Tester, title, item string) {
	t.Helper()
	if err := tt.RightClick("完成 " + title); err != nil { // its check box, as the title may be elsewhere too
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(item); err != nil {
		t.Fatalf("%v in the menu %q", err, tt.Menu())
	}
	tt.Frame()
}

func hasText(tt *ui.Tester, s string) bool { return slices.Contains(tt.Texts(), s) }

func TestPushTaskToTomorrow(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Todo.AddTask("留在今天")
	id := a.Todo.AddTask("写方案").ID
	a.Timer.StartTask(id, "2026-09-09", false)
	c.advance(3 * time.Minute)
	a.Timer.Tick()
	tt := ui.NewTester(a.MainView, 1060, 780)

	chooseMenu(t, tt, "写方案", "推到明天")
	wantTexts(t, tt, "已推到明天")
	if today, next := taskTitles(a.Todo.TasksForDay("2026-09-09")), taskTitles(a.Todo.TasksForDay("2026-09-10")); today != "留在今天" || next != "写方案" {
		t.Fatalf("today = %q, tomorrow = %q", today, next)
	}
	// The round goes on, for the task where it is now.
	if s := a.Timer.Snapshot().Timer; !s.Running || s.Task == nil || s.Task.ID != id || s.Task.Day != "2026-09-10" {
		t.Fatalf("timer = %+v, task = %+v", s, s.Task)
	}
	clickAll(t, tt, "撤销")
	if today, next := taskTitles(a.Todo.TasksForDay("2026-09-09")), taskTitles(a.Todo.TasksForDay("2026-09-10")); today != "写方案,留在今天" || next != "" {
		t.Fatalf("after undo: today = %q, tomorrow = %q", today, next)
	}
	if s := a.Timer.Snapshot().Timer; s.Task == nil || s.Task.Day != "2026-09-09" {
		t.Fatalf("after undo the round is for %+v", s.Task)
	}

	// Back from another day.
	a.Todo.SetViewDay("2026-09-12")
	a.Todo.AddTask("周末的事")
	tt.Frame()
	chooseMenu(t, tt, "周末的事", "移到今天")
	wantTexts(t, tt, "已移到今天")
	if got := taskTitles(a.Todo.TasksForDay("2026-09-09")); got != "周末的事,写方案,留在今天" {
		t.Fatalf("today = %q", got)
	}
}

func TestPickAnotherDay(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)} // a Wednesday
	a := newClockApp(t, t.TempDir(), c)
	for _, s := range []string{"丙", "乙", "甲"} {
		a.Todo.AddTask(s)
	}
	done := a.Todo.AddTask("做完的").ID
	a.Todo.ToggleTask(done)
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.SetLocale("zh-Hans")
	open := func(title string) {
		t.Helper()
		hover(t, tt, title)
		clickAll(t, tt, "安排 "+title)
		wantTexts(t, tt, "2026年9月", "周一")
	}
	moved := func() string { return taskTitles(a.Todo.TasksForDay("2026-09-09")) }

	open("甲")
	offered := tt.Texts()[slices.Index(tt.Texts(), "哪一天"):]
	if slices.Contains(offered, "今天") || !slices.Contains(offered, "明天") || !slices.Contains(offered, "后天") || !slices.Contains(offered, "下周一") {
		t.Fatalf("the days offered are wrong: %q", offered)
	}
	clickAll(t, tt, "下周一")
	if got := taskTitles(a.Todo.TasksForDay("2026-09-14")); got != "甲" || moved() != "做完的,乙,丙" || a.plan.task != "" {
		t.Fatalf("Monday has %q, today %q, still asking for %q", got, moved(), a.plan.task)
	}
	wantTexts(t, tt, "已改到 9月14日 星期一")

	// A day in the calendar, also in another month; one that has passed is refused and the question stays.
	open("乙")
	clickAll(t, tt, "8")
	wantTexts(t, tt, "只能改到今天或以后的日子", "2026年9月")
	if moved() != "做完的,乙,丙" || a.plan.task == "" || a.plan.date.Day() != 9 {
		t.Fatalf("today has %q, asking for %q from %v", moved(), a.plan.task, a.plan.date)
	}
	clickAll(t, tt, "下个月", "20")
	if got := taskTitles(a.Todo.TasksForDay("2026-10-20")); got != "乙" {
		t.Fatalf("20 October has %q, today %q", got, moved())
	}

	// Escape and a press elsewhere leave the task where it is.
	open("丙")
	tt.Key(0, ui.KeyEscape)
	if tt.HasText("2026年9月") || a.plan.task != "" {
		t.Fatal("Escape did not close the question")
	}
	open("丙")
	tt.ClickAt(600, 760)
	if tt.HasText("2026年9月") || a.plan.task != "" || moved() != "做完的,丙" {
		t.Fatalf("a press elsewhere did not close the question; today has %q", moved())
	}

	// Shortcuts wait while it is open.
	open("丙")
	tt.Key(0, ui.KeySpace)
	if a.Timer.Snapshot().Timer.Running {
		t.Fatal("Space began a round behind the question")
	}
	tt.Key(0, ui.KeyEscape)

	// Finished tasks stay where they were done.
	if err := tt.RightClick("做完的"); err != nil {
		clickAll(t, tt, "已完成")
		if err = tt.RightClick("做完的"); err != nil {
			t.Fatal(err)
		}
	}
	if m := tt.Menu(); slices.Contains(m, "推到明天") || slices.Contains(m, "改到其他日期…") {
		t.Fatalf("a finished task can be moved: %q", m)
	}
}

func TestRepeatLabels(t *testing.T) {
	const wednesday = "2026-09-09"
	for _, tc := range []struct {
		on           dateutil.Repeat
		label, badge string
	}{
		{dateutil.Repeat{}, "每天", "每日"},
		{dateutil.Repeat{Weekdays: []int{1, 2, 3, 4, 5}}, "工作日", "工作日"},
		{dateutil.Repeat{Weekdays: []int{6, 7}}, "周末", "周末"},
		{dateutil.Repeat{Weekdays: []int{5}}, "每周五", "每周五"},
		{dateutil.Repeat{Weekdays: []int{3, 7}}, "每周三、日", "每周三、日"},
		{dateutil.Repeat{Weekdays: []int{1, 3, 5}}, "每周一、三、五", "每周"},
		{dateutil.Repeat{Weekdays: []int{1, 2, 3, 4, 5, 6}}, "每周一、二、三、四、五、六", "每周"},
		{dateutil.Repeat{MonthDay: 15}, "每月15日", "每月15日"},
		{dateutil.Repeat{MonthDay: 31}, "每月最后一天", "每月底"},
	} {
		if l, b := repeatLabel(tc.on), repeatBadge(tc.on); l != tc.label || b != tc.badge {
			t.Errorf("%v: %q, %q", tc.on, l, b)
		}
		if got := pickOf(&tc.on, wednesday).repeat(wednesday); !got.Same(tc.on) {
			t.Errorf("%v became %v in the picker", tc.on, got)
		}
	}
	// Without another choice the day of the week and of the month are those of the task.
	pick := pickOf(nil, wednesday)
	if pick.repeat(wednesday) != nil {
		t.Error("a task that doesn't come back is taken for one that does")
	}
	pick.mode = everyWeek
	if got := pick.repeat("2026-09-14"); !slices.Equal(got.Weekdays, []int{1}) {
		t.Errorf("moved to a Monday it comes on %v", got)
	}
	pick.mode = everyMonth
	if got := pick.repeat("2026-09-14"); got.MonthDay != 14 {
		t.Errorf("moved to the 14th it comes on %v", got)
	}
}

func TestRepeatOnSomeDays(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)} // a Wednesday
	a := newClockApp(t, t.TempDir(), c)
	openSettings(a, setDailies)
	tt := ui.NewTester(a.MainView, 1060, 1500)
	add := func(title string, picks ...string) {
		t.Helper()
		clickAll(t, tt, "新重复任务")
		tt.Type(title)
		clickAll(t, tt, picks...)
		clickAll(t, tt, "添加")
	}
	today := func() string { return taskTitles(a.Todo.TasksForDay("2026-09-09")) }

	add("背单词")
	add("整理收件箱", "工作日")
	// "每周" begins with today's weekday, of which one always stays.
	add("写周报", "每周", "每周五", "每周三", "每周五")
	if got := a.Todo.DailyConfig().Tasks; len(got) != 3 || got[0].Weekdays != nil || !slices.Equal(got[1].Weekdays, workdays) || !slices.Equal(got[2].Weekdays, []int{5}) {
		t.Fatalf("templates = %+v", got)
	}
	if today() != "背单词,整理收件箱" {
		t.Fatalf("today has %q, want the weekly report only on Friday", today())
	}
	if a.newDailyDays.mode != 0 {
		t.Fatal("the choice of days was kept for the next task")
	}
	wantTexts(t, tt, "每天", "工作日", "每周五")

	// The report is due today after all, and gets another name.
	hover(t, tt, "写周报")
	clickAll(t, tt, "修改重复任务 写周报", "每周三", "编辑重复任务")
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type("写周报和总结")
	clickAll(t, tt, "保存")
	if got := a.Todo.DailyConfig().Tasks[2]; got.Title != "写周报和总结" || !slices.Equal(got.Weekdays, []int{3, 5}) || today() != "背单词,整理收件箱,写周报和总结" {
		t.Fatalf("template = %+v, today = %q", got, today())
	}
	wantTexts(t, tt, "每周三、五")

	// On the list the badge is short, and says all when pointed at.
	a.Todo.SetDailyRepeat(a.Todo.DailyConfig().Tasks[2].ID, dateutil.Repeat{Weekdays: []int{1, 3, 5}}, "")
	a.navigate("")
	tt.Frame()
	for _, s := range []string{"每日", "工作日", "每周"} {
		if !hasText(tt, s) {
			t.Fatalf("no badge %q in %q", s, tt.Texts())
		}
	}
	hover(t, tt, "写周报和总结") // its buttons make room for themselves
	hover(t, tt, "每周")
	tt.Advance(2 * time.Second)
	wantTexts(t, tt, "每周一、三、五重复")
}
