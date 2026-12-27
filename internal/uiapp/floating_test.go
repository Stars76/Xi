package uiapp

import (
	"bytes"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

func TestCardStaysOnTheScreen(t *testing.T) {
	screen := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1040}
	for _, tc := range []struct{ r, want mygo.Rectangle }{
		{mygo.Rectangle{X: 100, Y: 200, Width: 320, Height: 430}, mygo.Rectangle{X: 100, Y: 200, Width: 320, Height: 430}},
		{mygo.Rectangle{X: 1650, Y: 980, Width: 320, Height: 430}, mygo.Rectangle{X: 1600, Y: 610, Width: 320, Height: 430}},
		{mygo.Rectangle{X: -40, Y: -10, Width: 320, Height: 430}, mygo.Rectangle{X: 0, Y: 0, Width: 320, Height: 430}},
		{mygo.Rectangle{X: 50, Y: 50, Width: 320, Height: 2000}, mygo.Rectangle{X: 50, Y: 0, Width: 320, Height: 2000}},
	} {
		if got := within(tc.r, screen); got != tc.want {
			t.Errorf("%v goes to %v, want %v", tc.r, got, tc.want)
		}
	}
	left := mygo.Rectangle{X: -1280, Y: 200, Width: 1280, Height: 984}
	if got := within(mygo.Rectangle{X: -100, Y: 1100, Width: 320, Height: 430}, left); got.X != -320 || got.Y != 754 {
		t.Errorf("on a screen at the left it goes to %v", got)
	}
}

func TestMainWindowFitsTheScreen(t *testing.T) {
	for _, tc := range []struct{ width, height, wantWidth, wantHeight int }{
		{1920, 1032, 1060, 780}, // 1920 × 1080
		{1536, 816, 1060, 768},  // at 125 %
		{1280, 672, 1060, 624},  // at 150 %
		{1097, 569, 1049, 560},  // at 175 %
		{0, 0, 1060, 780},       // unknown
	} {
		got := roomFor(mygo.Size{Width: mainWidth, Height: mainHeight}, mygo.Rectangle{Width: tc.width, Height: tc.height})
		if got != (mygo.Size{Width: tc.wantWidth, Height: tc.wantHeight}) {
			t.Errorf("on a screen of %d × %d it opens with %v", tc.width, tc.height, got)
		}
	}
}

func TestMainWindowCanBeReached(t *testing.T) {
	big, right := mygo.Rectangle{Width: 1920, Height: 1032}, mygo.Rectangle{X: 1920, Y: 100, Width: 1920, Height: 1032}
	notebook := mygo.Rectangle{Width: 1280, Height: 672}
	for name, tc := range map[string]struct {
		r, area mygo.Rectangle
		areas   []mygo.Rectangle
		want    mygo.Rectangle
	}{
		"in the middle":               {mygo.Rectangle{X: 430, Y: 126, Width: 1060, Height: 780}, big, nil, mygo.Rectangle{X: 430, Y: 126, Width: 1060, Height: 780}},
		"snapped to the left":         {mygo.Rectangle{X: -7, Y: 0, Width: 974, Height: 1039}, big, nil, mygo.Rectangle{X: -7, Y: 0, Width: 974, Height: 1039}},
		"snapped to the right":        {mygo.Rectangle{X: 953, Y: 0, Width: 974, Height: 1039}, big, nil, mygo.Rectangle{X: 953, Y: 0, Width: 974, Height: 1039}},
		"its foot below the screen":   {mygo.Rectangle{X: 430, Y: 700, Width: 1060, Height: 780}, big, nil, mygo.Rectangle{X: 430, Y: 700, Width: 1060, Height: 780}},
		"on two screens":              {mygo.Rectangle{X: 1400, Y: 200, Width: 1060, Height: 780}, right, []mygo.Rectangle{big, right}, mygo.Rectangle{X: 1400, Y: 200, Width: 1060, Height: 780}},
		"its title above the screen":  {mygo.Rectangle{X: 110, Y: -54, Width: 1060, Height: 780}, notebook, nil, mygo.Rectangle{X: 110, Y: 0, Width: 1060, Height: 672}},
		"its buttons past the screen": {mygo.Rectangle{X: 700, Y: 40, Width: 1060, Height: 600}, notebook, nil, mygo.Rectangle{X: 220, Y: 40, Width: 1060, Height: 600}},
		"from a bigger screen":        {mygo.Rectangle{X: 466, Y: 40, Width: 1500, Height: 1300}, notebook, nil, mygo.Rectangle{X: 0, Y: 0, Width: 1280, Height: 672}},
	} {
		if tc.areas == nil {
			tc.areas = []mygo.Rectangle{tc.area}
		}
		if got := reachable(tc.r, tc.area, tc.areas); got != tc.want {
			t.Errorf("%s: %v goes to %v, want %v", name, tc.r, got, tc.want)
		}
	}
}

