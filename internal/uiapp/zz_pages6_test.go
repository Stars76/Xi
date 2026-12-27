package uiapp

// Pictures of screens in both themes. OUT names the directory, SCALE the display scale, ONLY the pages.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	_ "github.com/egoist/mygo/locales/zh-Hans"
	"github.com/egoist/mygo/ui"
)

type page6 struct {
	t    *testing.T
	a    *App
	c    *shotClock
	tt   *ui.Tester
	w, h float32
	view func(*ui.Context)
}

func (p *page6) click(ss ...string) {
	for _, s := range ss {
		if err := p.tt.Click(s); err != nil {
			p.t.Errorf("%v", err)
		}
		p.tt.Advance(300 * time.Millisecond)
	}
}

func (p *page6) scrollTo(text string) {
	for range 40 {
		r, ok := p.tt.Find(text)
		if ok && r.Y > 60 && r.Y+r.H < p.h-60 {
			return
		}
		p.tt.Move(p.w/2, p.h/2)
		p.tt.Scroll(p.w/2, p.h/2, 0, 120)
		p.tt.Frame()
	}
}

type shot6 struct {
	name string
	prep func(p *page6) // before the first frame
	act  func(p *page6) // after it
}

var pages6 = []shot6{
	{"licenses", func(p *page6) { set6(p, setData) }, func(p *page6) {
		p.scrollTo("开源许可")
		p.click("查看")
	}},
	{"about", func(p *page6) { set6(p, setData) }, func(p *page6) {
		p.scrollTo("开源许可")
	}},
	{"save-trouble", func(p *page6) {
		p.a.Store.Flush()
		dir := p.a.Store.Dir()
		os.RemoveAll(dir)
		os.WriteFile(dir, nil, 0o644)
		p.a.Todo.AddTask("写不下去的任务")
		p.a.Store.Flush()
	}, nil},
	{"notice", func(p *page6) {
		p.a.notices = append(p.a.notices, notice{openedNotice(store.LoadResult{Recovered: "backup"}, p.c.wall.Add(-28*time.Hour), p.c.wall), "打开数据文件夹", func() {}})
	}, nil},
	{"notice-narrow", func(p *page6) {
		p.w = 720
		p.a.notices = append(p.a.notices, notice{openedNotice(store.LoadResult{Damaged: []string{"9 月的专注记录", "统计里的补录和改动"}}, time.Time{}, p.c.wall), "打开数据文件夹", func() {}})
	}, nil},
	{"backups", func(p *page6) {
		p.a.settingsTab = setData
		_ = p.a.Store.Flush()
		for i := range 7 {
			at := p.c.wall.AddDate(0, 0, -i).Add(-time.Duration(i*53) * time.Minute)
			name := fmt.Sprintf("sisy-store-%s.json", at.Format("20060102"))
			if i == 1 {
				name = fmt.Sprintf("sisy-store-%s-pre-import.json", at.Format("20060102-150405"))
			}
			if i == 3 {
				name = fmt.Sprintf("sisy-store-%s-pre-clear.json", at.Format("20060102-150405"))
			}
			f := filepath.Join(p.a.Store.BackupDir(), name)
			raw, _ := os.ReadFile(p.a.Store.File())
			if err := errors.Join(os.MkdirAll(p.a.Store.BackupDir(), 0o755), os.WriteFile(f, raw, 0o644), os.Chtimes(f, at, at)); err != nil {
				p.t.Error(err)
			}
		}
	}, func(p *page6) {
		p.click("设置与备份")
		p.scrollTo("打开数据文件夹")
	}},
	{"restore", nil, func(p *page6) {
		res := p.a.Store.Backup("")
		p.a.readBackup(res.Path)
	}},
	{"restore-empty", nil, func(p *page6) {
		res := p.a.Store.Backup("")
		p.a.readBackup(res.Path)
		p.a.Store.Clear(nil)
		p.a.reloadData(true)
	}},
	{"clear", nil, func(p *page6) { p.a.clearAskOpen = true }},

	{"today", nil, nil},
	{"first-today", first6, nil},
	{"first-typed", first6, func(p *page6) { p.click("明天下午3点交周报") }},
	{"rung", rung6, nil},
	{"rung-menu", rung6, func(p *page6) { p.click("稍后提醒") }},
	{"rung-narrow", func(p *page6) { p.w, p.h = 720, 560; rung6(p) }, nil},
	{"rung-focus", func(p *page6) { rung6(p); p.a.navigate("focus") }, nil},
	{"rung-later", rung6, func(p *page6) { p.click("稍后提醒", "10 分钟后，13:15") }},
	{"first-focus", func(p *page6) { first6(p); p.a.navigate("focus") }, nil},
	{"first-calendar", func(p *page6) { first6(p); p.a.navigate("calendar") }, nil},
	{"first-stats", func(p *page6) { first6(p); p.a.navigate("stats") }, nil},
	{"first-week", func(p *page6) { first6(p); p.a.navigate("stats"); p.a.statsTab = 1 }, nil},
	{"first-year", func(p *page6) { first6(p); p.a.navigate("stats"); p.a.statsTab = 3 }, nil},
	{"first-dailies", func(p *page6) { first6(p); set6(p, setDailies) }, nil},
	{"today-narrow", func(p *page6) { p.w, p.h = 720, 560 }, nil},
	{"today-drawer", func(p *page6) { p.a.tlDrawerOpen = true; manual6(p) }, nil},
	{"today-hover", nil, func(p *page6) {
		r, _ := p.tt.Find(p.a.Todo.Tasks()[0].Title)
		p.tt.Move(r.X+20, r.Y+r.H/2)
	}},
	{"today-running", func(p *page6) { run6(p) }, nil},
	{"today-typed", nil, func(p *page6) {
		p.click("新任务")
		p.tt.Type("明天下午3点交周报")
		p.tt.Frame()
	}},
	{"today-typed-repeat", nil, func(p *page6) {
		p.click("新任务")
		p.tt.Type("每周一、四倒垃圾 21:00")
		p.tt.Frame()
	}},
	{"today-plan", nil, func(p *page6) {
		p.a.openPlan(p.a.Todo.Tasks()[1])
		p.tt.Frame()
		p.click("每周")
	}},
	{"today-plan-month", nil, func(p *page6) {
		p.a.openPlan(p.a.Todo.Tasks()[0])
		p.tt.Frame()
		p.click("每月")
	}},
	{"today-plan-narrow", func(p *page6) { p.w, p.h = 720, 560 }, func(p *page6) {
		p.a.openPlan(p.a.Todo.Tasks()[1])
		p.tt.Frame()
		p.click("每周")
	}},
	{"today-more", nil, func(p *page6) {
		r, _ := p.tt.Find(p.a.Todo.Tasks()[0].Title)
		p.tt.Move(r.X+20, r.Y+r.H/2)
		p.tt.Frame()
		p.click("更多 " + p.a.Todo.Tasks()[0].Title)
	}},
	{"tomorrow", func(p *page6) { p.a.goDay(dateutil.ShiftDay(p.a.Todo.TodayKey(), 1)) }, nil},
	{"later", func(p *page6) { later6(p); p.a.goDay(dateutil.Someday) }, nil},
	{"later-hover", func(p *page6) { later6(p); p.a.goDay(dateutil.Someday) }, func(p *page6) {
		r, _ := p.tt.Find(p.a.Todo.Tasks()[1].Title)
		p.tt.Move(r.X+20, r.Y+r.H/2)
		p.tt.Frame()
	}},
	{"later-empty", func(p *page6) { p.a.goDay(dateutil.Someday) }, nil},
	{"later-plan", func(p *page6) { later6(p); p.a.goDay(dateutil.Someday) }, func(p *page6) {
		p.a.openPlan(p.a.Todo.Tasks()[0])
		p.tt.Frame()
	}},
	{"today-later", func(p *page6) { later6(p); note6(p) }, nil},
	{"today-note", func(p *page6) { later6(p); note6(p) }, func(p *page6) {
		p.a.startNote(p.a.Todo.Tasks()[1])
		p.tt.Frame()
	}},
	{"today-pasted", func(p *page6) { note6(p) }, func(p *page6) {
		p.a.newTaskDraft = ""
		p.a.focusNewTask = true
		p.tt.Frame()
		p.tt.SetClipboard("- 周末大扫除\n  - 擦窗户\n  - 洗床单\n- 周五下午3点 交物业费\n- 给妈妈打电话\n")
		p.tt.Command("paste")
		p.tt.Frame()
	}},
	{"focus-note", func(p *page6) { note6(p); p.a.StartTaskFocus(nil, p.a.Todo.Tasks()[1]) }, nil},
	{"quick", func(p *page6) { p.w, p.h, p.view = quickWidth, quickHeight, p.a.QuickView }, nil},
	{"quick-typed", func(p *page6) { p.w, p.h, p.view = quickWidth, quickHeight, p.a.QuickView; p.a.quickDraft = "明天下午3点交周报" }, nil},
	{"calendar", func(p *page6) { p.a.navigate("calendar") }, nil},
	{"calendar-later", func(p *page6) { later6(p); plans6(p); p.a.navigate("calendar") }, nil},
	{"calendar-day", func(p *page6) { later6(p); plans6(p); p.a.navigate("calendar"); p.a.goDay("2026-09-12") }, func(p *page6) { p.click("新任务"); p.tt.Type("下午3点看牙") }},
	{"calendar-past", func(p *page6) { later6(p); p.a.navigate("calendar"); p.a.goDay("2026-09-04") }, nil},
	{"calendar-wide", func(p *page6) { p.w, p.h = 1600, 900; later6(p); plans6(p); p.a.navigate("calendar") }, nil},
	{"calendar-rail", func(p *page6) { p.w, p.h = 900, 640; later6(p); plans6(p); p.a.navigate("calendar") }, nil},
	{"calendar-narrow", func(p *page6) { p.w, p.h = 720, 560; p.a.navigate("calendar") }, nil},
	{"day", func(p *page6) { manual6(p); p.a.navigate("stats") }, nil},
	{"day-chosen", func(p *page6) { manual6(p); p.a.navigate("stats") }, func(p *page6) {
		blocks, _ := p.a.dayTimelineCached(p.a.tlDayKey)
		p.a.tlActionKey = blocks[len(blocks)-1].Key
		p.tt.Frame()
		p.click("改起止")
	}},
	{"day-narrow", func(p *page6) { p.w, p.h = 720, 560; manual6(p); p.a.navigate("stats") }, func(p *page6) { p.click("+ 补录时段") }},
	{"week", func(p *page6) { manual6(p); p.a.navigate("stats"); p.a.statsTab = 1 }, nil},
	{"week-full", func(p *page6) { work6(p); p.a.navigate("stats"); p.a.statsTab = 1 }, nil},
	{"week-hover", func(p *page6) { work6(p); p.a.navigate("stats"); p.a.statsTab = 1 }, func(p *page6) { r, _ := p.tt.Access("每日专注"); _ = r; b := chart6(p); p.tt.Move(b.X+b.W*1.5/7, b.Y+60) }},
	{"week-last", func(p *page6) { work6(p); p.a.navigate("stats"); p.a.statsTab = 1; p.a.weeksBack = 1 }, nil},
	{"month-full", func(p *page6) { work6(p); p.a.navigate("stats"); p.a.statsTab = 2 }, nil},
	{"month-last", func(p *page6) { work6(p); p.a.navigate("stats"); p.a.statsTab = 2; p.a.monthsBack = 1 }, func(p *page6) { b := chart6(p); p.tt.Move(b.X+b.W*19.5/31, b.Y+60) }},
	{"week-narrow", func(p *page6) { p.w, p.h = 720, 640; work6(p); p.a.navigate("stats"); p.a.statsTab = 1; p.a.weeksBack = 1 }, nil},
	{"week-narrow-cards", func(p *page6) { p.w, p.h = 720, 640; work6(p); p.a.navigate("stats"); p.a.statsTab = 1; p.a.weeksBack = 1 }, func(p *page6) { p.scrollTo("专注记录明细") }},
	{"month-narrow-cards", func(p *page6) { p.w, p.h = 720, 640; work6(p); p.a.navigate("stats"); p.a.statsTab = 2; p.a.monthsBack = 1 }, func(p *page6) { p.scrollTo("专注记录明细") }},
	{"week-empty", func(p *page6) { p.a.Timer.DeleteHistoryEntries(p.a.Store.History()); p.a.markStatsDirty(); p.a.navigate("stats"); p.a.statsTab = 1 }, nil},
	{"month-narrow", func(p *page6) { p.w, p.h = 720, 560; manual6(p); p.a.navigate("stats"); p.a.statsTab = 2 }, func(p *page6) { p.scrollTo("专注记录明细") }},
	{"year", func(p *page6) { manual6(p); p.a.navigate("stats"); p.a.statsTab = 3 }, func(p *page6) { p.tt.Move(700, 330) }},
	{"year-narrow", func(p *page6) { p.w, p.h = 720, 560; p.a.navigate("stats"); p.a.statsTab = 3 }, nil},
	{"focus", func(p *page6) { p.a.navigate("focus") }, nil},
	{"focus-running", func(p *page6) { run6(p); p.a.navigate("focus") }, nil},
	{"focus-paused", func(p *page6) { run6(p); p.a.Timer.Command("pause"); p.a.navigate("focus") }, nil},
	{"focus-setup", func(p *page6) { p.a.navigate("focus"); p.a.openClockDialog(&p.a.timerShowSetup, false) }, nil},
	{"focus-plan", func(p *page6) { p.a.navigate("focus"); p.a.openClockDialog(&p.a.timerShowSetup, false) }, func(p *page6) { p.click("修改计划 标准番茄") }},
	{"focus-settings", func(p *page6) { p.a.navigate("focus"); p.a.openClockDialog(&p.a.timerShowSet, false) }, nil},
	{"focus-scene", func(p *page6) { p.a.navigate("focus"); p.a.sceneModalOpen = true }, nil},
	{"focus-scene-low", func(p *page6) { p.w, p.h = 720, 560; p.a.navigate("focus"); p.a.sceneModalOpen = true }, nil},
	{"focus-all", func(p *page6) {
		p.w, p.h = 720, 560
		for i := range 22 {
			p.a.Todo.AddTask(fmt.Sprintf("第 %d 件要做的事", i+1))
		}
		p.a.navigate("focus")
		p.a.stageBindAll = true
	}, nil},
	{"done", func(p *page6) { over6(p) }, nil},
	{"ask", func(p *page6) { run6(p) }, func(p *page6) { p.click("开始专注 " + p.a.Todo.Tasks()[1].Title) }},
	{"pip", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; run6(p) }, nil},
	{"pip-setup", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; p.a.openClockDialog(&p.a.timerShowSetup, true) }, nil},
	{"pip-plan", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; p.a.openClockDialog(&p.a.timerShowSetup, true) }, func(p *page6) { p.click("修改计划 标准番茄") }},
	{"pip-settings", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; p.a.openClockDialog(&p.a.timerShowSet, true) }, nil},
	{"pip-done", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; over6(p) }, nil},
	{"pip-ask", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; run6(p); p.a.openClockDialog(&p.a.timerShowSetup, true) }, func(p *page6) { p.click("深专注") }},
	{"focus-early", func(p *page6) { early6(p, 2*time.Minute); p.a.navigate("focus") }, nil},
	{"focus-mid", func(p *page6) { early6(p, 6*time.Minute); p.a.navigate("focus") }, nil},
	{"focus-inplan", func(p *page6) { plan6(p); p.a.navigate("focus") }, nil},
	{"focus-max", func(p *page6) { p.w, p.h = 1920, 1032; run6(p); p.a.navigate("focus") }, nil},
	{"focus-small", func(p *page6) { p.w, p.h = 720, 560; run6(p); p.a.navigate("focus") }, nil},
	{"pip-inplan", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; plan6(p) }, nil},
	{"focus-end", func(p *page6) { run6(p); p.a.navigate("focus") }, func(p *page6) { p.click("结束"); p.tt.Frame() }},
	{"focus-end-plan", func(p *page6) { plan6(p); p.a.navigate("focus") }, func(p *page6) { p.click("结束"); p.tt.Frame() }},
	{"pip-end", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; run6(p) }, func(p *page6) { p.click("结束"); p.tt.Frame() }},
	{"pip-break", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView; p.a.Timer.Command("setPhase", timer.CmdPayload{Phase: "short"}); p.a.Timer.Command("start") }, nil},
	{"focus-break", func(p *page6) { p.a.navigate("focus"); p.a.Timer.Command("setPhase", timer.CmdPayload{Phase: "short"}); p.a.Timer.Command("start") }, nil},
	{"pip-big", func(p *page6) { p.w, p.h, p.view = 520, 640, p.a.TimerView; run6(p) }, nil},
	{"pip-idle", func(p *page6) { p.w, p.h, p.view = 320, 430, p.a.TimerView }, nil},
	{"pill", func(p *page6) { p.w, p.h, p.view = 264, 50, p.a.TimerView; run6(p); p.a.timerMiniPill = true }, nil},
	{"pill-done", func(p *page6) { p.w, p.h, p.view = 264, 50, p.a.TimerView; over6(p); p.a.timerMiniPill = true }, nil},
	{"day-mistake", func(p *page6) { p.w, p.h = 720, 560; manual6(p); p.a.navigate("stats") }, func(p *page6) {
		p.a.SetPendingAction("⏰ 闹钟：写周报", "去看看", func() {})
		p.click("+ 补录时段")
		p.tt.Type("听课")
		p.a.tlForm.start = "25:00"
		p.tt.Frame()
		p.click("保存")
	}},
	{"focus-toast", func(p *page6) { p.w, p.h = 720, 560; p.a.navigate("focus") }, func(p *page6) {
		p.a.SetPendingToast("深专注 · 第 2/7 段：休息 10 分钟，等你开始", nil)
		p.a.SetPendingAction("⏰ 闹钟：写周报", "去看看", func() {})
		p.tt.Frame()
		p.tt.Advance(400 * time.Millisecond)
	}},
	{"alarm-mistake", nil, func(p *page6) {
		p.a.openPlan(p.a.Todo.Tasks()[0])
		p.a.plan.alarm = "25:00"
		p.tt.Frame()
		p.click("完成")
	}},
	{"plan-mistake", func(p *page6) { p.a.navigate("focus"); p.a.openClockDialog(&p.a.timerShowSetup, false) }, func(p *page6) {
		p.click("修改计划 深专注")
		p.a.planEdit.Name = " "
		p.tt.Frame()
		p.click("保存")
	}},
	{"settings", func(p *page6) { set6(p, setGeneral) }, nil},
	{"settings-focus", func(p *page6) { set6(p, setFocus) }, nil},
	{"settings-keys", func(p *page6) { set6(p, setKeys) }, nil},
	{"settings-data", func(p *page6) { set6(p, setData) }, nil},
	{"settings-narrow", func(p *page6) { p.w, p.h = 720, 560; set6(p, setFocus) }, nil},
	{"dailies", func(p *page6) { set6(p, setDailies); dailies6(p) }, func(p *page6) {
		p.click("重复任务 吃药")
		p.tt.Key(0, ui.KeyF2)
	}},
	{"templates", func(p *page6) { set6(p, setTemplates) }, func(p *page6) {
		p.click("预览")
		p.a.tplDraft[0] += "\n"
	}},
	{"goal-today", func(p *page6) { p.a.setGoal(120) }, nil},
	{"goal-week", func(p *page6) { work6(p); p.a.setGoal(100); p.a.navigate("stats"); p.a.statsTab = 1; p.a.weeksBack = 1 }, nil},
	{"goal-month", func(p *page6) { work6(p); p.a.setGoal(120); p.a.navigate("stats"); p.a.statsTab = 2; p.a.monthsBack = 1 }, nil},
	{"goal-done", func(p *page6) { p.a.setGoal(100); over6(p) }, nil},
	{"goal-less", func(p *page6) { p.a.setGoal(180); over6(p) }, nil},
	{"strong-today", func(p *page6) { strong6(p); run6(p) }, nil},
	{"strong-focus", func(p *page6) { strong6(p); p.a.navigate("focus") }, nil},
	{"strong-day", func(p *page6) { strong6(p); manual6(p); p.a.navigate("stats") }, nil},
	{"strong-calendar", func(p *page6) { strong6(p); p.a.navigate("calendar") }, nil},
	{"big-text", func(p *page6) {}, func(p *page6) { p.tt.SetPreferences(ui.Preferences{TextScale: 1.5}); p.tt.Frame() }},
}

