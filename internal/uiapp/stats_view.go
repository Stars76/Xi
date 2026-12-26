package uiapp

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/stats"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

func (a *App) loadOverrides() store.TimelineOverrides {
	a.mu.Lock()
	if !a.overridesDirty {
		ov := a.cachedOverrides
		a.mu.Unlock()
		return ov
	}
	a.mu.Unlock()

	var ov store.TimelineOverrides
	if a.Store.GetJSON(store.KeyTimelineOverrides, &ov) {
		if ov.Edits == nil {
			ov.Edits = []store.TimelineEdit{}
		}
		if ov.Manual == nil {
			ov.Manual = []store.ManualBlock{}
		}
	} else {
		ov = store.TimelineOverrides{Edits: []store.TimelineEdit{}, Manual: []store.ManualBlock{}}
	}

	a.mu.Lock()
	a.cachedOverrides = ov
	a.overridesDirty = false
	a.mu.Unlock()
	return ov
}

func (a *App) saveOverrides(ov store.TimelineOverrides) {
	a.Store.SetJSON(store.KeyTimelineOverrides, ov)
	a.mu.Lock()
	a.cachedOverrides = ov
	a.overridesDirty = false
	a.tlCacheDirty, a.summaryDirty, a.yearDirty = true, true, true
	a.mu.Unlock()
	a.Timer.Recount() // times entered by hand count for today
}

// focusTime returns the minutes and rounds of focus on day. Every page has them from here or from the
// timer, which counts the same way.
func (a *App) focusTime(day string) (minutes, rounds int) {
	ov := a.loadOverrides()
	return stats.FocusTime(a.Store.HistoryBetween(day, day), &ov, day)
}

// focusByDay returns the minutes of focus on each of the days from one to another that have some.
func (a *App) focusByDay(from, to string) map[string]int {
	ov := a.loadOverrides()
	out := map[string]int{}
	for _, h := range stats.WithManual(a.Store.HistoryBetween(from, to), &ov) {
		if n := stats.FocusMinutes(h); n > 0 && h.Day >= from && h.Day <= to {
			out[h.Day] += n
		}
	}
	return out
}

func (a *App) dayTimelineCached(dayKey string) ([]stats.TimelineBlock, []string) {
	a.mu.Lock()
	if !a.tlCacheDirty && a.cachedTlDay == dayKey {
		b, h := a.cachedTlBlocks, a.cachedTlHidden
		a.mu.Unlock()
		return b, h
	}
	a.mu.Unlock()

	history := a.Store.History()
	ov := a.loadOverrides()
	blocks := stats.LayoutTimelineWithMinSpan(stats.DayTimeline(history, dayKey, &ov), tlMinVisualMin)
	hidden := stats.HiddenTimelineKeys(history, dayKey, &ov)

	a.mu.Lock()
	a.cachedTlDay = dayKey
	a.cachedTlBlocks = blocks
	a.cachedTlHidden = hidden
	a.tlCacheDirty = false
	a.mu.Unlock()
	return blocks, hidden
}

func (a *App) rangeSummaryCached(period string) stats.PeriodSummary {
	today := a.Todo.TodayKey()
	a.mu.Lock()
	if !a.summaryDirty && a.cachedSumPeriod == period && a.cachedSumDay == today {
		s := a.cachedSummary
		a.mu.Unlock()
		return s
	}
	a.mu.Unlock()

	ov := a.loadOverrides()
	sum := stats.Summary(stats.WithManual(a.Store.History(), &ov), a.Todo.Days(), period, a.now())

	a.mu.Lock()
	a.cachedSumPeriod = period
	a.cachedSumDay = today
	a.cachedSummary = sum
	a.summaryDirty = false
	a.mu.Unlock()
	return sum
}

func (a *App) yearSummaryCached() stats.YearSummary {
	today := a.Todo.TodayKey()
	a.mu.Lock()
	if !a.yearDirty && a.cachedYearDay == today {
		ys := a.cachedYearSum
		a.mu.Unlock()
		return ys
	}
	a.mu.Unlock()

	ov := a.loadOverrides()
	ys := stats.YearlySummary(stats.WithManual(a.Store.History(), &ov), a.Todo.Days(), a.now())

	a.mu.Lock()
	a.cachedYearDay = today
	a.cachedYearSum = ys
	a.yearDirty = false
	a.mu.Unlock()
	return ys
}

