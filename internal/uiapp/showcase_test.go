package uiapp

// Regenerates the showcase image and the README screenshots from the real views.
//
//	XI_SHOTS=$PWD/docs/screenshots go test -tags mygo_nowebview -run TestShowcaseShots ./internal/uiapp
//
// and the pictures of the installer's last page:
//
//	XI_WIZARD=$PWD/installer go test -tags mygo_nowebview -run TestWizardPictures ./internal/uiapp
//
// Skipped unless the variable names an output directory (an absolute path: the tests run in their package folder).

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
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
	a.Todo.SetTaskAlarm(a.Todo.TodayKey(), ts[0].ID, "16:30")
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
			title := []string{"写季度总结", "读论文", "改设计稿", "练口语", "深度工作"}[int(cellHash(d, k)*5)]
			add(past, 9+k*2, []int{25, 45, 25, 50}[k%4], title, "")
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

	// README: the Calendar with a day ahead beside it, and the week in Stats.
	{
		c := &shotClock{wall: time.Date(2026, 11, 27, 14, 5, 0, 0, time.Local)}
		a := newShotApp(t, c)
		seedShotData(a, c.wall)
		for _, of := range [][3]string{
			{"2026-11-28", "爬山，带上相机", "08:00"}, {"2026-11-29", "整理照片", ""},
			{"2026-11-30", "提交季度总结", "10:00"}, {"2026-11-30", "和设计师过一遍新图标", "15:30"}, {"2026-11-30", "取快递", ""},
			{dateutil.Someday, "学一首吉他曲", ""}, {dateutil.Someday, "给阳台换几盆花", ""},
		} {
			a.Todo.AddTaskOn(of[0], of[1], of[2])
		}
		tt := ui.NewTester(a.MainView, 1060, 780)
		tt.SetScale(2)
		tt.Key(ui.Ctrl, ui.Key3)
		a.goDay("2026-11-30")
		saveShot(t, tt, c, dir, "calendar", 6)

		tt.Key(ui.Ctrl, ui.Key4)
		a.statsTab = 1
		a.weeksBack = 1
		saveShot(t, tt, c, dir, "stats-week", 6)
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

// TestWizardPictures paints the sea below the logo, once for each usual scale of Windows: the installer
// would stretch a picture of another size without smoothing it.
func TestWizardPictures(t *testing.T) {
	dir := os.Getenv("XI_WIZARD")
	if dir == "" {
		t.Skip("set XI_WIZARD to an output directory to paint the installer's pictures again")
	}
	// The size of the picture on the page at 100 %, in the font of the Chinese wizard.
	const w, h = 164, 290
	for _, percent := range []int{100, 125, 150, 200} {
		sea := NewSeaState()
		tt := ui.NewTester(func(c *ui.Context) {
			box := ui.Column(c).Fill().Background(LightPalette.Paper).Padding(34, 0, 0, 0).AlignItems(ui.Center)
			sea.Draw(c, box, SeaView{RemainRatio: 0.62, Motion: "full", Weather: "clear", TimeLighting: true,
				Now: time.Date(2026, 11, 27, 6, 40, 0, 0, time.Local)})
			box.Children(func() { ui.Image(c, logoSource()).Size(52, 52) })
		}, w, h)
		tt.SetScale(float32(percent) / 100)
		for i := 0; i < 60; i++ {
			tt.Advance(100 * time.Millisecond)
			tt.Frame()
		}
		name := filepath.Join(dir, fmt.Sprintf("wizard-%d.bmp", percent))
		if err := os.WriteFile(name, bitmap(tt.Image()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// bitmap encodes img as a BMP file of 24 bits, the kind that every Windows control takes.
func bitmap(img image.Image) []byte {
	size := img.Bounds().Size()
	row := (size.X*3 + 3) &^ 3
	var b bytes.Buffer
	_ = binary.Write(&b, binary.LittleEndian, struct {
		Magic                  [2]byte
		File, Reserved, Offset uint32
		Header, Width, Height  uint32
		Planes, Bits           uint16
		Compression, Pixels    uint32
		_                      [4]uint32
	}{[2]byte{'B', 'M'}, uint32(54 + row*size.Y), 0, 54, 40, uint32(size.X), uint32(size.Y), 1, 24, 0, uint32(row * size.Y), [4]uint32{}})
	line := make([]byte, row)
	for y := size.Y - 1; y >= 0; y-- { // from the bottom up
		for x := 0; x < size.X; x++ {
			r, g, bl, _ := img.At(img.Bounds().Min.X+x, img.Bounds().Min.Y+y).RGBA()
			line[3*x], line[3*x+1], line[3*x+2] = byte(bl>>8), byte(g>>8), byte(r>>8)
		}
		b.Write(line)
	}
	return b.Bytes()
}