// clockApp opens the app with a task of today and both windows; the tests move its clock.
func clockApp(t *testing.T) (a *App, c *shotClock, main, pip *ui.Tester) {
	t.Helper()
	c = &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a = newClockApp(t, t.TempDir(), c)
	a.Todo.AddTask("买菜")
	a.Todo.AddTask("写方案")
	return a, c, ui.NewTester(a.MainView, 1060, 780), ui.NewTester(a.TimerView, cardWidth, cardHeight)
}

func (c *shotClock) run(a *App, d time.Duration, windows ...*ui.Tester) {
	c.advance(d)
	a.Timer.Tick()
	for _, tt := range windows {
		tt.Frame()
		tt.Frame()
	}
}

func TestPillTellsThatTheRoundIsOver(t *testing.T) {
	a, c, _, pip := clockApp(t)
	a.Timer.StartTask(a.Todo.Tasks()[0].ID, "2026-09-09", false)
	pill := ui.NewTester(a.TimerView, pillWidth, pillHeight)
	a.SetTimerMiniPill(true)
	c.run(a, 10*time.Minute, pill)
	wantTexts(t, pill, "15:00")
	c.run(a, 15*time.Minute, pill)
	if !a.timerMiniPill {
		t.Fatal("the pill unfolded by itself")
	}
	wantTexts(t, pill, "专注完成！")
	clickAll(t, pill, "展开小窗")
	pip.Frame()
	wantTexts(t, pip, "专注完成！", "再来一轮", "休息 5 分钟", "知道了")
	clickAll(t, pip, "再来一轮")
	if now := a.Timer.Snapshot().Timer; !now.Running || now.Task == nil || now.Task.Title != "写方案" {
		t.Errorf("another round runs %v on %+v", now.Running, now.Task)
	}
}

// An open dialog has the keyboard to itself: Space must not start the clock behind it, and Tab stays inside.
func TestDialogsKeepTheKeyboard(t *testing.T) {
	a, c, main, pip := clockApp(t)
	still := "off" // each key takes the tester much longer with the sea in motion
	a.Timer.SetPrefs(timer.PrefsPatch{Motion: &still})
	a.navigate("focus")
	for name, open := range map[string]func(){
		"the plans": func() { a.openClockDialog(&a.timerShowSetup, false) },
		"the scene": func() { a.sceneModalOpen = true },
	} {
		open()
		main.Frame()
		main.Frame()
		outside := []string{"今日事", "搜索任务", "开始专注"}
		for range 25 {
			main.Key(0, ui.KeyTab)
			main.Frame()
			for _, s := range outside {
				if main.Focused(s) {
					t.Fatalf("with %s open, Tab goes to %q", name, s)
				}
			}
		}
		press(main, ui.Ctrl, ui.Key1)
		if a.activeOverlay != "focus" {
			t.Errorf("with %s open, Ctrl+1 turns the page", name)
		}
		a.timerShowSetup, a.sceneModalOpen = false, false
		main.Frame()
		open()
		main.Frame()
		press(main, 0, ui.KeyTab, ui.KeyEscape)
		if a.timerShowSetup || a.sceneModalOpen || a.activeOverlay != "focus" {
			t.Errorf("Escape does not just close %s", name)
		}
	}

	// The card of a finished round doesn't take what is being typed as its answer.
	a.navigate("")
	main.Frame()
	a.Timer.StartTask(a.Todo.Tasks()[0].ID, "2026-09-09", false)
	clickAll(t, main, "新任务")
	main.Type("写到一")
	c.run(a, 25*time.Minute, main, pip)
	wantTexts(t, main, "专注完成！")
	press(main, 0, ui.KeyEnter, ui.KeySpace)
	if now := a.Timer.Snapshot().Timer; !now.Idle || a.Todo.Tasks()[0].Done {
		t.Fatalf("typing on answered the card: running %v, done %v", now.Running, a.Todo.Tasks()[0].Done)
	}
	press(main, 0, ui.KeyEscape)
	if a.timerDoneVisible || a.newTaskDraft != "写到一" {
		t.Errorf("the card shows %v, the field has %q", a.timerDoneVisible, a.newTaskDraft)
	}
}

