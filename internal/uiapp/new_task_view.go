package uiapp

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// The field for a new task. A line typed in it says what to do, and may say when; a list pasted into it
// makes a task of each line.

// readDraft reads what is in the field. What it says about a time is a part of the title once the user has said
// so, for as long as the line begins the same.
func (a *App) readDraft() dateutil.Phrase {
	if begin := []rune(a.plainDraft); len(begin) > 0 && strings.HasPrefix(a.newTaskDraft, string(begin[:min(2, len(begin))])) {
		return dateutil.Phrase{Title: strings.TrimSpace(a.newTaskDraft)}
	}
	a.plainDraft = ""
	return a.readTask(a.newTaskDraft, a.Todo.ViewDay())
}

// readTask reads a task as it was typed, which is for day if it says nothing else. One to be reminded of at
// some time needs a day for that.
func (a *App) readTask(typed, day string) dateutil.Phrase {
	list := day
	if list == dateutil.Someday {
		list = a.Todo.TodayKey() // from where it gets the next day on which it is that late
	}
	ph := dateutil.ReadPhrase(typed, list, a.now())
	if ph.Alarm != "" && ph.Repeat == nil && cmp.Or(ph.Day, day) == dateutil.Someday {
		ph.Day = nextAt(ph.Alarm, a.now())
	}
	return ph
}

// nextAt returns the day on which it is hhmm next.
func nextAt(hhmm string, now time.Time) string {
	today := dateutil.TodayKey(now)
	if hhmm > now.Format("15:04") {
		return today
	}
	return dateutil.ShiftDay(today, 1)
}

// whenLabel says in short when a task is to be done, by what was typed.
func (a *App) whenLabel(ph dateutil.Phrase) string {
	var parts []string
	if ph.Day != "" {
		parts = append(parts, fullDayName(ph.Day, a.now(), " 周"))
	}
	if ph.Repeat != nil {
		parts = append(parts, repeatLabel(*ph.Repeat)+"重复")
	}
	if ph.Alarm != "" {
		parts = append(parts, ph.Alarm+" 提醒")
	}
	return strings.Join(parts, " · ")
}

// putTask adds a task to the day it names, or the one in view, with its steps. One that comes back is on today's
// list if it comes today. Otherwise it is on none yet, unless it has steps: they are with the first one, on its
// day. undo is nil if there was nothing to add.
func (a *App) putTask(ph dateutil.Phrase, steps ...string) (day string, task store.Task, undo func()) {
	today := a.Todo.TodayKey()
	if ph.Repeat == nil || len(steps) > 0 && !ph.Repeat.On(today) {
		day = cmp.Or(ph.Day, a.Todo.ViewDay())
		if ph.Repeat != nil {
			day = ph.Repeat.Next(today)
		}
		added := a.Todo.AddTaskOn(day, ph.Title, ph.Alarm)
		if added == nil {
			return "", task, nil
		}
		task = *added
		a.Todo.AddSteps(day, task.ID, steps)
		comeNoMore := func() {}
		if ph.Repeat != nil {
			if undo, ok := a.Todo.RepeatTask(day, task.ID, ph.Repeat); ok {
				comeNoMore = undo
			}
		}
		return day, task, func() {
			comeNoMore()
			a.Todo.TakeBack(day, task.ID)
		}
	}

	dt := a.Todo.AddDaily(ph.Title, *ph.Repeat)
	if dt == nil {
		return "", task, nil
	}
	if ph.Alarm != "" {
		a.Todo.SetDailyAlarm(dt.ID, ph.Alarm)
	}
	tasks := a.Todo.TasksForDay(today)
	if i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.DailyID == dt.ID }); i >= 0 {
		day, task = today, tasks[i]
		a.Todo.MoveTaskIndex(i, 0)
		a.Todo.AddSteps(day, task.ID, steps)
	}
	return day, task, func() {
		a.Todo.RemoveDaily(dt.ID)
		a.Todo.TakeBack(today, task.ID)
	}
}

// addTask adds the task typed, and says where it went if it is not to be seen.
func (a *App) addTask(c *ui.Context, ph dateutil.Phrase) bool {
	day, task, undo := a.putTask(ph)
	if undo == nil {
		return false
	}
	a.markStatsDirty()
	switch {
	case day == a.Todo.ViewDay():
		if ph.Alarm != "" {
			c.Toast(a.alarmPromise(task))
		}
		if a.todoScroll.Y > 0 {
			a.markFound(task.ID) // new tasks go to the top, which is out of sight
		}
	case ph.Repeat != nil:
		first := ph.Repeat.Next(a.Todo.TodayKey())
		a.pointTo(c, repeatLabel(*ph.Repeat)+"重复，从"+fullDayName(first, a.now(), " 星期")+"开始", func() {
			a.navigate("settings")
			a.settingsTab = setDailies
			for _, dt := range a.Todo.DailyConfig().Tasks {
				a.focusDaily = dt.ID // the last one is the one added
			}
		})
	case day == dateutil.Someday:
		a.pointTo(c, "已放到“以后再说”", func() { a.showTask(day, task) })
	default:
		msg := "已加到" + dayName(day, a.now()) + "（" + dateutil.WeekdayLabel(day) + "）"
		if ph.Alarm != "" {
			msg += "，" + ph.Alarm + " 提醒"
		}
		a.pointTo(c, msg, func() { a.showTask(day, task) })
	}
	return true
}

