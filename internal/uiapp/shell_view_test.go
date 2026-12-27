package uiapp

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

func TestSidebarMakesRoom(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "写周报")
	rail := func() bool {
		tt.Frame()
		return place(t, tt, "设置与备份").W < 100
	}
	toggle := func() bool {
		el, _ := tt.Access("切换侧栏")
		return !el.Disabled
	}
	if rail() || !toggle() {
		t.Fatal("a window of 1060 has room for the sidebar")
	}
	clickAll(t, tt, "切换今日时间轴侧栏")
	if !a.tlDrawerOpen || !rail() || toggle() {
		t.Fatalf("with the timeline open (%v): rail %v, toggle %v", a.tlDrawerOpen, rail(), toggle())
	}
	tt.SetSize(1300, 780)
	if rail() || !toggle() {
		t.Fatal("a window of 1300 has room for both")
	}
	clickAll(t, tt, "切换侧栏")
	if !rail() || !a.sidebarCollapsed {
		t.Fatal("the sidebar does not fold")
	}
	clickAll(t, tt, "切换侧栏", "切换今日时间轴侧栏")
	tt.SetSize(880, 600)
	if !rail() || toggle() || a.sidebarCollapsed {
		t.Fatalf("at 880: rail %v, toggle %v, folded by choice %v", rail(), toggle(), a.sidebarCollapsed)
	}
	// There is no room for the timeline here, so its button leads to the page of it.
	clickAll(t, tt, "切换今日时间轴侧栏")
	if a.activeOverlay != "stats" || a.statsTab != 0 || a.tlDrawerOpen {
		t.Fatalf("the button leads to %q", a.activeOverlay)
	}
	for _, page := range navPages {
		a.navigate(page.ID)
		tt.Frame()
		if _, ok := tt.Find("切换今日时间轴侧栏"); ok != (page.ID == "") {
			t.Errorf("on the page %q the button of the timeline is there: %v", page.Label, ok)
		}
	}
}

// Things that come and go by themselves leave the keyboard where it is, and what is being typed.
func TestKeyboardStaysPut(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "写周报")
	still := "off"
	a.Timer.SetPrefs(timer.PrefsPatch{Motion: &still})
	a.settingsTab = setDailies
	for _, at := range []struct{ page, control string }{
		{"", "新任务"}, {"focus", "开始专注"}, {"calendar", "下个月"}, {"stats", "复制周报"}, {"settings", "新重复任务"}} {
		a.navigate(at.page)
		tt.Frame()
		tabTo(t, tt, at.control)
		a.notices = []notice{{text: "有件事要说"}}
		a.Todo.AddDaily("每天的事 "+at.page, dateutil.Repeat{})
		a.SetPendingToast("一条消息", nil)
		tt.Frame()
		tt.Frame()
		wantTexts(t, tt, "有件事要说", "一条消息")
		wantFocus(t, tt, at.control)
		a.notices = nil
		tt.Frame()
		tt.Frame()
		wantFocus(t, tt, at.control)
	}
}

func TestEscapeOnToday(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "写周报")
	a.navigate("focus")
	a.openClockDialog(&a.timerShowSetup, false)
	tt.Frame()
	a.navigate("") // the dialog waits there, and has no part in what follows
	tt.Frame()
	hover(t, tt, "写周报")
	clickAll(t, tt, "安排 写周报")
	tt.Move(5, 500) // or its tooltip shows, which takes the first Escape
	press(tt, 0, ui.KeyEscape)
	if a.plan.task != "" {
		t.Fatal("Escape does not close the question when to do it")
	}
	a.Todo.ShiftView(-3)
	tt.Frame()
	clickAll(t, tt, "今日事")
	if day := a.Todo.ViewDay(); day != "2026-09-09" {
		t.Fatalf("今日事 leads to %s", day)
	}
}

func TestSearchOpensOverATooltip(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "写周报", "周末买菜")
	hover(t, tt, "搜索任务")
	tt.Advance(1500 * time.Millisecond)
	tt.Frame()
	press(tt, ui.Ctrl, ui.KeyF)
	for _, s := range []string{"周", "末"} {
		tt.Advance(50 * time.Millisecond)
		tt.Type(s)
	}
	tt.Frame()
	if a.search.query != "周末" {
		t.Fatalf("typed 周末, it searches for %q", a.search.query)
	}
	press(tt, 0, ui.KeyEnter)
	if a.search.open || a.foundTaskID != a.Todo.Tasks()[1].ID {
		t.Fatalf("still open: %v, found %q", a.search.open, a.foundTaskID)
	}
}

// Messages keep clear of what there is to click at the bottom of a page.
func TestMessagesKeepClear(t *testing.T) {
	below := func(tt *ui.Tester, msg, button string) {
		t.Helper()
		tt.Advance(300 * time.Millisecond) // they glide there
		m, b := place(t, tt, msg), place(t, tt, button)
		if m.Y+m.H > b.Y {
			t.Errorf("the message at %+v is on the button at %+v", m, b)
		}
	}
	a, _, tt := statsApp(t, minMainWidth, minMainHeight)
	for _, s := range []string{"第一件", "第二件", "第三件"} {
		a.SetPendingToast(s, nil)
	}
	tt.Frame()
	wantTexts(t, tt, "第一件", "第二件") // none in the place of another
	below(tt, "第三件", "+ 补录时段")
	clickAll(t, tt, "+ 补录时段")
	below(tt, "第三件", "时段名称")
}

func TestPlanThatWaitsSaysSo(t *testing.T) {
	a, c, main, _ := clockApp(t)
	a.Timer.Command("applyPlan", timer.CmdPayload{Plan: "classic"})
	a.Timer.Command("start")
	c.advance(3 * time.Hour) // the computer slept
	a.Timer.Tick()
	main.Frame()
	if a.Timer.Snapshot().Timer.Running {
		t.Fatal("the break began without anybody there")
	}
	wantTexts(t, main, "，等你开始")
}

