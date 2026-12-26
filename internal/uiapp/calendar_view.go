package uiapp

import (
	"fmt"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/egoist/mygo/ui"
)

// calendarFits is the height of the window from which on the calendar shows its days at full height.
const calendarFits = 660

// showMonth has the calendar show the month of day.
func (a *App) showMonth(day string) {
	if t, ok := dateutil.ParseKey(day); ok {
		a.calMonth = time.Date(t.Year(), t.Month(), 1, 12, 0, 0, 0, time.Local)
	}
}

// closeCalendar goes back from the calendar to the list it was opened from, whatever day has been chosen in it.
func (a *App) closeCalendar() {
	if a.activeOverlay == "calendar" {
		a.goDay(a.calFrom)
		a.activeOverlay = ""
	}
}

// calendarWidths shares a page out between the calendar and the day chosen in it. That goes without, 0, where
// the calendar would get too narrow.
func calendarWidths(page float32) (month, day float32) {
	const gap, most, least, dayLeast, dayMost = calendarGap, 580, 480, 300, 340
	room := page - 2*24
	if room < least+gap+dayLeast {
		return most, 0
	}
	day = min(dayMost, max(dayLeast, room-gap-most))
	return min(most, room-gap-day), day
}

const calendarGap = 16 // between the two

// dayWidth is how wide the day beside the calendar is, 0 if there is none.
func (a *App) dayWidth() float32 {
	_, day := calendarWidths(a.pageWidth)
	return day
}

// renderCalendarOverlay is the Calendar page: a month, with what was done and planned on each day, and beside
// it the day that is chosen, the one in view. A double click on a day opens its list, or a single one where
// the window is too narrow for the two. The arrows move among the days, and Enter opens one.
func (a *App) renderCalendarOverlay(c *ui.Context, p Palette) {
	now := a.now()
	if a.calMonth.IsZero() {
		a.calMonth = time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, time.Local)
	}
	y, m, _ := a.calMonth.Date()
	turn := func(by int) {
		a.calMonth = time.Date(y, m+time.Month(by), 1, 12, 0, 0, 0, time.Local)
	}
	offset := dateutil.Weekday(a.calMonth.Format("2006-01-02")) - 1 // weeks begin on Monday, as in the statistics
	days := time.Date(y, m+1, 0, 12, 0, 0, 0, time.Local).Day()
	weeks := (offset + days + 6) / 7
	minutes := a.monthFocus(y, m)

	// The rows get lower rather than out of the window.
	_, winH := c.Size()
	rowH, gap, pad := float32(52), float32(6), float32(24)
	if winH < calendarFits {
		rowH, gap, pad = 42, 4, 12
	}

	width, dayWidth := calendarWidths(a.pageWidth)
	month := func() {
		card := ui.Column(c.Key("cal-card")).Width(width).MaxWidthPercent(94).Radius(18).
			Background(p.Paper).Border(1, p.Line).Shadow(0, 10, 30, 0, p.CardShadow).
			Transition(calCardMotion).Clip()
		if card.Shortcut(0, ui.KeyPageUp) {
			turn(-1)
		}
		if card.Shortcut(0, ui.KeyPageDown) {
			turn(1)
		}
		card.Children(func() {
			ui.Row(c).FillWidth().Height(56).Padding(0, 22).AlignItems(ui.Center).
				Background(p.Surface).BorderWidth(0, 0, 1, 0).BorderColor(p.LineSoft).Gap(8).Children(func() {
				if a.turnBtn(c, IconLeft, "上个月", p).Clicked() {
					turn(-1)
				}
				ui.Spacer(c)
				ui.Textf(c, "%d年%d月", y, int(m)).Font(FontNum).FontSize(22).FontWeight(700).TextColor(p.Navy)
				if y != now.Year() || m != now.Month() {
					if back := outlineBtn(c, "回到本月", 11, p).Height(24).Padding(0, 9).Radius(999); back.Clicked() {
						a.calMonth = time.Date(now.Year(), now.Month(), 1, 12, 0, 0, 0, time.Local)
						a.turnedBack(back, "上个月")
					}
				}
				ui.Spacer(c)
				if a.turnBtn(c, IconRight, "下个月", p).Clicked() {
					turn(1)
				}
			})

			ui.Column(c).FillWidth().Padding(12, 22, 18, 22).Gap(gap).Children(func() {
				ui.Grid(c).Columns(7).Gap(gap).FillWidth().Children(func() {
					for _, name := range weekdayNames {
						ui.Box(c).Center().PaddingY(2).Children(func() {
							ui.Text(c, name).Font(FontMono).FontSize(12).FontWeight(600).TextColor(p.Ink3)
						})
					}
				})
				ui.Grid(c.Key("cal-days")).Columns(7).Gap(gap).FillWidth().Children(func() {
					for i := range weeks * 7 {
						day := i - offset + 1
						if day < 1 || day > days {
							ui.Box(c).Height(rowH)
							continue
						}
						a.renderCalendarDay(c, fmt.Sprintf("%04d-%02d-%02d", y, int(m), day), day, minutes, rowH, dayWidth > 0, p)
					}
				})
			})
		})
	}

	ui.Column(c).Fill().Center().Padding(pad).Gap(pad * 2 / 3).Background(p.Surface).Children(func() {
		legend := "数字是专注分钟；圆点是有任务，绿点是都完成了"
		if dayWidth > 0 {
			legend += "。任务可以拖到别的日子"
			ui.Row(c.Key("cal-row")).Gap(calendarGap).AlignItems(ui.Stretch).Children(func() {
				month()
				a.renderChosenDay(c, dayWidth, p)
			})
		} else {
			month()
		}
		ui.Row(c.Key("cal-legend")).Gap(14).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, "返回任务").Height(34).Padding(0, 22).Radius(10).Clicked() {
				a.closeCalendar()
			}
			ui.Text(c, legend).FontSize(12).TextColor(p.Ink3)
		})
	})
}

