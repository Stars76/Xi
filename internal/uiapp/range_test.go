package uiapp

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// rangeApp is statsApp with some rounds before this week, on the page for a week.
func rangeApp(t *testing.T, w, h int) (*App, *ui.Tester) {
	t.Helper()
	a, _, tt := statsApp(t, w, h)
	at := func(day, hour int) time.Time { return time.Date(2026, 9, day, hour, 0, 0, 0, time.Local) }
	a.Timer.RestoreHistoryEntries([]store.HistoryEntry{
		roundAt(time.Date(2026, 8, 5, 9, 0, 0, 0, time.Local), 25, 25, "写方案"),
		roundAt(at(1, 9), 50, 50, "写方案"), roundAt(at(2, 11), 25, 25, "背单词"),
		roundAt(at(2, 15), 25, 25, "背单词"), // later in the day than it is now
		roundAt(at(5, 9), 25, 25, ""),
	})
	a.markTotalsDirty()
	tt.Frame()
	clickAll(t, tt, "每周")
	return a, tt
}

// chartOfDays is where the bars of the days are.
func chartOfDays(t *testing.T, tt *ui.Tester) ui.AccessInfo {
	t.Helper()
	for _, el := range tt.AccessAll() {
		if strings.HasPrefix(el.Name, "每日专注。") {
			return el
		}
	}
	t.Fatal("no bars for the days")
	return ui.AccessInfo{}
}

func TestWeeksAndMonths(t *testing.T) {
	a, tt := rangeApp(t, 1060, 780)
	// This week up to now against the last one up to the same moment.
	wantTexts(t, tt, "9月7日 至 13日", "日均 25 分钟", "和上周同期一样多", "2 件事")
	if el, _ := tt.Access("下一周"); !el.Disabled {
		t.Fatal("there is a week to come")
	}
	clickAll(t, tt, "上一周")
	wantTexts(t, tt, "8月31日 至 9月6日", "125", "日均 18 分钟", "2 件事", "写方案", "背单词", "50 分钟", "未定任务")
	if hasText(tt, "和上周同期一样多") {
		t.Fatal("a week that is over is compared as if it was not")
	}
	if chart := chartOfDays(t, tt).Name; !strings.Contains(chart, "9月2日 星期三 50 分钟") {
		t.Fatalf("the chart says %q", chart)
	}
	// Its report, not that of this week.
	clickAll(t, tt, "复制周报")
	if clip := tt.Clipboard(); !strings.Contains(clip, "2026-08-31") || !strings.Contains(clip, "125") {
		t.Fatalf("the report is %q", clip)
	}
	// The records are those of that week, and one deleted there is gone from it all.
	wantTexts(t, tt, "专注记录明细（4 条）")

	clickAll(t, tt, "回到本周")
	if a.weeksBack != 0 || !hasText(tt, "9月7日 至 13日") {
		t.Fatalf("%d weeks back: %q", a.weeksBack, tt.Texts())
	}
	clickAll(t, tt, "每月")
	wantTexts(t, tt, "2026年9月", "日均 22 分钟", "比上月同期多 175 分钟")
	clickAll(t, tt, "上个月")
	wantTexts(t, tt, "2026年8月", "25 分钟", "日均 1 分钟")
	if el, _ := tt.Access("上个月"); !el.Disabled {
		t.Fatal("there is a month before the first round")
	}
	// The page opens on the current ones again.
	a.navigate("")
	a.navigate("stats")
	tt.Frame()
	wantTexts(t, tt, "2026年9月")
}

