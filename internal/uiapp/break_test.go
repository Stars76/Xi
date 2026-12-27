package uiapp

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// newBreakApp has a task and is one minute into the first break of the classic plan.
func newBreakApp(t *testing.T) (*App, *shotClock) {
	t.Helper()
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	id := a.Todo.AddTask("写方案").ID
	a.Timer.Command("applyPlan", timer.CmdPayload{Plan: "classic"})
	a.Timer.StartTask(id, "2026-09-09", false)
	c.advance(25 * time.Minute)
	a.Timer.Tick()
	c.advance(time.Minute)
	a.Timer.Tick()
	if s := a.Timer.Snapshot().Timer; s.Phase != "short" || !s.Running || s.LeftSec != 4*60 {
		t.Fatalf("timer = %+v, want a break with 4 minutes left", s)
	}
	return a, c
}

func TestBreakCanEndSoonerOrLater(t *testing.T) {
	for _, pip := range []bool{false, true} {
		t.Run(map[bool]string{false: "main window", true: "floating window"}[pip], func(t *testing.T) {
			a, _ := newBreakApp(t)
			a.navigate("focus")
			tt := ui.NewTester(a.MainView, 1060, 780)
			if pip {
				tt = ui.NewTester(a.TimerView, 320, 430)
			}
			clickAll(t, tt, "延长 5 分钟")
			if s := a.Timer.Snapshot().Timer; s.LeftSec != 9*60 || !s.Running {
				t.Fatalf("timer = %+v, want 9 minutes left", s)
			}
			clickAll(t, tt, "暂停")
			wantTexts(t, tt, "继续", "跳过休息")
			if !pip {
				wantTexts(t, tt, "短休息 · 标准番茄 · 第 2 / 8 段")
			}
			clickAll(t, tt, "跳过休息")
			if s := a.Timer.Snapshot().Timer; s.Phase != "focus" || !s.Running || s.LeftSec != 25*60 || s.Plan == nil || s.Plan.Index != 2 {
				t.Fatalf("timer = %+v, want the second round of the plan", s)
			}
			tt.Frame()
			if tt.HasText("跳过休息") || tt.HasText("延长 5 分钟") {
				t.Fatal("a round of focus has the buttons of a break")
			}
			// The minutes rested are kept, and no focus is made of them.
			h := a.Timer.History()
			if len(h) != 2 || h[1].Phase != "short" || a.Timer.Snapshot().Stats.Minutes != 25 {
				t.Fatalf("history = %+v", h)
			}
		})
	}
}

func TestStateOfABreak(t *testing.T) {
	a, _ := newBreakApp(t)
	tt := ui.NewTester(a.MainView, 1060, 780)
	wantTexts(t, tt, "短休息 · 今日专注 25 分钟", "短休息 4:00")
	if tt.HasText("专注中") {
		t.Fatalf("a break is called focus: %q", tt.Texts())
	}
	if got := trayTitle(a.Timer.Snapshot()); got != "短休息 4:00" {
		t.Errorf("the tray says %q", got)
	}
	a.Timer.Command("pause")
	tt.Frame()
	wantTexts(t, tt, "休息已暂停 · 今日专注 25 分钟", "继续")
	if got := trayTitle(a.Timer.Snapshot()); got != "休息已暂停 4:00" {
		t.Errorf("the tray says %q", got)
	}
}

func TestTrayMenu(t *testing.T) {
	a, c := newBreakApp(t)
	menu := func() string {
		var list []string
		for _, m := range NewTray(a).buildMenu(a.Timer.Snapshot()).Items()[1:] { // after the title
			label := m.Label
			if m.Type == mygo.MenuItemRadio && m.Checked {
				label += "*"
			}
			if m.Disabled {
				label = "(" + label + ")"
			}
			if label != "" {
				list = append(list, label)
			}
		}
		return strings.Join(list, "|")
	}
	const phases, rest = "|专注 25 分钟|短休息 5 分钟*|长休息 15 分钟", "|记一件事|打开小窗|显示主窗口|退出"
	if got := menu(); got != "暂停|跳过休息|延长 5 分钟|结束计划"+phases+rest {
		t.Errorf("during a break: %s", got)
	}
	a.Timer.Command("pause")
	if got := menu(); got != "继续|跳过休息|延长 5 分钟|结束计划"+phases+rest {
		t.Errorf("during a paused break: %s", got)
	}
	a.Timer.Command("reset")
	const focus = "|专注 25 分钟*|短休息 5 分钟|长休息 15 分钟"
	if got := menu(); got != "开始"+focus+rest {
		t.Errorf("before a round: %s", got)
	}
	a.Timer.Command("start")
	c.advance(10 * time.Minute)
	if got := menu(); got != "暂停|提前完成，计入 10 分钟|放弃这一轮，不计入"+focus+rest {
		t.Errorf("during a round: %s", got)
	}
}

