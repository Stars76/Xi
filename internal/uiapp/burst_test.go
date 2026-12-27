package uiapp

import (
	"strconv"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"
)

// bursts has text and the key after it arrive in one frame of view, as they do while the computer is busy,
// or for someone who types fast.
func bursts(view func(*ui.Context), w, h int) (tt *ui.Tester, burst func(text string, key ui.Key)) {
	var typed string
	var then ui.Key
	tt = ui.NewTester(func(c *ui.Context) {
		if text := typed; text != "" {
			typed = ""
			tt.Type(text)
			tt.Key(0, then)
		}
		view(c)
	}, w, h)
	return tt, func(text string, key ui.Key) {
		typed, then = text, key
		tt.Frame()
		tt.Frame()
	}
}

func TestEnterRightAfterTyping(t *testing.T) {
	const day = "2026-09-09"
	for _, tc := range []struct {
		name        string
		open        func(*testing.T, *App, *ui.Tester)
		first, rest string
		got         func(a *App) string
		want        string
	}{
		{"new task", func(_ *testing.T, _ *App, tt *ui.Tester) { press(tt, ui.Ctrl, ui.KeyN) }, "买牛奶和", "面包 16:30",
			func(a *App) string { t := a.Todo.Tasks()[0]; return t.Title + " " + t.Alarm }, "买牛奶和面包 16:30"},
		{"new task of a day", func(t *testing.T, a *App, tt *ui.Tester) {
			a.navigate("calendar")
			tt.Frame()
			fill(t, tt, "新任务", "")
		}, "买牛奶和", "面包", func(a *App) string { return a.Todo.TasksForDay(day)[0].Title }, "买牛奶和面包"},
		{"title", func(t *testing.T, _ *App, tt *ui.Tester) {
			chooseMenu(t, tt, "写周报", "修改标题")
			press(tt, ui.Ctrl, ui.KeyA)
		}, "写月", "报", func(a *App) string { return a.Todo.Tasks()[0].Title }, "写月报"},
		{"step", func(t *testing.T, _ *App, tt *ui.Tester) { chooseMenu(t, tt, "写周报", "添加步骤") }, "收集", "数据",
			func(a *App) string { return a.Todo.Tasks()[0].Subtasks[0].Title }, "收集数据"},
		{"search", func(_ *testing.T, _ *App, tt *ui.Tester) { press(tt, ui.Ctrl, ui.KeyF) }, "写", "代码",
			func(a *App) string { return a.foundTaskID + "=" + a.Todo.Tasks()[1].ID }, ""},
		{"alarm", func(t *testing.T, _ *App, tt *ui.Tester) {
			chooseMenu(t, tt, "写周报", "日期、闹钟与重复…")
			fill(t, tt, "闹钟时间", "")
		}, "16:", "45", func(a *App) string { return a.Todo.Tasks()[0].Alarm }, "16:45"},
		{"repeating task", func(t *testing.T, a *App, tt *ui.Tester) {
			openSettings(a, setDailies)
			tt.Frame()
			fill(t, tt, "新重复任务", "")
		}, "背单", "词", dailies, "背单词"},
		{"minutes", func(t *testing.T, a *App, tt *ui.Tester) {
			a.navigate("focus")
			tt.Frame()
			a.openClockDialog(&a.timerShowSetup, false)
			tt.Frame()
			fill(t, tt, "自定义分钟", "")
		}, "3", "5", func(a *App) string { return strconv.Itoa(a.Timer.Snapshot().Timer.TotalSec / 60) }, "35"},
		{"time spent", func(t *testing.T, a *App, tt *ui.Tester) {
			a.navigate("stats")
			tt.Frame()
			a.openTimeForm(timeForm{kind: formAdd, start: "08:00", end: "08:30"})
			tt.Frame()
			fill(t, tt, "时段名称", "")
		}, "晨", "跑", func(a *App) string {
			var out []string
			blocks, _ := a.dayTimelineCached(day)
			for _, b := range blocks {
				out = append(out, b.Title)
			}
			return strings.Join(out, ",")
		}, "晨跑"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, _ := listApp(t, 1060, 1000, "写周报", "写代码")
			tt, burst := bursts(a.MainView, 1060, 1000)
			tc.open(t, a, tt)
			tt.Type(tc.first)
			burst(tc.rest, ui.KeyEnter)
			got := tc.got(a)
			if tc.want == "" { // two that are to be the same
				var ok bool
				if got, tc.want, ok = strings.Cut(got, "="); !ok || got == "" {
					t.Fatal("nothing was found")
				}
			}
			if got != tc.want {
				t.Errorf("got %q, want %q", got, tc.want)
			}
		})
	}

	t.Run("little window", func(t *testing.T) {
		a, _ := listApp(t, 1060, 780)
		tt, burst := bursts(a.QuickView, quickWidth, quickHeight)
		tt.Type("买牛奶和")
		burst("面包 16:30", ui.KeyEnter)
		if tasks := a.Todo.Tasks(); len(tasks) != 1 || tasks[0].Title != "买牛奶和面包" || tasks[0].Alarm != "16:30" {
			t.Errorf("it added %+v", tasks)
		}
	})
}

func TestTabRightAfterANumber(t *testing.T) {
	a, _ := listApp(t, 1060, 1000)
	tt, burst := bursts(a.MainView, 1060, 1000)
	openSettings(a, setFocus)
	tt.Frame()
	fill(t, tt, "每日目标（分钟）", "")
	tt.Type("9")
	burst("0", ui.KeyTab)
	if goal := a.appPrefsSnapshot().GoalMin; goal != 90 {
		t.Errorf("the goal is %d minutes", goal)
	}
}
