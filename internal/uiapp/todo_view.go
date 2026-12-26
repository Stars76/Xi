package uiapp

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/notes"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

var (
	taskRowMotion = ui.ElementTransition{
		Duration:     170 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 130 * time.Millisecond,
		Colors:       true,
		Enter:        &ui.Motion{Y: 6, Opacity: 0},
		Exit:         &ui.Motion{Collapse: true, Opacity: 0},
	}
	calCardMotion = ui.ElementTransition{
		Duration: 160 * time.Millisecond,
		Ease:     ui.EaseOut,
		Enter:    &ui.Motion{Scale: 0.96, Opacity: 0},
	}
)

// goDay turns the list to another day.
func (a *App) goDay(day string) {
	a.leaveList()
	if day == a.Todo.TodayKey() {
		a.Todo.GoToday()
	} else {
		a.Todo.SetViewDay(day)
	}
}

// leaveList puts away what is open in the list, as the user turns to something else.
func (a *App) leaveList() {
	a.settleEdits()
	a.plan, a.moreTaskID, a.bindPickOpen = planAsk{}, "", false
}

// readDraft reads what is in the field for a new task.
func (a *App) readDraft() dateutil.Phrase {
	if a.newTaskDraft == "" {
		a.plainDraft = false
	}
	if a.plainDraft {
		return dateutil.Phrase{Title: strings.TrimSpace(a.newTaskDraft)}
	}
	return dateutil.ReadPhrase(a.newTaskDraft, a.now())
}

// whenLabel says in short when a task is to be done, by what was typed.
func (a *App) whenLabel(ph dateutil.Phrase) string {
	var parts []string
	if ph.Day != "" {
		parts = append(parts, dayName(ph.Day, a.now())+" 周"+weekdayNames[dateutil.Weekday(ph.Day)-1])
	}
	if ph.Repeat != nil {
		parts = append(parts, repeatLabel(*ph.Repeat)+"重复")
	}
	if ph.Alarm != "" {
		parts = append(parts, ph.Alarm+" 提醒")
	}
	return strings.Join(parts, " · ")
}

// addTask adds a task to the day it names, or the one in view, and says so where that is not to be seen.
func (a *App) addTask(c *ui.Context, ph dateutil.Phrase) bool {
	if ph.Title == "" {
		return false
	}
	if ph.Repeat != nil {
		return a.addRepeating(c, ph)
	}
	day := cmp.Or(ph.Day, a.Todo.ViewDay())
	added := a.Todo.AddTaskOn(day, ph.Title, ph.Alarm)
	if added == nil {
		return false
	}
	task := *added
	a.markStatsDirty()
	switch {
	case day != a.Todo.ViewDay():
		msg := "已加到" + dayName(day, a.now()) + "（" + dateutil.WeekdayLabel(day) + "）"
		if ph.Alarm != "" {
			msg += "，" + ph.Alarm + " 提醒"
		}
		a.pointTo(c, msg, func() { a.showTask(day, task) })
		return true
	case ph.Alarm != "":
		c.Toast(a.alarmPromise(task))
	}
	if a.todoScroll.Y > 0 {
		a.markFound(task.ID) // new tasks go to the top, which is out of sight
	}
	return true
}

// addRepeating adds a task that comes back, on top of today's list if it comes today.
func (a *App) addRepeating(c *ui.Context, ph dateutil.Phrase) bool {
	dt := a.Todo.AddDaily(ph.Title, *ph.Repeat)
	if dt == nil {
		return false
	}
	if ph.Alarm != "" {
		a.Todo.SetDailyAlarm(dt.ID, ph.Alarm)
	}
	a.markStatsDirty()
	today := a.Todo.TodayKey()
	if a.Todo.IsToday() {
		i := slices.IndexFunc(a.Todo.Tasks(), func(t store.Task) bool { return t.DailyID == dt.ID })
		if i >= 0 {
			task := a.Todo.Tasks()[i]
			a.Todo.MoveTaskIndex(i, 0)
			if ph.Alarm != "" {
				c.Toast(a.alarmPromise(task))
			}
			if a.todoScroll.Y > 0 {
				a.markFound(task.ID)
			}
			return true
		}
	}
	first := ph.Repeat.Next(today)
	from := dayName(first, a.now())
	if first > dateutil.ShiftDay(today, 2) {
		from += " " + dateutil.WeekdayLabel(first)
	}
	a.pointTo(c, repeatLabel(*ph.Repeat)+"重复，从"+from+"开始", func() {
		a.navigate("settings")
		a.focusDaily = dt.ID
	})
	return true
}

