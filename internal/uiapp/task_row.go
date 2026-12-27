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

// A task in the list of a day: its line, its steps, and what can be done with it.

// taskList is what the lines of the list in view have in common.
type taskList struct {
	day, today string // the day in view, and today
	open, done []store.Task
	totals     map[string]int
	snap       timer.Snapshot
}

// onClock reports whether the clock is on the task: in a round, or waiting for its plan. The clock keeps
// a task after its round, too, but that is no reason for the line to stand out.
func (l *taskList) onClock(id string) bool {
	t := l.snap.Timer
	return t.Task != nil && t.Task.ID == id && t.Task.Day == l.day && (!t.Idle || t.AwaitPlan)
}

// canPlan reports whether there is something about when the task is to be done that can still be changed.
func (l *taskList) canPlan(task store.Task) bool { return !task.Done || l.day >= l.today }

// planName says what that is.
func (l *taskList) planName(task store.Task) string {
	switch {
	case l.day < l.today:
		return "改到别的日子"
	case task.Done:
		return "闹钟与重复"
	}
	return "日期、闹钟与重复"
}

func (a *App) renderTaskCard(c *ui.Context, idx int, task store.Task, l *taskList, p Palette) {
	ruled(c.Key(task.ID), p).Transition(taskRowMotion).Children(func() {
		a.renderTaskRow(c, idx, task, l, p)
	})
}

