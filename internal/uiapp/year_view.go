package uiapp

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/stats"
	"github.com/egoist/mygo/ui"
)

// The year page of the statistics: a square for each day of 52 weeks, the months, and the day chosen.

// heatColors are for the levels of a day, from none on.
func heatColors(dark bool) [5]ui.Color {
	if dark {
		return [5]ui.Color{ui.Hex("#192638"), ui.Hex("#1D3D61"), ui.Hex("#245C96"), ui.Hex("#2F7FD4"), ui.Hex("#5EB2FF")}
	}
	return [5]ui.Color{ui.Hex("#EAF2FA"), ui.Hex("#BFE0FF"), ui.Hex("#6FB8FF"), ui.Hex("#1A88FF"), ui.Hex("#0057B8")}
}

const (
	heatWeeks  = 52
	heatGap    = float32(3)
	heatHeight = float32(156) // of the box, at most
	// Around the squares there is room for the names of the days and months, and below for a line of text.
	heatLeft, heatRight, heatTop, heatBottom = float32(24), float32(6), float32(20), float32(22)
)

// heatGrid is where the squares are in their box: a column for each week, from Monday down.
type heatGrid struct{ x, y, cell float32 }

// heatGridIn returns it for a box that is w wide.
func heatGridIn(w float32) heatGrid {
	const gaps = float32(heatWeeks-1) * heatGap
	room := w - heatLeft - heatRight
	cell := max(4, min((room-gaps)/heatWeeks, (heatHeight-heatTop-heatBottom-6*heatGap)/7))
	return heatGrid{x: heatLeft + max(0, (room-cell*heatWeeks-gaps)/2), y: heatTop, cell: cell}
}

// square is that of the i-th day.
func (g heatGrid) square(i int) ui.Rect {
	step := g.cell + heatGap
	return ui.Rect{X: g.x + float32(i/7)*step, Y: g.y + float32(i%7)*step, W: g.cell, H: g.cell}
}

// at returns the day whose square is at (x, y), or else -1.
func (g heatGrid) at(x, y float32) int {
	step := g.cell + heatGap
	col, row := int((x-g.x+heatGap/2)/step), int((y-g.y+heatGap/2)/step)
	if x < g.x-heatGap/2 || y < g.y-heatGap/2 || col >= heatWeeks || row > 6 {
		return -1
	}
	return col*7 + row
}

// monthNames are the names over the squares, each at the first week that begins in the month. One that has
// the next too close gives way.
func monthNames(days []stats.YearHeatmapDay) map[int]string {
	const least = 3 // weeks
	out, last, before := map[int]string{}, "", -least
	for i := 0; i < len(days); i += 7 {
		month := days[i].Day[5:7]
		if month == last {
			continue
		}
		if i/7-before < least {
			delete(out, before)
		}
		last, before = month, i/7
		out[before] = strings.TrimLeft(month, "0") + "月"
	}
	return out
}

func heatWords(d stats.YearHeatmapDay) string {
	if d.Minutes == 0 {
		return d.Day + " · 没有专注记录"
	}
	return fmt.Sprintf("%s · %d 分钟（%d 轮）", d.Day, d.Minutes, d.Rounds)
}

func (a *App) renderYearHeatmapTab(c *ui.Context, ys stats.YearSummary, p Palette) {
	ui.Scroll(c.Key("stats-year-scroll")).Grow(1).Gap(16).Children(func() {
		a.renderFigures(c, ys.TotalMinutes, "年度专注分钟", []figure{
			{ys.ActiveDays, "专注天数"},
			{ys.LongestStreak, "最长连续天数"},
			{ys.TotalRounds, "完成轮次"},
		}, p)
		a.renderHeatmap(c, ys, p)
		// Below the heatmap: month-by-month totals beside the chosen day.
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Stretch).Children(func() {
			a.renderYearMonthBars(c, ys, p)
			a.renderYearDayDetail(c, ys, p)
		})
	})
}

// yearDay is the day chosen on the year page, today until the user chooses one.
func (a *App) yearDay() string { return cmp.Or(a.yearSelDay, a.Todo.TodayKey()) }

