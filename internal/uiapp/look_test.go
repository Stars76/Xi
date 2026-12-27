package uiapp

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// contrast is the contrast ratio of two opaque colours as WCAG has it.
func contrast(a, b ui.Color) float64 {
	light := func(c ui.Color) float64 {
		lin := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	}
	x, y := light(a), light(b)
	return (max(x, y) + 0.05) / (min(x, y) + 0.05)
}

// on is c as it looks on an opaque background.
func on(c, back ui.Color) ui.Color {
	a := float64(c.A) / 255
	mix := func(f, b uint8) uint8 { return uint8(math.Round(float64(f)*a + float64(b)*(1-a))) }
	return ui.Color{R: mix(c.R, back.R), G: mix(c.G, back.G), B: mix(c.B, back.B), A: 255}
}

func TestTextIsLegible(t *testing.T) {
	white := ui.Hex("#FFFFFF")
	for name, l := range map[string]look{"light": looks[0][0], "dark": looks[1][0], "strong light": looks[0][1], "strong dark": looks[1][1]} {
		p, th := l.palette, l.theme
		atLeast := func(want float64, what string, text, back ui.Color) {
			t.Helper()
			back = on(back, p.Paper)
			if got := contrast(on(text, back), back); got < want {
				t.Errorf("%s: %s has a contrast of %.2f", name, what, got)
			}
		}
		enough := 4.5
		if strings.HasPrefix(name, "strong") {
			enough = 7
		}
		check := func(what string, text, back ui.Color) {
			t.Helper()
			atLeast(enough, what, text, back)
		}
		backs := map[string]ui.Color{"paper": p.Paper, "surface": p.Surface, "surface 2": p.Surface2, "accent": p.AccentSoft,
			"timeline": p.TlBg, "chart": p.ChartBgB, "dock": p.TimerDockBg, "chip": p.TimerChipBg}
		for on, back := range backs {
			for what, ink := range map[string]ui.Color{"Navy": p.Navy, "Ink": p.Ink, "Ink2": p.Ink2, "Ink3": p.Ink3, "Ink4": p.Ink4, "BlueDeep": p.BlueDeep} {
				check(what+" on "+on, ink, back)
			}
		}
		// What is no text still has to be seen: the box to check, and the ring around what has the keyboard.
		for on, back := range map[string]ui.Color{"paper": p.Paper, "surface": p.Surface, "a line in use": p.AccentSoft} {
			atLeast(3, "an empty check box on "+on, p.CheckBorder, back)
			atLeast(3, "the focus ring on "+on, th.Focus, back)
			if enough > 4.5 {
				atLeast(3, "a line on "+on, p.Line, back)
				atLeast(3, "a border on "+on, p.BorderMid, back)
			}
		}
		check("the badge of what is done", p.DoneBadgeInk, p.DoneBadgeBg)
		check("a carried-over task", p.RolledInk, p.RolledBg)
		check("a warning", p.WarnInk, p.WarnBg)
		check("a running round", p.Success, p.SuccessSoft)
		check("a destructive action", p.Danger, p.DangerSoft)
		check("a badge in grey", p.Ink2, p.CreditBg)
		for what, fill := range map[string]ui.Color{"the top of a button": p.BtnA, "the bottom of a button": p.BtnB,
			"the top of a hovered button": p.BtnHotA, "the bottom of a hovered button": p.BtnHotB,
			"the accent": th.Accent, "the hovered accent": th.AccentHover, "the pressed accent": th.AccentPressed} {
			if p.Dark || what != "the pressed accent" {
				check("white on "+what, white, fill)
			}
		}
		if contrast(p.Ink3, p.Paper) <= contrast(p.Ink4, p.Paper) || contrast(p.Ink2, p.Paper) <= contrast(p.Ink3, p.Paper) {
			t.Errorf("%s: the inks do not get fainter from Ink2 to Ink4", name)
		}
	}
}