func (a *App) renderTaskRow(c *ui.Context, idx int, task store.Task, l *taskList, p Palette) {
	current := l.onClock(task.ID)
	row := ui.Column(c).FillWidth().Padding(14, 12).Radius(11).Transition(cardFadeFast).Gap(8).Clip()
	inUse := row.Hovered() || a.keyTaskID == task.ID && row.FocusWithin() || a.plan.task == task.ID || a.moreTaskID == task.ID
	if current {
		row.Background(p.AccentSoft).Border(1.5, p.Blue).Shadow(0, 6, 18, 0, p.BtnGlow).
			Draw(func(pt *ui.Painter, r ui.Rect) {
				// Clean 3px ocean-blue focus rail, inside the round corners + whisper-soft bottom glow (zero glyphs colliding with task text)
				pt.Fill(ui.Rect{X: r.X + 4, Y: r.Y + 12, W: 3, H: r.H - 24}, p.Blue, 1.5)
				if l.snap.Timer.Running {
					pt.FillGradient(ui.Rect{X: r.X + 11, Y: r.Y + r.H - 14, W: r.W - 22, H: 14}, ui.LinearGradient{
						Angle: 180,
						Stops: []ui.GradientStop{
							{Color: ui.Transparent, At: 0.0},
							{Color: p.Blue.Alpha(0.10), At: 1.0},
						},
					}, 0)
				}
			})
	} else if inUse {
		row.Background(p.AccentSoft)
	}

	if a.foundTaskID == task.ID {
		if time.Since(a.foundAt) < foundMark {
			// Drawn, as a border would move the rows below.
			row.Background(p.AccentSoft).Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Stroke(r, p.Blue, 11, 1.5)
			})
		} else {
			a.foundTaskID = ""
		}
		if a.foundScroll {
			a.foundScroll = false
			row.ScrollIntoView(ui.ScrollIntoViewOptions{Block: ui.ScrollCenter})
		}
	}

	canSort := l.day >= l.today
	if canSort {
		// A task goes where the line shows: dragged up before this one, dragged down after it.
		if dragged, over := ui.DragOver[string](row); over && dragged != task.ID {
			below := a.comesBefore(dragged, task.ID)
			row.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				line := ui.Rect{X: r.X + 8, Y: r.Y, W: r.W - 16, H: 2.5}
				if below {
					line.Y = r.Y + r.H - line.H
				}
				pt.Fill(line, p.Blue, line.H/2)
			})
		}
		if dragged, ok := ui.Drop[string](row); ok && dragged != task.ID {
			a.Todo.MoveTask(dragged, task.ID, a.comesBefore(dragged, task.ID))
		}
	}

	editing := a.editingTaskID == task.ID
	if !editing && a.keyTaskID == task.ID {
		a.taskKeys(c, row, task, l)
	}
	row.PopoverMenu(func(m *ui.Menu) { a.taskMenu(c, m, task, l) })

	// The keyboard shows the line's buttons while it is on one of the line's controls.
	byKey := false
	key := func(el ui.Element) ui.Element {
		byKey = byKey || el.FocusVisible()
		return el
	}
	row.Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Children(func() {
			// Crisp monospace index marker tying list rhythm to the ASCII character-grid world
			idxCol := p.Ink4
			if current {
				idxCol = p.BlueDeep
			}
			ui.Textf(c, "%02d", idx+1).Font(FontMono).FontSize(11).FontWeight(600).TextColor(idxCol).Width(20).SingleLine()

			// Circular 24px check button with expanding completion ripple + synced sea wave pulse!
			cb := key(a.circleCheck(c.Key("cb-"+task.ID), task.ID, task.Done, 24, "完成 "+task.Title, p))
			if a.focusTaskID == task.ID {
				a.focusTaskID = ""
				cb.Focus()
			}
			if cb.Clicked() {
				a.toggleTask(c, task, cb.FocusVisible())
			}

			if editing {
				a.renderTitleEditor(c, task, p)
				return
			}
			ui.Row(c).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Center).Children(func() {
				title := a.renderTaskTitle(c, task, current, p)
				info := ui.Row(c).Gap(6).Shrink(0).AlignItems(ui.Center)
				info.Children(func() { a.renderTaskInfo(c, task, l, current, p) })
				if !inUse {
					return
				}
				// The buttons lie on top, for the title to keep its width and what comes after it its place:
				// over the end of the title, or over the badges too where that leaves too little of it.
				right := info.Bounds().W + 10
				if title.Bounds().W < taskButtonsWidth+48 {
					right = 0
				}
				a.renderTaskButtons(c, task, l, right, key, p)
			})
			if foldable(task) {
				key(a.foldBadge(c, task, p))
			}

			// Start-focus stays visible on every open task today
			if l.day == l.today && !task.Done {
				tip := "开始专注"
				if current {
					tip = "回到本轮专注钟"
				}
				fBtn := key(iconBtn(c.Key("focus-"+task.ID), IconTimer, tip+" "+task.Title, tip, p).Size(28, 28))
				if current {
					fBtn.Background(p.Paper.Alpha(0.88))
				}
				if fBtn.Clicked() {
					a.StartTaskFocus(c, task)
				}
			}
			if l.day == dateutil.Someday && !task.Done {
				if key(outlineBtn(c.Key("today-"+task.ID), "今天做", 12, p).Height(28).Padding(0, 10)).Label("今天做 " + task.Title).Clicked() {
					a.rescheduleTask(c, l.day, task.ID, l.today)
				}
			}
		})

		if a.collapsed[task.ID] {
			return
		}
		if task.Note != "" || a.noteTaskID == task.ID {
			a.renderNote(c, task, p)
		}
		if len(task.Subtasks) > 0 || a.subAddTaskID == task.ID {
			a.renderSteps(c, task, key, p)
		}
	})
	if byKey != (a.keyTaskID == task.ID) {
		if a.keyTaskID = ""; byKey {
			a.keyTaskID = task.ID
		}
		c.Invalidate()
	}
}

func (a *App) renderTaskTitle(c *ui.Context, task store.Task, current bool, p Palette) ui.Element {
	title := ui.Text(c, task.Title).FontSize(16).FontWeight(600).Grow(1).MinWidth(0).MaxLines(2)
	switch {
	case task.Done:
		title.FontWeight(500).TextColor(p.Ink3).Strikethrough()
	case current:
		title.FontWeight(700).TextColor(p.Navy)
	default:
		title.TextColor(p.Ink)
	}
	if overflows(c, title, task.Title, 16, 2) {
		title.Tooltip(task.Title)
	}
	if title.Clicked() && foldable(task) {
		a.foldTask(task.ID)
	}
	if title.DoubleClicked() {
		a.startTitle(task)
	}
	return title
}

// overflows reports whether text needs more than lines lines at the width its element had last time.
func overflows(c *ui.Context, el ui.Element, text string, size float32, lines int) bool {
	width := el.Bounds().W
	if width <= 0 || float32(len([]rune(text)))*size*1.4 <= width { // no character is wider than that
		return false
	}
	_, one := c.MeasureText(0, ui.Span{Text: "汐", Size: size, Weight: 600})
	_, h := c.MeasureText(width, ui.Span{Text: text, Size: size, Weight: 600})
	return h > one*(float32(lines)+0.5)
}

