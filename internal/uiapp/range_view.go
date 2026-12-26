package uiapp

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/notes"
	"github.com/Stars76/Xi/internal/stats"
	"github.com/egoist/mygo/ui"
)

// The pages of the statistics for a week and for a month: which one they show, the focus of each of its days,
// and what that went to.

// rangeSummary sums up a week or a month.
type rangeSummary struct {
	stats.PeriodSummary
	Before int // the minutes of the period before it, as far as this one goes
}

// statsPeriod returns what the page in view shows, and how far back that is.
func (a *App) statsPeriod() (period string, back *int) {
	if a.statsTab == 2 {
		return "month", &a.monthsBack
	}
	return "week", &a.weeksBack
}

// rangeSummaryCached sums up the week or month that its page shows.
func (a *App) rangeSummaryCached(period string) rangeSummary {
	back, now := a.weeksBack, a.now()
	if period == "month" {
		back = a.monthsBack
	}
	of := fmt.Sprintf("%s %d %s", period, back, now.Truncate(10*time.Minute)) // the period before has it by the minute
	a.mu.Lock()
	if !a.summaryDirty && a.cachedSumOf == of {
		s := a.cachedSummary
		a.mu.Unlock()
		return s
	}
	a.mu.Unlock()

	ov := a.loadOverrides()
	history := stats.WithManual(a.Store.History(), &ov)
	end, before := stats.PeriodEnds(period, back, now)
	sum := rangeSummary{
		PeriodSummary: stats.Summary(history, a.Todo.Days(), period, end),
		Before:        stats.Summary(history, nil, period, before).Minutes,
	}

	a.mu.Lock()
	a.cachedSumOf, a.cachedSummary, a.summaryDirty = of, sum, false
	a.mu.Unlock()
	return sum
}

// day returns the i-th day of the period.
func (s rangeSummary) day(i int) string { return dateutil.ShiftDay(s.Since, i) }

// passed is how many of its days there have been.
func (s rangeSummary) passed() int {
	for i := range s.ByDay {
		if s.day(i) >= s.Until {
			return i + 1
		}
	}
	return len(s.ByDay)
}

// renderRangeNav names the week or month in view, between two buttons that go to the ones beside it.
func (a *App) renderRangeNav(c *ui.Context, sum rangeSummary, p Palette) {
	period, back := a.statsPeriod()
	from, _ := dateutil.ParseKey(sum.Since)
	to, _ := dateutil.ParseKey(sum.day(len(sum.ByDay) - 1))
	name := from.Format("1月2日") + " 至 "
	if to.Month() != from.Month() {
		name += to.Format("1月")
	}
	name += to.Format("2日")
	if to.Year() != a.now().Year() {
		name = from.Format("2006年") + name
	}
	last, next, this := "上一周", "下一周", "本周"
	if period == "month" {
		name = from.Format("2006年1月")
		last, next, this = "上个月", "下个月", "本月"
	}
	turn := func(to int) {
		*back = to
		a.statsShowAllRecs, a.statsAllTasks, a.rangeDay = false, false, ""
	}
	ui.Row(c.Key("range-nav")).Grow(1).MinWidth(0).Gap(2).Padding(4, 0, 0, 0).AlignItems(ui.Center).Children(func() {
		if a.turnBtn(c, IconLeft, last, p).Size(24, 24).Disabled(!sum.Earlier).Clicked() {
			turn(*back + 1)
		}
		ui.Text(c, name).FontSize(13).FontWeight(600).FontFeatures("tnum").TextColor(p.Ink2).SingleLine()
		if b := a.turnBtn(c, IconRight, next, p).Size(24, 24).Disabled(*back == 0); b.Clicked() {
			if turn(*back - 1); *back == 0 {
				a.turnedBack(b, last)
			}
		}
		if *back > 0 {
			if b := outlineBtn(c, this, 12, p).Height(26).Padding(0, 10).Margin(0, 0, 0, 4).Label("回到" + this); b.Clicked() {
				turn(0)
				a.turnedBack(b, last)
			}
		}
		ui.Spacer(c)
		if w, _ := c.Size(); period == "week" && w >= railBelowWidth { // or else it is on the page for a day
			if outlineBtn(c, "复制周报", 12, p).Height(28).Padding(0, 11).Tooltip("复制这一周的复盘（Markdown）").Clicked() {
				a.copyNote(c, notes.BuildRequest{Kind: "weekly", Day: sum.Since})
			}
		}
	})
}

// bar is one of a chart: how high it is, up to 1, with the words above and below it.
type bar struct {
	height      float32
	value, name string
	ink         ui.Color // of its name
	rail        ui.Color // behind it, for its place to show without it as well
}

