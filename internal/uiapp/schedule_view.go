package uiapp

import (
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// When a task is on the list: moving it to another day, and the days a repeating one comes on.

var (
	workdays     = []int{1, 2, 3, 4, 5}
	weekend      = []int{6, 7}
	weekdayNames = []string{"一", "二", "三", "四", "五", "六", "日"}
)

// repeatLabel names the days a repeating task comes on, as in "工作日" or "每周一、三、五".
func repeatLabel(weekdays []int) string {
	switch {
	case len(weekdays) == 0:
		return "每天"
	case slices.Equal(weekdays, workdays):
		return "工作日"
	case slices.Equal(weekdays, weekend):
		return "周末"
	}
	names := make([]string, len(weekdays))
	for i, d := range weekdays {
		names[i] = weekdayNames[d-1]
	}
	return "每周" + strings.Join(names, "、")
}

// repeatBadge is repeatLabel for the narrow badge of a task.
func repeatBadge(weekdays []int) string {
	if n := len(weekdays); n == 0 {
		return "每日"
	} else if s := repeatLabel(weekdays); n < 3 || !strings.HasPrefix(s, "每周") {
		return s
	}
	return "每周"
}

// repeatPick is the choice of days in Settings.
type repeatPick struct {
	mode int     // 0 every day, 1 work days, 2 those in days
	days [7]bool // from Monday
}

func pickOf(weekdays []int) repeatPick {
	r := repeatPick{mode: 2}
	switch {
	case len(weekdays) == 0:
		r.mode = 0
	case slices.Equal(weekdays, workdays):
		r.mode = 1
	}
	for _, d := range weekdays {
		r.days[d-1] = true
	}
	return r
}

func (r repeatPick) weekdays() []int {
	switch r.mode {
	case 0:
		return nil
	case 1:
		return workdays
	}
	var out []int
	for i, on := range r.days {
		if on {
			out = append(out, i+1)
		}
	}
	return out
}

// renderRepeatPicker lets the user choose r: every day, work days, or some days of the week, of which
// one stays chosen.
func (a *App) renderRepeatPicker(c *ui.Context, r *repeatPick, p Palette) {
	ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		if ui.Segmented(c, &r.mode, "每天", "工作日", "每周").Label("重复").Changed() && r.mode == 2 && len(r.weekdays()) == 0 {
			r.days[dateutil.Weekday(a.Todo.TodayKey())-1] = true
		}
		if r.mode != 2 {
			return
		}
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			for i, name := range weekdayNames {
				on := r.days[i]
				b := ui.ButtonBase(c.Key("wd-"+name)).Size(28, 28).Radius(999).Center().Transition(colorFadeFast).
					Background(p.Paper).Border(1, p.Line).Label("周" + name).Checked(on)
				col := p.Ink2
				if on {
					b.Background(p.AccentSoft).Border(1.5, p.Blue)
					col = p.BlueDeep
				} else if b.Hovered() {
					b.Border(1, p.Blue)
				}
				b.Children(func() {
					ui.Text(c, name).FontSize(12).FontWeight(600).TextColor(col).SingleLine()
				})
				if b.Clicked() && (!on || len(r.weekdays()) > 1) {
					r.days[i] = !on
				}
			}
		})
	})
}

// rescheduleTask moves a task of the day in view to another day.
func (a *App) rescheduleTask(c *ui.Context, id, day string) {
	from, today, next := a.Todo.ViewDay(), a.Todo.TodayKey(), a.neighbour(id)
	undo, ok := a.Todo.RescheduleTask(id, day)
	if !ok {
		a.moveDate, _ = dateutil.ParseKey(from)
		c.Toast("只能改到今天或以后的日子")
		return
	}
	a.moveTaskID = ""
	a.Timer.MoveTask(id, day)
	a.markStatsDirty()
	if a.moveByKey {
		a.goToTask(next)
	}
	msg := "已改到 " + dayName(day, a.now()) + " " + dateutil.WeekdayLabel(day)
	switch day {
	case today:
		msg = "已移到今天"
	case dateutil.ShiftDay(today, 1):
		msg = "已推到明天"
	}
	a.undoable(c, msg, func() {
		if undo() {
			a.Timer.MoveTask(id, from)
			a.markStatsDirty()
		}
	})
}

// dayName is a day as one says it: "今天", "明天", or its date.
func dayName(day string, now time.Time) string {
	today := dateutil.TodayKey(now)
	for i, name := range []string{"昨天", "今天", "明天", "后天"} {
		if day == dateutil.ShiftDay(today, i-1) {
			return name
		}
	}
	return dateutil.DayLabel(day, now.Year())
}

// openReschedule asks for a new day for the task, below its line.
func (a *App) openReschedule(id string) {
	a.moveTaskID, a.moveByKey = id, a.keyTaskID == id
	a.moveDate, _ = dateutil.ParseKey(a.Todo.ViewDay())
}

// renderReschedule is the question of openReschedule: the likely days, and a calendar for the others.
func (a *App) renderReschedule(c *ui.Context, anchor ui.Element, task store.Task, p Palette) {
	open := true
	ui.PopoverBase(c, anchor, &open, func(panel ui.Element) {
		panel.Padding(12).Margin(4, 0).Radius(12).Background(p.Paper).Border(1, p.Line).
			Shadow(0, 8, 24, 0, p.ElevatedShadow).Label("改期")
		panel.Children(func() {
			ui.Column(c).Gap(10).Children(func() {
				ui.Row(c).Gap(6).Children(func() {
					today := a.Todo.TodayKey()
					shown := []string{a.Todo.ViewDay()}
					for _, d := range []struct{ day, name string }{
						{today, "今天"},
						{dateutil.ShiftDay(today, 1), "明天"},
						{dateutil.ShiftDay(today, 2), "后天"},
						{dateutil.ShiftDay(today, 8-dateutil.Weekday(today)), "下周一"},
					} {
						if slices.Contains(shown, d.day) {
							continue
						}
						shown = append(shown, d.day)
						b := outlineBtn(c, d.name, 12, p).Height(28).Padding(0, 11)
						if b.Clicked() {
							a.rescheduleTask(c, task.ID, d.day)
						}
					}
				})
				cal := ui.Calendar(c, &a.moveDate).Browse().AutoFocus()
				if cal.Changed() {
					a.rescheduleTask(c, task.ID, dateutil.TodayKey(a.moveDate))
				}
			})
		})
	})
	if !open {
		a.moveTaskID = ""
	}
}

// renderRepeatBadge marks a task that comes back.
func (a *App) renderRepeatBadge(c *ui.Context, dailyID string, p Palette) {
	label, tip := "重复", "已不再重复" // its template has been deleted
	for _, dt := range a.Todo.DailyConfig().Tasks {
		if dt.ID == dailyID {
			label, tip = repeatBadge(dt.Weekdays), repeatLabel(dt.Weekdays)+"重复"
		}
	}
	badgeChip(c, label, p.AccentSoft, p.BlueDeep, ui.Transparent).Tooltip(tip)
}