// taskMenu is the menu of the right mouse button and of the line's last button: everything that can be done
// with a task.
func (a *App) taskMenu(c *ui.Context, m *ui.Menu, task store.Task, l *taskList) {
	if l.day == l.today && !task.Done && m.Item("开始专注").Chosen() {
		a.StartTaskFocus(c, task)
	}
	if m.Item("添加步骤").Chosen() {
		a.toggleStepField(task.ID)
	}
	note := "写备注"
	if task.Note != "" {
		note = "修改备注"
	}
	if m.Item(note).Chosen() {
		a.startNote(task)
	}
	m.Separator()
	if !task.Done {
		if l.day == l.today && m.Item("推到明天").Chosen() {
			a.rescheduleTask(c, l.day, task.ID, dateutil.ShiftDay(l.today, 1))
		}
		if l.day != l.today && m.Item("移到今天").Chosen() {
			a.rescheduleTask(c, l.day, task.ID, l.today)
		}
		if l.day != dateutil.Someday && m.Item("放到以后再说").Chosen() {
			a.rescheduleTask(c, l.day, task.ID, dateutil.Someday)
		}
	}
	if l.canPlan(task) && m.Item(l.planName(task)+"…").Chosen() {
		a.openPlan(task)
	}
	if l.day >= l.today {
		m.Separator()
		if m.Item("上移").Shortcut(ui.Alt, ui.KeyUp).Disabled(a.taskBeside(task.ID, -1) == "").Chosen() {
			a.shiftTask(task.ID, -1)
		}
		if m.Item("下移").Shortcut(ui.Alt, ui.KeyDown).Disabled(a.taskBeside(task.ID, 1) == "").Chosen() {
			a.shiftTask(task.ID, 1)
		}
	}
	m.Separator()
	if m.Item("修改标题").Shortcut(0, ui.KeyF2).Chosen() {
		a.startTitle(task)
	}
	if m.Item("删除任务").Shortcut(0, ui.KeyDelete).Danger().Chosen() {
		a.deleteTask(c, task)
	}
}

// taskKeys has the keys of that menu work on the line of the task, which has the keyboard.
func (a *App) taskKeys(c *ui.Context, row ui.Element, task store.Task, l *taskList) {
	canSort := l.day >= l.today
	switch {
	case row.Shortcut(0, ui.KeyF2):
		a.startTitle(task)
	case row.Shortcut(0, ui.KeyDelete):
		a.deleteTask(c, task)
	case canSort && row.Shortcut(ui.Alt, ui.KeyUp):
		a.shiftTask(task.ID, -1)
	case canSort && row.Shortcut(ui.Alt, ui.KeyDown):
		a.shiftTask(task.ID, 1)
	}
}

// renderTaskInfo is what the line tells of a task beside its title.
func (a *App) renderTaskInfo(c *ui.Context, task store.Task, l *taskList, current bool, p Palette) {
	if current {
		live := clockState(l.snap.Timer) + " " + dateutil.FmtClock(l.snap.Timer.LeftSec)
		if l.snap.Timer.Idle {
			live = "选好计划就开始"
		}
		pill := ui.ButtonBase(c).Height(24).Padding(0, 9).Radius(999).
			Background(p.Paper).Border(1, p.Blue).Label("回到专注钟")
		pill.Children(func() {
			ui.Text(c, live).Font(FontMono).FontSize(11).FontWeight(700).TextColor(p.BlueDeep).SingleLine()
		})
		if pill.Clicked() {
			a.navigate("focus")
		}
	}
	if task.RolledFrom != "" {
		badgeChip(c, "顺延", p.RolledBg, p.RolledInk, ui.Transparent).
			Tooltip("从" + dayName(task.RolledFrom, a.now()) + "顺延过来")
	}
	if task.DailyID != "" {
		a.renderRepeatBadge(c, task, l.canPlan(task), p)
	}
	if mins := l.totals[task.ID]; mins > 0 {
		badgeChip(c, fmt.Sprintf("%d分", mins), p.CreditBg, p.Ink2, ui.Transparent).
			Tooltip(fmt.Sprintf("已经专注 %d 分钟", mins))
	}
	if task.Alarm != "" {
		at := task.Alarm
		again := a.snoozed(task)
		if again != "" {
			at = again
		}
		al := ui.ButtonBase(c.Key("alarm")).Height(20).Padding(0, 8).Radius(999).Gap(4).AlignItems(ui.Center).
			Background(p.AccentSoft).Border(1, p.AccentVeil).Label("闹钟 " + at)
		al.Children(func() {
			ui.Icon(c, IconAlarm).Size(11, 11).TextColor(p.BlueDeep)
			ui.Text(c, at).Font(FontMono).FontSize(11).FontWeight(600).TextColor(p.BlueDeep).SingleLine()
			if again != "" {
				ui.Text(c, "再提醒").FontSize(11).FontWeight(600).TextColor(p.BlueDeep).SingleLine()
			}
		})
		if again != "" {
			al.Tooltip("原定 " + task.Alarm)
		}
		if al.Clicked() && l.canPlan(task) {
			a.openPlan(task)
		}
	}
}

