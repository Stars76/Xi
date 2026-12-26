package uiapp

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/egoist/mygo/ui"
)

// calendarApp is the calendar of September 2026 on the 9th, a Wednesday, with these tasks for today.
func calendarApp(t *testing.T, w int, titles ...string) (*App, *ui.Tester) {
	t.Helper()
	a, tt := listApp(t, w, 780, titles...)
	a.navigate("calendar")
	tt.Frame()
	return a, tt
}

func onDay(a *App, day string) string { return taskTitles(a.Todo.TasksForDay(day)) }

// dayAt is where a day of the calendar is, by the beginning of its name.
func dayAt(t *testing.T, tt *ui.Tester, day string) ui.Rect {
	t.Helper()
	for _, el := range tt.AccessAll() {
		if el.Name == day || strings.HasPrefix(el.Name, day+"，") {
			return el.Bounds
		}
	}
	t.Fatalf("no %s in the calendar", day)
	return ui.Rect{}
}

func clickDay(t *testing.T, tt *ui.Tester, day string) {
	t.Helper()
	r := dayAt(t, tt, day)
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
}

// drag drags what is at from to a day of the calendar.
func drag(t *testing.T, tt *ui.Tester, from ui.Rect, day string) {
	t.Helper()
	to := dayAt(t, tt, day)
	x, y := from.X+from.W/2, from.Y+from.H/2
	tt.Press(x, y)
	tt.Move(x+8, y+8)
	tt.Move(to.X+to.W/2, to.Y+to.H/2)
	tt.Frame()
	tt.Release(to.X+to.W/2, to.Y+to.H/2)
	tt.Frame()
}

func TestADayBesideTheCalendar(t *testing.T) {
	a, tt := calendarApp(t, 1060, "买菜", "写周报")
	a.Todo.AddTaskOn("2026-09-12", "爬山", "08:00")
	wantTexts(t, tt, "9月9日", "星期三 · 今天", "买菜", "写周报", "完成 0/2 项")

	clickDay(t, tt, "9月12日")
	if a.activeOverlay != "calendar" || a.Todo.ViewDay() != "2026-09-12" {
		t.Fatalf("a click on a day leads to %q with %s", a.activeOverlay, a.Todo.ViewDay())
	}
	wantTexts(t, tt, "9月12日", "星期六", "爬山", "08:00", "已安排 1 项")
	if hasText(tt, "买菜") {
		t.Fatal("today's tasks are on another day")
	}

	// What is typed is for the day chosen, unless it says something else.
	typeTask(t, tt, "下午3点看牙")
	wantTexts(t, tt, "15:00 提醒")
	press(tt, 0, ui.KeyEnter)
	typeTask(t, tt, "明天交周报")
	press(tt, 0, ui.KeyEnter)
	if onDay(a, "2026-09-12") != "看牙,爬山" || onDay(a, "2026-09-10") != "交周报" {
		t.Fatalf("Saturday has %q, tomorrow %q", onDay(a, "2026-09-12"), onDay(a, "2026-09-10"))
	}

	// Done and not done, and a click on the title leads to it in the list.
	clickAll(t, tt, "完成 看牙")
	wantTexts(t, tt, "完成 1/2 项")
	clickAll(t, tt, "打开 爬山")
	if a.activeOverlay != "" || a.Todo.ViewDay() != "2026-09-12" || a.foundTaskID == "" {
		t.Fatalf("a click on a task leads to %q with %s", a.activeOverlay, a.Todo.ViewDay())
	}

	// A day that has passed can be looked at, but nothing be planned for it.
	a.navigate("calendar")
	tt.Frame()
	clickDay(t, tt, "9月4日")
	wantTexts(t, tt, "没有任务")
	if _, ok := tt.Access("新任务"); ok {
		t.Fatal("a task can be added to a day that has passed")
	}
	clickAll(t, tt, "打开这一天")
	if a.activeOverlay != "" || a.Todo.ViewDay() != "2026-09-04" {
		t.Fatalf("the button leads to %q with %s", a.activeOverlay, a.Todo.ViewDay())
	}
}