func (a *App) renderStatsPanel(c *ui.Context, p Palette) {
	if a.tlDayKey == "" {
		a.tlDayKey = a.Todo.TodayKey()
	}

	var rangeSum *stats.PeriodSummary
	var yearSum *stats.YearSummary
	if a.statsTab == 1 || a.statsTab == 2 {
		period := "week"
		if a.statsTab == 2 {
			period = "month"
		}
		s := a.rangeSummaryCached(period)
		rangeSum = &s
	} else if a.statsTab == 3 {
		ys := a.yearSummaryCached()
		yearSum = &ys
	}

	ui.Column(c).Fill().AlignItems(ui.Center).Background(p.Paper).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(980).Grow(1).MinHeight(0).Padding(24, 32, 18, 32).Gap(14).Children(func() {
			// Top header (mirrors .stats-panel .settings-head)
			ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(10).Children(func() {
				back := iconBtn(c, IconLeft, "返回任务", "返回任务（Esc）", p)
				if back.Clicked() {
					a.activeOverlay = ""
				}
				ui.Text(c, "专注统计").FontSize(24).FontWeight(700).TextColor(p.Navy).SingleLine().Shrink(0)
				span := ""
				if rangeSum != nil {
					span = rangeSum.Since + " 至 " + rangeSum.Until
				} else if yearSum != nil {
					span = yearSum.Since + " 至 " + yearSum.Until
					if w, _ := c.Size(); w >= railBelowWidth {
						span = "近 52 周 · " + span
					}
				}
				ui.Text(c, span).FontSize(12.5).FontFeatures("tnum").TextColor(p.Ink4).Padding(6, 0, 0, 2).Grow(1).MinWidth(0).SingleLine()
				ui.Segmented(c, &a.statsTab, "每日", "本周", "本月", "年度").Label("统计范围").Shrink(0)
			})

			switch a.statsTab {
			case 0:
				a.renderDayTimelineTab(c, p)
			case 1, 2:
				if rangeSum != nil {
					a.renderRangeStatsTab(c, *rangeSum, p)
				}
			case 3:
				if yearSum != nil {
					a.renderYearHeatmapTab(c, *yearSum, p)
				}
			}
		})
	})
}

func (a *App) deleteFocusHistory(c *ui.Context, records []store.HistoryEntry, label string) {
	removed := a.Timer.DeleteHistoryEntries(records)
	if len(removed) == 0 {
		return
	}
	a.tlActionKey = ""
	a.markTotalsDirty()
	a.markStatsDirty()
	msg := fmt.Sprintf("已删除专注记录（%s）", label)
	if len(removed) > 1 {
		msg = fmt.Sprintf("已删除 %d 条专注记录（%s）", len(removed), label)
	}
	a.undoable(c, msg, func() {
		a.Timer.RestoreHistoryEntries(removed)
		a.markTotalsDirty()
		a.markStatsDirty()
	})
}

// drawCardTide draws the still water at the bottom of a statistics card. It begins behind the card's
// label, which it would make hard to read.
func (a *App) drawCardTide(c *ui.Context, p Palette) {
	box := ui.Box(c).Absolute().Bottom(0).Left(3).Right(0).Height(26).ZIndex(0).PassThrough()
	a.miniSea.DrawTideRibbon(c, box, SeaView{
		RemainRatio:  1.0,
		Idle:         true,
		Motion:       "off",
		Dark:         p.Dark,
		ReduceMotion: true,
		Now:          a.now(),
		Shore:        96,
	})
}

// figure is a number of the statistics with what it counts.
type figure struct {
	n     int
	label string
}