// circleCheck renders the 24px (or 20px for subtasks) circular check button with optional completion ripple.
func (a *App) circleCheck(c *ui.Context, taskID string, checked bool, size float32, label string, p Palette) ui.Element {
	btn := ui.ButtonBase(c).Size(size, size).Radius(999).Center().
		Transition(colorFadeFast).Label(label).Checked(checked)
	hov := btn.Hovered()
	if checked {
		btn.Background(p.BtnB).Border(1.5, p.BtnB)
	} else {
		bd := p.CheckBorder
		if hov {
			bd = p.Blue
		}
		btn.Background(p.Paper).Border(1.5, bd)
	}
	if taskID != "" && a.checkRippleID == taskID {
		rippleStart := a.checkRippleAt
		if time.Since(rippleStart) < 420*time.Millisecond {
			btn.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				elapsed := time.Since(rippleStart)
				if elapsed < 0 || elapsed >= 380*time.Millisecond {
					return
				}
				t := float32(elapsed.Seconds() / 0.38)
				ease := 1 - (1-t)*(1-t)*(1-t)
				cx := r.X + r.W/2
				cy := r.Y + r.H/2
				rad := (size / 2) + ease*(size*0.58)
				alpha := (1 - ease) * 0.55
				var ring ui.Path
				ring.Circle(cx, cy, rad)
				pt.StrokePath(&ring, 2.0*(1-0.4*ease), p.Blue.Alpha(alpha))
				pt.AnimationFrameRate(60)
			})
		} else {
			a.checkRippleID = ""
		}
	}
	btn.Children(func() {
		if checked {
			icSz := size * 0.54
			ui.Icon(c, IconCheck).Size(icSz, icSz).TextColor(ui.Hex("#FFFFFF"))
		}
	})
	return btn
}

func (a *App) renderTodoWorkspace(c *ui.Context, snap timer.Snapshot, p Palette) {
	l := &taskList{day: a.Todo.ViewDay(), today: a.Todo.TodayKey(), totals: a.taskTotals(), snap: snap}
	for _, t := range a.Todo.Tasks() {
		if t.Done {
			l.done = append(l.done, t)
		} else {
			l.open = append(l.open, t)
		}
	}

	ui.Column(c).Fill().AlignItems(ui.Center).Background(p.Paper).Children(func() {
		ui.Column(c).FillWidth().MaxWidth(780).Grow(1).MinHeight(0).Padding(PagePadTop, PagePadX, 0, PagePadX).Children(func() {
			if l.day == l.today {
				a.renderTodayHero(c, snap, p)
				if a.bindPickOpen {
					a.renderBindPicker(c, l.open, p)
				}
			} else {
				a.renderDayHeader(c, l, p)
			}
			if l.day >= l.today {
				a.renderNewTask(c, l, p)
			} else {
				ui.Row(c).FillWidth().Padding(10, 14).Margin(0, 0, 14, 0).Radius(10).Background(p.Surface).Border(1, p.LineSoft).Children(func() {
					ui.Text(c, "这一天已经过去，可以勾选和修改；新任务请加到今天或以后。").FontSize(13).TextColor(p.Ink3)
				})
			}
			a.renderListHeader(c, l, p)
			a.renderTaskList(c, l, p)
		})
	})
}

// heroStatus says what the clock is at, for the card on top of today's list.
func heroStatus(snap timer.Snapshot) string {
	t := snap.Timer
	if t.Phase != "focus" || t.Task == nil || t.Task.Title == "" {
		return fmt.Sprintf("%s · 今日专注 %d 分钟", clockState(t), snap.Stats.Minutes)
	}
	if t.Idle {
		return "下一轮 · " + t.Task.Title
	}
	return clockState(t) + " · " + t.Task.Title
}