func set6(p *page6, page int) {
	p.a.navigate("settings")
	p.a.settingsTab = page
}

func strong6(p *page6) {
	on := true
	p.a.Timer.SetPrefs(timer.PrefsPatch{HighContrast: &on})
}

func manual6(p *page6) {
	ov := p.a.loadOverrides()
	ov.Manual = append(ov.Manual, store.ManualBlock{ID: "m1", Day: "2026-09-09", Start: "07:30", End: "08:20", Title: "通勤路上听课"})
	p.a.saveOverrides(ov)
}

func dailies6(p *page6) {
	p.a.newDailyDraft = "吃药 21:00"
	p.a.addDaily()
}

// run6 is ten minutes into a round on the first task.
func run6(p *page6) {
	p.a.Timer.StartTask(p.a.Todo.Tasks()[0].ID, p.a.Todo.TodayKey(), false)
	p.c.advance(10 * time.Minute)
	p.a.Timer.Tick()
}

// early6 is some time into a round on the first task.
func early6(p *page6, d time.Duration) {
	p.a.Timer.StartTask(p.a.Todo.Tasks()[0].ID, p.a.Todo.TodayKey(), false)
	p.c.advance(d)
	p.a.Timer.Tick()
}

// plan6 is ten minutes into the first round of a plan.
func plan6(p *page6) {
	p.a.Timer.Command("applyPlan", timer.CmdPayload{Plan: "deep"})
	run6(p)
}