// lookApp is an app with a day's worth of data in one of the themes, on one of the pages.
func lookApp(t *testing.T, theme, page string) (*App, Palette) {
	return lookAppAt(t, &shotClock{wall: time.Date(2026, 9, 9, 13, 5, 0, 0, time.Local)}, theme, page)
}

func lookAppAt(t *testing.T, c *shotClock, theme, page string) (*App, Palette) {
	a := newClockApp(t, t.TempDir(), c)
	seedShotData(a, c.wall)
	a.Timer.SetPrefs(timer.PrefsPatch{Theme: &theme})
	a.navigate(page)
	_, p := BuildUITheme(theme == "dark", false)
	return a, p
}

// plain reports the first pixel of r that is not the colour c, or so close to it that nobody sees it.
func plain(img *image.RGBA, r ui.Rect, c ui.Color) (at image.Point, got color.RGBA, ok bool) {
	for y := int(r.Y); y < int(r.Y+r.H); y++ {
		for x := int(r.X); x < int(r.X+r.W); x++ {
			if q := img.RGBAAt(x, y); contrast(ui.Color{R: q.R, G: q.G, B: q.B, A: 255}, c) > 1.1 {
				return image.Pt(x, y), q, false
			}
		}
	}
	return image.Point{}, color.RGBA{}, true
}

// inkOf is where the digits show that the tester found at n, a line of text as high as the font wants it.
func inkOf(n ui.Rect) ui.Rect {
	const step = 4 // as countdownFor
	m := ui.Font{Family: FontNum, Size: 100}.Metrics()
	size := math.Round(float64(n.H*100/(m.Ascent+m.Descent+m.LineGap)/step)) * step
	return countdown(size).ink(n)
}

// The water follows the shape of the digits: it touches none, and yet comes close to them.
func TestSeaFollowsTheDigits(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		a, p := lookApp(t, theme, "focus")
		for name, tt := range map[string]*ui.Tester{
			"the Focus Clock":        ui.NewTester(a.MainView, 1060, 780),
			"the picture in picture": ui.NewTester(a.TimerView, 320, 430),
		} {
			tt.Frame()
			img := tt.Image()
			line, ok := tt.Find("25:00")
			if !ok {
				t.Fatalf("%s: %s shows no time", theme, name)
			}
			shape := countdown(math.Round(float64(inkOf(line).H/0.76/4))*4).shape(line, "25:00")
			if len(shape) < 15 {
				t.Fatalf("%s: %s has digits of %d stripes", theme, name, len(shape))
			}
			// Beyond the pixel at the edge, which the digits share.
			nearest := float32(math.Inf(1))
			for _, r := range shape {
				right := r.X + r.W
				for _, side := range []ui.Rect{{X: r.X - 3, Y: r.Y + 1, W: 2, H: r.H - 2}, {X: right + 2, Y: r.Y + 1, W: 1, H: r.H - 2}} {
					if at, got, ok := plain(img, side, p.Paper); !ok {
						t.Errorf("%s: %s has %v at %v, next to the time", theme, name, got, at)
					}
				}
				for d := float32(3); d < nearest; d++ {
					if _, _, ok := plain(img, ui.Rect{X: r.X - d, Y: r.Y, W: 1, H: r.H}, p.Paper); !ok {
						nearest = d
					}
				}
			}
			if nearest > 10 {
				t.Errorf("%s: %s has the water %v away from the time", theme, name, nearest)
			}
		}
	}
}

// The countdown makes use of the window it is in, and leaves the rest of the page its room.
func TestCountdownGrowsWithTheWindow(t *testing.T) {
	a, _ := lookApp(t, "light", "focus")
	last := float32(0)
	for _, size := range [][2]int{{720, 560}, {1060, 780}, {1920, 1032}} {
		tt := ui.NewTester(a.MainView, size[0], size[1])
		tt.Frame()
		n, _ := tt.Find("25:00")
		n = inkOf(n)
		start, _ := tt.Find("开始专注")
		if n.H <= last || n.Y < titleBarHeight || start.Y < n.Y+n.H || start.Y+start.H > float32(size[1]) {
			t.Errorf("in a window of %v the countdown is %v, and the button at %v", size, n, start)
		}
		last = n.H
	}
}