// renderTodayHero is the card on top of today's list: the date and the clock on plain paper, and below
// them the tide ribbon, the sea of the Focus Clock in miniature.
func (a *App) renderTodayHero(c *ui.Context, snap timer.Snapshot, p Palette) {
	t, prefs := snap.Timer, snap.Prefs
	ui.Column(c.Key("today-ocean-hero")).FillWidth().Height(116).Margin(0, 0, 14, 0).Radius(16).
		Background(p.Paper).Border(1, p.Line).Shadow(0, 4, 18, 0, p.CardShadow).Clip().Children(func() {
		ui.Row(c).FillWidth().Height(84).Padding(14, 22, 6, 22).Gap(12).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					pageTitle(c, "今日", "事", p)
					a.renderDaySwitch(c, dateutil.DayLabel(a.Todo.TodayKey(), a.now().Year())+" · 今天", p)
				})
				ui.Text(c, heroStatus(snap)).FontSize(13).TextColor(p.Ink3).SingleLine()
			})

			ui.Row(c).Gap(10).Shrink(0).AlignItems(ui.Center).Children(func() {
				rollDigits(c, ui.Text(c, dateutil.FmtDuration(t.LeftSec, prefs.ShowSeconds)).Font(FontNum).FontSize(32).FontWeight(700).
					FontFeatures("tnum").TextColor(p.Navy).SingleLine(), prefs.Motion)

				ui.Box(c).Width(2).Height(24).BorderWidth(0, 0, 0, 1).BorderColor(p.LineSoft)

				start := primaryBtn(c, startLabel(t), 14, p).Tooltip("空格")
				if start.Clicked() && !a.doubleClick() {
					// Asks which task the round is for when there is none, so history is not filled with unbound records.
					a.primaryTimerAction(snap, true)
				}
				if outlineBtn(c, "专注钟 →", 13, p).Padding(0, 11).Label("进入专注钟").Clicked() {
					a.navigate("focus")
				}
			})
		})

		ribbon := ui.Box(c.Key("today-tide-ribbon")).FillWidth().Height(32)
		px, py, in := ribbon.PointerPosition()
		if ribbon.Clicked() {
			a.stageSea.PulseTaskWave(a.now())
		}
		remain := 1.0
		if t.TotalSec > 0 {
			remain = float64(t.LeftMs) / float64(int64(t.TotalSec)*1000)
		}
		a.stageSea.DrawTideRibbon(c, ribbon, SeaView{
			RemainRatio:  remain,
			RemainSec:    t.LeftSec,
			Running:      t.Running,
			Paused:       t.Paused,
			Idle:         t.Idle,
			Motion:       prefs.Motion,
			HighContrast: a.highContrast(c),
			Dark:         p.Dark,
			ReduceMotion: c.Preferences().ReduceMotion,
			PointerX:     px,
			PointerY:     py,
			PointerIn:    in,
			Now:          a.liveNow(),
			MaxFPS:       frameCap(c, restFPS),
		})
	})
}

// renderDaySwitch names the day in view, between two buttons that go to the ones beside it.
func (a *App) renderDaySwitch(c *ui.Context, label string, p Palette) {
	day := a.Todo.ViewDay()
	ui.Row(c).Height(28).Padding(0, 3).Radius(9).Shrink(0).Background(p.Surface2).Border(1, p.Line).Gap(2).AlignItems(ui.Center).Children(func() {
		for _, step := range []struct {
			by          int
			icon        *ui.SVG
			label, text string
		}{{-1, IconLeft, "前一天", ""}, {0, nil, "", label}, {1, IconRight, "后一天", ""}} {
			if step.by == 0 {
				ui.Text(c, step.text).Font(FontMono).FontSize(12).FontWeight(600).TextColor(p.Ink2).Padding(0, 4).SingleLine()
			} else if iconBtn(c, step.icon, step.label, step.label, p).Size(24, 24).Clicked() {
				a.goDay(dateutil.ShiftDay(day, step.by))
			}
		}
	})
}

// renderDayHeader is what another day than today has on top.
func (a *App) renderDayHeader(c *ui.Context, l *taskList, p Palette) {
	ui.Row(c).FillWidth().Padding(14, 18).Margin(0, 0, 14, 0).Radius(14).
		Background(p.Surface).Border(1, p.Line).AlignItems(ui.Center).Gap(12).Children(func() {
		word := "往日"
		if l.day == dateutil.ShiftDay(l.today, 1) {
			word = "明日"
		} else if l.day > l.today {
			word = "来日"
		}
		pageTitle(c, word, "事", p)
		a.renderDaySwitch(c, dateutil.DayLabel(l.day, a.now().Year())+" "+dateutil.WeekdayLabel(l.day), p)
		if outlineBtn(c, "回今天", 12, p).Height(28).Padding(0, 10).Clicked() {
			a.goDay(l.today)
		}
		ui.Spacer(c)
		line := fmt.Sprintf("已安排 %d 项", len(l.open)+len(l.done))
		if l.day < l.today {
			minutes, _ := a.focusTime(l.day)
			line = fmt.Sprintf("完成 %d/%d 项 · 专注 %d 分钟", len(l.done), len(l.open)+len(l.done), minutes)
		}
		ui.Text(c, line).FontSize(13).FontWeight(600).TextColor(p.Ink3).SingleLine()
	})
}