func TestDraggingTasksInTheCalendar(t *testing.T) {
	a, tt := calendarApp(t, 1060, "买菜", "写周报")
	a.Todo.AddTaskOn("9999-12-31", "学吉他", "")
	tt.Frame()

	drag(t, tt, place(t, tt, "写周报"), "9月18日")
	if onDay(a, "2026-09-09") != "买菜" || onDay(a, "2026-09-18") != "写周报" {
		t.Fatalf("today has %q, the 18th %q", onDay(a, "2026-09-09"), onDay(a, "2026-09-18"))
	}
	wantTexts(t, tt, "已改到 9月18日 星期五")
	undoLatest(t, tt)
	if onDay(a, "2026-09-09") != "买菜,写周报" || onDay(a, "2026-09-18") != "" {
		t.Fatalf("taken back, today has %q, the 18th %q", onDay(a, "2026-09-09"), onDay(a, "2026-09-18"))
	}

	// Those without a day are below, to be dragged as well, or put on the day chosen with a click.
	drag(t, tt, place(t, tt, "学吉他"), "9月20日")
	if later(a) != "" || onDay(a, "2026-09-20") != "学吉他" {
		t.Fatalf("someday has %q, the 20th %q", later(a), onDay(a, "2026-09-20"))
	}
	undoLatest(t, tt)
	clickDay(t, tt, "9月11日")
	clickAll(t, tt, "放到这一天 学吉他")
	if later(a) != "" || onDay(a, "2026-09-11") != "学吉他" {
		t.Fatalf("someday has %q, the 11th %q", later(a), onDay(a, "2026-09-11"))
	}

	// Nothing goes to a day that has passed.
	drag(t, tt, place(t, tt, "学吉他"), "9月3日")
	if onDay(a, "2026-09-03") != "" || onDay(a, "2026-09-11") != "学吉他" {
		t.Fatalf("the 3rd has %q, the 11th %q", onDay(a, "2026-09-03"), onDay(a, "2026-09-11"))
	}
}

func TestCalendarByKeyboard(t *testing.T) {
	a, tt := calendarApp(t, 1060, "买菜")
	day := func(name string) func(ui.AccessInfo) bool {
		return func(el ui.AccessInfo) bool { return strings.HasPrefix(el.Name, name) && el.Focused }
	}
	for range 40 {
		press(tt, 0, ui.KeyTab)
		if slices.ContainsFunc(tt.AccessAll(), day("9月9日")) {
			break
		}
	}
	if !slices.ContainsFunc(tt.AccessAll(), day("9月9日")) {
		t.Fatal("Tab does not get to the day chosen")
	}
	// The arrows choose as they go, and one Tab leaves the days.
	press(tt, 0, ui.KeyDown)
	press(tt, 0, ui.KeyRight)
	if a.Todo.ViewDay() != "2026-09-17" || !slices.ContainsFunc(tt.AccessAll(), day("9月17日")) {
		t.Fatalf("the arrows choose %s", a.Todo.ViewDay())
	}
	press(tt, 0, ui.KeyTab)
	if slices.ContainsFunc(tt.AccessAll(), func(el ui.AccessInfo) bool { return strings.HasPrefix(el.Name, "9月") && el.Focused }) {
		t.Fatal("Tab goes on to another day")
	}
	press(tt, ui.Shift, ui.KeyTab)
	for range 14 {
		press(tt, 0, ui.KeyRight)
	}
	if a.Todo.ViewDay() != "2026-10-01" || a.calMonth.Month() != time.October {
		t.Fatalf("the arrows choose %s in %s", a.Todo.ViewDay(), a.calMonth.Month())
	}
	press(tt, 0, ui.KeyEnter)
	if a.activeOverlay != "" || a.Todo.ViewDay() != "2026-10-01" {
		t.Fatalf("Enter leads to %q with %s", a.activeOverlay, a.Todo.ViewDay())
	}
}

func TestOpeningADayOfTheCalendar(t *testing.T) {
	// With a double click where the day chosen shows beside it, and a single one without the room for that.
	a, tt := calendarApp(t, 1060, "买菜")
	r := dayAt(t, tt, "9月12日")
	for range 2 {
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	}
	tt.Frame()
	if a.activeOverlay != "" || a.Todo.ViewDay() != "2026-09-12" {
		t.Fatalf("a double click leads to %q with %s", a.activeOverlay, a.Todo.ViewDay())
	}

	a, tt = calendarApp(t, 720, "买菜")
	if _, ok := tt.Access("打开这一天"); ok {
		t.Fatal("the day chosen has no room in a narrow window")
	}
	clickDay(t, tt, "9月12日")
	if a.activeOverlay != "" || a.Todo.ViewDay() != "2026-09-12" {
		t.Fatalf("a click leads to %q with %s", a.activeOverlay, a.Todo.ViewDay())
	}

	// It opens on the month of the day in view, and on today for want of one.
	a.goDay("2026-11-03")
	a.navigate("calendar")
	if a.calMonth.Month() != time.November {
		t.Fatalf("it opens on %s", a.calMonth.Month())
	}
	a.goDay("9999-12-31")
	a.navigate("calendar")
	if a.calMonth.Month() != time.September || a.Todo.ViewDay() != "2026-09-09" {
		t.Fatalf("it opens on %s with %s", a.calMonth.Month(), a.Todo.ViewDay())
	}
}

func TestMenuBesideTheCalendar(t *testing.T) {
	a, tt := calendarApp(t, 1060, "买菜", "写周报")
	chooseMenu(t, tt, "写周报", "推到明天")
	if onDay(a, "2026-09-10") != "写周报" || a.activeOverlay != "calendar" {
		t.Fatalf("tomorrow has %q, on %q", onDay(a, "2026-09-10"), a.activeOverlay)
	}
	// What needs a field is asked for in the list.
	chooseMenu(t, tt, "买菜", "修改标题")
	tt.Frame()
	if a.activeOverlay != "" || a.editingTaskID == "" {
		t.Fatalf("the title is to be changed on %q", a.activeOverlay)
	}
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("买菜和水果")
	press(tt, 0, ui.KeyEnter)
	wantTasks(t, a, "买菜和水果")
}