func (a *App) renderHeatmap(c *ui.Context, ys stats.YearSummary, p Palette) {
	colors := heatColors(p.Dark)
	ui.Column(c.Key("year-heatmap-card")).FillWidth().Padding(18, 20).Radius(16).
		Background(p.Paper).Border(1, p.Line).Shadow(0, 6, 20, 0, p.CardShadow).Gap(12).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "年度热力图").FontSize(14).FontWeight(700).TextColor(p.Navy)
			ui.Textf(c, "完成 %d 项任务", ys.TotalTasks).FontSize(12).TextColor(p.Ink3)
			ui.Spacer(c)
			ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "少").FontSize(10.5).TextColor(p.Ink4)
				for _, col := range colors {
					ui.Box(c).Size(10, 10).Radius(2.5).Background(col)
				}
				ui.Text(c, "多").FontSize(10.5).TextColor(p.Ink4)
			})
		})

		// The box is as high as the squares need, with the height following from its width: what is in it is a
		// week wide and 52 high, and the gaps make up the rest.
		const gaps = heatGap*7 - heatGap*(heatWeeks-1)*7/heatWeeks
		box := ui.Box(c.Key("year-hm-canvas")).FillWidth().MaxHeight(heatHeight).Radius(8).Focusable().Label("年度热力图").
			Padding(heatTop, heatRight, heatBottom+gaps, heatLeft)
		box.Children(func() { ui.Box(c).FillWidth().AspectRatio(heatWeeks / 7.0) })
		chosen := slices.IndexFunc(ys.Days, func(d stats.YearHeatmapDay) bool { return d.Day == a.yearDay() })
		if chosen >= 0 {
			box.Description(heatWords(ys.Days[chosen]) + "。方向键换一天")
		}
		pick := func(i int) {
			if i >= 0 && i < len(ys.Days) {
				a.yearSelDay = ys.Days[i].Day
			}
		}
		for key, by := range map[ui.Key]int{ui.KeyLeft: -7, ui.KeyRight: 7, ui.KeyUp: -1, ui.KeyDown: 1} {
			if box.Shortcut(0, key) {
				pick(chosen + by)
			}
		}
		x, y, over := box.PointerPosition()
		if box.Clicked() {
			pick(heatGridIn(box.Bounds().W).at(x, y))
		}
		names, byKey := monthNames(ys.Days), box.FocusVisible()
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			g := heatGridIn(r.W)
			under := -1
			if over {
				under = g.at(x, y)
			}
			for _, row := range []int{0, 2, 4} {
				pt.Text(r.X+g.x-18, r.Y+g.square(row).Y+g.cell*0.1, weekdayNames[row], 10, p.Ink4)
			}
			for col, name := range names {
				pt.Text(r.X+g.square(col*7).X, r.Y+4, name, 10, p.Ink4)
			}
			for i, d := range ys.Days {
				sq := g.square(i)
				sq.X, sq.Y = sq.X+r.X, sq.Y+r.Y
				pt.Fill(sq, colors[d.Level], 2.5)
				if d.Day == a.yearSelDay || byKey && i == chosen {
					pt.Stroke(sq, p.Blue, 2.5, 2)
				}
				if i == under {
					pt.Stroke(sq, p.Navy, 2.5, 1.5)
				}
			}
			words, ink := "指着方块看那天的记录，点一下在下面固定显示", p.Ink4
			if under < 0 && byKey {
				under = chosen
			}
			if under >= 0 && under < len(ys.Days) {
				words, ink = heatWords(ys.Days[under]), p.BlueDeep
			}
			pt.Text(r.X+g.x, r.Y+g.square(6).Y+g.cell+heatGap+6, words, 11.5, ink)
		})
	})
}

// monthSum is the focus of a month, "2026-09", as far as it is in the 52 weeks.
type monthSum struct {
	key     string
	minutes int
}

func (m monthSum) name() string { return strings.TrimLeft(m.key[5:], "0") }