// A second click that comes too fast for a person is part of a double click. It must not land on the button
// that has taken the place of the first one.
func TestDoubleClickOnTheClock(t *testing.T) {
	doubleClickTime = 500 * time.Millisecond
	defer func() { doubleClickTime = 0 }()
	a, _, main, pip := clockApp(t)
	a.navigate("focus")
	main.Frame()
	for _, tt := range []*ui.Tester{main, pip} {
		clickAll(t, tt, "开始专注")
		tt.Frame()
		clickAll(t, tt, "暂停")
		clickAll(t, tt, "结束")
		if s := a.Timer.Snapshot().Timer; !s.Running {
			t.Fatalf("a double click on the start leaves %+v", s)
		}
		a.clockClickedAt = time.Time{}
		clickAll(t, tt, "结束")
		if s := a.Timer.Snapshot().Timer; !s.Idle || len(a.Timer.History()) != 0 {
			t.Fatalf("a round begun by mistake: %+v, history %+v", s, a.Timer.History())
		}
		a.clockClickedAt = time.Time{}
		tt.Frame()
	}
}

// Ending a round asks what becomes of its minutes.
func TestEndingARound(t *testing.T) {
	a, c, main, pip := clockApp(t)
	a.navigate("focus")
	for _, tt := range []*ui.Tester{main, pip} {
		begin := func(plan string) {
			if plan != "" {
				a.Timer.Command("applyPlan", timer.CmdPayload{Plan: plan})
			}
			a.Timer.Command("start")
			c.run(a, 10*time.Minute, tt)
		}
		choose := func(item string) timer.TimerView {
			t.Helper()
			clickAll(t, tt, "结束")
			tt.Frame()
			clickAll(t, tt, item)
			tt.Frame()
			return a.Timer.Snapshot().Timer
		}
		minutes := func() int { return a.Timer.Snapshot().Stats.Minutes }
		before := minutes()

		begin("")
		clickAll(t, tt, "结束")
		if tt.Key(0, ui.KeyEscape); !a.Timer.Snapshot().Timer.Running {
			t.Fatal("Escape ended the round")
		}
		if s := choose("提前完成，计入 10 分钟"); !s.Idle || minutes() != before+10 {
			t.Fatalf("%d minutes, %+v", minutes()-before, s)
		}
		wantTexts(t, tt, "专注完成！")
		clickAll(t, tt, "知道了")
		tt.Advance(300 * time.Millisecond)

		begin("")
		if s := choose("放弃这一轮，不计入"); !s.Idle || minutes() != before+10 {
			t.Fatalf("%d minutes of a round that was given up, %+v", minutes()-before, s)
		}

		begin("deep")
		if s := choose("计入 10 分钟，进入下一段"); !s.Running || s.Phase != "short" || minutes() != before+20 {
			t.Fatalf("%d minutes, %+v", minutes()-before, s)
		}
		if s := choose("结束计划"); !s.Idle || s.Plan != nil {
			t.Fatalf("the plan goes on: %+v", s)
		}
		begin("deep")
		if s := choose("计入 10 分钟，结束计划"); !s.Idle || s.Plan != nil || minutes() != before+30 {
			t.Fatalf("%d minutes, %+v", minutes()-before, s)
		}
		a.timerDoneVisible = false
		tt.Advance(300 * time.Millisecond)
	}
}