const (
	taskButtonsFade  = 20 // where the title goes under the buttons
	taskButtonsWidth = taskButtonsFade + 24 + 3*28 + 3*2
)

// renderTaskButtons lays the buttons of a line over it, right from its end, on the line's own colour. They
// are the ones used most; the last one opens the menu, which has the others.
func (a *App) renderTaskButtons(c *ui.Context, task store.Task, l *taskList, right float32, key func(ui.Element) ui.Element, p Palette) {
	const fade = taskButtonsFade
	bar := ui.Row(c).Absolute().Right(right).Top(-4).Bottom(-4).Padding(0, 0, 0, fade).Gap(2).AlignItems(ui.Center)
	bar.Draw(func(pt *ui.Painter, r ui.Rect) {
		pt.FillGradient(ui.Rect{X: r.X, Y: r.Y, W: fade, H: r.H}, ui.LinearGradient{From: p.AccentSoft.Alpha(0), To: p.AccentSoft, Angle: 90}, 0)
		pt.Fill(ui.Rect{X: r.X + fade, Y: r.Y, W: r.W - fade, H: r.H}, p.AccentSoft, 0)
	})
	bar.Children(func() {
		if l.day >= l.today {
			grip := ui.Box(c.Key("drag-"+task.ID)).Size(24, 28).Radius(6).Center().
				Cursor(ui.CursorGrab).Tooltip("拖动排序").Drag(task.ID)
			grip.Children(func() {
				ui.Icon(c, IconMove).Size(14, 14).TextColor(p.Ink4)
			})
		}
		if l.canPlan(task) {
			when := key(iconBtn(c.Key("plan-"+task.ID), IconCalendar, "安排 "+task.Title, l.planName(task), p).Size(28, 28))
			if when.Clicked() {
				a.openPlan(task)
			}
			if a.plan.task == task.ID {
				a.renderPlan(c, when, task, l, p)
			}
		}
		if key(iconBtn(c.Key("step-"+task.ID), IconAdd, "加步骤 "+task.Title, "添加步骤", p).Size(28, 28)).Clicked() {
			a.toggleStepField(task.ID)
		}
		open := a.moreTaskID == task.ID
		key(iconBtn(c.Key("more-"+task.ID), IconMore, "更多 "+task.Title, "更多", p).Size(28, 28)).
			PopoverMenuButton(func(m *ui.Menu) { a.taskMenu(c, m, task, l) },
				ui.PopoverMenuButtonOptions{At: ui.AnchorBottomEnd, Self: ui.AnchorTopEnd, Open: &open})
		if open {
			a.moreTaskID = task.ID
		} else if a.moreTaskID == task.ID {
			a.moreTaskID = ""
		}
	})
}

// foldable reports whether a task has something below its line.
func foldable(task store.Task) bool { return len(task.Subtasks) > 0 || task.Note != "" }

