package uiapp

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// listApp opens the app on 9 September with the given tasks, from the top of the list down.
func listApp(t *testing.T, w, h int, titles ...string) (*App, *ui.Tester) {
	t.Helper()
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	for i := len(titles) - 1; i >= 0; i-- {
		if a.Todo.AddTask(titles[i]) == nil {
			t.Fatalf("no task %q", titles[i])
		}
	}
	tt := ui.NewTester(a.MainView, w, h)
	tt.Frame()
	return a, tt
}

func place(t *testing.T, tt *ui.Tester, s string) ui.Rect {
	t.Helper()
	r, ok := tt.Find(s)
	if !ok {
		t.Fatalf("%q is not on screen: %q", s, tt.Texts())
	}
	return r
}

// tabTo gives the keyboard to the control called name.
func tabTo(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	for range 200 {
		if tt.Focused(name) {
			return
		}
		tt.Key(0, ui.KeyTab)
		tt.Frame()
	}
	t.Fatalf("Tab does not reach %q", name)
}

func press(tt *ui.Tester, mods ui.Modifiers, keys ...ui.Key) {
	for _, k := range keys {
		tt.Key(mods, k)
		tt.Frame()
	}
	tt.Frame()
}

func wantFocus(t *testing.T, tt *ui.Tester, name string) {
	t.Helper()
	if tt.Focused(name) {
		return
	}
	has := "nothing"
	for _, a := range tt.AccessAll() {
		if a.Focused {
			has = a.Name
		}
	}
	t.Fatalf("the keyboard is on %q, want it on %q", has, name)
}

func wantTasks(t *testing.T, a *App, want string) {
	t.Helper()
	if got := taskTitles(a.Todo.Tasks()); got != want {
		t.Fatalf("the list is %q, want %q", got, want)
	}
}

// What the user aims at stays where it is as the pointer comes near.
func TestLineKeepsStillUnderThePointer(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "写周报", "买菜")
	a.Todo.SetTaskAlarm(a.Todo.TodayKey(), a.Todo.Tasks()[0].ID, "16:30")
	tt.Frame()
	names := []string{"开始专注 写周报", "闹钟 16:30", "写周报", "买菜"}
	before := map[string]ui.Rect{}
	for _, s := range names {
		before[s] = place(t, tt, s)
	}
	focus := before[names[0]]
	x, y := focus.X+focus.W/2, focus.Y+focus.H/2
	tt.Move(x, y)
	for range 3 {
		tt.Frame()
	}
	for _, s := range names {
		if now := place(t, tt, s); now.X != before[s].X || now.Y != before[s].Y {
			t.Errorf("%s moved from %v to %v", s, before[s], now)
		}
	}
	tt.ClickAt(x, y)
	if task := a.Timer.Snapshot().Timer.Task; task == nil || task.Title != "写周报" {
		t.Errorf("the click on the clock started a round on %+v", task)
	}
}

func TestLongTitles(t *testing.T) {
	const long = "把第三季度的市场推广方案重新整理一遍，补上渠道投放数据、预算执行情况与竞品对比，然后发给设计、运营和财务三个部门的负责人确认"
	for _, w := range []int{minMainWidth, 1060} {
		a, tt := listApp(t, w, 780, long, "短的")
		a.Todo.SetTaskAlarm(a.Todo.TodayKey(), a.Todo.Tasks()[0].ID, "16:30")
		a.Todo.AddSubtask(a.Todo.Tasks()[0].ID, long)
		tt.Frame()
		hover(t, tt, long)
		tt.Frame()
		if r := place(t, tt, long); r.H < 30 {
			t.Errorf("at %d the title has one line: %v", w, r)
		}
		for _, info := range tt.AccessAll() {
			if b := info.Bounds; b.X < 0 || b.X+b.W > float32(w)+0.5 {
				t.Errorf("at %d %q reaches out of the window: %v", w, info.Name, b)
			}
		}
		// What is cut off can be read in the tooltip.
		tt.Advance(1500 * time.Millisecond)
		n := 0
		for _, s := range tt.Texts() {
			if s == long {
				n++
			}
		}
		if n != 3 {
			t.Errorf("at %d the text is there %d times, want title, step and tooltip", w, n)
		}
	}
}

