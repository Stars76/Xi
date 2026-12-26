package uiapp

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// When a task is on the list: the day it is for, the time to remind of it, and the days it comes back on.

var (
	workdays     = []int{1, 2, 3, 4, 5}
	weekend      = []int{6, 7}
	weekdayNames = []string{"一", "二", "三", "四", "五", "六", "日"}
)

const lastDay = 31 // as the day of the month: the last one, however long the month is

// repeatLabel names the days a repeating task comes on, as in "工作日" or "每周一、三、五".
func repeatLabel(on dateutil.Repeat) string {
	days := on.Weekdays
	switch {
	case on.MonthDay == lastDay:
		return "每月最后一天"
	case on.MonthDay > 0:
		return fmt.Sprintf("每月%d日", on.MonthDay)
	case len(days) == 0:
		return "每天"
	case slices.Equal(days, workdays):
		return "工作日"
	case slices.Equal(days, weekend):
		return "周末"
	}
	names := make([]string, len(days))
	for i, d := range days {
		names[i] = weekdayNames[d-1]
	}
	return "每周" + strings.Join(names, "、")
}

// repeatBadge is repeatLabel for the narrow badge of a task.
func repeatBadge(on dateutil.Repeat) string {
	s := repeatLabel(on)
	switch {
	case on.MonthDay == lastDay:
		return "每月底"
	case len(on.Weekdays) > 2 && strings.HasPrefix(s, "每周"):
		return "每周"
	}
	return s
}

// The ways to come back, in the order they are offered, to a task of the list with never first.
const (
	never = iota - 1
	everyDay
	everyWorkday
	everyWeek
	everyMonth
)

// repeatPick is the choice of the days something comes back on.
type repeatPick struct {
	mode    int
	days    [7]bool // of the week, from Monday
	date    int     // of the month
	follows bool    // those two go by the day the task is for, as nobody has chosen any
}

// pickOf begins with the days of on, or never for nil, for something of day.
func pickOf(on *dateutil.Repeat, day string) repeatPick {
	r := repeatPick{mode: never}
	r.follow(day)
	switch {
	case on == nil:
	case on.MonthDay > 0:
		r.mode, r.date, r.follows = everyMonth, on.MonthDay, false
	case len(on.Weekdays) == 0:
		r.mode = everyDay
	default:
		r.mode, r.days, r.follows = everyWeek, [7]bool{}, false
		if slices.Equal(on.Weekdays, workdays) {
			r.mode = everyWorkday
		}
		for _, d := range on.Weekdays {
			r.days[d-1] = true
		}
	}
	return r
}

func (r *repeatPick) follow(day string) {
	t, _ := dateutil.ParseKey(day)
	r.follows, r.date, r.days = true, t.Day(), [7]bool{}
	r.days[dateutil.Weekday(day)-1] = true
}

func (r repeatPick) weekdays() (days []int) {
	for i, on := range r.days {
		if on {
			days = append(days, i+1)
		}
	}
	return days
}

// repeat returns the choice for something of day, nil for never.
func (r repeatPick) repeat(day string) *dateutil.Repeat {
	if r.follows {
		r.follow(day)
	}
	switch r.mode {
	case never:
		return nil
	case everyWorkday:
		return &dateutil.Repeat{Weekdays: workdays}
	case everyWeek:
		return &dateutil.Repeat{Weekdays: r.weekdays()}
	case everyMonth:
		return &dateutil.Repeat{MonthDay: r.date}
	}
	return &dateutil.Repeat{}
}