func TestTrayOffersToSkipABreak(t *testing.T) {
	a, _ := newBreakApp(t)
	item := func(label string) *mygo.MenuItem {
		items := NewTray(a).buildMenu(a.Timer.Snapshot()).Items()
		if i := slices.IndexFunc(items, func(m *mygo.MenuItem) bool { return strings.Contains(m.Label, label) }); i >= 0 {
			return items[i]
		}
		return nil
	}
	item("延长 5 分钟").Click(nil, nil)
	if s := a.Timer.Snapshot().Timer; s.LeftSec != 9*60 {
		t.Fatalf("%d seconds left, want 9 minutes", s.LeftSec)
	}
	item("跳过休息").Click(nil, nil)
	if s := a.Timer.Snapshot().Timer; s.Phase != "focus" || !s.Running {
		t.Fatalf("timer = %+v, want the next round", s)
	}
	if item("跳过休息") != nil || item("延长 5 分钟") != nil {
		t.Fatal("the menu of a round of focus offers to skip a break")
	}
}

// The next step of a plan is said in the main window: in the floating one the message would cover the
// buttons of the break that begins.
func TestFloatingWindowKeepsItsControls(t *testing.T) {
	a, c := newBreakApp(t)
	pip := ui.NewTester(a.TimerView, 320, 430)
	tt := ui.NewTester(a.MainView, 1060, 780)
	if tt.HasText("第 2/8 段") {
		t.Fatal("a message of a minute ago is shown")
	}
	c.advance(4 * time.Minute)
	a.Timer.Tick()
	if pip.Frame(); pip.HasText("第 3/8 段") {
		t.Fatal("a message covers the floating window")
	}
	tt.Frame()
	wantTexts(t, tt, "第 3/8 段：专注 25 分钟")
}

func TestSpaceInTheFloatingWindow(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	state := func() string {
		c.advance(2 * time.Second)
		a.Timer.Tick()
		return clockState(a.Timer.Snapshot().Timer)
	}
	for _, pill := range []bool{false, true} {
		a.timerMiniPill = pill
		tt := ui.NewTester(a.TimerView, 320, 430)
		main := "开始专注"
		if pill {
			tt = ui.NewTester(a.TimerView, 264, 50)
			main = "开始计时"
		}
		for _, want := range []string{"专注中", "已暂停", "专注中"} {
			if tt.Key(0, ui.KeySpace); state() != want {
				t.Fatalf("pill %v: %q after Space, want %q", pill, state(), want)
			}
		}
		// A button that has the focus takes Space for itself: the clock changes once, not twice.
		a.Timer.Command("reset")
		tt.Frame()
		clickAll(t, tt, main)
		if state() != "专注中" {
			t.Fatalf("pill %v: %q after a click", pill, state())
		}
		if tt.Key(0, ui.KeySpace); state() != "已暂停" {
			t.Fatalf("pill %v: %q after a click and Space, want one change", pill, state())
		}
		a.Timer.Command("reset")
		if pill {
			// The main window's overlay is not in the pill's way.
			a.openClockDialog(&a.timerShowSetup, false)
			tt = ui.NewTester(a.TimerView, 264, 50)
			if tt.Key(0, ui.KeySpace); state() != "专注中" {
				t.Fatalf("Space does nothing in the pill while the main window shows the plans: %q", state())
			}
			continue
		}
		a.openClockDialog(&a.timerShowSet, true)
		tt = ui.NewTester(a.TimerView, 320, 430)
		if tt.Key(0, ui.KeySpace); state() != "待机中" {
			t.Fatalf("Space began a round behind the settings: %q", state())
		}
		a.timerShowSet = false
	}
}

// fill puts v in the field with this label.
func fill(t *testing.T, tt *ui.Tester, label, v string) {
	t.Helper()
	r, ok := tt.Find(label)
	if !ok {
		t.Fatalf("no field %q on screen: %q", label, tt.Texts())
	}
	tt.ClickAt(r.X+20, r.Y+r.H/2)
	tt.Key(ui.Ctrl, ui.KeyA)
	tt.Type(v)
	tt.Frame()
}

