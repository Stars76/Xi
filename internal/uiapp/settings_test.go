package uiapp

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/notes"
	"github.com/egoist/mygo/ui"
)

// openSettings opens one of the pages of the settings.
func openSettings(a *App, page int) {
	a.navigate("settings")
	a.settingsTab = page
}

// clickBelow clicks the control name of the page, scrolling down to it first where the page is longer than the window.
// How long it is depends on the font.
func clickBelow(t *testing.T, tt *ui.Tester, height int, name string) {
	t.Helper()
	tt.Frame()
	r, ok := tt.Find(name)
	if !ok {
		t.Fatalf("there is no %q\non screen: %q", name, tt.Texts())
	}
	if over := r.Y + r.H + 20 - float32(height); over > 0 {
		tt.Scroll(r.X, float32(height)/2, 0, over)
		tt.Frame()
	}
	clickAll(t, tt, name)
}

func settingsApp(t *testing.T, page int) (*App, *ui.Tester) {
	t.Helper()
	a, tt := listApp(t, 1060, 1100, "写周报")
	openSettings(a, page)
	tt.Frame()
	tt.Frame()
	return a, tt
}

func dailies(a *App) string {
	var out []string
	for _, d := range a.Todo.DailyConfig().Tasks {
		out = append(out, strings.TrimSpace(d.Title+" "+d.Alarm))
	}
	return strings.Join(out, ", ")
}

func TestRepeatingTasksByKeyboard(t *testing.T) {
	a, tt := settingsApp(t, setDailies)
	clickAll(t, tt, "新重复任务")
	for _, s := range []string{"倒垃圾 21：00", "读书", "浇花"} {
		tt.Type(s)
		press(tt, 0, ui.KeyEnter)
	}
	if got := dailies(a); got != "倒垃圾 21:00, 读书, 浇花" {
		t.Fatalf("the repeating tasks are %q", got)
	}
	today := map[string]string{}
	for _, task := range a.Todo.Tasks() {
		today[task.Title] = task.Alarm
	}
	if alarm, ok := today["倒垃圾"]; !ok || alarm != "21:00" || len(today) != 4 {
		t.Fatalf("today has %v", today)
	}

	tabTo(t, tt, "重复任务 读书")
	press(tt, 0, ui.KeyF2)
	wantFocus(t, tt, "编辑重复任务")
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type(" ")
	press(tt, 0, ui.KeyEnter)
	wantTexts(t, tt, "请写上要做什么")
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("读书 7:30")
	press(tt, 0, ui.KeyEnter)
	wantFocus(t, tt, "重复任务 读书")
	if got := dailies(a); got != "倒垃圾 21:00, 读书 07:30, 浇花" {
		t.Fatalf("after the change they are %q", got)
	}

	press(tt, 0, ui.KeyDelete)
	wantTexts(t, tt, "「读书」以后不再出现", "撤销")
	wantFocus(t, tt, "重复任务 浇花")
	if got := dailies(a); got != "倒垃圾 21:00, 浇花" {
		t.Fatalf("after deleting one they are %q", got)
	}
	press(tt, ui.Ctrl, ui.KeyZ)
	if got := dailies(a); got != "倒垃圾 21:00, 读书 07:30, 浇花" {
		t.Fatalf("after undoing they are %q", got)
	}

	// Escape ends the editing, and only then leaves the page.
	press(tt, 0, ui.KeyEnter)
	wantFocus(t, tt, "编辑重复任务")
	tt.Type("改了一半")
	press(tt, 0, ui.KeyEscape)
	if a.editingDid != "" || a.activeOverlay != "settings" || strings.Contains(dailies(a), "改了一半") {
		t.Fatalf("after Escape: editing %q, page %q, %s", a.editingDid, a.activeOverlay, dailies(a))
	}
	press(tt, 0, ui.KeyEscape)
	if a.activeOverlay != "" {
		t.Fatal("the second Escape doesn't leave the page")
	}
}