// Digits beside a button are level with it, whatever room their font wants above and below them.
func TestDigitsAreLevelWithTheButtons(t *testing.T) {
	a, p := lookApp(t, "light", "")
	a.timerMiniPill = true
	for _, v := range []struct {
		tt     *ui.Tester
		button string
	}{{ui.NewTester(a.MainView, 1060, 780), "开始专注"}, {ui.NewTester(a.TimerView, 264, 50), "开始计时"}} {
		v.tt.Frame()
		img := v.tt.Image()
		line, ok := v.tt.Find("25:00")
		b, there := v.tt.Access(v.button)
		if !ok || !there {
			t.Fatalf("no time beside %s", v.button)
		}
		top, bottom := img.Bounds().Max.Y, 0
		for y := range img.Bounds().Max.Y {
			for x := int(line.X); x < int(line.X+line.W); x++ {
				q := img.RGBAAt(x, y)
				if line.Y-6 < float32(y) && float32(y) < line.Y+line.H+6 && contrast(ui.Color{R: q.R, G: q.G, B: q.B, A: 255}, p.Paper) > 7 {
					top, bottom = min(top, y), max(bottom, y+1)
				}
			}
		}
		if off := float32(top+bottom)/2 - (b.Bounds.Y + b.Bounds.H/2); bottom <= top || off < -1 || off > 1 {
			t.Errorf("the digits, from %d to %d, are %.1f off the middle of %s, which is at %v", top, bottom, off, v.button, b.Bounds)
		}
	}
}

// A whale that surfaces above the countdown is whole, though the water keeps away there. One
// that surfaces behind the digits leaves them readable.
func TestWhaleNextToTheTime(t *testing.T) {
	for _, theme := range []string{"light", "dark"} {
		// The countdown and what is to be seen in r, a whale having come up after so many minutes, and
		// what was there before it did.
		look := func(minutes int) (digits, whale ui.Rect, p Palette, see func(r ui.Rect, fn func(now, before ui.Color))) {
			c := &shotClock{wall: time.Date(2026, 9, 9, 13, 5, 0, 0, time.Local)}
			a, p := lookAppAt(t, c, theme, "focus")
			a.Timer.Command("start")
			c.advance(time.Duration(minutes) * time.Minute)
			a.Timer.Tick()
			tt := ui.NewTester(a.MainView, 720, 560)
			tt.Frame()
			before := tt.Image()
			a.stageSea.TriggerEncounter(EncounterWhale, c.wall.Add(-5*time.Second), false)
			a.stageSea.scene.active.dir = -1
			tt.Advance(time.Millisecond)
			tt.Frame()
			digits, ok := tt.Find(fmt.Sprintf("%d:00", 25-minutes))
			if !ok {
				t.Fatal("no countdown")
			}
			now := tt.Image()
			return inkOf(digits), a.stageSea.scene.active.bounds, p, func(r ui.Rect, fn func(now, before ui.Color)) {
				for y := int(r.Y); y < int(r.Y+r.H); y++ {
					for x := int(r.X); x < int(r.X+r.W); x++ {
						q, b := now.RGBAAt(x, y), before.RGBAAt(x, y)
						fn(ui.Color{R: q.R, G: q.G, B: q.B, A: 255}, ui.Color{R: b.R, G: b.G, B: b.B, A: 255})
					}
				}
			}
		}

		begun := 8
		digits, whale, p, see := look(begun)
		row := whale.H / float32(len(artWhale))
		bottom := whale.Y + 7*row  // the rest is under water
		for digits.Y-bottom > 50 { // the water falls
			begun++
			digits, whale, p, see = look(begun)
			bottom = whale.Y + 7*row
		}
		if gap := digits.Y - bottom; gap < 0 {
			t.Fatalf("%s: the whale is %v above the digits", theme, gap)
		}
		var most, last float64
		see(whale, func(q, _ ui.Color) { most = max(most, contrast(q, p.Paper)) })
		see(ui.Rect{X: whale.X, Y: bottom - row, W: whale.W, H: row}, func(q, _ ui.Color) { last = max(last, contrast(q, p.Paper)) })
		if last < 0.9*most {
			t.Errorf("%s: the whale fades out towards the digits, from a contrast of %.1f to %.1f", theme, most, last)
		}

		var over ui.Rect
		for minutes := begun + 1; whale.X > over.X || whale.Y > over.Y+12 || over.H < 20; minutes++ { // when, that depends on the font
			if minutes > 20 {
				t.Fatalf("%s: the whale at %v is not behind the digits at %v", theme, whale, digits)
			}
			digits, whale, p, see = look(minutes)
			over = ui.Rect{X: digits.X, Y: digits.Y, W: whale.X + whale.W - digits.X, H: whale.Y + 5*row - digits.Y}
		}
		shows, strong := 0, 0
		see(over, func(q, before ui.Color) {
			if before != p.Paper || q == p.Paper {
				return // a digit, or nothing
			}
			shows++
			if contrast(p.Navy, q) < 4.5 {
				strong++
			}
		})
		// It shows whole beside the digits, as in the corner below a 1.
		if shows < 100 || strong > shows/20 {
			t.Errorf("%s: of the whale behind the digits %d pixels show, %d of them too much", theme, shows, strong)
		}
	}
}