func TestEditAPlan(t *testing.T) {
	for _, pip := range []bool{false, true} {
		t.Run(map[bool]string{false: "main window", true: "floating window"}[pip], func(t *testing.T) {
			c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
			a := newClockApp(t, t.TempDir(), c)
			a.navigate("focus")
			a.openClockDialog(&a.timerShowSetup, pip)
			tt := ui.NewTester(a.MainView, 1060, 780)
			if pip {
				tt = ui.NewTester(a.TimerView, 320, 640)
			}
			fill := func(label, v string) { t.Helper(); fill(t, tt, label, v) }
			clickAll(t, tt, "修改计划 深专注")
			wantTexts(t, tt, "修改计划", "全程 1 小时 50 分钟")
			if tt.HasText("恢复默认") {
				t.Fatal("a plan nobody changed can be put back")
			}
			fill("计划名称", "  ")
			clickAll(t, tt, "保存")
			wantTexts(t, tt, "请给计划起个名字")
			fill("计划名称", "写作")
			fill("专注（分钟）", "50")
			fill("轮数（轮）", "3")
			fill("最后的长休息（分钟）", "0")
			wantTexts(t, tt, "全程 2 小时 40 分钟", "恢复默认")
			clickAll(t, tt, "保存")
			if got := a.Timer.Prefs().Plans[1]; got != (store.PlanDef{Key: "deep", Name: "写作", Rounds: 3, Focus: 50, Short: 5}) || a.planEdit != nil {
				t.Fatalf("plan = %+v, still editing: %v", got, a.planEdit != nil)
			}

			// It is there after a restart, and chosen like any other.
			clickAll(t, tt, "写作")
			if s := a.Timer.Snapshot().Timer; s.Plan == nil || s.Plan.Name != "写作" || s.Plan.Total != 5 || s.TotalSec != 50*60 {
				t.Fatalf("timer = %+v, plan = %+v", s, s.Plan)
			}
			if err := a.Store.Flush(); err != nil {
				t.Fatal(err)
			}
			if again := newClockApp(t, a.Store.Dir(), c); again.Timer.Prefs().Plans[1].Name != "写作" {
				t.Fatalf("after a restart the plans are %+v", again.Timer.Prefs().Plans)
			}

			// Escape leaves the form first, then the list, without a change.
			a.openClockDialog(&a.timerShowSetup, pip)
			tt.Frame()
			clickAll(t, tt, "修改计划 写作")
			fill("计划名称", "别的")
			if tt.Key(0, ui.KeyEscape); a.planEdit != nil || !a.timerShowSetup {
				t.Fatal("Escape did not go back to the plans")
			}
			clickAll(t, tt, "修改计划 写作", "恢复默认", "保存")
			if got := a.Timer.Prefs().Plans[1]; got != timer.DefaultPlans[1] {
				t.Fatalf("plan = %+v, want the default", got)
			}
			// So do the buttons to close them.
			clickAll(t, tt, "修改计划 标准番茄", "关闭修改计划")
			if a.planEdit != nil || !a.timerShowSetup {
				t.Fatal("closing the form did not go back to the plans")
			}
			clickAll(t, tt, "关闭时长与计划")
			if a.timerShowSetup {
				t.Fatal("the plans are still shown")
			}
		})
	}
}

func TestLengthsInSettings(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	openSettings(a, setFocus)
	tt := ui.NewTester(a.MainView, 1060, 780)
	fill(t, tt, "专注（分钟）", "40")
	fill(t, tt, "短休息（分钟）", "8")
	fill(t, tt, "长休息（分钟）", "20")
	if got, want := a.Timer.Prefs().Phases, (timer.Phases{Focus: 40 * 60, Short: 8 * 60, Long: 20 * 60}); got != want {
		t.Fatalf("lengths = %+v, want %+v", got, want)
	}
	if s := a.Timer.Snapshot().Timer; s.TotalSec != 40*60 {
		t.Fatalf("the clock stands at %d seconds, want 40 minutes", s.TotalSec)
	}
	a.navigate("focus")
	a.openClockDialog(&a.timerShowSetup, false)
	tt.Frame()
	wantTexts(t, tt, "短休息 8 分钟", "长休息 20 分钟")
	clickAll(t, tt, "短休息 8 分钟")
	if s := a.Timer.Snapshot().Timer; s.Phase != "short" || s.TotalSec != 8*60 {
		t.Fatalf("timer = %+v, want a break of 8 minutes", s)
	}
}