// renderRepeatPicker lets the user choose r: every day, work days, some days of the week, of which one
// stays chosen, or a day of the month. canStop offers never, too.
func (a *App) renderRepeatPicker(c *ui.Context, r *repeatPick, canStop bool, p Palette) {
	ways, first := []string{"不重复", "每天", "工作日", "每周", "每月"}, never
	if !canStop {
		ways, first = ways[1:], everyDay
	}
	ui.Row(c).FillWidth().Gap(10).Wrap().AlignItems(ui.Center).Children(func() {
		i := r.mode - first
		if ui.Segmented(c, &i, ways...).Label("重复").Changed() {
			r.mode = i + first
		}
		switch r.mode {
		case everyWeek:
			ui.Row(c.Key("week")).Gap(5).AlignItems(ui.Center).Children(func() {
				for i, name := range weekdayNames {
					on := r.days[i]
					b := ui.ButtonBase(c.Key("wd-"+name)).Size(28, 28).Radius(999).Center().Transition(colorFadeFast).
						Background(p.Paper).Border(1, p.Line).Label("每周" + name).Checked(on)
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
						r.days[i], r.follows = !on, false
					}
				}
			})
		case everyMonth:
			names := make([]string, lastDay)
			for i := range names {
				names[i] = fmt.Sprintf("%d 日", i+1)
			}
			names[lastDay-1] = "最后一天"
			name := names[r.date-1]
			if ui.Select(c.Key("month"), &name, names).Width(104).Label("每月几号").Changed() {
				r.date, r.follows = slices.Index(names, name)+1, false
			}
		}
	})
}

// dayName is a day as one says it: "今天", "明天", or its date.
func dayName(day string, now time.Time) string {
	if day == dateutil.Someday {
		return "以后再说"
	}
	today := dateutil.TodayKey(now)
	for i, name := range []string{"昨天", "今天", "明天", "后天"} {
		if day == dateutil.ShiftDay(today, i-1) {
			return name
		}
	}
	return dateutil.DayLabel(day, now.Year())
}

// fullDayName is dayName with the day of the week, which comes after week, as in " 周".
func fullDayName(day string, now time.Time, week string) string {
	name := dayName(day, now)
	if day == dateutil.Someday {
		return name
	}
	return name + week + weekdayNames[dateutil.Weekday(day)-1]
}

// moveTask moves a task from one day to another, with what the timer knows of it.
func (a *App) moveTask(from, id, day string) (undo func(), ok bool) {
	a.settleTask(id)
	back, ok := a.Todo.RescheduleTask(from, id, day)
	if !ok {
		return nil, false
	}
	a.Timer.MoveTask(id, day)
	return func() {
		if back() {
			a.Timer.MoveTask(id, from)
		}
	}, true
}

func (a *App) movedTo(day string) string {
	switch dayName(day, a.now()) {
	case "今天":
		return "已移到今天"
	case "明天":
		return "已推到明天"
	case "以后再说":
		return "已放到“以后再说”"
	}
	return "已改到 " + fullDayName(day, a.now(), " 星期")
}

// rescheduleTask moves a task from one day to another.
func (a *App) rescheduleTask(c *ui.Context, from, id, day string) {
	next, byKey := a.neighbour(id), a.keyTaskID == id
	undo, ok := a.moveTask(from, id, day)
	if !ok {
		return
	}
	a.markStatsDirty()
	if byKey {
		a.goToTask(next)
	}
	a.undoable(c, a.movedTo(day), func() {
		undo()
		a.markStatsDirty()
	})
}

// planAsk is the popover that asks when a task is to be done. What is said in it counts once it closes, or
// a day is chosen.
type planAsk struct {
	task   string    // its ID, or "" while there is no popover
	byKey  bool      // opened with the keyboard
	date   time.Time // chosen in the calendar
	alarm  string    // as typed
	repeat repeatPick
}

// repeatOf returns the days a task comes back on, or nil if it does not.
func (a *App) repeatOf(task store.Task) *dateutil.Repeat {
	if task.DailyID != "" {
		for _, dt := range a.Todo.DailyConfig().Tasks {
			if dt.ID == task.DailyID {
				return &dt.Repeat
			}
		}
	}
	return nil
}