// At rest the length of a round can be changed beside the digits.
func TestLengthBesideTheDigits(t *testing.T) {
	a, _, main, pip := clockApp(t)
	a.navigate("focus")
	for _, tt := range []*ui.Tester{main, pip} {
		tt.Frame()
		clickAll(t, tt, "延长 5 分钟", "延长 5 分钟")
		wantTexts(t, tt, "35:00")
		clickAll(t, tt, "缩短 5 分钟", "缩短 5 分钟")
		if got := a.Timer.Prefs().Phases.Focus; got != 25*60 {
			t.Fatalf("%d seconds", got)
		}
	}
	for _, c := range [][3]int{{25, 5, 30}, {27, 5, 30}, {27, -5, 25}, {5, -5, 5}, {3, 5, 5}, {180, 5, 180}, {178, 5, 180}} {
		if got := nudged(c[0], c[1]); got != c[2] {
			t.Errorf("%d minutes by %d are %d, want %d", c[0], c[1], got, c[2])
		}
	}
	// In a plan, or while the clock runs, the length is given.
	a.Timer.Command("start")
	main.Frame()
	if _, ok := main.Find("延长 5 分钟"); ok {
		t.Error("the round can be made longer while it runs")
	}
}

func TestAnotherTaskDuringARound(t *testing.T) {
	a, c, main, _ := clockApp(t)
	on := func() string {
		if task := a.Timer.Snapshot().Timer.Task; task != nil {
			return task.Title
		}
		return ""
	}
	focus := func(title string) {
		t.Helper()
		a.navigate("")
		main.Frame()
		clickAll(t, main, "开始专注 "+title)
		main.Frame()
	}
	// A round without a task takes one on.
	a.Timer.Command("start")
	c.run(a, 5*time.Minute, main)
	focus("写方案")
	if left := a.Timer.Snapshot().Timer.LeftSec; on() != "写方案" || left != 20*60 {
		t.Fatalf("the round is on %q with %d s left", on(), left)
	}
	// One that has a task asks, and the keyboard is on the answer that loses nothing.
	focus("买菜")
	wantTexts(t, main, "先结束这一轮？", "已经专注了 5 分钟，可以照实计入，也可以放弃。")
	press(main, 0, ui.KeyEscape)
	if on() != "写方案" || a.activeOverlay != "" || a.askingRound(false) {
		t.Fatalf("Escape gave the round up for %q", on())
	}
	focus("买菜")
	press(main, 0, ui.KeyEnter)
	if on() != "买菜" || a.activeOverlay != "focus" || !a.Timer.Snapshot().Timer.Running || a.timerDoneVisible {
		t.Fatalf("the clock is on %q, the page %q", on(), a.activeOverlay)
	}
	if h := a.Timer.History(); len(h) != 1 || h[0].Result != "done" || h[0].TaskTitle != "写方案" || h[0].PlannedMinutes != 5 {
		t.Fatalf("history = %+v, want the 5 minutes on the first task", h)
	}
	c.run(a, 2*time.Minute, main)
	focus("写方案")
	clickAll(t, main, "放弃并更换")
	if h := a.Timer.History(); on() != "写方案" || len(h) != 2 || h[1].Result != "abandoned" {
		t.Fatalf("the clock is on %q, history = %+v", on(), h)
	}
	focus("买菜")
	if on() != "买菜" {
		t.Fatal("a round that has just begun is not worth a question")
	}
	// A break is no round to lose.
	a.Timer.Command("reset")
	a.Timer.Command("setPhase", timer.CmdPayload{Phase: "short"})
	a.Timer.Command("start")
	c.run(a, time.Minute, main)
	focus("写方案")
	if on() != "写方案" || a.Timer.Snapshot().Timer.Phase != "focus" {
		t.Fatalf("during a break the clock stays on %q", on())
	}
}