// monthFocus returns the minutes of focus on each day of a month that has some.
func (a *App) monthFocus(y int, m time.Month) map[string]int {
	month := fmt.Sprintf("%04d-%02d-", y, int(m))
	return a.focusByDay(month+"01", month+"31")
}

// renderCalendarDay is a day of the calendar. beside tells that the one chosen shows next to it.
func (a *App) renderCalendarDay(c *ui.Context, key string, day int, minutes map[string]int, height float32, beside bool, p Palette) {
	isToday, inView := key == a.Todo.TodayKey(), key == a.Todo.ViewDay()
	tasks, open := a.Todo.TasksForDay(key), 0
	for _, t := range tasks {
		if !t.Done {
			open++
		}
	}
	name := dateutil.DayLabel(key, a.now().Year())
	if n := minutes[key]; n > 0 {
		name += fmt.Sprintf("，专注 %d 分钟", n)
	}
	if len(tasks) > 0 {
		name += fmt.Sprintf("，%d 项任务，%d 项未完成", len(tasks), open)
	}

	// Tab stops at one of the days, for the arrows to go on from.
	stop := inView || day == 1 && key[:7] != a.Todo.ViewDay()[:7]
	cell := ui.ButtonBase(c.Key("cal-" + key)).Height(height).Radius(12).Center().Transition(colorFadeFast).Label(name).TabStop(stop)
	over := false
	if key >= a.Todo.TodayKey() {
		if id, ok := ui.Drop[string](cell); ok {
			a.planFor(c, id, key)
		}
		_, over = ui.DragOver[string](cell)
	}
	ink, mark := p.Ink2, p.BlueDeep
	switch {
	case over:
		cell.Background(p.AccentSoft).Border(2, p.Blue)
		ink = p.BlueDeep
	case isToday:
		cell.Background(p.BtnB).Shadow(0, 4, 12, 0, p.BtnGlow)
		ink, mark = ui.Hex("#FFFFFF"), ui.Hex("#FFFFFF")
	case inView:
		cell.Background(p.AccentSoft).Border(2, p.BlueDeep)
		ink = p.BlueDeep
	case cell.Hovered():
		cell.Background(p.AccentSoft).Border(1, p.AccentVeil)
	}
	cell.Children(func() {
		ui.Column(c).Center().Gap(2).Children(func() {
			ui.Text(c, fmt.Sprint(day)).Font(FontNum).FontSize(16).FontWeight(600).TextColor(ink)
			switch {
			case minutes[key] > 0:
				ui.Textf(c, "%d分", minutes[key]).FontSize(11).FontWeight(600).FontFeatures("tnum").TextColor(mark).SingleLine()
			case len(tasks) > 0:
				if open == 0 && !isToday {
					mark = p.Success
				}
				ui.Box(c).Size(5, 5).Radius(999).Background(mark)
			default:
				ui.Box(c).Size(5, 5)
			}
		})
	})

	if open, choose := cell.DoubleClicked(), cell.Clicked(); open || choose {
		if !beside || inView && cell.FocusVisible() {
			open = true
		}
		a.goDay(key)
		if open {
			a.activeOverlay = ""
		}
	}
	// The arrows go to the days around it, into the next month if need be.
	if a.calFocus == key {
		a.calFocus = ""
		cell.Focus()
	}
	for _, step := range []struct {
		key ui.Key
		by  int
	}{{ui.KeyLeft, -1}, {ui.KeyRight, 1}, {ui.KeyUp, -7}, {ui.KeyDown, 7}} {
		if cell.Shortcut(0, step.key) {
			a.calFocus = dateutil.ShiftDay(key, step.by)
			a.showMonth(a.calFocus)
			if beside {
				a.goDay(a.calFocus)
			}
		}
	}
}