// drawBars draws them side by side, on a grid, with a broken line at the height of the goal unless that is 0.
func drawBars(pt *ui.Painter, r ui.Rect, bars []bar, goal float32, p Palette) {
	const topPad, botPad = float32(22), float32(26)
	chartH := r.H - topPad - botPad
	base := r.Y + topPad + chartH
	for i := range 5 {
		y := r.Y + topPad + chartH*float32(i)/4
		pt.Line(r.X, y, r.X+r.W, y, 1, p.ChartGrid)
	}
	slot := r.W / float32(len(bars))
	w := min(34, slot*0.58)
	round := min(6, w/2)
	words := func(s string, x, y, size float32, weight int, ink ui.Color) {
		sw, _ := pt.MeasureText(80, ui.Span{Text: s, Size: size, Weight: weight})
		pt.Text(max(r.X, min(x+(w-sw)/2, r.X+r.W-sw)), y, s, size, ink)
	}
	for i, b := range bars {
		x := r.X + slot*float32(i) + (slot-w)/2
		if b.rail != (ui.Color{}) {
			pt.Fill(ui.Rect{X: x, Y: r.Y + topPad, W: w, H: chartH}, b.rail, round)
		}
	}
	if goal > 0 {
		for x := r.X; x < r.X+r.W; x += 7 {
			pt.Line(x, base-chartH*goal, min(x+4, r.X+r.W), base-chartH*goal, 1, p.BlueDeep.Alpha(0.6))
		}
	}
	for i, b := range bars {
		x := r.X + slot*float32(i) + (slot-w)/2
		h := float32(0)
		if b.height > 0.005 {
			h = max(6, chartH*b.height)
			pt.FillGradient(ui.Rect{X: x, Y: base - h, W: w, H: h}, ui.LinearGradient{From: p.Blue2, To: p.Blue, Angle: 180}, round)
		}
		if b.value != "" {
			words(b.value, x, base-h-16, 10.5, 600, p.BlueDeep)
		}
		if b.name != "" {
			words(b.name, x, base+8, 11, 0, b.ink)
		}
	}
}

// rangeCard is one of the cards beside each other below the hours.
func rangeCard(c *ui.Context, key, title, words string, p Palette, fn func()) {
	ui.Column(c.Key(key)).Grow(1).Basis(0).MinWidth(0).Padding(18, 20).Radius(16).
		Background(p.Paper).Border(1, p.Line).Shadow(0, 6, 20, 0, p.CardShadow).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(700).TextColor(p.Navy).SingleLine().Shrink(0)
			ui.Text(c, words).FontSize(12).FontFeatures("tnum").TextColor(p.Ink3).SingleLine()
		})
		fn()
	})
}

// renderDayBars shows the focus of each day. A click on one leads to its timeline.
func (a *App) renderDayBars(c *ui.Context, sum rangeSummary, p Palette) {
	days, passed, most, goal := len(sum.ByDay), sum.passed(), slices.Max(sum.ByDay), a.goal()
	top, reached := max(1, most, goal), 0
	month := days > 7
	name := func(i int) string {
		return dateutil.DayLabel(sum.day(i), a.now().Year()) + " " + dateutil.WeekdayLabel(sum.day(i))
	}
	var all []string
	for i, n := range sum.ByDay {
		if n > 0 {
			all = append(all, fmt.Sprintf("%s %d 分钟", name(i), n))
		}
		if n >= goal {
			reached++
		}
	}
	average := "还没有专注记录"
	if sum.Minutes > 0 {
		average = fmt.Sprintf("日均 %d 分钟", (sum.Minutes+passed/2)/passed)
		if goal > 0 {
			average += fmt.Sprintf(" · %d 天达到目标", reached)
		}
	}
	rangeCard(c, "range-days", "每日专注", average, p, func() {
		box := ui.Box(c.Key("range-days-chart")).FillWidth().Height(150).Radius(8).Focusable().
			Label("每日专注。" + cmp.Or(strings.Join(all, "，"), average))
		on := passed - 1 // where the keyboard is
		for i := range passed {
			if sum.day(i) == a.rangeDay {
				on = i
			}
		}
		box.Description(name(on) + "。方向键换一天，回车看那天的时间轴")
		for key, by := range map[ui.Key]int{ui.KeyLeft: -1, ui.KeyRight: 1} {
			if box.Shortcut(0, key) {
				on = min(max(0, on+by), passed-1)
				a.rangeDay = sum.day(on)
			}
		}
		shown := -1 // the day told about below
		if x, _, over := box.PointerPosition(); over {
			shown = int(x / (box.Bounds().W / float32(days)))
		} else if box.FocusVisible() {
			shown = on
		}
		if box.Clicked() {
			if box.FocusVisible() {
				shown = on
			}
			if shown >= 0 && shown < passed {
				a.showDay(sum.day(shown))
				a.statsTab = 0
			}
		}

		heights := make([]float32, days)
		for i, n := range sum.ByDay {
			heights[i] = box.AnimateTo(fmt.Sprint("day-", i), float32(n)/float32(top), ui.Snappy)
		}
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			var bars []bar
			for i, n := range sum.ByDay {
				b := bar{height: heights[i], ink: p.Ink4}
				if i < passed {
					b.rail = p.ChartSlot
					if i == shown {
						b.rail = p.AccentSoft
					}
				}
				if sum.day(i) == a.Todo.TodayKey() {
					b.ink = p.BlueDeep
				}
				if !month {
					b.name = weekdayNames[i]
				} else if day := i + 1; day == 1 || day%5 == 0 {
					b.name = fmt.Sprint(day)
				}
				// There is no room for every number of a month.
				if n > 0 && (!month || i == shown || shown < 0 && n == most && i == slices.Index(sum.ByDay, most)) {
					b.value = fmt.Sprint(n)
				}
				bars = append(bars, b)
			}
			drawBars(pt, r, bars, float32(goal)/float32(top), p)
		})

		words, ink := a.comparedWords(sum), p.Ink3
		if shown >= 0 && shown < passed {
			words, ink = name(shown)+" · 没有专注记录", p.BlueDeep
			if n := sum.ByDay[shown]; n > 0 {
				words = fmt.Sprintf("%s · %d 分钟，点一下看时间轴", name(shown), n)
			}
		}
		ui.Text(c, words).FontSize(12).FontFeatures("tnum").TextColor(ink).SingleLine()
	})
}

