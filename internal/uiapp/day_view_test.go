package uiapp

import (
	"strings"
	"testing"
	"time"

	"github.com/Stars76/Xi/internal/stats"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// roundAt is a round of focus, one that was broken off if it is shorter than planned. It counts for the day
// that it ended on.
func roundAt(start time.Time, planned, actual int, title string) store.HistoryEntry {
	end := start.Add(time.Duration(actual) * time.Minute)
	h := store.HistoryEntry{Day: end.Format("2006-01-02"), Phase: "focus", Result: "done", TaskTitle: title,
		StartedAt: start.Format(time.RFC3339), FinishedAt: end.Format(time.RFC3339),
		PlannedMinutes: planned, ActualMinutes: actual}
	if title != "" {
		h.TaskID, h.TaskDay = "id-"+title, h.Day
	}
	if actual < planned {
		h.Result = "abandoned"
	}
	return h
}

// statsApp opens the statistics on Wednesday 9 September at 13:00. On the 9th there is a round on 读书 from
// 9:00 and one on nothing from 10:00, and one of 45 minutes was broken off at 11:10 after 10. The day before
// has one on 写方案, from 23:50 on Monday to 0:15.
func statsApp(t *testing.T, w, h int) (*App, *shotClock, *ui.Tester) {
	t.Helper()
	c := &shotClock{wall: time.Date(2026, 9, 9, 13, 0, 0, 0, time.Local)}
	a := newClockApp(t, t.TempDir(), c)
	a.Timer.RestoreHistoryEntries([]store.HistoryEntry{
		roundAt(time.Date(2026, 9, 7, 23, 50, 0, 0, time.Local), 25, 25, "写方案"),
		roundAt(time.Date(2026, 9, 9, 9, 0, 0, 0, time.Local), 25, 25, "读书"),
		roundAt(time.Date(2026, 9, 9, 10, 0, 0, 0, time.Local), 25, 25, ""),
		roundAt(time.Date(2026, 9, 9, 11, 0, 0, 0, time.Local), 45, 10, "读书"),
	})
	a.markTotalsDirty()
	a.navigate("stats")
	tt := ui.NewTester(a.MainView, w, h)
	tt.Frame()
	return a, c, tt
}

func fillIn(t *testing.T, tt *ui.Tester, fields ...string) {
	t.Helper()
	for i := 0; i < len(fields); i += 2 {
		clickAll(t, tt, fields[i])
		press(tt, ui.Ctrl, ui.KeyA)
		tt.Type(fields[i+1])
		tt.Frame()
	}
}

// undoLatest clicks 撤销 in the newest of the messages.
func undoLatest(t *testing.T, tt *ui.Tester) {
	t.Helper()
	var at ui.Rect
	for _, el := range tt.AccessAll() {
		if el.Name == "撤销" {
			at = el.Bounds
		}
	}
	if at.W == 0 {
		t.Fatal("nothing to undo")
	}
	tt.ClickAt(at.X+at.W/2, at.Y+at.H/2)
	tt.Frame()
}

func (a *App) spans(day string) string {
	var out []string
	blocks, _ := a.dayTimelineCached(day)
	for _, b := range blocks {
		out = append(out, blockSpan(b)+" "+b.Title)
	}
	return strings.Join(out, ", ")
}

func TestTimesEnteredByHand(t *testing.T) {
	a, _, tt := statsApp(t, 1060, 780)
	wantTexts(t, tt, "专注 50 分钟 · 2 轮 · 另有中断 10 分钟")
	add := func(title, from, to string) {
		t.Helper()
		if !a.tlFormOpen {
			clickAll(t, tt, "+ 补录时段")
			tt.Frame()
			wantFocus(t, tt, "时段名称")
		}
		fillIn(t, tt, "时段名称", title, "开始时间", from, "结束时间", to)
		press(tt, 0, ui.KeyEnter)
	}
	for _, bad := range []struct{ title, from, to, says string }{
		{"听课", "25:00", "26:00", "时间请写成 9:30 或 21:05 这样"},
		{"听课", "10:00", "9:30", "结束时间要晚于开始时间"},
		{" ", "9:30", "10:00", "请填写做了什么"},
	} {
		add(bad.title, bad.from, bad.to)
		wantTexts(t, tt, bad.says)
	}
	add("听课", "7：30", "800") // typed with a Chinese colon, and without any
	if a.tlFormOpen || !strings.HasPrefix(a.spans("2026-09-09"), "07:30–08:00 听课, 09:00") {
		t.Fatalf("the timeline has %s", a.spans("2026-09-09"))
	}
	wantTexts(t, tt, "已补录 07:30–08:00「听课」", "专注 80 分钟 · 2 轮 · 含补录 30 分钟 · 另有中断 10 分钟")
	wantFocus(t, tt, "+ 补录时段")
	if top := a.tlScroll.Y; top > tlPadTop+7.5*tlHourHeight || top < 6*tlHourHeight {
		t.Errorf("the timeline is scrolled to %v, the new time is out of sight", top)
	}

	// The same number everywhere.
	for _, tab := range []string{"每周", "每月", "年度"} {
		clickAll(t, tt, tab)
		want := map[string]string{"每周": "105", "每月": "105", "年度": "105"}[tab]
		if !hasText(tt, want) {
			t.Errorf("%s has not %s minutes: %q", tab, want, tt.Texts())
		}
	}
	if m := a.Timer.Snapshot().Stats.Minutes; m != 80 {
		t.Errorf("today's focus is %d minutes", m)
	}

	// It can be changed, and what was changed or deleted comes back.
	clickAll(t, tt, "每日", "听课", "修改补录")
	tt.Frame()
	fillIn(t, tt, "结束时间", "24:00")
	press(tt, 0, ui.KeyEnter)
	if got := a.spans("2026-09-09"); !strings.Contains(got, "07:30–24:00 听课") {
		t.Fatalf("after the change: %s", got)
	}
	undoLatest(t, tt)
	if got := a.spans("2026-09-09"); !strings.Contains(got, "07:30–08:00 听课") {
		t.Fatalf("after undoing the change: %s", got)
	}
	tt.Advance(undoShown + 2*time.Second)
	tt.Frame()
	clickAll(t, tt, "听课", "删除补录")
	if got := a.spans("2026-09-09"); strings.Contains(got, "听课") || a.Timer.Snapshot().Stats.Minutes != 50 {
		t.Fatalf("after deleting: %s", got)
	}
	undoLatest(t, tt)
	if got := a.spans("2026-09-09"); !strings.Contains(got, "07:30–08:00 听课") {
		t.Fatalf("after undoing the deletion: %s", got)
	}
}

func TestRoundsOnTheTimeline(t *testing.T) {
	a, _, tt := statsApp(t, minMainWidth, minMainHeight)
	day := "2026-09-09"
	before := a.spans(day)
	if before != "09:00–09:25 读书, 10:00–10:25 专注, 11:00–11:10 读书" && !strings.HasPrefix(before, "09:00–09:25 读书, 10:00–10:25") {
		t.Fatalf("the timeline has %s", before)
	}
	clickAll(t, tt, "读书", "改起止")
	tt.Frame()
	wantFocus(t, tt, "开始时间")
	fillIn(t, tt, "开始时间", "8:00", "结束时间", "8:25")
	press(tt, 0, ui.KeyEnter)
	if got := a.spans(day); !strings.HasPrefix(got, "08:00–08:25 读书") {
		t.Fatalf("after moving it: %s", got)
	}
	wantTexts(t, tt, "专注 50 分钟") // which it still is
	undoLatest(t, tt)
	if got := a.spans(day); got != before {
		t.Fatalf("after undoing: %s", got)
	}

	// A form left open doesn't follow to another day.
	clickAll(t, tt, "读书")
	if a.tlActionKey == "" {
		clickAll(t, tt, "读书")
	}
	clickAll(t, tt, "改起止", "时间轴前一天")
	if a.tlFormOpen || a.tlActionKey != "" {
		t.Error("the form is still open on the day before")
	}
	clickAll(t, tt, "今天")

	clickAll(t, tt, "读书", "隐藏")
	wantTexts(t, tt, "已隐藏「读书」，时长仍然计入", "恢复隐藏 (1)", "专注 50 分钟")
	if strings.Contains(a.spans(day), "09:00") {
		t.Fatalf("still there: %s", a.spans(day))
	}
	clickAll(t, tt, "恢复隐藏 (1)")
	if got := a.spans(day); got != before {
		t.Fatalf("after showing it again: %s", got)
	}

	clickAll(t, tt, "清空未定 (1)")
	wantTexts(t, tt, "专注 25 分钟 · 1 轮")
	undoLatest(t, tt)
	if got := a.spans(day); got != before {
		t.Fatalf("after undoing: %s", got)
	}
}

func TestRecordsOfTheWeek(t *testing.T) {
	a, _, tt := statsApp(t, 1060, 780)
	a.setManual("m1", &store.ManualBlock{ID: "m1", Day: "2026-09-08", Start: "20:00", End: "21:00", Title: "听课"})
	clickAll(t, tt, "每周")
	tt.Frame()
	wantTexts(t, tt, "专注记录明细（5 条）", "补录", "未定任务", "中断 10分", "2026-09-08 00:00", "2026-09-08 20:00")
	count := func() int { return len(a.recordsBetween("2026-09-07", "2026-09-09")) }

	// Whoever works by keyboard goes on from the next line.
	tabTo(t, tt, "专注记录 2026-09-09 10:00 未定任务的专注")
	press(tt, 0, ui.KeyDelete)
	wantFocus(t, tt, "专注记录 2026-09-09 09:00 读书")
	press(tt, 0, ui.KeyDown)
	tabTo(t, tt, "专注记录 2026-09-08 20:00 听课")
	press(tt, 0, ui.KeyDelete)
	wantFocus(t, tt, "专注记录 2026-09-08 00:00 写方案")
	if count() != 3 || a.rangeSummaryCached("week").Minutes != 50 {
		t.Fatalf("%d records and %d minutes are left", count(), a.rangeSummaryCached("week").Minutes)
	}
	press(tt, ui.Ctrl, ui.KeyZ, ui.KeyZ)
	if count() != 5 || a.rangeSummaryCached("week").Minutes != 135 {
		t.Fatalf("%d records and %d minutes after undoing", count(), a.rangeSummaryCached("week").Minutes)
	}
	clickAll(t, tt, "筛选未定任务")
	wantTexts(t, tt, "专注记录明细（1 条）")
}

func TestEscapeInTheStatistics(t *testing.T) {
	a, _, tt := statsApp(t, 1060, 780)
	clickAll(t, tt, "读书", "改起止")
	tt.Frame()
	press(tt, 0, ui.KeyEscape)
	if a.tlFormOpen || a.tlActionKey == "" || a.activeOverlay != "stats" {
		t.Fatalf("the first Escape: form %v, chosen %q, page %q", a.tlFormOpen, a.tlActionKey, a.activeOverlay)
	}
	press(tt, 0, ui.KeyEscape)
	if a.tlActionKey != "" || a.activeOverlay != "stats" {
		t.Fatalf("the second: chosen %q, page %q", a.tlActionKey, a.activeOverlay)
	}
	press(tt, 0, ui.KeyEscape)
	if a.activeOverlay != "" {
		t.Fatalf("the third: page %q", a.activeOverlay)
	}
}

func TestHeatmap(t *testing.T) {
	a, _, tt := statsApp(t, 1060, 780)
	a.statsTab = 3
	tt.Frame()
	tt.Frame()
	squares := func() ui.AccessInfo { // which have the name of the heading above them
		for _, el := range tt.AccessAll() {
			if el.Name == "年度热力图" && el.Description != "" {
				return el
			}
		}
		t.Fatal("no heat map")
		return ui.AccessInfo{}
	}
	at := squares().Bounds
	for i, d := range a.yearSummaryCached().Days {
		if d.Day == "2026-09-08" {
			sq := heatGridIn(at.W).square(i)
			tt.ClickAt(at.X+sq.X+sq.W/2, at.Y+sq.Y+sq.H/2)
			tt.Frame()
		}
	}
	if a.yearSelDay != "2026-09-08" {
		t.Fatalf("a click on the square of the 8th chooses %q", a.yearSelDay)
	}
	wantTexts(t, tt, "9月8日 星期二", "1 轮专注 · 完成 0/0 项任务")
	press(tt, 0, ui.KeyDown, ui.KeyDown, ui.KeyLeft) // there are no later days
	if a.yearSelDay != "2026-09-02" {
		t.Errorf("down, down and left lead to %s", a.yearSelDay)
	}
	press(tt, 0, ui.KeyRight, ui.KeyRight)
	if a.yearSelDay != "2026-09-09" {
		t.Errorf("then right leads to %s", a.yearSelDay)
	}
	if words := squares().Description; !strings.Contains(words, "2026-09-09 · 50 分钟（2 轮）") {
		t.Errorf("a screen reader says %q", words)
	}
	press(tt, 0, ui.KeyUp)
	clickAll(t, tt, "查看当日时间轴")
	if a.statsTab != 0 || a.tlDayKey != "2026-09-08" {
		t.Errorf("the timeline shows %s", a.tlDayKey)
	}
	wantTexts(t, tt, "00:00–00:15")
}

func TestHeatmapFitsAndNamesItsMonths(t *testing.T) {
	for w := float32(500); w <= 1000; w += 25 {
		g := heatGridIn(w)
		last := g.square(heatWeeks*7 - 1)
		if last.X+last.W > w || last.Y+last.H > heatHeight-heatBottom+1 {
			t.Errorf("at %v the last square ends at %v, %v", w, last.X+last.W, last.Y+last.H)
		}
		for _, i := range []int{0, 6, 7, 180, heatWeeks*7 - 1} {
			if sq := g.square(i); g.at(sq.X+sq.W/2, sq.Y+sq.H/2) != i {
				t.Errorf("at %v the square %d is taken for %d", w, i, g.at(sq.X+sq.W/2, sq.Y+sq.H/2))
			}
		}
		if g.at(g.x-10, g.y) != -1 || g.at(g.x, g.y-10) != -1 || g.at(last.X+last.W+10, last.Y) != -1 {
			t.Errorf("at %v there are days beside the squares", w)
		}
	}
	// Whichever day it is, the names of the months keep clear of each other.
	for d := range 400 {
		end := time.Date(2026, 1, 1, 12, 0, 0, 0, time.Local).AddDate(0, 0, d)
		names := monthNames(stats.YearlySummary(nil, nil, end).Days)
		before := -10
		for col := range heatWeeks {
			if names[col] == "" {
				continue
			}
			if col-before < 3 {
				t.Fatalf("on %s %s is %d weeks from the one before", end.Format("2006-01-02"), names[col], col-before)
			}
			before = col
		}
		if len(names) < 11 {
			t.Fatalf("on %s there are %d names", end.Format("2006-01-02"), len(names))
		}
	}
}