// foldBadge counts a task's steps, or says that it has a note, and folds them away.
func (a *App) foldBadge(c *ui.Context, task store.Task, p Palette) ui.Element {
	done := 0
	for _, s := range task.Subtasks {
		if s.Done {
			done++
		}
	}
	what, text := "步骤", fmt.Sprintf("%d/%d", done, len(task.Subtasks))
	bg, fg := p.AccentSoft, p.BlueDeep
	switch {
	case len(task.Subtasks) == 0:
		what, text = "备注", "备注"
	case done == len(task.Subtasks):
		bg, fg = p.DoneBadgeBg, p.DoneBadgeInk
	}
	folded := a.collapsed[task.ID]
	icon, tip := IconDown, "收起"+what
	if folded {
		icon, tip = IconRight, "展开"+what
	}
	b := ui.ButtonBase(c.Key("steps-"+task.ID)).Height(20).Padding(0, 8, 0, 6).Radius(999).Background(bg).
		Label(tip + " " + task.Title).Tooltip(tip).Expanded(!folded)
	b.Children(func() {
		ui.Row(c).Gap(3).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icon).Size(10, 10).TextColor(fg)
			ui.Text(c, text).FontSize(11).FontWeight(700).FontFeatures("tnum").TextColor(fg).SingleLine()
		})
	})
	if b.Clicked() {
		a.foldTask(task.ID)
	}
	return b
}

func (a *App) renderTitleEditor(c *ui.Context, task store.Task, p Palette) {
	in := ui.TextInput(c.Key("edit-task-"+task.ID), &a.editingTaskVal).FontSize(16).AutoFocus().Grow(1).Label("修改任务标题")
	save := primaryBtn(c, "保存", 13, p).Height(30)
	cancel := ui.Button(c, "取消").Height(30).Padding(0, 12).FontSize(13)
	switch {
	case in.Submitted() || save.Clicked():
		a.settleEdits()
	case cancel.Clicked():
		a.editingTaskID = ""
	default:
		return
	}
	a.focusTaskID = task.ID
}

// renderSteps lists the steps of a task, with a field for a new one, along a line on the left.
func (a *App) renderSteps(c *ui.Context, task store.Task, key func(ui.Element) ui.Element, p Palette) {
	ui.Column(c).Margin(4, 0, 0, 41).Padding(2, 0, 2, 22).
		BorderWidth(0, 0, 0, 1).BorderColor(p.Line).Gap(6).Children(func() {
		for _, sub := range task.Subtasks {
			a.renderStep(c, task, sub, key, p)
		}
		if a.subAddTaskID != task.ID {
			return
		}
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			in := ui.TextInput(c.Key("sub-add-"+task.ID), &a.subAddDraft).FontSize(14).Placeholder("输入步骤，回车添加").AutoFocus().Grow(1).Label("新步骤")
			add := primaryBtn(c, "添加", 12, p).Height(28)
			cancel := ui.Button(c, "取消").Height(28).Padding(0, 12).FontSize(12)
			if in.Submitted() || add.Clicked() {
				if a.Todo.AddSubtask(task.ID, a.subAddDraft) != nil {
					a.subAddDraft = ""
				}
			} else if cancel.Clicked() {
				a.subAddTaskID, a.subAddDraft = "", ""
				a.focusTaskID = task.ID
			}
		})
	})
}