func TestScenePresetsCanBeUndone(t *testing.T) {
	a, _, main, _ := clockApp(t)
	openSettings(a, setFocus)
	main.Frame()
	before, length := a.seaSceneSnapshot(), a.Timer.Snapshot().Timer.TotalSec
	clickBelow(t, main, 780, "布置海域场景")
	if a.activeOverlay != "focus" {
		t.Fatalf("the scene is set on the page %q", a.activeOverlay)
	}
	clickAll(t, main, "雷暴")
	if sc := a.seaSceneSnapshot(); sc.WeatherMode != "storm" || a.Timer.Snapshot().Timer.TotalSec != 45*60 {
		t.Fatalf("the preset gives %s and %d s", sc.WeatherMode, a.Timer.Snapshot().Timer.TotalSec)
	}
	main.Frame()
	clickAll(t, main, "撤销")
	if sc := a.seaSceneSnapshot(); sc.WeatherMode != before.WeatherMode || sc.AmbientOn != before.AmbientOn || a.Timer.Snapshot().Timer.TotalSec != length {
		t.Errorf("after undoing: %s and %d s", sc.WeatherMode, a.Timer.Snapshot().Timer.TotalSec)
	}
}

// The sea does not play with the pointer: there is nothing on the Focus Clock to fiddle with.
func TestTheSeaMindsNoPointer(t *testing.T) {
	a, _, main, _ := clockApp(t)
	a.navigate("focus")
	main.Move(-1, -1)
	main.Frame()
	still := main.Image()
	main.Move(400, 620)
	main.Frame()
	if !bytes.Equal(still.Pix, main.Image().Pix) {
		t.Error("the sea moves under the pointer")
	}
}

// While a round of focus runs, the clock has the main window to itself, and the floating window shows its bars
// only while the pointer is there. A pause brings all of it back.
func TestTheRunningClockIsAlone(t *testing.T) {
	a, _, main, pip := clockApp(t)
	a.navigate("focus")
	a.Timer.Command("start")
	around := []string{"切换侧栏", "搜索任务", "今日事", "设置与备份"}
	main.Frame()
	for _, name := range around {
		if _, ok := main.Find(name); ok {
			t.Errorf("%s shows beside the running clock", name)
		}
	}
	for _, name := range []string{"暂停", "结束", "最小化", "关闭"} {
		if _, ok := main.Find(name); !ok {
			t.Errorf("there is no %s", name)
		}
	}

	p := LightPalette
	if a.Timer.Prefs().Theme == "dark" {
		p = DarkPalette
	}
	bar := ui.Rect{X: 2, Y: 2, W: 316, H: pipBar - 6}
	pip.Move(-1, -1)
	pip.Advance(time.Second)
	pip.Frame()
	if at, got, ok := plain(pip.Image(), bar, p.Paper); !ok {
		t.Errorf("the bar of the floating window shows %v at %v", got, at)
	}
	pip.Move(160, 200)
	pip.Advance(time.Second)
	pip.Frame()
	if _, _, ok := plain(pip.Image(), bar, p.Paper); ok {
		t.Error("the bar of the floating window does not come for the pointer")
	}

	clickAll(t, main, "暂停")
	main.Frame()
	for _, name := range around {
		if _, ok := main.Find(name); !ok {
			t.Errorf("%s has not come back with the pause", name)
		}
	}
	a.Timer.Command("start")
	main.Frame()
	press(main, 0, ui.KeyEscape)
	if a.activeOverlay != "" {
		t.Errorf("Escape leads from the clock to %q", a.activeOverlay)
	}
}
