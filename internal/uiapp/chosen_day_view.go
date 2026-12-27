package uiapp

import (
	"fmt"
	"slices"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// The day chosen in the calendar, beside it: its tasks, with a field for another one, and below them those that
// have no day yet. Each of them can be dragged to a day.

// planFor moves a task that is beside the calendar to day.
func (a *App) planFor(c *ui.Context, id, day string) {
	from := a.Todo.ViewDay()
	if !slices.ContainsFunc(a.Todo.Tasks(), func(t store.Task) bool { return t.ID == id }) {
		from = dateutil.Someday
	}
	a.rescheduleTask(c, from, id, day)
}

func (a *App) renderChosenDay(c *ui.Context, width float32, p Palette) {
	l := &taskList{day: a.Todo.ViewDay(), today: a.Todo.TodayKey()}
	for _, t := range a.Todo.Tasks() {
		if t.Done {
			l.done = append(l.done, t)
		} else {
			l.open = append(l.open, t)
		}
	}
	later := a.Todo.TasksForDay(dateutil.Someday)

	// It is as high as the calendar, whatever is in it.
	ui.Box(c.Key("chosen-day")).Width(width).Shrink(0).Children(func() {
		ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).Radius(18).Background(p.Paper).Border(1, p.Line).
			Shadow(0, 10, 30, 0, p.CardShadow).Transition(calCardMotion).Clip().Children(func() {
			ui.Row(c).FillWidth().Height(56).Shrink(0).Padding(0, 14, 0, 18).Gap(8).AlignItems(ui.Center).
				Background(p.Surface).BorderWidth(0, 0, 1, 0).BorderColor(p.LineSoft).Children(func() {
				ui.Text(c, dateutil.DayLabel(l.day, a.now().Year())).Font(FontNum).FontSize(18).FontWeight(700).
					TextColor(p.Navy).SingleLine().Shrink(0)
				ui.Text(c, a.chosenDayName(l)).FontSize(13).TextColor(p.Ink3).SingleLine().Grow(1).MinWidth(0)
				if outlineBtn(c, "打开", 12, p).Height(28).Padding(0, 11).Label("打开这一天").
					Tooltip("在任务页里打开，双击日期也行").Clicked() {
					a.activeOverlay = ""
				}
			})
			if l.day >= l.today {
				a.renderChosenDayField(c, p)
			}
			ui.Scroll(c.Key("chosen-list")).Grow(1).MinHeight(0).Padding(6, 10, 12, 10).Children(func() {
				if words := a.chosenDayWords(l); words != "" {
					ui.Text(c, words).FontSize(12).TextColor(p.Ink3).Padding(4, 8, 6, 8).SingleLine()
				}
				for _, t := range slices.Concat(l.open, l.done) {
					a.renderChosenTask(c, t, l, p)
				}
				if len(later) == 0 {
					return
				}
				ui.Row(c.Key("later-head")).FillWidth().Padding(12, 8, 4, 8).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconLater).Size(13, 13).TextColor(p.Ink3)
					ui.Textf(c, "以后再说 %d", len(later)).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(p.Ink3).SingleLine()
					hairline(c, p.LineSoft).Grow(1)
				})
				for _, t := range later {
					a.renderLaterTask(c, t, l, p)
				}
			})
		})
	})
	// What was chosen in the menu may need the list itself.
	if t := a.editedTask(); t != nil {
		a.activeOverlay = ""
		a.doneGroupOpen = a.doneGroupOpen || t.Done
		a.markFound(t.ID)
	}
}

// chosenDayName is what the day is called beside its date.
func (a *App) chosenDayName(l *taskList) string {
	week := dateutil.WeekdayLabel(l.day)
	if name := dayName(l.day, a.now()); name != dateutil.DayLabel(l.day, a.now().Year()) {
		return week + " · " + name
	}
	return week
}