func (a *App) renderStep(c *ui.Context, task store.Task, sub store.Subtask, key func(ui.Element) ui.Element, p Palette) {
	name := task.ID + "/" + sub.ID
	row := ui.Row(c.Key("sub-"+sub.ID)).FillWidth().Gap(9).Padding(2, 4).Radius(6).AlignItems(ui.Center)
	inUse := row.Hovered() || a.keyTaskID == task.ID && row.FocusWithin()
	remove := func() {
		undo, ok := a.Todo.DeleteSubtask(task.ID, sub.ID)
		if !ok {
			return
		}
		a.focusTaskID = task.ID
		a.undoable(c, "已删除步骤「"+shorten(sub.Title)+"」", func() { undo() })
	}
	edit := func() {
		a.settleEdits()
		a.editingSubKey, a.editingSubVal = name, sub.Title
	}
	if a.editingSubKey != name && a.keyTaskID == task.ID {
		// Taken here, they don't reach the task.
		if row.Shortcut(0, ui.KeyF2) {
			edit()
		}
		if row.Shortcut(0, ui.KeyDelete) {
			remove()
		}
	}
	row.Children(func() {
		cb := key(a.circleCheck(c.Key("scb-"+sub.ID), "", sub.Done, 20, "步骤 "+sub.Title, p))
		if cb.Clicked() {
			done, _, _ := a.Todo.ToggleSubtask(task.ID, sub.ID)
			a.markStatsDirty()
			if done {
				a.settleTask(task.ID)
				a.sayDoneToday(c, task, sub.ID)
			}
		}
		if a.editingSubKey == name {
			in := ui.TextInput(c.Key("sed-"+sub.ID), &a.editingSubVal).FontSize(14).AutoFocus().Grow(1).Label("修改步骤")
			save := primaryBtn(c, "保存", 12, p).Height(26).Padding(0, 10)
			cancel := ui.Button(c, "取消").Height(26).Padding(0, 10).FontSize(12)
			switch {
			case in.Submitted() || save.Clicked():
				a.settleEdits()
			case cancel.Clicked():
				a.editingSubKey = ""
			default:
				return
			}
			a.focusTaskID = task.ID
			return
		}
		text := ui.Text(c, sub.Title).FontSize(14).Grow(1).MinWidth(0).MaxLines(2).TextColor(p.Ink2)
		if sub.Done {
			text.TextColor(p.Ink3).Strikethrough()
		}
		if text.DoubleClicked() {
			edit()
		}
		// They keep their room, for the text not to move under the pointer.
		buttons := ui.Row(c).Gap(2).Height(24).Shrink(0)
		if !inUse {
			buttons.Invisible()
		}
		buttons.Children(func() {
			if key(iconBtn(c, IconEdit, "修改步骤 "+sub.Title, "修改步骤", p).Size(24, 24)).Clicked() {
				edit()
			}
			if key(iconBtn(c, IconDelete, "删除步骤 "+sub.Title, "删除步骤", p).Size(24, 24)).Clicked() {
				remove()
			}
		})
	})
}

// toggleTask checks a task off, or opens it again. For the keyboard, which would be left without its
// place as the line goes to the finished ones, the next task takes its turn.
func (a *App) toggleTask(c *ui.Context, task store.Task, byKey bool) {
	a.settleTask(task.ID)
	next := a.neighbour(task.ID)
	done, ok := a.Todo.ToggleTask(task.ID)
	if !ok {
		return
	}
	if done {
		a.checkRippleID = task.ID
		a.checkRippleAt = time.Now()
		a.stageSea.PulseTaskWave(a.now())
		a.sayDoneToday(c, task, "")
	}
	if byKey {
		a.goToTask(next)
	}
	a.markStatsDirty()
}

// sayDoneToday tells where a task has gone that is done without having had a day. step is the one that was the
// last to do, or "".
func (a *App) sayDoneToday(c *ui.Context, task store.Task, step string) {
	if a.Todo.ViewDay() != dateutil.Someday {
		return
	}
	today := a.Todo.TodayKey()
	a.Timer.MoveTask(task.ID, today)
	a.undoable(c, "已完成「"+shorten(task.Title)+"」，记在今天", func() {
		if a.Todo.NotDone(today, task.ID) {
			a.Todo.ToggleSubtaskInDay(dateutil.Someday, task.ID, step)
			a.Timer.MoveTask(task.ID, dateutil.Someday)
		}
		a.markStatsDirty()
	})
}

func (a *App) deleteTask(c *ui.Context, task store.Task) {
	a.settleTask(task.ID) // for the undo
	day, next, byKey := a.Todo.ViewDay(), a.neighbour(task.ID), a.keyTaskID == task.ID
	removed, idx, ok := a.Todo.DeleteTask(task.ID)
	if !ok {
		return
	}
	if byKey {
		a.goToTask(next)
	}
	a.markStatsDirty()
	a.undoable(c, "已删除「"+shorten(task.Title)+"」", func() {
		a.Todo.RestoreTask(day, removed, idx)
		a.markStatsDirty()
	})
}

// neighbour returns the open task below id in the list in view, or else above it, or "".
func (a *App) neighbour(id string) string {
	tasks := a.Todo.Tasks()
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.ID == id })
	if i < 0 {
		return ""
	}
	above := slices.Clone(tasks[:i])
	slices.Reverse(above)
	for _, t := range slices.Concat(tasks[i+1:], above) {
		if !t.Done {
			return t.ID
		}
	}
	return ""
}