// renderFigures shows the numbers at the top of a page, the minutes of focus first.
func (a *App) renderFigures(c *ui.Context, minutes int, label string, others []figure, p Palette) {
	roll := ui.ContentTransition{Numeric: true}
	ui.Grid(c).Columns(4).Gap(12).FillWidth().Children(func() {
		hero := ui.Box(c).Radius(14).Height(92).
			LinearGradient(ui.LinearGradient{From: p.Paper, To: p.StatHeroB, Angle: 165, Oklab: true}).
			Border(1, p.AccentVeil).Shadow(0, 4, 16, 0, p.CardShadow).Clip()
		hero.Children(func() {
			a.drawCardTide(c, p)
			ui.Row(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(1).Children(func() {
				ui.Box(c).Width(3).FillHeight().Background(p.Blue)
				ui.Column(c).Padding(14, 16).Gap(4).Children(func() {
					ui.Textf(c, "%d", minutes).Font(FontNum).FontSize(34).FontWeight(700).
						FontFeatures("tnum").TextColor(p.BlueDeep).ContentTransition(roll)
					ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(p.Ink2)
				})
			})
		})
		for _, f := range others {
			ui.Row(c).Radius(14).Background(p.Paper).Border(1, p.Line).Shadow(0, 6, 18, 0, p.CardShadow).Clip().Children(func() {
				ui.Box(c).Width(3).FillHeight().Background(p.AccentVeil)
				ui.Column(c).Padding(16, 16).Gap(6).Children(func() {
					ui.Textf(c, "%d", f.n).Font(FontNum).FontSize(30).FontWeight(700).
						FontFeatures("tnum").TextColor(p.Navy).ContentTransition(roll)
					ui.Text(c, f.label).FontSize(12).TextColor(p.Ink3).SingleLine()
				})
			})
		}
	})
}

func (a *App) renderRangeStatsTab(c *ui.Context, sum stats.PeriodSummary, p Palette) {
	ui.Scroll(c.Key("stats-range-scroll")).TrackScroll(&a.statsScroll).Grow(1).Gap(18).Children(func() {
		a.renderFigures(c, sum.Minutes, "专注分钟", []figure{
			{sum.Rounds, "完成轮次"},
			{sum.Tasks, "完成任务"},
			{sum.Streak, "连续天数"},
		}, p)

		// Section heading with hairline divider + peak scale (mirrors .stats-section)
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "专注时段").FontSize(14).FontWeight(700).TextColor(p.Navy).SingleLine()
			hairline(c, p.Line).Grow(1)
			if sum.Peak > 0 && sum.PeakIndex >= 0 {
				ui.Textf(c, "峰值 %02d–%02d 点 · %d 分钟", sum.PeakIndex*2, sum.PeakIndex*2+2, sum.Peak).
					Font(FontMono).FontSize(11.5).FontWeight(600).TextColor(p.Ink3).SingleLine()
			}
		})

		// 12-bin chart card (mirrors .hours with smooth animated bars & centered labels)
		chartCard := ui.Column(c.Key("stats-hours-card")).FillWidth().Padding(20, 14, 16, 14).Radius(14).
			LinearGradient(ui.LinearGradient{From: p.ChartBgA, To: p.ChartBgB, Angle: 180}).
			Border(1, p.Line).Shadow(0, 6, 18, 0, ui.RGBA(0, 46, 88, 0.04))

		// Animate normalized bar heights (0..1) so switching week/month glides smoothly
		maxVal := max(1, sum.Peak)
		var animFrac [12]float32
		for i := 0; i < 12; i++ {
			target := float32(0)
			if sum.Bins[i] > 0 {
				target = float32(math.Min(1, float64(sum.Bins[i])/float64(maxVal)))
			}
			animFrac[i] = chartCard.AnimateTo(fmt.Sprintf("bar-%d", i), target, ui.Snappy)
		}

		hours := []string{}
		for i, n := range sum.Bins {
			if n > 0 {
				hours = append(hours, fmt.Sprintf("%d 到 %d 点 %d 分钟", i*2, i*2+2, n))
			}
		}
		chartCard.Children(func() {
			ui.Box(c).FillWidth().Height(180).Role(ui.RoleImage).Label(cmp.Or(strings.Join(hours, "，"), "还没有专注记录")).Draw(func(pt *ui.Painter, r ui.Rect) {
				topPad := float32(22)
				botPad := float32(26)
				chartH := r.H - topPad - botPad
				baseY := r.Y + topPad + chartH

				// Subtle horizontal 25% grid lines
				for g := 0; g <= 4; g++ {
					y := r.Y + topPad + chartH*float32(g)/4.0
					pt.Line(r.X, y, r.X+r.W, y, 1, p.ChartGrid)
				}
				slotW := r.W / 12.0
				barW := min(34, slotW*0.58)
				for i := 0; i < 12; i++ {
					cx := r.X + slotW*float32(i) + (slotW-barW)/2
					// Slot backing rail
					pt.Fill(ui.Rect{X: cx, Y: r.Y + topPad, W: barW, H: chartH}, p.ChartSlot, 6)
					val := sum.Bins[i]
					frac := animFrac[i]
					if frac > 0.005 {
						bh := max(6, chartH*frac)
						by := baseY - bh
						pt.FillGradient(ui.Rect{X: cx, Y: by, W: barW, H: bh},
							ui.LinearGradient{From: p.Blue2, To: p.Blue, Angle: 180}, 6)
						if val > 0 {
							lbl := fmt.Sprint(val)
							lw, _ := pt.MeasureText(80, ui.Span{Text: lbl, Size: 10.5, Weight: 600})
							pt.Text(cx+(barW-lw)/2, by-16, lbl, 10.5, p.BlueDeep)
						}
					}
					hr := fmt.Sprintf("%02d", i*2)
					hw, _ := pt.MeasureText(40, ui.Span{Text: hr, Size: 11})
					pt.Text(cx+(barW-hw)/2, baseY+8, hr, 11, p.Ink4)
				}
			})
		})

		a.renderRecords(c, sum.Since, sum.Until, p)

		ui.Row(c).Padding(12, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(p.Line).Children(func() {
			ui.Text(c, "上面的数字和时段图算的是完成的轮次和补录的时间，中断的不算。删除记录后会重新统计，可以撤销。").
				FontSize(12).TextColor(p.Ink4)
		})
	})
}