// comparedWords compares the period with the one before it.
func (a *App) comparedWords(sum rangeSummary) string {
	period, back := a.statsPeriod()
	before := "上周同期"
	switch {
	case period == "month" && *back > 0:
		before = "前一个月"
	case period == "month":
		before = "上月同期"
	case *back > 0:
		before = "前一周"
	}
	switch more := sum.Minutes - sum.Before; {
	case sum.Before == 0:
		return "指着一天看多少分钟，点一下看那天的时间轴"
	case more > 0:
		return fmt.Sprintf("比%s多 %d 分钟", before, more)
	case more < 0:
		return fmt.Sprintf("比%s少 %d 分钟", before, -more)
	}
	return "和" + before + "一样多"
}

// renderTaskTimes shows what the focus went to: the tasks with the most of it, and the time without a task last.
func (a *App) renderTaskTimes(c *ui.Context, sum rangeSummary, p Palette) {
	const lines = 5
	var tasks []stats.TaskTime
	none, most := 0, 0
	for _, t := range sum.ByTask {
		if t.Title == "" {
			none = t.Minutes
		} else {
			tasks = append(tasks, t)
		}
		most = max(most, t.Minutes)
	}
	room, words := lines, ""
	if none > 0 {
		room--
	}
	if len(tasks) > 0 {
		words = fmt.Sprintf("%d 件事", len(tasks))
	}
	shown, rest := tasks, 0
	if len(tasks) > room && !a.statsAllTasks {
		shown = tasks[:room-1]
		for _, t := range tasks[room-1:] {
			rest += t.Minutes
		}
	}

	line := func(title string, minutes int, ink ui.Color) {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			el := ui.Text(c, title).FontSize(13).TextColor(ink).Grow(1).MinWidth(0).SingleLine()
			if overflows(c, el, title, 13, 1) {
				el.Tooltip(title)
			}
			if minutes > 0 {
				ui.Textf(c, "%d 分钟", minutes).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(p.Ink2).SingleLine().Shrink(0)
			}
		})
	}
	withBar := func(key, title string, minutes int, ink, fill ui.Color) {
		ui.Column(c.Key(key)).FillWidth().Gap(5).Children(func() {
			line(title, minutes, ink)
			ui.Box(c).FillWidth().Height(4).Radius(999).Background(p.ChartSlot).Children(func() {
				ui.Box(c).WidthPercent(max(1, float32(minutes)*100/float32(most))).Height(4).Radius(999).Background(fill)
			})
		})
	}
	rangeCard(c, "range-tasks", "任务用时", words, p, func() {
		if sum.Minutes == 0 {
			ui.Column(c).Grow(1).FillWidth().Center().Children(func() {
				ui.Text(c, "专注时选好任务，这里就能看到时间花在哪").FontSize(12.5).TextColor(p.Ink4)
			})
			return
		}
		for i, t := range shown {
			withBar(fmt.Sprint("task-", i), t.Title, t.Minutes, p.Ink, p.Blue)
		}
		if len(tasks) > room {
			title := fmt.Sprintf("其他 %d 件", len(tasks)-len(shown))
			if a.statsAllTasks {
				title = "收起"
			}
			fold := ui.ButtonBase(c.Key("rest")).Height(26).Margin(-3, -8).Padding(0, 8).Radius(7).
				Transition(colorFadeFast).Label(title)
			ink := p.Ink3
			if fold.Hovered() {
				fold.Background(p.AccentSoft)
				ink = p.BlueDeep
			}
			fold.Children(func() { line(title, rest, ink) })
			if fold.Clicked() {
				a.statsAllTasks = !a.statsAllTasks
			}
		}
		if none > 0 {
			withBar("none", "未定任务", none, p.Ink3, p.BorderMid)
		}
	})
}