// goToTask moves the keyboard to a task of the list in view, or to the field for a new one without any.
func (a *App) goToTask(id string) {
	a.focusTaskID, a.focusNewTask = id, id == ""
}

// taskBeside returns the task that is next to id, above it for -1 and below it for 1, among the open or
// the finished ones as it is itself.
func (a *App) taskBeside(id string, by int) string {
	tasks := a.Todo.Tasks()
	i := slices.IndexFunc(tasks, func(t store.Task) bool { return t.ID == id })
	for j := i + by; i >= 0 && j >= 0 && j < len(tasks); j += by {
		if tasks[j].Done == tasks[i].Done {
			return tasks[j].ID
		}
	}
	return ""
}

func (a *App) shiftTask(id string, by int) {
	if beside := a.taskBeside(id, by); beside != "" {
		a.Todo.MoveTask(id, beside, by > 0)
	}
}

// comesBefore reports whether task x is above task y in the list in view.
func (a *App) comesBefore(x, y string) bool {
	for _, t := range a.Todo.Tasks() {
		if t.ID == x || t.ID == y {
			return t.ID == x
		}
	}
	return false
}

func (a *App) foldTask(id string) {
	a.settleTask(id)
	a.collapsed[id] = !a.collapsed[id]
	a.saveTodoViewPrefs()
}

// settleTask is settleEdits for one task, which is about to go out of sight. What is being chosen for it goes too.
func (a *App) settleTask(id string) {
	withStep, _, _ := strings.Cut(a.editingSubKey, "/")
	if slices.Contains([]string{a.editingTaskID, withStep, a.subAddTaskID, a.noteTaskID}, id) {
		a.settleEdits()
	}
	if a.plan.task == id {
		a.plan = planAsk{}
	}
}

func (a *App) startTitle(task store.Task) {
	a.settleEdits()
	a.editingTaskID, a.editingTaskVal = task.ID, task.Title
}

func (a *App) toggleStepField(id string) {
	open := a.subAddTaskID == id
	a.settleEdits()
	a.subAddTaskID, a.subAddDraft = "", ""
	if !open {
		a.subAddTaskID = id
		delete(a.collapsed, id)
	}
}

// settleEdits takes over a title, a step or a note that is still being typed. It runs when the user turns to
// something else: only Escape and 取消 throw away what was typed.
func (a *App) settleEdits() {
	if id := a.editingTaskID; id != "" {
		a.Todo.SetTaskTitle(id, a.editingTaskVal)
		a.editingTaskID = ""
	}
	if task, step, ok := strings.Cut(a.editingSubKey, "/"); ok {
		a.Todo.SetSubTitle(task, step, a.editingSubVal)
		a.editingSubKey = ""
	}
	if id := a.subAddTaskID; id != "" {
		a.Todo.AddSubtask(id, a.subAddDraft)
		a.subAddTaskID, a.subAddDraft = "", ""
	}
	if id := a.noteTaskID; id != "" {
		a.Todo.SetTaskNote(id, a.noteDraft)
		a.noteTaskID = ""
	}
}

// alarmPromise says when the alarm of a task in the list in view rings.
func (a *App) alarmPromise(task store.Task) string {
	day, now := a.Todo.ViewDay(), a.now()
	past, repeats := day == a.Todo.TodayKey() && task.Alarm <= now.Format("15:04"), a.repeatOf(task) != nil
	if again := a.snoozed(task); again != "" {
		return again + " 再提醒一次，原定 " + task.Alarm
	}
	switch {
	case repeats && past:
		return "以后每次都在 " + task.Alarm + " 提醒，今天的已经过了"
	case repeats:
		return "每次都在 " + task.Alarm + " 提醒"
	case past:
		return "今天的 " + task.Alarm + " 已经过了，不会再响"
	}
	return dayName(day, now) + " " + task.Alarm + " 提醒"
}

// shorten cuts a title for a message, which has one line.
func shorten(title string) string {
	const most = 16
	if r := []rune(title); len(r) > most {
		return string(r[:most-1]) + "…"
	}
	return title
}