// renderNewTask is the field for a new task. What it understands of a time shows at its end, and a click on
// that has it taken for a part of the title.
func (a *App) renderNewTask(c *ui.Context, l *taskList, p Palette) {
	placeholder := "添加任务，可以带上时间：明天下午3点交周报"
	if l.day != l.today {
		placeholder = "安排这一天的任务，可以带上时间：下午3点开会"
	}
	ph := a.readDraft()
	ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Margin(0, 0, 16, 0).Children(func() {
		var in ui.Element
		ui.Box(c).Grow(1).MinWidth(0).Children(func() {
			when, room := a.whenLabel(ph), float32(14)
			if when != "" {
				w, _ := c.MeasureText(0, ui.Span{Text: when, Size: 12, Weight: 600})
				room = w + 56
			}
			in = ui.TextInput(c.Key("add-task-input"), &a.newTaskDraft).FillWidth().
				Height(44).FontSize(16).Padding(10, room, 10, 14).Radius(11).
				Background(p.Surface2).Placeholder(placeholder).Label("新任务")
			if when == "" {
				return
			}
			chip := ui.ButtonBase(c.Key("add-task-when")).Absolute().Right(8).Top(8).Height(28).Padding(0, 9, 0, 11).Gap(7).
				Radius(8).AlignItems(ui.Center).Background(p.AccentSoft).Border(1, p.AccentVeil).Transition(colorFadeFast).
				Label("识别出：" + when).Tooltip("不是时间？点一下，按原文添加")
			if chip.Hovered() {
				chip.Border(1, p.Blue)
			}
			chip.Children(func() {
				ui.Text(c, when).FontSize(12).FontWeight(600).FontFeatures("tnum").TextColor(p.BlueDeep).SingleLine()
				ui.Icon(c, IconClose).Size(9, 9).TextColor(p.Ink3)
			})
			if chip.Clicked() {
				a.plainDraft, a.focusNewTask = true, true
			}
		})
		if !in.Focused() {
			in.Tooltip("Ctrl+N") // no more use, and in the way, for one who is typing
		}
		if a.focusNewTask {
			a.focusNewTask = false
			in.Focus()
		}
		add := outlineBtn(c, "添加", 14, p).Height(44).Padding(0, 18).Radius(10)
		if (in.Submitted() || add.Clicked()) && a.addTask(c, a.readDraft()) {
			a.newTaskDraft, a.plainDraft = "", false
		}
	})
}

func (a *App) renderListHeader(c *ui.Context, l *taskList, p Palette) {
	done, total := len(l.done), len(l.done)+len(l.open)
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Margin(0, 0, 8, 0).Children(func() {
		heading := dateutil.DayLabel(l.day, a.now().Year()) + "的任务"
		if l.day == l.today {
			heading = "今天的任务"
		}
		ui.Text(c, heading).FontSize(13).FontWeight(700).TextColor(p.Ink2).SingleLine()
		ui.Spacer(c)
		ui.Textf(c, "%02d / %02d", done, total).Font(FontMono).FontSize(12).FontWeight(600).TextColor(p.Ink3).SingleLine()
		ratio := 0.0
		if total > 0 {
			ratio = float64(done) / float64(total)
		}
		ui.Progress(c, ratio).Width(78).Height(4).TextColor(p.BlueDeep)
		if l.day <= l.today && total > 0 {
			if iconBtn(c, IconCopy, "复制当日复盘", "复制这一天的复盘（Markdown）", p).Size(28, 28).Margin(-4, -4, -4, -4).Clicked() {
				a.copyNote(c, notes.BuildRequest{Kind: "daily", Day: l.day})
			}
		}
	})
}