func (a *App) openPlan(task store.Task) {
	a.settleEdits()
	day := a.Todo.ViewDay()
	if day == dateutil.Someday {
		day = a.Todo.TodayKey() // to begin with
	}
	a.mistake = mistake{}
	a.plan = planAsk{task: task.ID, byKey: a.keyTaskID == task.ID, alarm: task.Alarm, repeat: pickOf(a.repeatOf(task), day)}
	a.plan.date, _ = dateutil.ParseKey(day)
}

// settlePlan does what the popover has been told, and moves the task to day unless that is "". One without a
// day gets one along with a time or with the days it comes back on. The popover stays open for what can't
// be done.
func (a *App) settlePlan(c *ui.Context, task store.Task, day string) {
	ask, from, now := a.plan, a.Todo.ViewDay(), a.now()
	alarm := ""
	if strings.TrimSpace(ask.alarm) != "" {
		var ok bool
		on := cmp.Or(day, from)
		switch {
		case ask.repeat.repeat(on) != nil:
			on = ""
		case on == dateutil.Someday:
			on = a.Todo.TodayKey()
		}
		if alarm, ok = dateutil.ReadTime(ask.alarm, on, now); !ok {
			a.mistake = mistake{ask.alarm, "没认出来，试试 8:30 或“下午3点”"}
			return
		}
	}
	if day == "" {
		day = from
		if on := ask.repeat.repeat(a.Todo.TodayKey()); from == dateutil.Someday && on != nil {
			day = on.Next(a.Todo.TodayKey())
		} else if from == dateutil.Someday && alarm != "" {
			day = nextAt(alarm, now)
		}
	}
	if day != from && day < a.Todo.TodayKey() {
		a.plan.date, _ = dateutil.ParseKey(from)
		c.Toast("只能改到今天或以后的日子")
		return
	}
	a.plan = planAsk{}

	var undos []func()
	var said []string
	did := func(what string) func(undo func(), ok bool) {
		return func(undo func(), ok bool) {
			if ok {
				undos, said = append(undos, undo), append(said, what)
			}
		}
	}
	next := a.neighbour(task.ID)
	was, on := a.repeatOf(task), ask.repeat.repeat(day)
	if day != from { // first, as the rest goes by the new day
		did(a.movedTo(day))(a.moveTask(from, task.ID, day))
	}
	if day != dateutil.Someday { // where there is neither
		switch {
		case on != nil && (was == nil || !was.Same(*on)):
			did(repeatLabel(*on) + "重复")(a.Todo.RepeatTask(day, task.ID, on))
		case on == nil && was != nil:
			did("以后不再重复")(a.Todo.RepeatTask(day, task.ID, nil))
		}
		if alarm != task.Alarm {
			what := "不再提醒"
			if task.Alarm, task.Snooze = alarm, ""; alarm != "" && day == from {
				what = a.alarmPromise(task)
			} else if alarm != "" {
				what = alarm + " 提醒"
			}
			did(what)(a.Todo.SetTaskAlarm(day, task.ID, alarm))
		}
	}
	if ask.byKey && day != from {
		a.goToTask(next)
	} else if ask.byKey {
		a.focusTaskID = task.ID
	}
	if len(undos) == 0 {
		return
	}
	a.markStatsDirty()
	a.undoable(c, strings.Join(said, "，"), func() {
		for _, undo := range slices.Backward(undos) {
			undo()
		}
		a.markStatsDirty()
	})
}

