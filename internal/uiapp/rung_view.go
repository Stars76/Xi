package uiapp

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// An alarm that has rung is a strip along the top of the main window until the user has answered it: a
// notification is gone before somebody who was away has seen it.

// rungAlarm is an alarm that nobody has answered yet.
type rungAlarm struct {
	task  string    // its ID, or "" while its day does not have it yet, as the computer has just woken up
	daily string    // the repeating task it is one of, or ""
	alarm string    // the time the task had then
	at    time.Time // when it was due
	rang  time.Time
}

// alarmDue tells the user of alarms, on any goroutine: with a sound, a notification and the strip, or with a
// message in the floating window if that is all there is to see of the app.
func (a *App) alarmDue(title, body string, due []timer.DueAlarm) {
	a.mu.Lock()
	for _, d := range due {
		r := rungAlarm{d.Task.ID, d.Task.DailyID, d.Task.Alarm, d.At, a.now()}
		if r.task == r.daily {
			r.task = ""
		}
		// It takes the place of the one before.
		a.rung = slices.DeleteFunc(a.rung, func(o rungAlarm) bool { return o.task == d.Task.ID || r.daily != "" && o.daily == r.daily })
		a.rung = append(a.rung, r)
	}
	a.mu.Unlock()
	if a.Timer.Prefs().Sound {
		a.Sound.Play("warn")
	}
	a.SendNotification(title, body, a.openRung)
	if showing(a.TimerWin) && !showing(a.MainWin) {
		a.SetPendingAction(title, "去看看", a.openRung)
	}
	a.InvalidateAll()
}

// openRung opens the main window on the task that rang last.
func (a *App) openRung() {
	a.showRung()
	a.OpenMainWindow()
}

// showRung has the main window show that task in its list.
func (a *App) showRung() {
	a.navigate("")
	if _, day, task, _ := a.lastRung(); task.ID != "" {
		a.showTask(day, task)
	}
}

// lastRung returns the alarm that rang last, with its task and the day that is on now, and how many more there
// are. It drops those that are settled: their task is done, gone or put off, or is to remind at another time.
func (a *App) lastRung() (r rungAlarm, day string, task store.Task, more int) {
	a.mu.Lock()
	defer a.mu.Unlock()
	var left []rungAlarm
	for _, o := range a.rung {
		if o.task == "" {
			for _, t := range a.Todo.TasksForDay(dateutil.TodayKey(o.at)) {
				if t.DailyID == o.daily {
					o.task = t.ID
				}
			}
		}
		on, t, ok := a.Todo.Find(o.task)
		switch {
		case ok && on <= a.Todo.TodayKey() && !t.Done && t.Alarm == o.alarm:
			if task.ID != "" {
				more++
			}
			r, day, task = o, on, t
		case o.task != "" || a.now().Sub(o.rang) >= time.Minute: // until then its day may be about to begin
			continue
		}
		left = append(left, o)
	}
	a.rung = left
	return r, day, task, more
}

// answered takes an alarm off the strip.
func (a *App) answered(r rungAlarm) {
	a.mu.Lock()
	a.rung = slices.DeleteFunc(a.rung, func(o rungAlarm) bool { return o == r })
	a.mu.Unlock()
}

// unanswered puts it back there.
func (a *App) unanswered(r rungAlarm) {
	a.mu.Lock()
	a.rung = append(a.rung, r)
	a.mu.Unlock()
}