func TestSortByDragging(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "甲", "乙", "丙", "丁")
	drag := func(from, to string, dy float32) {
		t.Helper()
		hover(t, tt, from)
		grip := place(t, tt, "安排 "+from) // beside it, 26 to the left
		x, y := grip.X-14, grip.Y+grip.H/2
		end := place(t, tt, to)
		toY := end.Y + end.H/2 + dy
		tt.Press(x, y)
		for i := range 8 {
			tt.Move(x, y+(toY-y)*float32(i+1)/8)
		}
		tt.Release(x, toY)
		tt.Frame()
	}
	drag("甲", "乙", 0)
	wantTasks(t, a, "乙,甲,丙,丁")
	drag("乙", "丁", 10)
	wantTasks(t, a, "甲,丙,丁,乙")
	drag("乙", "甲", -5)
	wantTasks(t, a, "乙,甲,丙,丁")
	drag("丁", "丙", 0)
	wantTasks(t, a, "乙,甲,丁,丙")
}

func TestListByKeyboard(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "甲", "乙", "丙", "丁")
	tabTo(t, tt, "完成 乙")

	press(tt, ui.Alt, ui.KeyDown)
	wantTasks(t, a, "甲,丙,乙,丁")
	wantFocus(t, tt, "完成 乙")
	press(tt, ui.Alt, ui.KeyUp, ui.KeyUp)
	wantTasks(t, a, "乙,甲,丙,丁")

	// Once a task is out of the way, the one below takes its turn.
	press(tt, 0, ui.KeySpace)
	wantFocus(t, tt, "完成 甲")
	press(tt, 0, ui.KeyDelete)
	wantTasks(t, a, "乙,丙,丁")
	wantFocus(t, tt, "完成 丙")
	press(tt, ui.Ctrl, ui.KeyZ)
	wantTasks(t, a, "乙,甲,丙,丁")

	press(tt, 0, ui.KeyF2)
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("丙改")
	press(tt, 0, ui.KeyEnter)
	wantTasks(t, a, "乙,甲,丙改,丁")
	wantFocus(t, tt, "完成 丙改")
	press(tt, 0, ui.KeyF2)
	tt.Type("不要")
	press(tt, 0, ui.KeyEscape)
	wantTasks(t, a, "乙,甲,丙改,丁")
	if a.activeOverlay != "" || a.editingTaskID != "" {
		t.Fatalf("Escape left the page for %q, editing %q", a.activeOverlay, a.editingTaskID)
	}

	// The others are gone after the last one.
	tabTo(t, tt, "完成 丁")
	press(tt, 0, ui.KeyDelete)
	wantFocus(t, tt, "完成 丙改")
	press(tt, 0, ui.KeyDelete)
	wantFocus(t, tt, "完成 甲")
	press(tt, 0, ui.KeyDelete)
	wantFocus(t, tt, "新任务")
	press(tt, ui.Ctrl, ui.KeyZ) // in a text field that is the field's own
	wantTasks(t, a, "乙")
}

func TestTurningToAnotherLineKeepsWhatWasTyped(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "甲", "乙")
	edit := func(title string) {
		t.Helper()
		chooseMenu(t, tt, title, "修改标题")
		press(tt, ui.Ctrl, ui.KeyA)
	}
	edit("甲")
	tt.Type("甲改")
	edit("乙")
	wantTasks(t, a, "甲改,乙")
	tt.Type("乙改")
	clickAll(t, tt, "日历")
	wantTasks(t, a, "甲改,乙改")

	clickAll(t, tt, "今日事")
	hover(t, tt, "甲改")
	clickAll(t, tt, "加步骤 甲改")
	tt.Type("第一步")
	clickAll(t, tt, "后一天")
	if steps := a.Todo.TasksForDay("2026-09-09")[0].Subtasks; len(steps) != 1 || steps[0].Title != "第一步" {
		t.Fatalf("the step being typed is gone: %+v", steps)
	}
}

func TestStepsOfATask(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "甲", "乙")
	id := a.Todo.Tasks()[0].ID
	a.Todo.AddSubtask(id, "一")
	a.Todo.AddSubtask(id, "二")
	a.Todo.ToggleSubtask(id, a.Todo.Tasks()[0].Subtasks[0].ID)
	tt.Frame()
	wantTexts(t, tt, "1/2")

	// Without its last open step the task still isn't done, and the step can come back.
	hover(t, tt, "二")
	clickAll(t, tt, "删除步骤 二")
	if task := a.Todo.Tasks()[0]; task.Done || len(task.Subtasks) != 1 {
		t.Fatalf("after deleting a step: %+v", task)
	}
	wantTexts(t, tt, "已删除步骤「二」")
	clickAll(t, tt, "撤销")
	if task := a.Todo.Tasks()[0]; task.Done || len(task.Subtasks) != 2 || task.Subtasks[1].Title != "二" {
		t.Fatalf("after undoing: %+v", task)
	}

	clickAll(t, tt, "收起步骤 甲")
	if hasText(tt, "二") {
		t.Error("the steps still show")
	}
	clickAll(t, tt, "展开步骤 甲")
	wantTexts(t, tt, "二")
	clickAll(t, tt, "甲") // the title does the same
	if hasText(tt, "二") {
		t.Error("a click on the title doesn't fold the steps away")
	}
}

