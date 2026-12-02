package uiapp

// Regenerates the showcase image and the README screenshots from the real views.
//
//	XI_SHOTS=$PWD/docs/screenshots go test -tags mygo_nowebview -run TestShowcaseShots ./internal/uiapp
//
// Skipped unless XI_SHOTS names an output directory (an absolute path: the test runs in its package folder).

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// shotClock is a wall clock and a monotonic clock the test moves by hand, so a round can be
// stopped at an exact point and an encounter caught mid-way.
type shotClock struct {
	wall time.Time
	mono time.Duration
}

func (c *shotClock) advance(d time.Duration) { c.wall = c.wall.Add(d); c.mono += d }

func newShotApp(t *testing.T, c *shotClock) *App {
	return NewApp(AppConfig{
		UserDataDir: t.TempDir(),
		Now:         func() time.Time { return c.wall },
		Mono:        func() time.Duration { return c.mono },
	})
}

// seedShotData fills the app with a believable day: tasks with steps and an alarm, a few already
// done, and most of a year of focus history so the stats have something to show.
func seedShotData(a *App, day time.Time) {
	for _, s := range []string{"校准 4 套天气环境音的响度", "整理读书笔记", "完成架构文档与发布准备", "阅读《深入理解计算机系统》第 6 章", "下午团队同步与进度复盘"} {
		a.Todo.AddTask(s)
	}
	ts := a.Todo.Tasks()
	a.Todo.SetTaskAlarm(ts[0].ID, "16:30")
	a.Todo.AddSubtask(ts[2].ID, "核对开源协议与自动发布")
	a.Todo.AddSubtask(ts[2].ID, "更新 README 截图")
	a.Todo.ToggleSubtask(ts[2].ID, a.Todo.Tasks()[2].Subtasks[0].ID)
	a.Todo.ToggleTask(ts[3].ID)
	a.Todo.ToggleTask(ts[4].ID)

	var hist []store.HistoryEntry
	add := func(d time.Time, hour, mins int, title, id string) {
		st := time.Date(d.Year(), d.Month(), d.Day(), hour, 0, 0, 0, time.Local)
		key := st.Format("2006-01-02")
		hist = append(hist, store.HistoryEntry{Day: key, Phase: "focus", Result: "done",
			PlannedMinutes: mins, ActualMinutes: mins, TaskTitle: title, TaskID: id, TaskDay: key,
			StartedAt: st.UTC().Format(time.RFC3339Nano), FinishedAt: st.Add(time.Duration(mins) * time.Minute).UTC().Format(time.RFC3339Nano)})
	}
	for d := 330; d >= 1; d-- {
		h := cellHash(d*7+3, 13)
		if h < 0.38 || (d > 200 && h < 0.7) {
			continue
		}
		past := day.AddDate(0, 0, -d)
		for k := 0; k < 1+int(h*4); k++ {
			add(past, 9+k*2, []int{25, 45, 25, 50}[k%4], "深度工作", "")
		}
	}
	add(day, 9, 50, ts[2].Title, ts[2].ID)
	add(day, 11, 25, ts[3].Title, ts[3].ID)
	a.Timer.RestoreHistoryEntries(hist)
	a.markStatsDirty()
}

func saveShot(t *testing.T, tt *ui.Tester, c *shotClock, dir, name string, frames int) {
	t.Helper()
	for i := 0; i < frames; i++ {
		c.advance(100 * time.Millisecond)
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	// Hold the clocks still for a moment so the rolling digits of the countdown come to rest.
	for i := 0; i < 12; i++ {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, tt.Image()); err != nil {
		t.Fatal(err)
	}
}

func TestShowcaseShots(t *testing.T) {
	dir := os.Getenv("XI_SHOTS")
	if dir == "" {
		t.Skip("set XI_SHOTS to an output directory to regenerate the screenshots")
	}

	// Showcase: the Focus Clock in the middle of a round at dawn. The sea has drained to the time
	// that is left, the low sun lays a path of light on it, and a small boat sits in the water.
	{
		c := &shotClock{wall: time.Date(2026, 11, 27, 6, 40, 0, 0, time.Local)}
		a := newShotApp(t, c)
		seedShotData(a, c.wall)
		a.sidebarCollapsed = true
		tt := ui.NewTester(a.MainView, 1280, 800)
		tt.SetScale(2)
		tt.Key(ui.Ctrl, ui.Key2)
		tt.Frame()
		task := a.Todo.Tasks()[2] // the task with steps
		if res := a.Timer.StartTask(task.ID, a.Todo.TodayKey(), false); !res.OK {
			t.Fatal(res.Error)
		}
		c.advance(10*time.Minute + 8*time.Second) // 14:52 of 25:00 left
		a.stageSea.TriggerEncounter(EncounterAngler, c.wall, false)
		c.advance(9 * time.Second)
		saveShot(t, tt, c, dir, "showcase", 60)
	}

	// README: Today, the Focus Clock with a whale by day, and the year in Stats.
	{
		c := &shotClock{wall: time.Date(2026, 11, 27, 14, 5, 0, 0, time.Local)}
		a := newShotApp(t, c)
		seedShotData(a, c.wall)
		tt := ui.NewTester(a.MainView, 1060, 660)
		tt.SetScale(2)
		saveShot(t, tt, c, dir, "today-light", 6)

		tt.Key(ui.Ctrl, ui.Key2)
		tt.Frame()
		a.stageSea.TriggerEncounter(EncounterWhale, c.wall, false)
		a.stageSea.scene.active.dir = -1
		c.advance(5 * time.Second)
		saveShot(t, tt, c, dir, "focus-whale-light", 6)

		a.stageSea.ClearEncounter()
		tt.Key(ui.Ctrl, ui.Key4)
		a.statsTab = 3
		saveShot(t, tt, c, dir, "stats-heatmap", 6)
	}

	// README: the Focus Clock at night in the dark theme, the lighthouse lit.
	{
		c := &shotClock{wall: time.Date(2026, 11, 27, 23, 10, 0, 0, time.Local)}
		a := newShotApp(t, c)
		seedShotData(a, c.wall)
		dark := "dark"
		a.Timer.SetPrefs(timer.PrefsPatch{Theme: &dark})
		tt := ui.NewTester(a.MainView, 1060, 660)
		tt.SetScale(2)
		tt.Key(ui.Ctrl, ui.Key2)
		tt.Frame()
		a.stageSea.TriggerEncounter(EncounterLighthouse, c.wall, false)
		c.advance(7 * time.Second)
		saveShot(t, tt, c, dir, "focus-night-dark", 6)
	}
}