func TestStatisticsLabelsStayDry(t *testing.T) {
	for tab, label := range map[int]string{1: "专注分钟", 3: "年度专注分钟"} {
		a, _ := lookApp(t, "light", "stats")
		a.statsTab = tab
		tt := ui.NewTester(a.MainView, 1060, 780)
		tt.Frame()
		img := tt.Image()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		// Next to the label, of 12 DIPs a character, there is the card alone, which is close to white.
		end := int(r.X) + 12*len([]rune(label))
		for y := int(r.Y); y < int(r.Y+r.H)+3; y++ {
			for x := end + 1; x < end+6; x++ {
				if c := img.RGBAAt(x, y); c.R < 0xF0 {
					t.Fatalf("water of the colour %v next to %q at %d, %d", c, label, x, y)
				}
			}
		}
	}
}

func TestFiguresAreEquallyHigh(t *testing.T) {
	a, p := lookApp(t, "light", "stats")
	tt := ui.NewTester(func(c *ui.Context) {
		a.renderFigures(c, 1555, "专注分钟", []figure{{45, "完成轮次"}, {2, "完成任务"}, {1, "连续天数"}}, p)
	}, 760, 200)
	tt.Frame()
	img := tt.Image()
	var feet [4]int // of the cards: where the border ends and their shadow begins
	for i := range feet {
		x := 760 * (2*i + 1) / 8
		for y := 198; y > 0 && feet[i] == 0; y-- {
			if int(img.RGBAAt(x, y+1).R)-int(img.RGBAAt(x, y).R) > 8 {
				feet[i] = y
			}
		}
	}
	if feet[0] < 80 || feet[1] != feet[0] || feet[2] != feet[0] || feet[3] != feet[0] {
		t.Errorf("the cards end at %v", feet)
	}
}

func TestTaskLinesAreStraight(t *testing.T) {
	a, p := lookApp(t, "light", "")
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	img := tt.Image()
	first, ok := tt.Find(a.Todo.Tasks()[0].Title)
	if !ok {
		t.Fatal("no task")
	}
	paper, line := color.RGBA{p.Paper.R, p.Paper.G, p.Paper.B, 255}, color.RGBA{p.LineSoft.R, p.LineSoft.G, p.LineSoft.B, 255}
	x, y := int(first.X), int(first.Y+first.H)
	for img.RGBAAt(x, y) == paper {
		y++
	}
	if got := img.RGBAAt(x, y); got != line {
		t.Fatalf("under the task there is %v, not a line", got)
	}
	left, right := x, x
	for img.RGBAAt(left-1, y) == line {
		left--
	}
	for img.RGBAAt(right+1, y) == line {
		right++
	}
	if right-left < 700 {
		t.Fatalf("the line goes from %d to %d", left, right)
	}
	for _, r := range []ui.Rect{{X: float32(left), Y: float32(y - 9), W: 11, H: 9}, {X: float32(right - 10), Y: float32(y - 9), W: 11, H: 9}} {
		if at, got, ok := plain(img, r, p.Paper); !ok {
			t.Errorf("the line turns up at its end: %v at %v", got, at)
		}
	}
}