// chosenDayWords sums the day up.
func (a *App) chosenDayWords(l *taskList) string {
	words, total := "", len(l.open)+len(l.done)
	if minutes, _ := a.focusTime(l.day); minutes > 0 {
		words = fmt.Sprintf("专注 %d 分钟 · ", minutes)
	}
	switch {
	case total == 0 && l.day < l.today:
		return words + "没有任务"
	case total == 0:
		return words + "还没有安排"
	case l.day > l.today && len(l.done) == 0:
		return words + fmt.Sprintf("已安排 %d 项", total)
	}
	return words + fmt.Sprintf("完成 %d/%d 项", len(l.done), total)
}

// renderChosenDayField is the field for a new task, on the day chosen unless it says something else.
func (a *App) renderChosenDayField(c *ui.Context, p Palette) {
	when := a.whenLabel(a.readDraft())
	ui.Column(c.Key("chosen-field")).FillWidth().Shrink(0).Padding(12, 14, 0, 14).Gap(8).AlignItems(ui.Start).Children(func() {
		in := a.taskField(c).FillWidth().Height(36).FontSize(14).Padding(0, 12).Radius(9).Background(p.Surface2).
			Placeholder("给这一天加件事")
		if when != "" {
			a.whenChip(c, when, p)
		}
		if in.Submitted() && a.addTask(c, a.readDraft()) {
			a.newTaskDraft = ""
		}
	})
}

// renderChosenTask is a task of the day: a click opens it in the list.
func (a *App) renderChosenTask(c *ui.Context, task store.Task, l *taskList, p Palette) {
	row := a.chosenRow(c, task, l.day, p, func() {
		cb := a.circleCheck(c.Key("cb-"+task.ID), task.ID, task.Done, 20, "完成 "+task.Title, p)
		if a.focusTaskID == task.ID {
			a.focusTaskID = ""
			cb.Focus()
		}
		if cb.Clicked() {
			a.toggleTask(c, task, cb.FocusVisible())
		}
	})
	if row.FocusWithin() {
		a.keyTaskID = task.ID
		a.taskKeys(c, row, task, l)
	}
	row.PopoverMenu(func(m *ui.Menu) { a.taskMenu(c, m, task, l) })
}

// renderLaterTask is a task that has no day yet, with a button to give it this one.
func (a *App) renderLaterTask(c *ui.Context, task store.Task, l *taskList, p Palette) {
	a.chosenRow(c, task, dateutil.Someday, p, func() {
		add := iconBtn(c.Key("give-"+task.ID), IconAdd, "放到这一天 "+task.Title, "放到"+dayName(l.day, a.now()), p).Size(24, 24).Margin(0, -2)
		if add.Disabled(l.day < l.today).Clicked() {
			a.planFor(c, task.ID, l.day)
		}
	})
}

// chosenRow is the line of a task of day. lead is what comes before its title.
func (a *App) chosenRow(c *ui.Context, task store.Task, day string, p Palette, lead func()) ui.Element {
	row := ui.Row(c.Key("chosen-"+task.ID)).FillWidth().Height(36).Shrink(0).Padding(0, 8).Radius(9).Gap(6).
		AlignItems(ui.Center).Transition(colorFadeFast)
	if row.Hovered() {
		row.Background(p.AccentSoft)
	}
	row.Children(func() {
		lead()
		open := ui.ButtonBase(c.Key("open-"+task.ID)).Grow(1).MinWidth(0).FillHeight().Padding(0, 2, 0, 4).Gap(8).Radius(6).
			AlignItems(ui.Center).Justify(ui.Start).Label("打开 " + task.Title)
		if !task.Done {
			open.Drag(task.ID)
		}
		open.Children(func() {
			title := ui.Text(c, task.Title).FontSize(14).TextColor(p.Ink).Grow(1).MinWidth(0).SingleLine()
			if task.Done {
				title.TextColor(p.Ink3).Strikethrough()
			}
			if overflows(c, title, task.Title, 14, 1) {
				open.Tooltip(task.Title)
			}
			if task.Alarm != "" {
				ui.Text(c, task.Alarm).Font(FontMono).FontSize(11).FontWeight(600).TextColor(p.BlueDeep).SingleLine().Shrink(0)
			}
		})
		if open.Clicked() {
			a.showTask(day, task)
		}
	})
	return row
}