// record is a line of the list under the statistics: a round, or a time entered by hand.
type record struct {
	store.HistoryEntry
	manual string // the ID of a time entered by hand
	key    string
}

// recordsBetween returns the focus of these days, the latest first.
func (a *App) recordsBetween(from, to string) []record {
	var out []record
	for _, h := range a.Store.HistoryBetween(from, to) {
		if h.Phase == "focus" {
			out = append(out, record{HistoryEntry: h})
		}
	}
	for _, m := range a.loadOverrides().Manual {
		if m.Day < from || m.Day > to {
			continue
		}
		for _, h := range stats.WithManual(nil, &store.TimelineOverrides{Manual: []store.ManualBlock{m}}) {
			out = append(out, record{HistoryEntry: h, manual: m.ID})
		}
	}
	slices.SortStableFunc(out, func(x, y record) int {
		return cmp.Or(cmp.Compare(y.Day, x.Day), finished(y).Compare(finished(x)))
	})
	seen := map[string]int{}
	for i := range out {
		key := out[i].manual + "|" + out[i].StartedAt + "|" + out[i].FinishedAt
		out[i].key = fmt.Sprintf("%s|%d", key, seen[key])
		seen[key]++
	}
	return out
}

func finished(r record) time.Time {
	_, end, _ := stats.RoundSpan(r.HistoryEntry)
	return end
}

// renderRecords lists the focus of these days, all of it or only that on no task, to tidy up in.
func (a *App) renderRecords(c *ui.Context, from, to string, p Palette) {
	const few = 60
	all := a.recordsBetween(from, to)
	var loose []record
	for _, r := range all {
		if r.TaskID == "" && r.manual == "" {
			loose = append(loose, r)
		}
	}
	shown := all
	if a.statsOnlyUnbound {
		shown = loose
	}

	ui.Row(c.Key("records-head")).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "专注记录明细（%d 条）", len(shown)).FontSize(14).FontWeight(700).TextColor(p.Navy).SingleLine()
		hairline(c, p.Line).Grow(1)
		if len(loose) > 0 {
			clear := ui.ButtonBase(c.Key("clear-loose")).Padding(4, 10).Radius(999).Background(p.DangerSoft).Border(1, p.DangerLine).
				Transition(colorFadeFast).Label("清空未定任务记录").Tooltip("删除这段时间里全部未定任务的专注记录（可撤销）")
			if clear.Hovered() {
				clear.Border(1, p.Danger)
			}
			clear.Children(func() {
				ui.Textf(c, "清空未定 (%d)", len(loose)).FontSize(11.5).FontWeight(600).TextColor(p.Danger).SingleLine()
			})
			if clear.Clicked() {
				var entries []store.HistoryEntry
				for _, r := range loose {
					entries = append(entries, r.HistoryEntry)
				}
				a.deleteFocusHistory(c, entries, "这段时间的全部未定任务")
			}
		}
		only := ui.ButtonBase(c.Key("only-loose")).Padding(4, 10).Radius(999).Background(p.Paper).Border(1, p.Line).
			Transition(colorFadeFast).Label("筛选未定任务").Checked(a.statsOnlyUnbound)
		ink := p.Ink3
		if a.statsOnlyUnbound {
			only.Background(p.AccentSoft).Border(1, p.Blue)
			ink = p.BlueDeep
		} else if only.Hovered() {
			only.Border(1, p.Blue)
		}
		only.Children(func() {
			ui.Textf(c, "仅未定任务 (%d)", len(loose)).FontSize(11.5).FontWeight(600).TextColor(ink).SingleLine()
		})
		if only.Clicked() {
			a.statsOnlyUnbound = !a.statsOnlyUnbound
		}
	})

	more := len(shown) - few
	if a.statsShowAllRecs || more <= 0 {
		more = 0
	}
	ui.Column(c.Key("records")).FillWidth().Padding(8, 12).Radius(14).Background(p.Paper).Border(1, p.Line).
		Shadow(0, 4, 14, 0, p.CardShadow).Gap(2).Children(func() {
		if len(shown) == 0 {
			msg := "这段时间还没有专注记录"
			if a.statsOnlyUnbound {
				msg = "这段时间没有未定任务的专注记录"
			}
			ui.Row(c).FillWidth().Padding(18, 10).Center().Children(func() {
				ui.Text(c, msg).FontSize(12.5).TextColor(p.Ink4)
			})
		}
		for i, r := range shown[:len(shown)-more] {
			next := "" // for the keyboard, once this one is gone
			if i+1 < len(shown) {
				next = shown[i+1].key
			} else if i > 0 {
				next = shown[i-1].key
			}
			ruled(c.Key("rec-"+r.key), p).Children(func() { a.renderRecordRow(c, r, next, p) })
		}
		if more > 0 {
			ui.Row(c).FillWidth().Padding(8, 0, 4, 0).Center().Children(func() {
				if ui.Button(c, fmt.Sprintf("展开剩余 %d 条记录", more)).Height(30).Padding(0, 14).Radius(8).FontSize(12).Clicked() {
					a.statsShowAllRecs = true
				}
			})
		}
	})
}