// over6 has just finished it.
func over6(p *page6) {
	run6(p)
	p.c.advance(15 * time.Minute)
	p.a.Timer.Tick()
}

func TestZZPages6(t *testing.T) {
	out := os.Getenv("OUT")
	if out == "" {
		t.Skip()
	}
	scale := 1.0
	if v, err := strconv.ParseFloat(os.Getenv("SCALE"), 64); err == nil {
		scale = v
	}
	only := strings.Fields(os.Getenv("ONLY"))
	for _, theme := range []string{"light", "dark"} {
		for _, pg := range pages6 {
			if len(only) > 0 && !slices.Contains(only, pg.name) {
				continue
			}
			t.Run(pg.name+"-"+theme, func(t *testing.T) {
				c := &shotClock{wall: time.Date(2026, 9, 9, 13, 5, 0, 0, time.Local)}
				a := newShotApp(t, c)
				t.Cleanup(func() { _ = a.Store.Flush() })
				seedShotData(a, c.wall)
				a.Todo.AddDaily("写周报并发给团队", dateutil.Repeat{Weekdays: []int{5}})
				a.Todo.AddDaily("背 30 个单词", dateutil.Repeat{})
				a.Todo.AddDaily("整理收件箱", dateutil.Repeat{Weekdays: []int{1, 2, 3, 4, 5}})
				a.Timer.SetPrefs(timer.PrefsPatch{Theme: &theme})
				a.mu.Lock()
				a.sysDark, a.hasSysDark = theme == "dark", true
				a.mu.Unlock()
				p := &page6{t: t, a: a, c: c, w: 1060, h: 780, view: a.MainView}
				if pg.prep != nil {
					pg.prep(p)
				}
				p.tt = ui.NewTester(p.view, int(p.w), int(p.h))
				p.tt.SetLocale("zh-Hans")
				p.tt.SetScale(float32(scale))
				p.tt.Frame()
				if pg.act != nil {
					pg.act(p)
				}
				saveShot(t, p.tt, c, out, pg.name+"-"+theme, 6)
			})
		}
	}
}