// renderTaskList lists the open tasks, and below them the finished ones, which can be folded away.
func (a *App) renderTaskList(c *ui.Context, l *taskList, p Palette) {
	when := "这一天的任务都完成了"
	if l.day == l.today {
		when = "今天的任务都完成了"
	}
	ui.Scroll(c.Key("todo-list-scroll")).TrackScroll(&a.todoScroll).Grow(1).MinHeight(0).Padding(0, 8, 14, 0).Margin(0, -8, 0, 0).Children(func() {
		if len(l.open)+len(l.done) == 0 {
			title, detail := "暂无任务", "在上方输入新任务，回车添加"
			switch {
			case l.day > l.today:
				title, detail = "这一天还没有安排", "在上方输入任务，提前规划"
			case l.day < l.today:
				title, detail = "这一天没有任务", "换个日期，或点“回今天”"
			}
			a.renderCalmSea(c, title, detail, p)
			return
		}

		for i, task := range l.open {
			a.renderTaskCard(c, i, task, l, p)
		}
		if len(l.open) == 0 {
			ui.Row(c).FillWidth().Padding(14, 16).Margin(2, 0, 8, 0).Radius(12).
				Background(p.Surface).Border(1, p.LineSoft).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconCheck).Size(15, 15).TextColor(p.Success)
				ui.Text(c, when).FontSize(14).FontWeight(600).TextColor(p.Navy)
			})
		}
		if len(l.done) == 0 {
			return
		}

		head := ui.ButtonBase(c.Key("done-group-toggle")).FillWidth().Height(34).Margin(10, 0, 4, 0).
			Padding(0, 8).Radius(8).Transition(colorFadeFast).
			Label(fmt.Sprintf("已完成 %d", len(l.done))).Expanded(a.doneGroupOpen)
		if head.Hovered() {
			head.Background(p.Surface)
		}
		icon := IconRight
		if a.doneGroupOpen {
			icon = IconDown
		}
		head.Children(func() {
			ui.Row(c).Fill().Gap(7).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icon).Size(12, 12).TextColor(p.Ink3)
				ui.Text(c, "已完成").FontSize(13).FontWeight(700).TextColor(p.Ink3).SingleLine()
				badgeChip(c, fmt.Sprint(len(l.done)), p.Surface, p.Ink3, p.LineSoft)
				hairline(c, p.LineSoft).Grow(1)
			})
		})
		if head.Clicked() {
			a.doneGroupOpen = !a.doneGroupOpen
			a.saveTodoViewPrefs()
		}
		if a.doneGroupOpen {
			for i, task := range l.done {
				a.renderTaskCard(c, i, task, l, p)
			}
		}
	})
}

// renderCalmSea stands where there is nothing to list.
func (a *App) renderCalmSea(c *ui.Context, title, detail string, p Palette) {
	ui.Column(c).FillWidth().Padding(44, 24).Margin(8, 0, 0, 0).Radius(16).
		Background(p.Surface).Border(1, p.LineSoft).Center().Gap(10).Children(func() {
		ui.Box(c).Width(280).Height(56).Draw(func(pt *ui.Painter, r ui.Rect) {
			a.miniSea.DrawCalmWave(pt, r, p.Dark)
		})
		ui.Text(c, title).FontSize(18).FontWeight(700).TextColor(p.Navy)
		ui.Text(c, detail).FontSize(13).TextColor(p.Ink3)
	})
}

// renderBindPicker asks which open task the next round is for. It can do without one.
func (a *App) renderBindPicker(c *ui.Context, open []store.Task, p Palette) {
	ui.Column(c.Key("bind-picker")).FillWidth().Padding(12, 16).Margin(0, 0, 14, 0).Radius(13).
		Background(p.AccentSoft).Border(1, p.AccentVeil).Transition(calCardMotion).Gap(9).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(8).Children(func() {
			ui.Text(c, "这一轮专注做哪件事？").FontSize(14).FontWeight(700).TextColor(p.Navy).Grow(1).SingleLine()
			if outlineBtn(c, "不选任务，直接开始", 12, p).Height(28).Padding(0, 11).Clicked() {
				a.bindPickOpen = false
				a.Timer.Command("start")
			}
			if iconBtn(c, IconClose, "取消选择任务", "取消", p).Size(26, 26).Clicked() {
				a.bindPickOpen = false
			}
		})
		// Many tasks scroll, for the list below to stay in reach.
		ui.Scroll(c.Key("bind-tasks")).FillWidth().MaxHeight(148).Children(func() {
			ui.Row(c).FillWidth().Gap(7).Wrap().Children(func() {
				for _, task := range open {
					pill := ui.ButtonBase(c.Key("bindpick-"+task.ID)).Height(30).Padding(0, 12).Radius(999).
						Background(p.Paper).Border(1, p.Line).Transition(colorFadeFast).Label("专注 " + task.Title)
					if pill.Hovered() {
						pill.Border(1, p.Blue)
					}
					pill.Children(func() {
						ui.Text(c, task.Title).FontSize(13).FontWeight(600).TextColor(p.Ink).MaxWidth(220).SingleLine()
					})
					if pill.Clicked() {
						a.bindPickOpen = false
						a.focusOn(c, task.ID, a.Todo.TodayKey(), func() {})
					}
				}
			})
		})
	})
}