// pastedTask is a task of a pasted list, with its steps.
type pastedTask struct {
	title string
	steps []string
}

const pastedMost = 50 // lines, past which a text is no list of tasks

// bullet is what a line of a list begins with. A number has to have something else after its point: 1.5 is
// not the first of a list.
var bullet = regexp.MustCompile(`^(?:[-*+•·●○◦▪■□☐☑✓✔]\s+|[●○▪■□☐☑✓✔①-⑳]|\[[ xX]?\]\s*|\d{1,2}(?:[.．]\s+|[、)）]\s*)|[(（]\d{1,2}[)）]\s*)`)

// readList reads text as a list with a task on each line, and the steps of it on the lines below that are
// indented. It returns nil for what is a single line, or too long to be a list.
func readList(text string) (list []pastedTask) {
	lines, base := 0, -1
	for line := range strings.Lines(text) {
		indent := 0
		for _, r := range line {
			if r == '\t' {
				indent += 4
			} else if r == ' ' || r == '　' {
				indent++
			} else {
				break
			}
		}
		line = strings.Join(strings.Fields(line), " ")
		for {
			rest := bullet.ReplaceAllString(line, "")
			if rest == line {
				break
			}
			line = rest
		}
		if line == "" || strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "##") {
			continue // nothing, or a heading
		}
		if lines++; base < 0 || indent < base {
			base = indent
		}
		if n := len(list); indent > base+1 && n > 0 {
			list[n-1].steps = append(list[n-1].steps, line)
		} else {
			list = append(list, pastedTask{title: line})
		}
	}
	if lines < 2 || lines > pastedMost {
		return nil
	}
	return list
}

// addPasted adds the tasks of a pasted list, in its order.
func (a *App) addPasted(c *ui.Context) {
	list, elsewhere := a.pasted, 0
	a.pasted = nil
	var undos []func()
	for _, t := range slices.Backward(list) {
		day, _, undo := a.putTask(a.readTask(t.title, a.Todo.ViewDay()), t.steps...)
		if undo == nil {
			continue
		}
		undos = append(undos, undo)
		if day != a.Todo.ViewDay() {
			elsewhere++
		}
	}
	if len(undos) == 0 {
		return
	}
	a.markStatsDirty()
	msg := fmt.Sprintf("已添加 %d 件任务", len(undos))
	if elsewhere > 0 {
		msg += fmt.Sprintf("，其中 %d 件不在这一天", elsewhere)
	}
	a.undoable(c, msg, func() {
		for _, undo := range slices.Backward(undos) {
			undo()
		}
		a.markStatsDirty()
	})
}

// taskField is the field itself, which every page that has it shares. The page has to add what is entered.
func (a *App) taskField(c *ui.Context) ui.Element {
	if a.pasted != nil {
		a.addPasted(c)
	}
	in := ui.TextInput(c.Key("add-task-input"), &a.newTaskDraft).Label("新任务").OnPaste(func(text string) bool {
		if strings.TrimSpace(a.newTaskDraft) != "" {
			return false // it goes into the middle of a title
		}
		a.pasted = readList(text)
		return a.pasted != nil
	})
	if a.focusNewTask {
		a.focusNewTask = false
		in.Focus()
	}
	return in
}

// whenChip shows what the field understands of a time. A click on it has that taken for a part of the title.
func (a *App) whenChip(c *ui.Context, when string, p Palette) ui.Element {
	chip := ui.ButtonBase(c.Key("add-task-when")).Height(28).Padding(0, 9, 0, 11).Gap(7).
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
		a.plainDraft, a.focusNewTask = a.newTaskDraft, true
	}
	return chip
}

// renderNewTask is the field for the list in view, with what it understands of a time at its end.
func (a *App) renderNewTask(c *ui.Context, l *taskList, p Palette) {
	placeholder := "添加任务，可以带上时间：明天下午3点交周报"
	switch l.day {
	case l.today:
	case dateutil.Someday:
		placeholder = "先记下来，想好哪天做再安排"
	default:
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
			in = a.taskField(c).FillWidth().Height(44).FontSize(16).Padding(10, room, 10, 14).Radius(11).
				Background(p.Surface2).Placeholder(placeholder)
			if when != "" {
				a.whenChip(c, when, p).Absolute().Right(8).Top(8)
			}
		})
		if !in.Focused() {
			in.Tooltip("Ctrl+N。粘贴一份清单，每行成一件任务") // in the way for one who is typing
		}
		add := outlineBtn(c, "添加", 14, p).Height(44).Padding(0, 18).Radius(10)
		if (in.Submitted() || add.Clicked()) && a.addTask(c, a.readDraft()) {
			a.newTaskDraft = ""
		}
	})
}