// renderRecordRow renders one line of that list. As with the tasks of Today, what can be done with it shows as
// the pointer or the keyboard comes to it, and is in its menu.
func (a *App) renderRecordRow(c *ui.Context, r record, next string, p Palette) {
	title := r.TaskTitle
	switch {
	case title != "":
	case r.TaskID != "":
		title = "（未命名任务）"
	default:
		title = "未定任务的专注"
	}
	when := r.Day
	if start, _, ok := stats.RoundSpan(r.HistoryEntry); ok {
		when += " " + start.Format("15:04")
	}
	remove := func(byKey bool) {
		if byKey {
			a.focusRecord = next
		}
		if r.manual != "" {
			a.removeManual(c, r.manual)
		} else {
			a.deleteFocusHistory(c, []store.HistoryEntry{r.HistoryEntry}, title)
		}
	}

	row := ui.Row(c).FillWidth().Height(44).Padding(0, 8).Radius(8).Transition(colorFadeFast).Gap(10).
		AlignItems(ui.Center).Focusable().Label("专注记录 " + when + " " + title)
	if a.focusRecord == r.key {
		a.focusRecord = ""
		row.Focus()
	}
	inUse := row.Hovered() || row.FocusWithin()
	if inUse {
		row.Background(p.AccentSoft)
	}
	if row.Shortcut(0, ui.KeyDelete) {
		remove(true)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item("删除记录").Shortcut(0, ui.KeyDelete).Chosen() {
			remove(false)
		}
	})
	row.Children(func() {
		ui.Text(c, when).Font(FontMono).FontSize(11.5).TextColor(p.Ink3).Width(116).SingleLine()
		ui.Text(c, title).FontSize(13).FontWeight(600).TextColor(p.Ink).Grow(1).SingleLine()
		if inUse {
			del := ui.ButtonBase(c).Height(26).Padding(0, 9).Radius(7).
				Background(p.DangerSoft).Border(1, p.DangerLine).Transition(colorFadeFast).
				Label("删除专注 " + when + " " + title).Tooltip("删除这条专注记录（可撤销）")
			if del.Hovered() {
				del.Border(1, p.Danger)
			}
			del.Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconDelete).Size(12, 12).TextColor(p.Danger)
					ui.Text(c, "删除").FontSize(11.5).FontWeight(600).TextColor(p.Danger).SingleLine()
				})
			})
			if del.Clicked() {
				remove(del.FocusVisible())
			}
		}
		switch {
		case r.manual != "":
			badgeChip(c, "补录", p.Surface, p.Ink3, p.LineSoft)
		case r.TaskID == "":
			badgeChip(c, "未定任务", p.Surface, p.Ink3, p.LineSoft)
		}
		if r.Result == "abandoned" {
			badgeChip(c, fmt.Sprintf("中断 %d分", r.ActualMinutes), p.WarnBg, p.WarnInk, p.WarnLine)
		} else {
			badgeChip(c, fmt.Sprintf("%d 分钟", r.PlannedMinutes), p.AccentSoft, p.BlueDeep, ui.Transparent)
		}
	})
}
