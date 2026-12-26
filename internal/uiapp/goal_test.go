package uiapp

import (
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

func TestGoalOfTheDay(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 13, 0, 0, 0, time.Local)} // a Wednesday
	dir := t.TempDir()
	a := newClockApp(t, dir, c)
	tt := ui.NewTester(a.MainView, 1060, 1000)
	wantTexts(t, tt, "待机中 · 今日专注 0 分钟", "专注 0 分钟 · 0 轮")

	openSettings(a, setFocus)
	tt.Frame()
	fill(t, tt, "每日目标（分钟）", "50")
	if a.goal() != 50 {
		t.Fatalf("the goal is %d", a.goal())
	}
	a.navigate("")
	tt.Frame()
	wantTexts(t, tt, "待机中 · 今日专注 0 / 50 分钟", "专注 0 / 50 分钟")

	// Each round tells how far it is, and the one that gets there says so.
	for _, want := range []string{"离今天的目标还差 25 分钟", "今天的目标 50 分钟达成了", ""} {
		a.Timer.Command("setPhase", timer.CmdPayload{Phase: "focus"})
		a.Timer.Command("start")
		c.advance(25 * time.Minute)
		a.Timer.Tick()
		tt.Frame()
		got, _ := a.goalNews(a.timerDoneEv)
		if !a.roundOver() || got != want || want != "" && !hasText(tt, want) {
			t.Fatalf("after a round: %q, want %q, on screen %q", got, want, tt.Texts())
		}
		clickAll(t, tt, "知道了")
	}
	wantTexts(t, tt, "专注 75 / 50 分钟")

	// The week shows on how many days it was reached.
	a.Timer.RestoreHistoryEntries([]store.HistoryEntry{
		roundAt(time.Date(2026, 9, 7, 9, 0, 0, 0, time.Local), 50, 50, "写方案"),
		roundAt(time.Date(2026, 9, 8, 9, 0, 0, 0, time.Local), 25, 25, "写方案"),
	})
	a.markTotalsDirty()
	a.navigate("stats")
	a.statsTab = 1
	tt.Frame()
	wantTexts(t, tt, "日均 50 分钟 · 2 天达到目标")

	// It is there after a restart, and 0 takes it away.
	_ = a.Store.Flush()
	b := newClockApp(t, dir, c)
	if b.goal() != 50 {
		t.Fatalf("after a restart the goal is %d", b.goal())
	}
	b.setGoal(0)
	tt = ui.NewTester(b.MainView, 1060, 1000)
	wantTexts(t, tt, "待机中 · 今日专注 75 分钟", "专注 75 分钟 · 3 轮")
	if news, _ := b.goalNews(&timer.Event{Phase: "focus", Minutes: 25, MinutesToday: 25}); news != "" {
		t.Errorf("without a goal: %q", news)
	}
}