func TestTextAsLargeAsInWindows(t *testing.T) {
	_, tt := listApp(t, 1060, 780, "写周报")
	normal := place(t, tt, "写周报").H
	for _, c := range []struct{ set, shown float32 }{{1.25, 1.25}, {2.25, 780.0 / minMainHeight}, {1, 1}} {
		tt.SetPreferences(ui.Preferences{TextScale: c.set})
		tt.Frame()
		tt.Frame()
		if got := place(t, tt, "写周报").H / normal; got < c.shown-0.06 || got > c.shown+0.06 {
			t.Errorf("text size %v in Windows shows as %v, want %v", c.set, got, c.shown)
		}
		if end := place(t, tt, "关闭"); end.X+end.W < 1058 || end.X+end.W > 1061 {
			t.Errorf("at %v the window ends at %v", c.set, end.X+end.W)
		}
	}
}

func TestNothingToUndoInOtherData(t *testing.T) {
	a, tt := listApp(t, 1060, 1100, "写周报", "买菜")
	chooseMenu(t, tt, "写周报", "删除任务")
	wantTasks(t, a, "买菜")
	openSettings(a, setData)
	tt.Frame()
	clickAll(t, tt, "清空全部数据…", "清空")
	tt.Advance(300 * time.Millisecond) // the message fades
	if hasText(tt, "撤销") {
		t.Error("the message with 撤销 outlasts the data")
	}
	a.navigate("")
	press(tt, ui.Ctrl, ui.KeyZ)
	wantTasks(t, a, "")
}

// While a round runs, every list says how long it still takes, in a window of any width.
func TestTheTimeIsOnEveryPage(t *testing.T) {
	for _, w := range []int{1060, 880, 720} {
		a, tt := listApp(t, w, 640, "写周报")
		a.Timer.StartTask(a.Todo.Tasks()[0].ID, a.Todo.TodayKey(), false)
		for _, day := range []string{"2026-09-09", "2026-09-10", "2026-09-08", dateutil.Someday} {
			a.goDay(day)
			tt.Frame()
			tt.Frame()
			if !tt.HasText("25:00") {
				t.Errorf("%d wide, the list of %s does not show the time", w, day)
			}
		}
	}
}

// The Focus Clock has the time, what it is for and the buttons of the round, all in sight in any window, and nothing
// to choose from. What can be chosen is on the Settings page.
func TestNothingButTheRoundOnTheFocusClock(t *testing.T) {
	for _, v := range []struct {
		w, h  int
		scale float32
	}{{720, 560, 1}, {1060, 780, 1.5}, {1060, 780, 1}} {
		c := &shotClock{wall: time.Date(2026, 9, 9, 16, 29, 50, 0, time.Local)}
		a := newClockApp(t, t.TempDir(), c)
		day, title := a.Todo.TodayKey(), "写方案"+strings.Repeat("，把上个季度的数据都核对一遍", 6)
		a.Todo.AddTaskOn(day, "寄快递", "16:30")
		id := a.Todo.AddTask(title).ID
		a.Todo.AddSteps(day, id, []string{"列提纲", "核对数据"})
		a.Todo.SetTaskNote(id, "会议号 482 113 907")
		tt := ui.NewTesterWith(a.MainView, v.w, v.h, ui.TesterOptions{Preferences: ui.Preferences{TextScale: v.scale}})
		a.Timer.Command("applyPlan", timer.CmdPayload{Plan: "classic"})
		a.navigate("focus")
		look := func() {
			t.Helper()
			tt.Frame()
			tt.Frame()
			for _, s := range tt.Texts() {
				for _, gone := range []string{"小窗", "晴空", "专注钟设置", "选择计划", "列提纲", "会议号", "从哪件事", "换一个", "其余"} {
					if strings.Contains(s, gone) {
						t.Errorf("%dx%d: the Focus Clock has %q", v.w, v.h, s)
					}
				}
			}
		}
		look()
		a.Timer.StartTask(id, day, false)
		a.Alarm.Tick()
		letPass(a, c, tt, 10*time.Second) // the alarm shows on top
		look()
		wantRung(t, tt, "16:30 的提醒：寄快递")
		last, caption := place(t, tt, "寄快递"), "标准番茄 · 第 1 / 8 段 · "+title
		for _, s := range []string{"24:50", caption, "暂停"} {
			b := place(t, tt, s)
			if b.Y < last.Y+last.H || b.Y+b.H > float32(v.h) || b.X < railWidth || b.X+b.W > float32(v.w) {
				t.Errorf("%dx%d, text x%g: %q is at %+v, after %+v", v.w, v.h, v.scale, s, b, last)
			}
			if last = b; s == "24:50" {
				last = inkOf(b)
			}
		}
	}
}

// A task stays with the clock from round to round, until it is taken off there.
func TestNextRoundWithoutTheTask(t *testing.T) {
	a, tt := listApp(t, 1060, 780, "写周报")
	a.navigate("focus")
	a.Timer.StartTask(a.Todo.Tasks()[0].ID, a.Todo.TodayKey(), false)
	tt.Frame()
	if _, ok := tt.Access("不记在这项任务上"); ok {
		t.Error("the task can be taken off during the round")
	}
	a.Timer.Command("reset")
	tt.Frame()
	wantTexts(t, tt, "写周报")
	clickAll(t, tt, "不记在这项任务上")
	tt.Frame()
	if hasText(tt, "写周报") || a.Timer.Snapshot().Timer.Task != nil {
		t.Error("the next round is still about the task")
	}
}