func TestTemplatesAreNotLost(t *testing.T) {
	a, tt := settingsApp(t, setTemplates)
	first := func() string { return strings.SplitN(a.tplDraft[0], "\n", 2)[0] }
	original := a.tplDraft[0]
	clickAll(t, tt, "模板内容")
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("我的复盘：")
	tt.Frame()
	clickAll(t, tt, "插入 "+notes.Words("daily")[0].What)
	if want := "我的复盘：" + notes.Words("daily")[0].Text; a.tplDraft[0] != want {
		t.Fatalf("the template is %q, want %q", a.tplDraft[0], want)
	}
	wantFocus(t, tt, "模板内容")
	wantTexts(t, tt, "有未保存的修改")

	// What is typed waits while another template or page is open.
	mine := a.tplDraft[0]
	clickAll(t, tt, "预览", "周报")
	if tt.HasText("有未保存的修改") || !tt.HasText("收起预览") || strings.Contains(a.tplPreview, "我的复盘") {
		t.Fatalf("the page of another template shows %q", a.tplPreview)
	}
	clickAll(t, tt, "每日复盘")
	if !strings.HasPrefix(a.tplPreview, "我的复盘：") || strings.Contains(a.tplPreview, "{{") {
		t.Fatalf("the preview is %q", a.tplPreview)
	}
	clickAll(t, tt, "今日事", "设置与备份")
	if a.tplDraft[0] != mine || !tt.HasText("有未保存的修改") {
		t.Fatalf("after a look at another page the template begins with %q", first())
	}

	clickAll(t, tt, "保存模板")
	wantTexts(t, tt, "模板已保存")
	if tt.HasText("有未保存的修改") {
		t.Fatal("it is saved, and not saved")
	}
	clickAll(t, tt, "恢复默认")
	if a.tplDraft[0] != original {
		t.Fatalf("the original begins with %q", first())
	}
	undoLatest(t, tt)
	if a.tplDraft[0] != mine || a.tplSaved[0] != mine {
		t.Fatalf("after undoing it begins with %q", first())
	}

	clickAll(t, tt, "模板内容")
	press(tt, ui.Ctrl, ui.KeyA)
	press(tt, 0, ui.KeyBackspace)
	clickAll(t, tt, "保存模板")
	if a.tplSaved[0] != mine {
		t.Fatal("nothing has been saved as the template")
	}
	wantTexts(t, tt, "模板是空的，想要原来的请点“恢复默认”")
}