func TestDaysOfTheWeek(t *testing.T) {
	a, tt := rangeApp(t, 1060, 780)
	clickAll(t, tt, "上一周")
	at := chartOfDays(t, tt).Bounds
	over := func(day int) (x, y float32) { return at.X + at.W*(float32(day)-0.5)/7, at.Y + at.H/2 }

	tt.Move(over(2))
	tt.Frame()
	wantTexts(t, tt, "9月1日 星期二 · 50 分钟，点一下看时间轴")
	tt.Move(over(4))
	tt.Frame()
	wantTexts(t, tt, "9月3日 星期四 · 没有专注记录")
	tt.ClickAt(over(2))
	tt.Frame()
	if a.statsTab != 0 || a.tlDayKey != "2026-09-01" {
		t.Fatalf("a click leads to page %d for %s", a.statsTab, a.tlDayKey)
	}
	// Back on the page for a week, it is still the same one.
	clickAll(t, tt, "每周")
	wantTexts(t, tt, "8月31日 至 9月6日")
	clickAll(t, tt, "下一周")

	// There is nothing to see of tomorrow.
	at = chartOfDays(t, tt).Bounds
	tt.ClickAt(over(4))
	tt.Frame()
	if a.statsTab != 1 {
		t.Fatalf("a click on tomorrow leads to %s", a.tlDayKey)
	}

	// The keyboard starts on today.
	tt.Move(0, 0)
	for range 60 {
		if chartOfDays(t, tt).Focused && hasText(tt, "9月9日 星期三 · 50 分钟，点一下看时间轴") {
			break
		}
		press(tt, 0, ui.KeyTab)
	}
	press(tt, 0, ui.KeyRight) // no further
	press(tt, 0, ui.KeyLeft)
	press(tt, 0, ui.KeyLeft)
	wantTexts(t, tt, "9月7日 星期一 · 没有专注记录")
	press(tt, 0, ui.KeyRight)
	press(tt, 0, ui.KeyEnter)
	if a.statsTab != 0 || a.tlDayKey != "2026-09-08" {
		t.Fatalf("Enter leads to page %d for %s", a.statsTab, a.tlDayKey)
	}
}

func TestWhatTheTimeWentTo(t *testing.T) {
	a, tt := rangeApp(t, 1060, 1000)
	var more []store.HistoryEntry
	for i, name := range []string{"甲", "乙", "丙", "丁", "戊"} {
		more = append(more, roundAt(time.Date(2026, 9, 3, 8+2*i, 0, 0, 0, time.Local), 10+i, 10+i, name))
	}
	a.Timer.RestoreHistoryEntries(more)
	a.markTotalsDirty()
	clickAll(t, tt, "上一周")
	// The three with the most time, the others together, and the time without a task.
	wantTexts(t, tt, "7 件事", "写方案", "背单词", "戊", "其他 4 件", "46 分钟", "未定任务")
	clickAll(t, tt, "其他 4 件")
	wantTexts(t, tt, "丁", "丙", "乙", "甲", "收起")
	clickAll(t, tt, "收起")
	wantTexts(t, tt, "其他 4 件")
	clickAll(t, tt, "其他 4 件", "上一周", "下一周")
	wantTexts(t, tt, "其他 4 件")
}

func TestWeeksInANarrowWindow(t *testing.T) {
	// Of a week in another year the name is the longest there is, and has to fit all the same.
	const name = "2025年10月27日 至 11月2日"
	a, _, _ := statsApp(t, 720, 900)
	a.Timer.RestoreHistoryEntries([]store.HistoryEntry{roundAt(time.Date(2025, 10, 28, 9, 0, 0, 0, time.Local), 25, 25, "写方案")})
	a.markTotalsDirty()
	a.statsTab, a.weeksBack = 1, 45
	var full float32
	tt := ui.NewTester(func(c *ui.Context) {
		a.MainView(c)
		full, _ = c.MeasureText(0, ui.Span{Text: name, Size: 13, Weight: 600})
	}, 720, 900)
	tt.Frame()
	n, back, tabs := place(t, tt, name), place(t, tt, "回到本周"), place(t, tt, "年")
	if n.W < full-1 || n.X+n.W > back.X || back.X+back.W > tabs.X || tabs.X+tabs.W > 720 {
		t.Fatalf("%.0f of the %.0f wide name show, and the button is at %v, the tabs at %v", n.W, full, back, tabs)
	}
}

// To turn the page with the keyboard leaves it where it is, though the head of the page is another one then.
func TestTurningPagesByKeyboard(t *testing.T) {
	a, tt := rangeApp(t, 1060, 780)
	for _, step := range []struct{ page, press, focus string }{
		{"stats", "上一周", "上一周"}, {"stats", "下一周", "上一周"}, {"stats", "上一周", "上一周"}, {"stats", "回到本周", "上一周"},
		{"calendar", "下个月", "下个月"}, {"calendar", "下个月", "下个月"}, {"calendar", "回到本月", "上个月"},
		{"", "前一天", "前一天"}, {"", "后一天", "后一天"}, {"", "后一天", "后一天"}, {"", "回今天", "前一天"},
	} {
		if a.activeOverlay != step.page {
			a.navigate(step.page)
			tt.Frame()
		}
		tabTo(t, tt, step.press)
		press(tt, 0, ui.KeyEnter)
		tt.Frame()
		wantFocus(t, tt, step.focus)
	}
	if !a.Todo.IsToday() || a.weeksBack != 0 {
		t.Errorf("it ends on %s, %d weeks back", a.Todo.ViewDay(), a.weeksBack)
	}
}
