package uiapp

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/egoist/mygo/ui"
)

func later(a *App) string { return taskTitles(a.Todo.TasksForDay(dateutil.Someday)) }

func TestTasksForSomeday(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "买菜", "写周报")
	typeTask(t, tt, "以后再说 学吉他")
	wantTexts(t, tt, "以后再说")
	press(tt, 0, ui.KeyEnter)
	wantTasks(t, a, "买菜,写周报")
	wantTexts(t, tt, "已放到“以后再说”")
	chooseMenu(t, tt, "写周报", "放到以后再说")
	if later(a) != "写周报,学吉他" {
		t.Fatalf("put off: %q", later(a))
	}

	clickAll(t, tt, "以后再说")
	wantTexts(t, tt, "2 件事", "今天做 学吉他")
	if hasText(tt, "后一天") || hasText(tt, "开始专注 学吉他") || hasText(tt, "00 / 02") {
		t.Errorf("it looks like a day: %q", tt.Texts())
	}
	clickAll(t, tt, "今天做 学吉他")
	if got := taskTitles(a.Todo.TasksForDay("2026-09-09")); got != "学吉他,买菜" {
		t.Fatalf("today has %q", got)
	}
	undoLatest(t, tt)
	if later(a) != "写周报,学吉他" && later(a) != "学吉他,写周报" {
		t.Fatalf("taken back: %q", later(a))
	}

	// Done without ever having had a day, it counts for today.
	clickAll(t, tt, "完成 学吉他")
	wantTexts(t, tt, "已完成「学吉他」，记在今天", "完成 1/2 项")
	undoLatest(t, tt)
	if later(a) != "学吉他,写周报" || taskTitles(a.Todo.TasksForDay("2026-09-09")) != "买菜" {
		t.Fatalf("taken back: %q", later(a))
	}

	// What is typed here stays here, unless there is a time to remind of it.
	typeTask(t, tt, "学游泳")
	press(tt, 0, ui.KeyEnter)
	typeTask(t, tt, "下午3点取快递")
	wantTexts(t, tt, "今天 周三 · 15:00 提醒")
	press(tt, 0, ui.KeyEnter)
	typeTask(t, tt, "9点给妈妈打电话")
	wantTexts(t, tt, "今天 周三 · 21:00 提醒")
	press(tt, 0, ui.KeyEnter)
	if today := taskTitles(a.Todo.TasksForDay("2026-09-09")); later(a) != "学游泳,学吉他,写周报" || today != "给妈妈打电话,取快递,买菜" {
		t.Fatalf("for someday %q, for today %q", later(a), today)
	}

	clickAll(t, tt, "回今天")
	if !a.Todo.IsToday() {
		t.Fatalf("回今天 leads to %s", a.Todo.ViewDay())
	}
}

func TestPlanningATaskForSomeday(t *testing.T) {
	a, tt := listApp(t, 1060, 780)
	for _, s := range []string{"丙", "乙", "甲"} {
		a.Todo.AddTaskOn(dateutil.Someday, s, "")
	}
	a.goDay(dateutil.Someday)
	tt.SetLocale("zh-Hans")
	tt.Frame()
	open := func(title string) {
		t.Helper()
		hover(t, tt, title)
		clickAll(t, tt, "安排 "+title)
		wantTexts(t, tt, "2026年9月", "下周一")
	}
	open("甲")
	clickAll(t, tt, "下周一")
	// A time or a way to come back gives it a day as well.
	open("乙")
	clickAll(t, tt, "闹钟时间")
	tt.Type("8:30")
	press(tt, 0, ui.KeyEnter)
	open("丙")
	clickAll(t, tt, "每月", "完成")
	for day, want := range map[string]string{"2026-09-14": "甲", "2026-09-10": "乙", "2026-09-09": "丙", dateutil.Someday: ""} {
		if got := taskTitles(a.Todo.TasksForDay(day)); got != want {
			t.Errorf("%s has %q, want %q", day, got, want)
		}
	}
	if got := a.Todo.TasksForDay("2026-09-10"); got[0].Alarm != "08:30" {
		t.Errorf("the alarm is %q", got[0].Alarm)
	}
}