// renderYearMonthBars draws focus minutes per calendar month across the heatmap's 52-week window.
func (a *App) renderYearMonthBars(c *ui.Context, ys stats.YearSummary, p Palette) {
	var months []monthSum
	for _, d := range ys.Days {
		key := d.Day[:7]
		if n := len(months); n == 0 || months[n-1].key != key {
			months = append(months, monthSum{key: key})
		}
		months[len(months)-1].minutes += d.Minutes
	}
	best, words := -1, []string{}
	for i, m := range months {
		if m.minutes == 0 {
			continue
		}
		words = append(words, fmt.Sprintf("%s月 %d 分钟", m.name(), m.minutes))
		if best < 0 || m.minutes > months[best].minutes {
			best = i
		}
	}
	summary := "还没有专注记录"
	if best >= 0 {
		summary = fmt.Sprintf("最高 %s月 · %d 分钟", months[best].name(), months[best].minutes)
	}

	ui.Column(c.Key("year-month-card")).Grow(1).MinWidth(0).Padding(18, 20).Radius(16).
		Background(p.Paper).Border(1, p.Line).Shadow(0, 6, 20, 0, p.CardShadow).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "月度专注").FontSize(14).FontWeight(700).TextColor(p.Navy)
			ui.Text(c, summary).FontSize(12).TextColor(p.Ink3).SingleLine()
		})
		box := ui.Box(c.Key("year-month-canvas")).FillWidth().Height(120).Role(ui.RoleImage).
			Label(cmp.Or(strings.Join(words, "，"), summary))
		x, _, over := box.PointerPosition()
		box.Draw(func(pt *ui.Painter, r ui.Rect) {
			const labelH, valueH, gap = float32(18), float32(16), float32(6)
			barW := (r.W - float32(len(months)-1)*gap) / float32(len(months))
			chartH := r.H - labelH - valueH
			middle := func(at float32, text string, y, size float32, ink ui.Color) {
				w, _ := pt.MeasureText(120, ui.Span{Text: text, Size: size})
				pt.Text(max(r.X, min(at-w/2, r.X+r.W-w)), y, text, size, ink)
			}
			for i, m := range months {
				left := r.X + float32(i)*(barW+gap)
				// Empty months keep a faint baseline so the axis still reads as twelve steps.
				h, col := float32(2), p.LineSoft
				if m.minutes > 0 {
					h, col = max(4, chartH*float32(m.minutes)/float32(months[best].minutes)), p.BlueSoft
					if i == best {
						col = p.Blue
					}
				}
				base := r.Y + valueH + chartH
				pt.Fill(ui.Rect{X: left, Y: base - h, W: barW, H: h}, col, 3)
				middle(left+barW/2, m.name(), base+4, 10, p.Ink4)
				if over && m.minutes > 0 && r.X+x >= left-gap/2 && r.X+x < left+barW+gap/2 {
					middle(left+barW/2, fmt.Sprintf("%d 分钟", m.minutes), base-h-15, 11, p.BlueDeep)
				}
			}
		})
	})
}

// renderYearDayDetail shows the day chosen on the heatmap.
func (a *App) renderYearDayDetail(c *ui.Context, ys stats.YearSummary, p Palette) {
	day := a.yearDay()
	var of stats.YearHeatmapDay
	if i := slices.IndexFunc(ys.Days, func(d stats.YearHeatmapDay) bool { return d.Day == day }); i >= 0 {
		of = ys.Days[i]
	}
	done, tasks := 0, a.Todo.TasksForDay(day)
	for _, t := range tasks {
		if t.Done {
			done++
		}
	}
	name := dateutil.DayLabel(day, a.now().Year()) + " " + dateutil.WeekdayLabel(day)

	ui.Column(c.Key("year-day-card")).Width(250).Padding(18, 20).Radius(16).
		Background(p.Paper).Border(1, p.Line).Shadow(0, 6, 20, 0, p.CardShadow).Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "当日详情").FontSize(14).FontWeight(700).TextColor(p.Navy).SingleLine().Shrink(0)
			ui.Text(c, name).FontSize(12).TextColor(p.Ink3).SingleLine()
		})
		ui.Row(c).Gap(6).AlignItems(ui.End).Children(func() {
			ui.Textf(c, "%d", of.Minutes).Font(FontNum).FontSize(30).FontWeight(700).FontFeatures("tnum").TextColor(p.BlueDeep)
			ui.Text(c, "分钟").FontSize(12).TextColor(p.Ink3).Padding(0, 0, 5, 0)
		})
		ui.Textf(c, "%d 轮专注 · 完成 %d/%d 项任务", of.Rounds, done, len(tasks)).FontSize(12.5).TextColor(p.Ink2)
		ui.Spacer(c)
		if ui.Button(c, "查看当日时间轴").FillWidth().Height(32).Radius(9).FontSize(12.5).Clicked() {
			a.statsTab = 0
			a.showDay(day)
		}
	})
}