// first6 is the app as somebody sees it who has just installed it.
func first6(p *page6) {
	light := p.a.Timer.Prefs().Theme
	p.a.Store.Clear(nil)
	p.a.reloadData(true)
	p.a.Timer.SetPrefs(timer.PrefsPatch{Theme: &light})
}

func rung6(p *page6) {
	day := p.a.Todo.TodayKey()
	tasks := p.a.Todo.Tasks()
	p.a.Todo.SetTaskAlarm(day, tasks[1].ID, "13:05")
	p.a.Todo.SetTaskAlarm(day, tasks[0].ID, "13:05")
	p.a.Alarm.Tick()
}

func later6(p *page6) {
	for _, t := range []string{"给客厅换一盏暖一点的灯", "整理去年的旅行照片", "学会做提拉米苏", "把旧笔记本电脑捐出去"} {
		p.a.Todo.AddTaskOn(dateutil.Someday, t, "")
	}
}

// work6 replaces the focus of the last two months by some on various tasks.
func work6(p *page6) {
	p.a.Timer.DeleteHistoryEntries(p.a.Store.History())
	names := []string{"写季度方案", "背单词", "", "阅读《深入理解计算机系统》第 6 章", "整理接口文档并同步给前端", "健身", "复习高数", "回邮件"}
	var hist []store.HistoryEntry
	now := p.c.wall
	for d := 62; d >= 0; d-- {
		day := now.AddDate(0, 0, -d)
		if d%7 == 5 && d > 14 {
			continue
		}
		for k := 0; k < 1+(d*5+3)%4; k++ {
			at := time.Date(day.Year(), day.Month(), day.Day(), 8+k*3, 10, 0, 0, time.Local)
			mins := []int{25, 50, 40, 25}[(k+d)%4]
			if at.Add(time.Duration(mins) * time.Minute).After(now) {
				break
			}
			key, name := at.Format("2006-01-02"), names[(d*3+k*k)%len(names)]
			id := ""
			if name != "" {
				id = "w" + name
			}
			hist = append(hist, store.HistoryEntry{Day: key, Phase: "focus", Result: "done", PlannedMinutes: mins, ActualMinutes: mins, TaskTitle: name, TaskID: id, TaskDay: key,
				StartedAt: at.UTC().Format(time.RFC3339Nano), FinishedAt: at.Add(time.Duration(mins) * time.Minute).UTC().Format(time.RFC3339Nano)})
		}
	}
	p.a.Timer.RestoreHistoryEntries(hist)
	p.a.markStatsDirty()
}

func chart6(p *page6) ui.Rect {
	for _, el := range p.tt.AccessAll() {
		if strings.HasPrefix(el.Name, "每日专注。") {
			return el.Bounds
		}
	}
	p.t.Fatal("no chart")
	return ui.Rect{}
}

func plans6(p *page6) {
	p.a.Todo.AddTaskOn("2026-09-12", "去爬山", "08:00")
	p.a.Todo.AddTaskOn("2026-09-12", "约小林吃饭，顺便还书", "18:30")
	p.a.Todo.AddTaskOn("2026-09-10", "交周报", "15:00")
	p.a.Todo.AddTaskOn("2026-09-18", "体检", "")
	p.a.Todo.AddTaskOn("2026-09-25", "订国庆车票", "")
}

func note6(p *page6) {
	tasks := p.a.Todo.Tasks()
	p.a.Todo.SetTaskNote(tasks[0].ID, "会议号 482 110 907，先看 https://docs.example.com/weekly/2026/09/progress 再开始")
	p.a.Todo.SetTaskNote(tasks[1].ID, "重点：缓存一致性、伪共享\n做完课后题 6.17、6.23")
}
