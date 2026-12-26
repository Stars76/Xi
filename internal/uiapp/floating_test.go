package uiapp

import (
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
	clickAll(t, pill, "展开专注钟")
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
		"the plans":    func() { a.openClockDialog(&a.timerShowSetup, false) },
		"the settings": func() { a.openClockDialog(&a.timerShowSet, false) },
		"the scene":    func() { a.sceneModalOpen = true },
	} {
		open()
		main.Frame()
		main.Frame()
		outside := []string{"今日事", "搜索任务", "画中画", "开始专注"}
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
		a.timerShowSetup, a.timerShowSet, a.sceneModalOpen = false, false, false
		main.Frame()
		open()
		main.Frame()
		press(main, 0, ui.KeyTab, ui.KeyEscape)
		if a.timerShowSetup || a.timerShowSet || a.sceneModalOpen || a.activeOverlay != "focus" {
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

func TestDoubleClickOnReset(t *testing.T) {
	doubleClickTime = 500 * time.Millisecond
	defer func() { doubleClickTime = 0 }()
	a, c, main, pip := clockApp(t)
	a.navigate("focus")
	for sure, tt := range map[string]*ui.Tester{"确认放弃本轮": main, "确认放弃": pip} {
		a.Timer.Command("start")
		c.run(a, 3*time.Minute, tt)
		clickAll(t, tt, "重置")
		tt.Frame()
		clickAll(t, tt, sure)
		if a.Timer.Snapshot().Timer.Idle {
			t.Fatal("a double click gives the round up")
		}
		a.resetArmedAt = a.resetArmedAt.Add(-time.Second)
		tt.Frame()
		clickAll(t, tt, sure)
		if !a.Timer.Snapshot().Timer.Idle {
			t.Fatal("the second click a second later does nothing")
		}
		tt.Frame()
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
	wantTexts(t, main, "放弃这一轮？", "这一轮已经专注了 5 分钟。放弃后会记为中断，不计入专注时长。")
	press(main, 0, ui.KeyEnter)
	if on() != "写方案" || a.activeOverlay != "" {
		t.Fatalf("Enter gave the round up for %q", on())
	}
	focus("买菜")
	clickAll(t, main, "放弃并更换")
	if on() != "买菜" || a.activeOverlay != "focus" || !a.Timer.Snapshot().Timer.Running {
		t.Fatalf("the clock is on %q, the page %q", on(), a.activeOverlay)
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
	a.navigate("focus")
	main.Frame()
	before, length := a.seaSceneSnapshot(), a.Timer.Snapshot().Timer.TotalSec
	clickAll(t, main, "晴空", "雷暴")
	if sc := a.seaSceneSnapshot(); sc.WeatherMode != "storm" || a.Timer.Snapshot().Timer.TotalSec != 45*60 {
		t.Fatalf("the preset gives %s and %d s", sc.WeatherMode, a.Timer.Snapshot().Timer.TotalSec)
	}
	main.Frame()
	clickAll(t, main, "撤销")
	if sc := a.seaSceneSnapshot(); sc.WeatherMode != before.WeatherMode || sc.AmbientOn != before.AmbientOn || a.Timer.Snapshot().Timer.TotalSec != length {
		t.Errorf("after undoing: %s and %d s", sc.WeatherMode, a.Timer.Snapshot().Timer.TotalSec)
	}
}

// A click on the boat is a click on the boat, in either window.
func TestClickOnTheBoat(t *testing.T) {
	a, c, main, pip := clockApp(t)
	a.navigate("focus")
	for name, tt := range map[string]*ui.Tester{"main": main, "floating": pip} {
		tt.Frame()
		a.stageSea.TriggerEncounter(EncounterAngler, a.now(), false)
		c.advance(8 * time.Second) // it takes its time to come up
		tt.Frame()
		tt.Image()
		boat := a.stageSea.scene.active
		at := boat.bounds
		if tt == pip {
			at = boat.pipBounds
		}
		if at.W <= 0 {
			t.Fatalf("no boat in the %s window", name)
		}
		for _, off := range []float32{at.W + 80, 0} {
			tt.ClickAt(at.X+at.W/2+off, at.Y+at.H/2)
			if hit := boat.reactCount > 0; hit != (off == 0) {
				t.Errorf("in the %s window, a click %v beside the boat at %v hits it: %v", name, off, at, hit)
			}
		}
	}
}

// The water rises under the pointer, not beside it.
func TestTheSeaFollowsThePointer(t *testing.T) {
	a, _, main, pip := clockApp(t)
	a.navigate("focus")
	for _, tc := range []struct {
		name string
		tt   *ui.Tester
		x, y float32
	}{{"main", main, 400, 620}, {"floating", pip, 80, 320}} {
		tc.tt.Move(-1, -1)
		tc.tt.Frame()
		still := tc.tt.Image()
		tc.tt.Move(tc.x, tc.y)
		tc.tt.Frame()
		lit := tc.tt.Image()
		var sumX, sumY, n float32
		for y := range still.Bounds().Dy() {
			for x := range still.Bounds().Dx() {
				if still.RGBAAt(x, y) != lit.RGBAAt(x, y) {
					sumX, sumY, n = sumX+float32(x), sumY+float32(y), n+1
				}
			}
		}
		if dx, dy := sumX/n-tc.x, sumY/n-tc.y; n < 50 || dx < -40 || dx > 40 || dy < -60 || dy > 60 {
			t.Errorf("in the %s window %v pixels change, around (%v, %v) for the pointer at (%v, %v)", tc.name, n, sumX/n, sumY/n, tc.x, tc.y)
		}
	}
}