func TestPastedList(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "买菜")
	paste := func(text string) {
		t.Helper()
		clickAll(t, tt, "新任务")
		tt.SetClipboard(text)
		tt.Command("paste")
		tt.Frame()
	}
	paste("## 这周\r\n- [ ] 写周报\r\n    1. 列提纲\r\n    2. 发给大家\r\n- [x] 明天取快递\r\n\r\n- 1.5 倍速听课\r\n")
	wantTasks(t, a, "写周报,1.5 倍速听课,买菜")
	if steps := a.Todo.Tasks()[0].Subtasks; len(steps) != 2 || steps[0].Title != "列提纲" || steps[1].Title != "发给大家" {
		t.Fatalf("the steps are %+v", steps)
	}
	if got := taskTitles(a.Todo.TasksForDay("2026-09-10")); got != "取快递" || a.newTaskDraft != "" {
		t.Fatalf("tomorrow has %q, the field %q", got, a.newTaskDraft)
	}
	wantTexts(t, tt, "已添加 3 件任务，其中 1 件不在这一天")
	undoLatest(t, tt)
	wantTasks(t, a, "买菜")
	if a.Todo.HasTasks("2026-09-10") {
		t.Fatal("tomorrow still has one of them")
	}

	// A line goes into the field, and so does a text that is no list, or one for a title begun.
	paste("给妈妈打电话\n")
	if got := strings.TrimSpace(a.newTaskDraft); got != "给妈妈打电话" {
		t.Fatalf("the field has %q", got)
	}
	paste("、买花\n和蛋糕")
	if got := a.newTaskDraft; !strings.HasSuffix(got, "买花 和蛋糕") {
		t.Fatalf("the field has %q", got)
	}
	a.newTaskDraft = ""
	tt.Frame()
	paste(strings.Repeat("一段很长的文章\n", pastedMost+1))
	wantTasks(t, a, "买菜")
}

// The steps of a repeating task that does not come today are with the first one, on its day.
func TestPastedRepeatingTaskWithSteps(t *testing.T) {
	c, dir := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}, t.TempDir() // a Wednesday
	a := newClockApp(t, dir, c)
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	paste := func() {
		clickAll(t, tt, "新任务")
		tt.SetClipboard("买菜\n每周五 15:00 写周报\n    列提纲\n    发给大家\n每周三例会\n    订会议室\n")
		tt.Command("paste")
		tt.Frame()
		tt.Advance(time.Second)
	}
	paste()
	wantTasks(t, a, "买菜,例会")
	undoLatest(t, tt)
	if wantTasks(t, a, ""); onDay(a, "2026-09-11") != "" || dailies(a) != "" {
		t.Errorf("taken back, Friday has %q, and there comes back %q", onDay(a, "2026-09-11"), dailies(a))
	}

	paste()
	typeTask(t, tt, "后来写下的")
	press(tt, 0, ui.KeyEnter)
	if err := a.Store.Flush(); err != nil {
		t.Fatal(err)
	}
	again := newClockApp(t, dir, c) // all of it is saved
	wantTasks(t, again, "后来写下的,买菜,例会")
	if got := again.Todo.Tasks()[2].Subtasks; len(got) != 1 {
		t.Errorf("the steps of today's are %+v", got)
	}
	c.advance(48 * time.Hour)
	friday := newClockApp(t, dir, c)
	n := 0
	for _, task := range friday.Todo.Tasks() {
		if task.Title == "写周报" {
			if n++; len(task.Subtasks) != 2 || task.Alarm != "15:00" || friday.repeatOf(task) == nil {
				t.Errorf("on Friday it is %+v", task)
			}
		}
	}
	if n != 1 {
		t.Errorf("on Friday it is there %d times", n)
	}
}

func TestReadList(t *testing.T) {
	for in, want := range map[string]string{
		"买菜\n做饭":                 "买菜 做饭",
		"1. 买菜\n2. 做饭\n10.洗碗":    "买菜 做饭 10.洗碗",
		"1、买菜\n2）做饭\n（3）洗碗\n①扫地": "买菜 做饭 洗碗 扫地",
		"• 买菜\n☐做饭\n- [ ] 洗碗":    "买菜 做饭 洗碗",
		"买菜\n\t鸡蛋\n\t牛奶\n做饭":     "买菜[鸡蛋 牛奶] 做饭",
		"  买菜\n    鸡蛋\n做饭\n　　煮粥": "买菜[鸡蛋] 做饭[煮粥]",
		"-买菜\n5 个苹果":             "-买菜 5个苹果",
		"买菜":                     "",
		"\n\n买菜\n\n":             "",
		"# 清单\n买菜":               "",
	} {
		var out []string
		for _, task := range readList(in) {
			s := strings.ReplaceAll(task.title, " ", "")
			if len(task.steps) > 0 {
				s += "[" + strings.Join(task.steps, " ") + "]"
			}
			out = append(out, s)
		}
		if got := strings.Join(out, " "); got != want {
			t.Errorf("%q reads %q, want %q", in, got, want)
		}
	}
}

