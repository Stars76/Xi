package uiapp

import (
	"slices"
	"strings"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// The repeating tasks, on their page of the settings. The time to remind of one is typed after its title, as it is for a
// task of the list.

const newDaily = "+" // the field for a new one, among the places for the keyboard

func (a *App) renderDailies(c *ui.Context, p Palette) {
	ui.Column(c).FillWidth().Padding(12, 0, 14, 0).Gap(8).Children(func() {
		ui.Text(c, "到了那天自动出现在今日事里，没做完就留到下一次。可以写成一句话，如“每周一倒垃圾 21:00”。").
			FontSize(13).TextColor(p.Ink3)
		for _, dt := range a.Todo.DailyConfig().Tasks {
			ruled(c.Key("dt-"+dt.ID), p).Children(func() {
				if a.editingDid == dt.ID {
					a.renderDailyEditor(c, dt, p)
				} else {
					a.renderDailyRow(c, dt, p)
				}
			})
		}
		ui.Row(c.Key("daily-new")).FillWidth().Margin(6, 0, 0, 0).Gap(8).Children(func() {
			in := ui.TextInput(c.Key("daily-new-in"), &a.newDailyDraft).Height(40).FontSize(14).Placeholder("例如：睡前读十分钟书").Grow(1).Label("新重复任务")
			if a.focusDaily == newDaily {
				a.focusDaily = ""
				in.Focus()
			}
			add := outlineBtn(c, "添加", 13, p).Height(40).Padding(0, 16)
			if in.Submitted() || add.Clicked() {
				a.addDaily()
			}
		})
		if a.newDailyDays.follows {
			a.newDailyDays.follow(a.Todo.TodayKey())
		}
		a.renderRepeatPicker(c.Key("daily-new-days"), &a.newDailyDays, false, p)
	})
}

// addDaily adds what is in the field for a new repeating task.
func (a *App) addDaily() {
	title, alarm := dateutil.CutAlarm(a.newDailyDraft)
	on := a.newDailyDays.repeat(a.Todo.TodayKey())
	if p := dateutil.ReadPhrase(a.newDailyDraft, "", a.now()); p.Day == "" && p.Words() { // "每周一倒垃圾 晚上9点"
		title, alarm = p.Title, p.Alarm
		if p.Repeat != nil {
			on = p.Repeat
		}
	}
	dt := a.Todo.AddDaily(title, *on)
	if dt == nil {
		return
	}
	if alarm != "" {
		a.Todo.SetDailyAlarm(dt.ID, alarm)
	}
	a.newDailyDraft, a.newDailyDays = "", pickOf(&dateutil.Repeat{}, a.Todo.TodayKey())
	a.markStatsDirty()
}

func (a *App) renderDailyRow(c *ui.Context, dt store.DailyTemplate, p Palette) {
	row := ui.Row(c.Key("row")).FillWidth().MinHeight(46).Padding(10, 6).Radius(7).Transition(colorFadeFast).Gap(8).
		AlignItems(ui.Center).Focusable().Label("重复任务 " + dt.Title).Description(repeatLabel(dt.Repeat) + " " + dt.Alarm)
	if a.focusDaily == dt.ID {
		a.focusDaily = ""
		row.Focus()
	}
	edit := func() {
		a.mistake = mistake{}
		a.editingDid = dt.ID
		a.editingDVal = strings.TrimSpace(dt.Title + " " + dt.Alarm)
		a.editingDDays = pickOf(&dt.Repeat, a.Todo.TodayKey())
	}
	remove := func(byKey bool) { a.removeDaily(c, dt, byKey) }
	if row.Shortcut(0, ui.KeyF2) || row.Shortcut(0, ui.KeyEnter) {
		edit()
	}
	if row.Shortcut(0, ui.KeyDelete) {
		remove(true)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item("修改").Shortcut(0, ui.KeyF2).Chosen() {
			edit()
		}
		if m.Item("删除").Shortcut(0, ui.KeyDelete).Chosen() {
			remove(false)
		}
	})
	inUse := row.Hovered() || row.FocusWithin()
	if inUse {
		row.Background(p.AccentSoft)
	}
	row.Children(func() {
		ui.Text(c, dt.Title).FontSize(14).FontWeight(500).TextColor(p.Ink).Grow(1)
		if inUse {
			if iconBtn(c, IconEdit, "修改重复任务 "+dt.Title, "修改（F2）", p).Size(26, 26).Clicked() {
				edit()
			}
			if del := iconBtn(c, IconDelete, "删除重复任务 "+dt.Title, "删除（Delete）", p).Size(26, 26); del.Clicked() {
				remove(del.FocusVisible())
			}
		}
		if dt.Alarm != "" {
			badgeChip(c, dt.Alarm, p.CreditBg, p.Ink2, ui.Transparent).Tooltip("到时提醒")
		}
		badgeChip(c, repeatLabel(dt.Repeat), p.AccentSoft, p.BlueDeep, ui.Transparent)
	})
}

func (a *App) renderDailyEditor(c *ui.Context, dt store.DailyTemplate, p Palette) {
	ui.Column(c.Key("editor")).FillWidth().Padding(10, 6).Radius(7).Background(p.AccentSoft).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			in := ui.TextInput(c.Key("dted-"+dt.ID), &a.editingDVal).AutoFocus().Grow(1).Label("编辑重复任务").Placeholder("标题，后面可以写上提醒时间")
			save := primaryBtn(c, "保存", 12, p).Padding(4, 10)
			if in.Submitted() || save.Clicked() {
				a.saveDaily(dt)
			}
			if ui.Button(c, "取消").Padding(4, 10).FontSize(12).Clicked() {
				a.editingDid, a.focusDaily = "", dt.ID
			}
		})
		a.renderMistake(c, a.editingDVal, p)
		a.renderRepeatPicker(c.Key("dted-days"), &a.editingDDays, false, p)
	})
}

// saveDaily saves the repeating task being edited, dt, with the title, the time and the days in its fields.
func (a *App) saveDaily(dt store.DailyTemplate) {
	title, alarm := dateutil.CutAlarm(a.editingDVal)
	if title == "" {
		a.mistake = mistake{a.editingDVal, "请写上要做什么"}
		return
	}
	busy := ""
	if ref := a.Timer.Snapshot().Timer.Task; ref != nil {
		busy = ref.ID
	}
	if on := a.editingDDays.repeat(a.Todo.TodayKey()); !dt.Same(*on) {
		on.From = dt.From
		a.Todo.SetDailyRepeat(dt.ID, *on, busy)
	}
	a.Todo.RenameDaily(dt.ID, title)
	if alarm != dt.Alarm {
		a.Todo.SetDailyAlarm(dt.ID, alarm)
	}
	a.editingDid, a.focusDaily = "", dt.ID
	a.markStatsDirty()
}

// removeDaily has a repeating task come no more. Whoever works by keyboard goes on from the one below it.
func (a *App) removeDaily(c *ui.Context, dt store.DailyTemplate, byKey bool) {
	tasks := a.Todo.DailyConfig().Tasks
	i := slices.IndexFunc(tasks, func(t store.DailyTemplate) bool { return t.ID == dt.ID })
	undo, ok := a.Todo.RemoveDaily(dt.ID)
	if !ok {
		return
	}
	if byKey {
		switch {
		case i+1 < len(tasks):
			a.focusDaily = tasks[i+1].ID
		case i > 0:
			a.focusDaily = tasks[i-1].ID
		default:
			a.focusDaily = newDaily
		}
	}
	a.undoable(c, "「"+shorten(dt.Title)+"」以后不再出现", func() {
		undo()
		a.markStatsDirty()
	})
}