// renderRung is the strip.
func (a *App) renderRung(c *ui.Context, p Palette) {
	r, day, task, more := a.lastRung()
	if task.ID == "" {
		return
	}
	today, now := a.Todo.TodayKey(), a.now()
	when := r.at.Format("15:04")
	if on := dateutil.TodayKey(r.at); on != today {
		when = dayName(on, now) + " " + when
	}
	ui.Row(c.Key("rung-"+task.ID)).FillWidth().MinHeight(46).Shrink(0).Padding(7, 12, 7, 18).Gap(8).AlignItems(ui.Center).
		Background(p.AccentSoft).BorderWidth(0, 0, 1, 0).BorderColor(p.AccentVeil).Role(ui.RoleAlert).
		Label(when + " 的提醒：" + task.Title).Children(func() {
		ui.Icon(c, IconAlarm).Size(15, 15).TextColor(p.BlueDeep)
		ui.Text(c, when).Font(FontMono).FontSize(13).FontWeight(700).TextColor(p.BlueDeep).SingleLine().Shrink(0)
		open := ui.ButtonBase(c.Key("rung-open")).Grow(1).MinWidth(0).Height(30).Padding(0, 6).Radius(7).Gap(8).
			AlignItems(ui.Center).Justify(ui.Start).Label("在列表里看 " + task.Title)
		ink := p.Navy
		if open.Hovered() {
			ink = p.BlueDeep
		}
		open.Children(func() {
			ui.Text(c, task.Title).FontSize(14).FontWeight(600).TextColor(ink).MinWidth(0).Shrink(1).SingleLine()
			if more > 0 {
				ui.Text(c, fmt.Sprintf("还有 %d 个", more)).FontSize(12).TextColor(p.Ink3).SingleLine().Shrink(0)
			}
		})
		if open.Clicked() {
			a.showTask(day, task)
		}

		if s := a.Timer.Snapshot().Timer; day == today && (s.Idle || s.Task == nil || s.Task.ID != task.ID) {
			if outlineBtn(c.Key("rung-focus"), "开始专注", 13, p).Height(30).Shrink(0).Clicked() {
				a.focusOn(c, task.ID, day, func() {
					a.answered(r)
					a.showClock()
				})
			}
		}
		later := outlineBtn(c.Key("rung-later"), "稍后提醒", 13, p).Height(30).Shrink(0)
		later.PopoverMenuButton(func(m *ui.Menu) {
			for _, s := range []struct {
				name string
				in   time.Duration
			}{{"10 分钟后", 10 * time.Minute}, {"30 分钟后", 30 * time.Minute}, {"1 小时后", time.Hour}} {
				if at := now.Add(s.in); m.Item(s.name + "，" + at.Format("15:04")).Chosen() {
					a.snooze(c, r, day, task, at)
				}
			}
			m.Separator()
			if m.Item("推到明天").Chosen() {
				a.putOff(c, r, day, task)
			}
		}, ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd})
		if outlineBtn(c.Key("rung-done"), "完成", 13, p).Height(30).Shrink(0).Label("完成 " + task.Title).Clicked() {
			a.finishTask(c, day, task)
		}
		if iconBtn(c.Key("rung-close"), IconClose, "知道了", "知道了", p).Size(28, 28).Shrink(0).Clicked() {
			a.answered(r)
		}
	})
}

// snooze has a task that has just reminded do so once more.
func (a *App) snooze(c *ui.Context, r rungAlarm, day string, task store.Task, at time.Time) {
	undo, ok := a.Todo.SnoozeTask(day, task.ID, at)
	if !ok {
		return
	}
	a.answered(r)
	a.undoable(c, at.Format("15:04")+" 再提醒「"+shorten(task.Title)+"」", func() {
		undo()
		a.unanswered(r)
	})
}

// putOff moves a task that has just reminded to tomorrow.
func (a *App) putOff(c *ui.Context, r rungAlarm, day string, task store.Task) {
	tomorrow := dateutil.ShiftDay(a.Todo.TodayKey(), 1)
	undo, ok := a.moveTask(day, task.ID, tomorrow)
	if !ok {
		return
	}
	a.answered(r)
	a.markStatsDirty()
	a.undoable(c, a.movedTo(tomorrow), func() {
		undo()
		a.unanswered(r)
		a.markStatsDirty()
	})
}

// finishTask ticks a task off from outside its list, and says so.
func (a *App) finishTask(c *ui.Context, day string, task store.Task) {
	if !a.Todo.ToggleTaskInDay(day, task.ID) {
		return
	}
	a.stageSea.PulseTaskWave(a.now())
	a.markStatsDirty()
	a.undoable(c, "已完成「"+shorten(task.Title)+"」", func() {
		if slices.ContainsFunc(a.Todo.TasksForDay(day), func(t store.Task) bool { return t.ID == task.ID && t.Done }) {
			a.Todo.ToggleTaskInDay(day, task.ID)
		}
		a.markStatsDirty()
	})
}

// snoozed is the time a task reminds once more, if that is still to come, or "".
func (a *App) snoozed(task store.Task) string {
	now := a.now()
	if task.Done || task.Snooze <= now.Format(dateutil.MinuteLayout) {
		return ""
	}
	day, clock, _ := strings.Cut(task.Snooze, " ")
	if day != dateutil.TodayKey(now) {
		clock = "明天 " + clock
	}
	return clock
}