func TestTaskNote(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "开周会", "买菜")
	chooseMenu(t, tt, "开周会", "写备注")
	wantFocus(t, tt, "备注")
	tt.Type("会议号 482，先看 https://example.com/weekly?id=7。")
	press(tt, 0, ui.KeyEnter)
	tt.Type("带上电脑")
	press(tt, ui.Ctrl, ui.KeyEnter)
	const note = "会议号 482，先看 https://example.com/weekly?id=7。\n带上电脑"
	if got := a.Todo.Tasks()[0].Note; got != note || a.noteTaskID != "" {
		t.Fatalf("the note is %q, still writing %q", got, a.noteTaskID)
	}
	wantTexts(t, tt, "example.com/weekly?id=7")
	clickAll(t, tt, "example.com/weekly?id=7")
	if urls := tt.OpenedURLs(); len(urls) != 1 || urls[0] != "https://example.com/weekly?id=7" || a.noteTaskID != "" {
		t.Fatalf("the link opens %q, writing %q", urls, a.noteTaskID)
	}

	// Escape leaves it as it was, turning to something else takes it over, and without a word it is gone.
	chooseMenu(t, tt, "开周会", "修改备注")
	tt.Type("！")
	press(tt, 0, ui.KeyEscape)
	if got := a.Todo.Tasks()[0].Note; got != note {
		t.Fatalf("after Escape the note is %q", got)
	}
	chooseMenu(t, tt, "买菜", "写备注")
	tt.Type("鸡蛋、牛奶")
	chooseMenu(t, tt, "开周会", "修改备注")
	if got := a.Todo.Tasks()[1].Note; got != "鸡蛋、牛奶" {
		t.Fatalf("the note left behind is %q", got)
	}
	a.noteDraft = " "
	clickAll(t, tt, "保存")
	if got := a.Todo.Tasks()[0].Note; got != "" {
		t.Fatalf("the note is %q", got)
	}

	// It folds away, the search finds it, and the Focus Clock shows it.
	clickAll(t, tt, "收起备注 买菜")
	tt.Advance(300 * time.Millisecond)
	if hasText(tt, "鸡蛋、牛奶") {
		t.Error("the note is still there after folding it away")
	}
	if hits, _ := findTasks(a.Todo.Days(), "买菜 牛奶", 9); len(hits) != 1 || hits[0].kind != "备注" || hits[0].detail != "鸡蛋、牛奶" {
		t.Errorf("found %+v", hits)
	}
	clickAll(t, tt, "开始专注 买菜")
	wantTexts(t, tt, "这一轮在做", "鸡蛋、牛奶")
}

func TestQuickAdd(t *testing.T) {
	a, _ := listApp(t, 1060, 780, "买菜")
	a.goDay("2026-09-12")
	tt := ui.NewTester(a.QuickView, quickWidth, quickHeight)
	wantFocus(t, tt, "记一件事")
	wantTexts(t, tt, "加到今天")
	add := func(line, where string) {
		t.Helper()
		tt.Type(line)
		tt.Frame()
		wantTexts(t, tt, where)
		press(tt, 0, ui.KeyEnter)
		if a.quickDraft != "" {
			t.Fatalf("%q is still in the field", a.quickDraft)
		}
	}
	add("取快递", "加到今天")
	add("后天下午3点交周报", "后天 周五 · 15:00 提醒")
	add("以后再说 学吉他", "放到“以后再说”")
	add("每天背单词", "每天重复")
	for day, want := range map[string]string{"2026-09-09": "取快递,买菜,背单词", "2026-09-11": "交周报", "2026-09-12": "", dateutil.Someday: "学吉他"} {
		if got := taskTitles(a.Todo.TasksForDay(day)); got != want {
			t.Errorf("%s has %q, want %q", day, got, want)
		}
	}
	press(tt, 0, ui.KeyEnter)
	tt.Type("算了")
	press(tt, 0, ui.KeyEscape)
	if got := taskTitles(a.Todo.TasksForDay("2026-09-09")); got != "取快递,买菜,背单词" || a.quickDraft != "" {
		t.Errorf("today has %q, the field %q", got, a.quickDraft)
	}
}

// The last step finishes a task without a day, which counts for today: here, and on the Focus Clock.
func TestDoneForSomeday(t *testing.T) {
	a, tt := listApp(t, 1060, 780)
	id := a.Todo.AddTaskOn(dateutil.Someday, "学吉他", "").ID
	a.Todo.AddSteps(dateutil.Someday, id, []string{"买琴", "找老师"})
	a.goDay(dateutil.Someday)
	tt.Frame()
	clickAll(t, tt, "步骤 买琴")
	tt.Advance(time.Second)
	clickAll(t, tt, "步骤 找老师")
	tt.Frame()
	if onDay(a, "2026-09-09") != "学吉他" || later(a) != "" {
		t.Fatalf("today has %q", onDay(a, "2026-09-09"))
	}
	undoLatest(t, tt)
	if task := a.Todo.TasksForDay(dateutil.Someday)[0]; task.Done || !task.Subtasks[0].Done || task.Subtasks[1].Done {
		t.Errorf("taken back it is %+v", task)
	}

	clickAll(t, tt, "今天做 学吉他", "回今天")
	a.Timer.StartTask(id, "2026-09-09", false)
	tt.Frame()
	chooseMenu(t, tt, "学吉他", "放到以后再说") // where the round goes with it
	a.navigate("focus")
	tt.Frame()
	clickAll(t, tt, "舞台完成 学吉他")
	tt.Frame()
	if ref := a.Timer.Snapshot().Timer.Task; ref == nil || ref.Day != "2026-09-09" {
		t.Errorf("the round is about %+v", ref)
	}
	wantTexts(t, tt, "这一轮在做", "学吉他")
}