func TestOneButtonStandsOut(t *testing.T) {
	filled := func(tt *ui.Tester, label string, p Palette) bool {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		c := tt.Image().RGBAAt(int(r.X)-6, int(r.Y+r.H/2))
		return c != (color.RGBA{p.Paper.R, p.Paper.G, p.Paper.B, 255})
	}
	a, p := lookApp(t, "light", "")
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	if !filled(tt, "开始专注", p) || filled(tt, "添加", p) {
		t.Error("on Today, starting a round stands out and nothing else")
	}
	for page, control := range map[int]string{setDailies: "添加", setTemplates: "保存模板", setData: "导出备份"} {
		openSettings(a, page)
		tt = ui.NewTester(a.MainView, 1060, 1100)
		tt.Frame()
		if filled(tt, control, p) != (page == setData) {
			t.Errorf("in the settings, the backup stands out and nothing else, but not %q", control)
		}
	}
}

func TestTodayCountsItsTasksOnceInThePage(t *testing.T) {
	a, _ := lookApp(t, "light", "")
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	wantTexts(t, tt, "02 / 05", "待机中 · 今日专注 75 分钟")
	for _, s := range tt.Texts() {
		if strings.Contains(s, "2/5") && s != "完成 2/5 项" { // the sidebar's
			t.Errorf("another count of the tasks: %q", s)
		}
	}
}

func TestRecordsShowTheirButtonOnDemand(t *testing.T) {
	a, _ := lookApp(t, "light", "stats")
	a.statsTab = 1
	tt := ui.NewTester(a.MainView, 1060, 1200) // the records are below the charts
	tt.Frame()
	shown := func() bool { return slices.Contains(tt.Texts(), "删除") }
	if shown() {
		t.Error("the button shows from the start")
	}
	hover(t, tt, "专注记录 2026-09-09 11:00 整理读书笔记")
	if !shown() {
		t.Error("the button does not show under the pointer")
	}
	tt.Move(5, 700)
	tt.Frame()
	if shown() {
		t.Error("the button stays")
	}

	before := len(a.Timer.History())
	for range 40 {
		if tt.Key(0, ui.KeyTab); shown() {
			break
		}
	}
	if !shown() {
		t.Fatal("the keyboard does not get to the button")
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if got := len(a.Timer.History()); got != before-1 {
		t.Errorf("%d records after deleting one of %d with the keyboard", got, before)
	}

	if err := tt.RightClick("专注记录 2026-09-09 09:00 完成架构文档与发布准备"); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem("删除记录"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := len(a.Timer.History()); got != before-2 {
		t.Errorf("%d records after deleting two of %d", got, before)
	}
}

func TestCalendarWeeksBeginOnMonday(t *testing.T) {
	a, _ := lookApp(t, "light", "calendar")
	tt := ui.NewTester(a.MainView, 1060, 780)
	tt.Frame()
	middle := func(s string) float32 {
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("no %q", s)
		}
		return r.X + r.W/2
	}
	for day, wd := range map[string]string{"7": "一", "9": "三", "6": "日", "1": "二"} {
		if d := math.Abs(float64(middle(day) - middle(wd))); d > 2 {
			t.Errorf("%s is not under %s", day, wd)
		}
	}
	if middle("一") > middle("日") {
		t.Error("the week begins on Sunday")
	}
}
