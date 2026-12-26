package uiapp

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

func TestFindTasks(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	add := func(day, title string, steps ...string) {
		a.Todo.SetViewDay(day)
		id := a.Todo.AddTask(title).ID
		for _, s := range steps {
			a.Todo.AddSubtask(id, s)
		}
	}
	add("2026-09-08", "更新 README")
	add("2026-09-09", "发布 3.2", "检查 Readme 截图", "写更新说明")
	add("2026-09-10", "readme 翻译")
	add("2026-09-10", "买菜")

	find := func(q string, limit int) string {
		hits, more := findTasks(a.Todo.Days(), q, limit)
		var out []string
		for _, h := range hits {
			s := h.day[8:] + " " + h.task.Title
			if h.step != "" {
				s += "/" + h.step
			}
			out = append(out, s)
		}
		return fmt.Sprint(strings.Join(out, ", "), " +", more)
	}
	for q, want := range map[string]string{
		"readme":    "10 readme 翻译, 09 发布 3.2/检查 Readme 截图, 08 更新 README +0",
		"README 更新": "09 发布 3.2/检查 Readme 截图, 08 更新 README +0",
		"发布  截图":    "09 发布 3.2/检查 Readme 截图 +0",
		"发布 菜":      " +0",
		"   ":       " +0",
		"":          " +0",
	} {
		if got := find(q, 9); got != want {
			t.Errorf("%q found %q, want %q", q, got, want)
		}
	}
	if got := find("readme", 1); got != "10 readme 翻译 +2" {
		t.Errorf("with room for one: %q", got)
	}
}

func TestMarkWords(t *testing.T) {
	blue := ui.Hex("#0067D6")
	for _, tc := range []struct{ text, words, want string }{
		{"更新 README 截图", "readme", "更新 |[README]| 截图"},
		{"截图截图", "截图 图截", "[截图截图]"},
		{"没有", "别的", "没有"},
		{"短", "比它长得多的词", "短"},
		{"İstanbul 之行", "之行", "İstanbul |[之行]"},
	} {
		var got []string
		for _, s := range markWords(tc.text, strings.Fields(tc.words), blue) {
			if s.Color == blue {
				s.Text = "[" + s.Text + "]"
			}
			got = append(got, s.Text)
		}
		if g := strings.Join(got, "|"); g != tc.want {
			t.Errorf("%q in %q: %q, want %q", tc.words, tc.text, g, tc.want)
		}
	}
}

func TestSearchOpensTheTask(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Todo.SetViewDay("2026-08-30")
	for i := range 30 {
		a.Todo.AddTask(fmt.Sprintf("八月的第 %d 件事", i+1))
	}
	first := a.Todo.Tasks()[29]
	a.Todo.AddSubtask(first.ID, "带上护照")
	a.collapsed[first.ID] = true
	a.Todo.SetViewDay("2026-09-08")
	a.Todo.AddTask("寄护照复印件")
	a.Todo.ToggleTask(a.Todo.Tasks()[0].ID)
	a.Todo.SetViewDay("2026-09-09")
	a.Todo.AddTask("换护照")
	a.onlyOpen, a.doneGroupOpen = true, false
	a.navigate("stats")
	tt := ui.NewTester(a.MainView, 1060, 780)
	shown := func(s string) bool {
		r, ok := tt.Find(s)
		return ok && r.Y > 180 && r.Y+r.H < 780
	}

	// The arrows go through the results, from the latest day back.
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Type("护照")
	wantTexts(t, tt, "昨天 星期二", "今天 星期三", "8月30日 星期日")
	tt.Key(0, ui.KeyUp) // already at the first
	tt.Key(0, ui.KeyDown)
	tt.Key(0, ui.KeyEnter)
	if a.search.open || a.activeOverlay != "" || a.Todo.ViewDay() != "2026-09-08" || !shown("寄护照复印件") {
		t.Fatalf("day %s, page %q, on screen: %q", a.Todo.ViewDay(), a.activeOverlay, tt.Texts())
	}

	// A step of a folded task far down the list comes into view, marked for a moment.
	clickAll(t, tt, "搜索任务")
	tt.Type("带上")
	clickAll(t, tt, "打开 8月30日 八月的第 1 件事")
	if a.Todo.ViewDay() != "2026-08-30" || !shown("八月的第 1 件事") || !shown("带上护照") {
		t.Fatalf("day %s, on screen: %q", a.Todo.ViewDay(), tt.Texts())
	}
	if a.foundTaskID != first.ID {
		t.Fatal("the task found is not marked")
	}
	a.foundAt = a.foundAt.Add(-foundMark)
	tt.Frame()
	if a.foundTaskID != "" {
		t.Fatal("the mark stays")
	}

	// Another query, no result, and Escape, which leaves everything as it was.
	tt.Key(ui.Ctrl, ui.KeyF)
	if tt.HasText("没有找到相关的任务") || a.search.query != "" {
		t.Fatal("the search does not begin empty")
	}
	tt.Type("没有这个")
	wantTexts(t, tt, "没有找到相关的任务")
	tt.Key(0, ui.KeyEnter)
	if !a.search.open {
		t.Fatal("Enter closed a search without a result")
	}
	tt.Key(0, ui.KeyEscape)
	if a.search.open || a.Todo.ViewDay() != "2026-08-30" {
		t.Fatalf("after Escape: open %v, day %s", a.search.open, a.Todo.ViewDay())
	}

	// Many results are cut, with a hint.
	for i := range searchLimit {
		a.Todo.AddTask(fmt.Sprintf("第 %d 份清单", i))
	}
	tt.Key(ui.Ctrl, ui.KeyF)
	tt.Type("第")
	wantTexts(t, tt, "还有 30 条更早的")
	a.search.sel = searchLimit - 2
	for range 3 {
		tt.Key(0, ui.KeyDown)
	}
	last := a.search.hits[searchLimit-1].task.Title
	if r, ok := tt.Find("打开 8月30日 " + last); !ok || r.H == 0 || r.Y+r.H > 64+520 || a.search.sel != searchLimit-1 {
		t.Fatalf("at result %d of %d, the last is at %+v", a.search.sel, len(a.search.hits), r)
	}
}

// A title being typed is saved as the user turns to another page, and its editor doesn't get in the way there.
func TestShortcutsWithAnEditorLeftOpen(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.startTitle(*a.Todo.AddTask("写方案"))
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	tt.Key(0, ui.KeyEnd)
	tt.Type("初稿")
	if tt.Key(ui.Ctrl, ui.KeyF); a.search.open {
		t.Fatal("the search opened over an editor")
	}
	a.navigate("calendar")
	tt.Frame()
	if tt.Key(ui.Ctrl, ui.KeyF); !a.search.open {
		t.Fatal("Ctrl+F does nothing on the calendar while a title is being edited in the list")
	}
	tt.Key(0, ui.KeyEscape)
	if a.search.open || a.activeOverlay != "calendar" {
		t.Fatalf("Escape: search open %v, page %q", a.search.open, a.activeOverlay)
	}
	if got := taskTitles(a.Todo.Tasks()); got != "写方案初稿" || a.editingTaskID != "" {
		t.Fatalf("the tasks are %q, editing %q", got, a.editingTaskID)
	}
}