func TestAlarmsAsTyped(t *testing.T) {
	a, tt := listApp(t, 1060, 780)
	add := func(typed, title, alarm, says string) {
		t.Helper()
		if err := tt.Click("新任务"); err != nil {
			t.Fatal(err)
		}
		tt.Type(typed)
		press(tt, 0, ui.KeyEnter)
		if task := a.Todo.Tasks()[0]; task.Title != title || task.Alarm != alarm {
			t.Errorf("%q became %q with the alarm %q", typed, task.Title, task.Alarm)
		}
		wantTexts(t, tt, says)
	}
	add("写周报 16：30", "写周报", "16:30", "今天 16:30 提醒")
	add("9:05吃药", "吃药", "09:05", "今天的 09:05 已经过了，不会再响")

	hover(t, tt, "吃药")
	clickAll(t, tt, "安排 吃药", "闹钟时间")
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("25:00")
	press(tt, 0, ui.KeyEnter)
	wantTexts(t, tt, "没认出来，试试 8:30 或“下午3点”")
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("2015")
	tt.Frame()
	if tt.HasText("没认出来") {
		t.Error("it still says that something is wrong with a time that is fine")
	}
	press(tt, 0, ui.KeyEnter)
	if got := a.Todo.Tasks()[0].Alarm; got != "20:15" || a.plan.task != "" {
		t.Errorf("the alarm is %q", got)
	}
}

func TestNewTaskComesIntoView(t *testing.T) {
	var titles []string
	for i := range 40 {
		titles = append(titles, fmt.Sprintf("第 %d 件", i+1))
	}
	a, tt := listApp(t, 1060, 780, titles...)
	list := place(t, tt, "第 3 件")
	tt.Scroll(list.X, list.Y, 0, 900)
	tt.Frame()
	if a.todoScroll.Y < 500 {
		t.Fatalf("the list has scrolled to %v", a.todoScroll)
	}
	clickAll(t, tt, "新任务")
	tt.Type("刚想到的")
	press(tt, 0, ui.KeyEnter)
	for range 30 {
		tt.Advance(20 * time.Millisecond)
	}
	r, input := place(t, tt, "刚想到的"), place(t, tt, "新任务")
	if r.Y < input.Y+input.H || r.Y > 700 || a.foundTaskID != a.Todo.Tasks()[0].ID {
		t.Errorf("the new task is at %v, out of sight", r)
	}
}

func TestTodayIsOneClickAway(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "今天的")
	a.Todo.AddTask("今天做完的")
	a.Todo.ToggleTask(a.Todo.Tasks()[0].ID)
	for name, back := range map[string]func(){
		"the sidebar": func() { clickAll(t, tt, "今日事") },
		"Ctrl+1":      func() { press(tt, ui.Ctrl, ui.Key1) },
		"回今天":         func() { clickAll(t, tt, "回今天") },
	} {
		clickAll(t, tt, "前一天", "前一天")
		if a.Todo.ViewDay() != "2026-09-07" {
			t.Fatalf("the list shows %s", a.Todo.ViewDay())
		}
		wantTexts(t, tt, "往日", "这一天没有任务", "9月7日的任务", "00 / 00")
		if back(); a.Todo.ViewDay() != "2026-09-09" {
			t.Errorf("%s leads to %s", name, a.Todo.ViewDay())
		}
		tt.Frame()
	}
	clickAll(t, tt, "后一天")
	wantTexts(t, tt, "明日", "这一天还没有安排", "已安排 0 项")
}

// One thing after another can be undone, by the button of its message and without it.
func TestUndoStepByStep(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "甲", "乙", "丙")
	remove := func(title string) {
		t.Helper()
		chooseMenu(t, tt, title, "删除任务")
	}
	remove("甲")
	remove("乙")
	remove("丙")
	wantTasks(t, a, "")
	wantTexts(t, tt, "已删除「甲」", "已删除「乙」", "已删除「丙」")
	press(tt, ui.Ctrl, ui.KeyZ)
	wantTasks(t, a, "丙")
	tt.Advance(undoShown + 5*time.Second)
	tt.Frame()
	if strings.Contains(strings.Join(tt.Texts(), " "), "已删除") {
		t.Fatal("the messages are still there")
	}
	press(tt, ui.Ctrl, ui.KeyZ, ui.KeyZ)
	wantTasks(t, a, "甲,乙,丙")
	press(tt, ui.Ctrl, ui.KeyZ) // nothing is left
	wantTasks(t, a, "甲,乙,丙")
}