// The list opens where that field is, though the task is below the fold or among the finished ones.
func TestMenuBesideTheCalendarLeadsToTheTask(t *testing.T) {
	inSight := func(t *testing.T, tt *ui.Tester, name string) {
		t.Helper()
		tt.Advance(time.Second)
		tt.Frame()
		if el, ok := tt.Access(name); !ok || el.Offscreen || el.Bounds.Y+el.Bounds.H > 780 {
			t.Errorf("%s is not in sight: %+v", name, el)
		}
	}
	for item, field := range map[string]string{"修改标题": "修改任务标题", "写备注": "备注", "添加步骤": "新步骤", "闹钟与重复…": "闹钟时间"} {
		t.Run(item, func(t *testing.T) {
			a, tt := calendarApp(t, 1060, "买菜", "写周报")
			a.Todo.ToggleTask(a.Todo.Tasks()[0].ID)
			tt.Frame()
			chooseMenu(t, tt, "买菜", item)
			inSight(t, tt, field)
		})
	}
	var titles []string
	for i := range 14 {
		titles = append(titles, fmt.Sprintf("第 %d 件", i+1))
	}
	_, tt := calendarApp(t, 1060, titles...)
	r := place(t, tt, "第 1 件")
	tt.Scroll(r.X, r.Y, 0, 3000)
	tt.Advance(time.Second)
	tt.Frame()
	chooseMenu(t, tt, "第 14 件", "日期、闹钟与重复…")
	inSight(t, tt, "完成")
}

// The keys that the menu names work beside the calendar too.
func TestKeysBesideTheCalendar(t *testing.T) {
	a, tt := calendarApp(t, 1060, "甲", "乙", "丙")
	tabTo(t, tt, "完成 乙")
	press(tt, ui.Alt, ui.KeyUp)
	wantTasks(t, a, "乙,甲,丙")
	press(tt, 0, ui.KeyDelete)
	wantTasks(t, a, "甲,丙")
	wantFocus(t, tt, "完成 甲")
	press(tt, 0, ui.KeyF2)
	tt.Frame()
	if a.activeOverlay != "" || a.editingTaskID != a.Todo.Tasks()[0].ID {
		t.Errorf("F2 leads to %q, changing %q", a.activeOverlay, a.editingTaskID)
	}
}

func TestLeavingTheCalendar(t *testing.T) {
	// Looking at a day in it does not take the list there.
	a, tt := calendarApp(t, 1060, "买菜")
	for name, leave := range map[string]func(){
		"the button":     func() { clickAll(t, tt, "返回任务") },
		"Escape":         func() { press(tt, 0, ui.KeyEscape) },
		"another page":   func() { clickAll(t, tt, "专注钟"); a.activeOverlay = "" },
		"a search":       func() { a.openSearch(); a.search.open = false; a.navigate("") },
		"the same again": func() { a.navigate("calendar"); press(tt, 0, ui.KeyEscape) },
	} {
		tt.Advance(time.Second) // or the next click makes a double one
		a.activeOverlay = ""
		a.goDay("2026-09-11")
		if name == "a search" {
			a.goDay("2026-09-09") // as that leads to today
		}
		from := a.Todo.ViewDay()
		a.navigate("calendar")
		tt.Frame()
		clickDay(t, tt, "9月20日")
		if a.Todo.ViewDay() != "2026-09-20" {
			t.Fatalf("%s: chosen is %s", name, a.Todo.ViewDay())
		}
		leave()
		if a.activeOverlay != "" || a.Todo.ViewDay() != from {
			t.Errorf("%s leads to %q with %s, from %s", name, a.activeOverlay, a.Todo.ViewDay(), from)
		}
	}
}

func TestNewTaskWhereOneIs(t *testing.T) {
	a, tt := calendarApp(t, 1060)
	write := func(title, page, day string) {
		t.Helper()
		press(tt, ui.Ctrl, ui.KeyN)
		tt.Type(title)
		press(tt, 0, ui.KeyEnter)
		if a.activeOverlay != page || onDay(a, day) != title {
			t.Errorf("%s: on the page %q, and %s has %q", title, a.activeOverlay, day, onDay(a, day))
		}
	}
	clickDay(t, tt, "9月12日")
	write("爬山", "calendar", "2026-09-12")
	clickAll(t, tt, "打开这一天")
	a.goDay("2026-09-13")
	write("洗车", "", "2026-09-13")
	a.goDay(dateutil.Someday)
	write("学吉他", "", dateutil.Someday)

	// What is past, or has no field, leads to today.
	a.goDay("2026-09-01")
	write("买菜", "", "2026-09-09")
	a.Todo.DeleteTask(a.Todo.Tasks()[0].ID)
	a.goDay("2026-09-12")
	a.navigate("focus")
	write("买米", "", "2026-09-09")
}