// renderPlan is the popover of openPlan, below anchor: on the left a calendar, on the right the likely
// days, the time and the days to come back. One that is done moves no more, and in a day gone by there is
// nothing but the day to change.
func (a *App) renderPlan(c *ui.Context, anchor ui.Element, task store.Task, l *taskList, p Palette) {
	open, escaped := true, false
	label := func(text string) { ui.Text(c, text).FontSize(12).FontWeight(600).TextColor(p.Ink3).SingleLine() }
	ui.PopoverBase(c, anchor, &open, func(panel ui.Element) {
		escaped = panel.OverlayShortcut(0, ui.KeyEscape)
		panel.Row().AlignItems(ui.Stretch).Padding(14).Margin(4, 0).Gap(18).Radius(12).Background(p.Paper).Border(1, p.Line).
			Shadow(0, 8, 24, 0, p.ElevatedShadow).Label("日期、闹钟与重复")
		if !task.Done {
			ui.Column(c.Key("plan-days")).Children(func() {
				if ui.Calendar(c, &a.plan.date).Browse().AutoFocus().Changed() {
					a.settlePlan(c, task, dateutil.TodayKey(a.plan.date))
				}
			})
		}
		ui.Column(c.Key("plan-rest")).Width(306).Gap(7).Children(func() {
			if !task.Done {
				label("哪一天")
				ui.Row(c).Gap(6).Margin(0, 0, 7, 0).Children(func() {
					shown := []string{l.day}
					for _, d := range []struct{ day, name string }{
						{l.today, "今天"},
						{dateutil.ShiftDay(l.today, 1), "明天"},
						{dateutil.ShiftDay(l.today, 2), "后天"},
						{dateutil.ShiftDay(l.today, 8-dateutil.Weekday(l.today)), "下周一"},
						{dateutil.Someday, "以后再说"},
					} {
						if slices.Contains(shown, d.day) {
							continue
						}
						shown = append(shown, d.day)
						if outlineBtn(c, d.name, 12, p).Height(28).Padding(0, 11).Clicked() {
							a.settlePlan(c, task, d.day)
						}
					}
				})
			}
			if l.day < l.today {
				return
			}
			label("闹钟")
			in := ui.TextInput(c.Key("plan-alarm"), &a.plan.alarm).FillWidth().Height(34).FontSize(14).
				Placeholder("不提醒。可以写 16:30 或 下午3点").Label("闹钟时间")
			if task.Done {
				in.AutoFocus()
			}
			a.renderMistake(c, a.plan.alarm, p)
			ui.Box(c).Height(0)
			label("重复")
			a.renderRepeatPicker(c.Key("plan-repeat"), &a.plan.repeat, true, p)
			ui.Spacer(c)
			ui.Row(c).FillWidth().Justify(ui.End).Margin(6, 0, 0, 0).Children(func() {
				if outlineBtn(c, "完成", 13, p).Height(30).Clicked() || in.Submitted() {
					a.settlePlan(c, task, "")
				}
			})
		})
	})
	switch {
	case escaped:
		a.closePlan()
	case !open && a.plan.task == task.ID:
		if a.settlePlan(c, task, ""); a.plan.task != "" { // a time that says nothing is no reason to stay
			c.Toast("没认出“" + shorten(strings.TrimSpace(a.plan.alarm)) + "”是几点，闹钟没有改")
			a.plan.alarm = task.Alarm
			a.settlePlan(c, task, "")
		}
	}
}

// closePlan puts the popover away with what was said in it.
func (a *App) closePlan() {
	if a.plan.byKey {
		a.focusTaskID = a.plan.task
	}
	a.plan = planAsk{}
}

// renderRepeatBadge marks a task that comes back.
func (a *App) renderRepeatBadge(c *ui.Context, task store.Task, canPlan bool, p Palette) {
	label, tip := "重复", "已不再重复" // its template has been deleted
	if on := a.repeatOf(task); on != nil {
		label, tip = repeatBadge(*on), repeatLabel(*on)+"重复"
	}
	b := ui.ButtonBase(c.Key("repeat")).Height(20).Padding(0, 8).Radius(999).Background(p.AccentSoft).Label(label).Tooltip(tip)
	b.Children(func() {
		ui.Text(c, label).FontSize(11).FontWeight(700).FontFeatures("tnum").TextColor(p.BlueDeep).SingleLine()
	})
	if canPlan && b.Clicked() {
		a.openPlan(task)
	}
}