func TestLicensesCanBeRead(t *testing.T) {
	a, tt := settingsApp(t, setData)
	at := func(s string) float32 {
		t.Helper()
		r, ok := tt.Find(s)
		if !ok {
			t.Fatalf("%q isn't there", s)
		}
		return r.Y
	}
	tt.Click("查看")
	tt.Frame()
	for _, s := range []string{"MIT License", "Copyright 2009 The Go Authors.", "Apache License", "The go-text authors"} {
		if !tt.HasText(s) {
			t.Errorf("the licenses lack %q", s)
		}
	}
	was := at("github.com/egoist/mygo")
	tt.Key(0, ui.KeyPageDown)
	for i := 0; i < 30; i++ {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if now := at("github.com/egoist/mygo"); now >= was {
		t.Errorf("Page Down doesn't scroll: %v, %v", was, now)
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	if a.licensesOpen || tt.HasText("MIT License") || !tt.HasText("设置与备份") {
		t.Errorf("Escape leaves them open (%v), or the page", a.licensesOpen)
	}
}

func TestPagesOfTheSettings(t *testing.T) {
	a, tt := settingsApp(t, setGeneral)
	for page, has := range []([]string){
		setGeneral:   {"主题", "动画", "高对比度", "托盘图标", "关闭窗口后继续运行"},
		setFocus:     {"短休息", "每日目标", "多轮计划", "提示音", "系统通知", "显示秒"},
		setDailies:   {"新重复任务"},
		setTemplates: {"模板内容", "保存模板"},
		setKeys:      {"记一件事", "切换页面", "Ctrl", "Shift", "Alt", "↑"},
		setData:      {"导出备份", "从文件恢复…", "清空全部数据…", "打开日志文件夹", "版本 " + AppVersion, "查看开源许可"},
	} {
		names := []string{"通用", "专注", "重复任务", "笔记模板", "快捷键", "数据与关于"}
		clickAll(t, tt, names[page])
		wantTexts(t, tt, has...)
		if a.settingsTab != page {
			t.Errorf("%s leads to page %d", names[page], a.settingsTab)
		}
	}
	// It is still that page after a look at another one.
	clickAll(t, tt, "今日事", "设置与备份")
	wantTexts(t, tt, "导出备份")

	clickAll(t, tt, "通用")
	flip(t, tt, "高对比度")
	clickAll(t, tt, "舒缓", "深色")
	if got := a.Timer.Prefs(); !got.HighContrast || got.Motion != "calm" || got.Theme != "dark" {
		t.Errorf("the settings are %+v", got)
	}
	flip(t, tt, "关闭窗口后继续运行")
	clickAll(t, tt, "专注")
	flip(t, tt, "提示音")
	flip(t, tt, "系统通知")
	flip(t, tt, "显示秒")
	if got := a.Timer.Prefs(); got.CloseToTray || got.Sound || got.Notify || got.ShowSeconds {
		t.Errorf("the settings are %+v", got)
	}
	clickAll(t, tt, "选择与修改多轮计划")
	if a.activeOverlay != "focus" || !a.timerShowSetup {
		t.Errorf("the plans are on the page %q, shown: %v", a.activeOverlay, a.timerShowSetup)
	}
}

// Without a choice of its own a new repeating task comes on the weekday of today, though the app was opened on
// another day.
func TestNewRepeatingTaskAfterMidnight(t *testing.T) {
	c := &shotClock{wall: time.Date(2026, 9, 9, 22, 0, 0, 0, time.Local)} // a Wednesday
	a := newClockApp(t, t.TempDir(), c)
	tt := ui.NewTester(a.MainView, 1060, 1100)
	tt.Frame()
	c.advance(12 * time.Hour)
	a.beginDay("2026-09-09")
	openSettings(a, setDailies)
	tt.Frame()
	clickAll(t, tt, "新重复任务")
	tt.Type("交周报")
	clickAll(t, tt, "每周")
	tt.Frame()
	if el, _ := tt.Access("每周四"); !el.Checked {
		t.Error("Thursday is not chosen")
	}
	clickAll(t, tt, "添加")
	if got := a.Todo.DailyConfig().Tasks; len(got) != 1 || repeatLabel(got[0].Repeat) != "每周四" {
		t.Errorf("there is %+v", got)
	}
}

// A repeating task that is being changed waits on its page, and keeps no other from working.
func TestEditorOnAnotherPageOfTheSettings(t *testing.T) {
	a, tt := settingsApp(t, setDailies)
	a.Todo.AddDaily("背单词", dateutil.Repeat{})
	tt.Frame()
	hover(t, tt, "背单词")
	clickAll(t, tt, "修改重复任务 背单词")
	press(tt, ui.Ctrl, ui.KeyA)
	tt.Type("背五十个单词")
	tt.Frame()
	clickAll(t, tt, "数据与关于")
	if press(tt, ui.Ctrl, ui.Key1); a.activeOverlay != "" {
		t.Error("Ctrl+1 does nothing")
	}
	openSettings(a, setData)
	tt.Frame()
	if press(tt, 0, ui.KeyEscape); a.activeOverlay != "" {
		t.Error("Escape does nothing")
	}
	openSettings(a, setDailies)
	tt.Frame()
	press(tt, 0, ui.KeyEnter)
	if got := dailies(a); got != "背五十个单词" {
		t.Errorf("there is %q", got)
	}
}
