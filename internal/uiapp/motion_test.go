package uiapp

import (
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// Building a page takes far longer than painting what moves on it, so nothing that goes on for a
// whole round may have the page built again and again.
func TestRunningRoundLeavesPagesAlone(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Timer.Command("start")
	if !a.mainShowsTime(a.Timer.Snapshot()) {
		t.Fatal("the main window would not show the time going down")
	}
	builds := 0
	count := func(view func(*ui.Context)) func(*ui.Context) {
		return func(c *ui.Context) { builds++; view(c) }
	}
	check := func(name string, tt *ui.Tester) {
		t.Helper()
		for _, active := range []bool{true, false} {
			tt.SetWindowActive(active)
			tt.Advance(2 * time.Second) // whatever moves as the page opens has settled
			builds = 0
			tt.Advance(2 * time.Second)
			if builds > 0 {
				t.Errorf("%s (in use: %v) was built %d times in two seconds in which nothing changed", name, active, builds)
			}
		}
	}
	for i, pg := range navPages {
		tt := ui.NewTester(count(a.MainView), 1060, 780)
		tt.Key(ui.Ctrl, ui.Key1+ui.Key(i))
		check(pg.Label, tt)
	}
	check("the floating window", ui.NewTester(count(a.TimerView), 320, 430))
	a.timerMiniPill = true
	check("the pill", ui.NewTester(count(a.TimerView), 264, 50))
}

func TestWaterMovesAlikeAtEveryFrameRate(t *testing.T) {
	flow := func(maxFPS float32) (level, wave, ribbon float64, paints int) {
		s := NewSeaState()
		v := SeaView{RemainRatio: 0.9, RemainSec: 900, Running: true, Motion: "full", Weather: "clear", MaxFPS: maxFPS,
			Now: time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local)}
		tt := ui.NewTester(func(c *ui.Context) {
			ui.Column(c).Fill().Children(func() {
				s.Draw(c, ui.Box(c).FillWidth().Height(400), v)
				s.DrawTideRibbon(c, ui.Box(c).FillWidth().Height(32), v)
				ui.Box(c).Size(1, 1).Draw(func(*ui.Painter, ui.Rect) { paints++ })
			})
		}, 600, 440)
		tt.Advance(time.Second)
		wave0, ribbon0 := s.wavePhase, s.ribbonPhase
		v.RemainRatio = 0.4
		tt.Frame()
		tt.Advance(200 * time.Millisecond)
		level = s.levelShown
		tt.Advance(800 * time.Millisecond)
		return level, s.wavePhase - wave0, s.ribbonPhase - ribbon0, paints
	}
	level, wave, ribbon, _ := flow(0)
	slowLevel, slowWave, slowRibbon, _ := flow(restFPS)
	if math.Abs(level-slowLevel) > 0.08 || level > 0.75 || level < 0.4 {
		t.Errorf("0.2 s after the level fell from 0.9 to 0.4 the water is at %.2f, and at %.2f when painted %d times a second", level, slowLevel, restFPS)
	}
	if math.Abs(wave-slowWave) > 0.15*wave || math.Abs(ribbon-slowRibbon) > 0.15*ribbon || wave <= 0 || ribbon <= 0 {
		t.Errorf("in a second the sea moved by %.2f and the ribbon by %.2f; painted %d times a second by %.2f and %.2f", wave, ribbon, restFPS, slowWave, slowRibbon)
	}
}
