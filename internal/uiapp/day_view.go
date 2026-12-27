package uiapp

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/notes"
	"github.com/Stars76/Xi/internal/stats"
	"github.com/Stars76/Xi/internal/store"
	"github.com/egoist/mygo/ui"
)

// The day page of the statistics: its timeline, and what can be done with the times on it. A block of the
// timeline stands for rounds of the clock, or for a time the user entered by hand.

const (
	tlHourHeight   = float32(60)
	tlMinBlockH    = float32(22) // one line of text
	tlVertGap      = float32(3)
	tlMinVisualMin = 25 // what the least block covers; rounds of 25 minutes in a row stay below each other
	tlPadTop       = float32(12)
	tlPadBottom    = float32(28)
	tlAxis         = float32(58) // where the lines begin, beside the hours
)

const (
	formAdd    = "add"    // enter a time by hand
	formManual = "manual" // change one
	formTimes  = "times"  // show rounds at another time
)

// timeForm is the form under the timeline.
type timeForm struct {
	kind              string
	key               string // of the block it is about
	id                string // of the time entered by hand
	until             string // see store.TimelineEdit
	title, start, end string
	fresh             bool // it takes the keyboard on the next frame
}

// typed is all that is in its fields.
func (f *timeForm) typed() string { return f.title + "|" + f.start + "|" + f.end }

func (a *App) openTimeForm(f timeForm) {
	f.fresh = true
	a.mistake = mistake{}
	a.tlForm, a.tlFormOpen = f, true
}

// closeTimeForm puts the form away, and the keyboard to where it came from.
func (a *App) closeTimeForm() {
	a.tlFormOpen, a.tlFocusAdd = false, true
}

// showDay turns the day page to a day.
func (a *App) showDay(day string) {
	a.tlDayKey, a.tlScrolledDay = day, ""
	a.tlActionKey, a.tlFormOpen = "", false
}

// openDay opens the statistics on the timeline of a day, with one of its blocks chosen if key names one.
func (a *App) openDay(day, key string) {
	a.navigate("stats")
	a.statsTab = 0
	a.showDay(day)
	a.tlActionKey = key
}

// dayWords says how long the focus of day was, as every page counts it, and what is or is not in that.
func (a *App) dayWords(day string) string {
	minutes, rounds := a.focusTime(day)
	ov := a.loadOverrides()
	byHand, cut := 0, 0
	for _, h := range stats.WithManual(a.Store.HistoryBetween(day, day), &ov) {
		switch {
		case h.Day != day || h.Phase != "focus":
		case h.Result == "manual":
			byHand += h.PlannedMinutes
		case h.Result == "abandoned":
			cut += h.ActualMinutes
		}
	}
	words := fmt.Sprintf("专注 %d 分钟 · %d 轮", minutes, rounds)
	if byHand > 0 {
		words += fmt.Sprintf(" · 含补录 %d 分钟", byHand)
	}
	if cut > 0 {
		words += fmt.Sprintf(" · 另有中断 %d 分钟", cut)
	}
	return words
}

// setEdit puts e in the place of the change to the block key, nil for none, and returns the one before.
func (a *App) setEdit(key string, e *store.TimelineEdit) (before *store.TimelineEdit) {
	ov := a.loadOverrides()
	edits := slices.Clone(ov.Edits)
	i := slices.IndexFunc(edits, func(e store.TimelineEdit) bool { return e.Key == key })
	switch {
	case i >= 0 && e == nil:
		before, edits = &ov.Edits[i], slices.Delete(edits, i, i+1)
	case i >= 0:
		before, edits[i] = &ov.Edits[i], *e
	case e != nil:
		edits = append(edits, *e)
	}
	ov.Edits = edits
	a.saveOverrides(ov)
	return before
}

// setManual does the same with a time entered by hand.
func (a *App) setManual(id string, m *store.ManualBlock) (before *store.ManualBlock) {
	ov := a.loadOverrides()
	manual := slices.Clone(ov.Manual)
	i := slices.IndexFunc(manual, func(m store.ManualBlock) bool { return m.ID == id })
	switch {
	case i >= 0 && m == nil:
		before, manual = &ov.Manual[i], slices.Delete(manual, i, i+1)
	case i >= 0:
		before, manual[i] = &ov.Manual[i], *m
	case m != nil:
		manual = append(manual, *m)
	}
	ov.Manual = manual
	a.saveOverrides(ov)
	return before
}

func (a *App) removeManual(c *ui.Context, id string) {
	m := a.setManual(id, nil)
	if m == nil {
		return
	}
	a.tlActionKey = ""
	a.undoable(c, "已删除补录「"+shorten(m.Title)+"」", func() { a.setManual(id, m) })
}

func (a *App) hideBlock(c *ui.Context, b stats.TimelineBlock) {
	hidden := true
	e := store.TimelineEdit{Key: b.Key}
	if i := slices.IndexFunc(a.loadOverrides().Edits, func(e store.TimelineEdit) bool { return e.Key == b.Key }); i >= 0 {
		e = a.loadOverrides().Edits[i]
	}
	e.Hidden, e.Until = &hidden, b.Until()
	before := a.setEdit(b.Key, &e)
	a.tlActionKey = ""
	a.undoable(c, "已隐藏「"+shorten(b.Title)+"」，时长仍然计入", func() { a.setEdit(b.Key, before) })
}

func (a *App) showHidden(c *ui.Context, keys []string) {
	for _, e := range a.loadOverrides().Edits {
		if !slices.Contains(keys, e.Key) {
			continue
		}
		e.Hidden = nil
		if e.Start == "" && e.End == "" {
			a.setEdit(e.Key, nil)
		} else {
			a.setEdit(e.Key, &e)
		}
	}
	c.Toast(fmt.Sprintf("已恢复隐藏的 %d 个时段", len(keys)))
}

// deleteBlock deletes what a block stands for.
func (a *App) deleteBlock(c *ui.Context, b stats.TimelineBlock) {
	if b.Result == "manual" {
		a.removeManual(c, b.ID)
	} else {
		a.deleteFocusHistory(c, b.Records, b.Title)
	}
}

// saveTimeForm takes over what is in the form, or says what is wrong with it.
func (a *App) saveTimeForm(c *ui.Context) {
	f, day := &a.tlForm, a.tlDayKey
	start, ok1 := dateutil.NormalizeAlarm(f.start)
	end, ok2 := dateutil.NormalizeEnd(f.end)
	title := strings.TrimSpace(f.title)
	wrong := ""
	switch {
	case !ok1 || !ok2:
		wrong = "时间请写成 9:30 或 21:05 这样"
	case end <= start:
		wrong = "结束时间要晚于开始时间"
	case title == "" && f.kind != formTimes:
		wrong = "请填写做了什么"
	}
	if wrong != "" {
		a.mistake = mistake{f.typed(), wrong}
		return
	}
	span := fmt.Sprintf("%s–%s「%s」", start, end, shorten(title))
	switch f.kind {
	case formTimes:
		key := f.key
		before := a.setEdit(key, &store.TimelineEdit{Key: key, Start: start, End: end, Until: f.until})
		a.undoable(c, "已改为 "+span, func() { a.setEdit(key, before) })
	default:
		id := cmp.Or(f.id, store.RandID("m"))
		before := a.setManual(id, &store.ManualBlock{ID: id, Day: day, Start: start, End: end, Title: title})
		msg := "已补录 " + span
		if before != nil {
			msg = "已改为 " + span
		}
		a.undoable(c, msg, func() { a.setManual(id, before) })
		a.tlActionKey = ""
	}
	a.closeTimeForm()
	if from, ok := stats.ToMin(start); ok {
		a.scrollToMinute(from)
	}
}

// scrollToMinute brings that time of the day to the upper part of the timeline.
func (a *App) scrollToMinute(min int) {
	a.tlScroll.Y = max(0, tlPadTop+float32(min-45)/60*tlHourHeight)
}

func (a *App) renderDayTimelineTab(c *ui.Context, p Palette) {
	blocks, hidden := a.dayTimelineCached(a.tlDayKey)

	// Once for each day, scroll to the first block, or to an hour and a half ago.
	if a.tlScrolledDay != a.tlDayKey {
		a.tlScrolledDay = a.tlDayKey
		from := 8 * 60
		if len(blocks) > 0 {
			from = blocks[0].StartMin
		} else if a.tlDayKey == a.Todo.TodayKey() {
			now := a.now().Local()
			from = now.Hour()*60 + now.Minute() - 45
		}
		a.scrollToMinute(from)
	}

	ui.Column(c).Grow(1).MinHeight(0).Gap(12).Children(func() {
		ui.Column(c.Key("tl-card")).Grow(1).MinHeight(200).Padding(12, 16, 16, 16).Radius(16).
			Background(p.Paper).Border(1, p.Line).Shadow(0, 8, 24, -10, ui.RGBA(0, 46, 88, 0.14)).Gap(10).Children(func() {
			a.renderDayNav(c, len(blocks) > 0, p)
			a.renderSchedule(c, blocks, p)
		})
		foot := ui.Column(c.Key("tl-foot")).FillWidth().Gap(12)
		a.keepClear(c, foot)
		foot.Children(func() {
			if i := slices.IndexFunc(blocks, func(b stats.TimelineBlock) bool { return b.Key == a.tlActionKey }); i >= 0 {
				a.renderBlockStrip(c, blocks[i], p)
			}
			if a.tlFormOpen {
				a.renderTimeForm(c, p)
			}
			a.renderDayActions(c, blocks, hidden, p)
		})
	})
}

func (a *App) renderDayNav(c *ui.Context, some bool, p Palette) {
	today := a.Todo.TodayKey()
	ui.Row(c).FillWidth().Padding(0, 0, 10, 0).BorderWidth(0, 0, 1, 0).BorderColor(p.Line).
		Gap(8).AlignItems(ui.Center).Children(func() {
		if iconBtn(c, IconLeft, "时间轴前一天", "前一天", p).Clicked() {
			a.showDay(dateutil.ShiftDay(a.tlDayKey, -1))
		}
		label := dateutil.DayLabel(a.tlDayKey, a.now().Year()) + " " + dateutil.WeekdayLabel(a.tlDayKey)
		if a.tlDayKey == today {
			label += " · 今天"
		}
		ui.Text(c, label).Font(FontMono).FontSize(13).FontWeight(600).TextColor(p.Ink).Padding(0, 6).SingleLine().Shrink(0)
		if iconBtn(c, IconRight, "时间轴后一天", "后一天", p).Disabled(a.tlDayKey >= today).Clicked() {
			a.showDay(dateutil.ShiftDay(a.tlDayKey, 1))
		}
		if a.tlDayKey != today && ui.Button(c, "今天").Height(28).Padding(0, 12).Radius(8).FontSize(12).Clicked() {
			a.showDay(today)
		}
		words := a.dayWords(a.tlDayKey)
		if minutes, _ := a.focusTime(a.tlDayKey); !some && minutes == 0 {
			words = "当日暂无时段记录"
		}
		ui.Text(c, words).FontSize(12).FontFeatures("tnum").TextColor(p.Ink3).Grow(1).TextAlign(ui.End).SingleLine()
	})
}

// renderSchedule draws the 24 hours of the day with its blocks, to scroll through.
func (a *App) renderSchedule(c *ui.Context, blocks []stats.TimelineBlock, p Palette) {
	ui.Scroll(c.Key("tl-scroll-"+a.tlDayKey)).TrackScroll(&a.tlScroll).Grow(1).MinHeight(0).
		Radius(12).Background(p.TlBg).Border(1, p.BorderSubtle).Children(func() {
		ui.Box(c).FillWidth().Height(tlHourHeight*24 + tlPadTop + tlPadBottom).Draw(func(pt *ui.Painter, r ui.Rect) {
			axis, top, right := r.X+tlAxis, r.Y+tlPadTop, r.X+r.W-12
			night := func(from, hours float32) {
				pt.Fill(ui.Rect{X: axis, Y: top + from*tlHourHeight, W: max(0, right-axis), H: hours * tlHourHeight}, p.TlNight, 0)
			}
			night(0, 6)
			night(22, 2)
			pt.Line(axis, top, axis, top+24*tlHourHeight, 1, p.TlGridMajor)
			for h := range 24 {
				y := top + float32(h)*tlHourHeight
				line, ink := p.TlGrid, p.Ink4
				if h%6 == 0 {
					line, ink = p.TlGridMajor, p.Ink2
				}
				pt.Line(axis, y, right, y, 1, line)
				pt.Text(r.X+12, y-5, fmt.Sprintf("%02d:00", h), 10.5, ink)
			}
			if a.tlDayKey == a.Todo.TodayKey() {
				now := a.now().Local()
				y := top + float32(now.Hour()*60+now.Minute())/60*tlHourHeight
				pt.Line(axis-4, y, right, y, 2, p.TlNow)
				pt.Fill(ui.Rect{X: axis - 7, Y: y - 4, W: 8, H: 8}, p.TlNow, 999)
			}
		}).Children(func() {
			// The blocks stay clear of the hours at the side.
			ui.Box(c).Absolute().Top(tlPadTop).Bottom(tlPadBottom).Left(tlAxis + 6).Right(14).Children(func() {
				for _, b := range blocks {
					a.renderBlock(c, b, p)
				}
			})
		})
	})
}

// blockLength is the length of a block with what kind it is.
func blockLength(b stats.TimelineBlock) string {
	switch b.Result {
	case "abandoned":
		return fmt.Sprintf("中断 %d分", b.Minutes)
	case "manual":
		return fmt.Sprintf("补录 %d分", b.Minutes)
	}
	return fmt.Sprintf("%d分", b.Minutes)
}

func blockSpan(b stats.TimelineBlock) string {
	return stats.ToHhmm(b.StartMin) + "–" + stats.ToHhmm(b.EndMin)
}

func (a *App) renderBlock(c *ui.Context, b stats.TimelineBlock, p Palette) {
	cols := max(1, b.Cols)
	width := 100 / float32(cols)
	height := max(tlMinBlockH, float32(b.EndMin-b.StartMin)/60*tlHourHeight-tlVertGap)
	bg, border, accent, ink, timeInk := p.TlBlockBg, p.TlBlockBorder, p.Blue, p.Ink2, p.BlueDeep
	if b.Result == "abandoned" {
		bg, border, accent, ink, timeInk = p.TlWarnBg, p.TlWarnBorder, p.Warn, p.WarnInk, p.RolledInk
	}
	chosen := a.tlActionKey == b.Key
	place := ui.Box(c.Key("tlwrap-"+b.Key)).Absolute().Top(float32(b.StartMin)/60*tlHourHeight).
		LeftPercent(float32(b.Col)*width).WidthPercent(width).Height(height).Padding(0, 4, 0, 0).ZIndex(1)
	lit := place.Hovered() || place.FocusWithin() || chosen
	if lit {
		place.ZIndex(5)
	}
	place.Children(func() {
		card := ui.Row(c).Fill().Radius(8).Background(bg).Border(1, border).Shadow(0, 1, 3, 0, ui.RGBA(0, 46, 88, 0.06)).
			Transition(cardFadeFast).Clip().AlignItems(ui.Stretch)
		if lit {
			card.Background(p.Paper).Border(1, p.Blue).Shadow(0, 6, 16, 0, ui.RGBA(0, 46, 88, 0.14))
		}
		card.Children(func() {
			ui.Box(c).Width(3).FillHeight().Background(accent)
			// The button to choose the block, beside the one to delete it.
			pick := ui.ButtonBase(c.Key("tlblk")).Grow(1).FillHeight().MinWidth(0).Padding(2, 8).Label(b.Title).
				Description(blockSpan(b) + "，" + blockLength(b)).Tooltip(blockSpan(b) + " · " + b.Title + " · " + blockLength(b))
			pick.Children(func() {
				start, title := stats.ToHhmm(b.StartMin), func(size float32) ui.Element {
					return ui.Text(c, b.Title).FontSize(size).FontWeight(600).TextColor(ink).SingleLine()
				}
				clock := func(text string, size float32) {
					ui.Text(c, text).Font(FontMono).FontSize(size).FontWeight(600).TextColor(timeInk).SingleLine()
				}
				switch {
				case cols >= 2 && height >= 44: // room for two lines
					ui.Column(c).Fill().Justify(ui.Center).Gap(1).Children(func() {
						ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
							clock(start, 10.5)
							ui.Spacer(c)
							if cols == 2 {
								ui.Text(c, blockLength(b)).FontSize(10).FontFeatures("tnum").TextColor(p.Ink3).SingleLine()
							}
						})
						title(11.5)
					})
				case cols >= 3: // room for little more than the title
					ui.Row(c).Fill().AlignItems(ui.Center).Children(func() { title(11).Grow(1) })
				case cols == 2:
					ui.Row(c).Fill().Gap(6).AlignItems(ui.Center).Children(func() {
						clock(start, 10.5)
						title(11.5).Grow(1)
					})
				default:
					ui.Row(c).Fill().Gap(8).AlignItems(ui.Center).Children(func() {
						clock(blockSpan(b), 11)
						title(12).Grow(1)
						ui.Text(c, blockLength(b)).FontSize(11).FontFeatures("tnum").TextColor(p.Ink3).SingleLine()
					})
				}
			})
			if pick.Clicked() {
				if chosen {
					a.tlActionKey = ""
				} else {
					a.tlActionKey = b.Key
				}
			}
			if !lit {
				return
			}
			ui.Row(c.Key("tldel")).FillHeight().Padding(0, 5, 0, 0).AlignItems(ui.Center).Children(func() {
				del := ui.ButtonBase(c).Size(20, 20).Radius(5).Center().Background(p.DangerSoft).Border(1, p.DangerLine).
					Transition(colorFadeFast).Label("删除时段 " + b.Title).Tooltip("删除（可撤销）")
				if del.Hovered() {
					del.Border(1, p.Danger)
				}
				del.Children(func() { ui.Icon(c, IconDelete).Size(11, 11).TextColor(p.Danger) })
				if del.Clicked() {
					a.tlFocusAdd = del.FocusVisible()
					a.deleteBlock(c, b)
				}
			})
		})
	})
}

// renderBlockStrip shows what can be done with the chosen block.
func (a *App) renderBlockStrip(c *ui.Context, b stats.TimelineBlock, p Palette) {
	ui.Row(c.Key("tl-strip")).FillWidth().Padding(8, 12).Radius(10).Background(p.Surface).Border(1, p.Line).Gap(8).
		AlignItems(ui.Center).Children(func() {
		ui.Textf(c, "已选：%s (%s)", b.Title, blockSpan(b)).FontSize(12.5).FontWeight(600).TextColor(p.Navy).Grow(1).SingleLine()
		// Whoever works by keyboard goes on from the button below once the block is gone.
		act := func(label string, gone bool, do func()) ui.Element {
			btn := ui.Button(c.Key("strip-"+label), label).Padding(4, 10).FontSize(12)
			if btn.Clicked() {
				a.tlFocusAdd = gone && btn.FocusVisible()
				do()
			}
			return btn
		}
		if b.Result == "manual" {
			act("修改补录", false, func() {
				a.openTimeForm(timeForm{kind: formManual, key: b.Key, id: b.ID, title: b.Title,
					start: stats.ToHhmm(b.StartMin), end: stats.ToHhmm(b.EndMin)})
			})
			act("删除补录", true, func() { a.deleteBlock(c, b) }).TextColor(p.Danger)
			return
		}
		act("改起止", false, func() {
			a.openTimeForm(timeForm{kind: formTimes, key: b.Key, until: b.Until(), title: b.Title,
				start: stats.ToHhmm(b.StartMin), end: stats.ToHhmm(b.EndMin)})
		}).Tooltip("只改时间轴上的位置，记录的时长不变")
		act("隐藏", true, func() { a.hideBlock(c, b) }).Tooltip("时间轴上不再显示，时长仍然计入")
		act("删除记录", true, func() { a.deleteBlock(c, b) }).TextColor(p.Danger)
		if b.TaskID != "" {
			act("复制任务记录", false, func() {
				a.copyNote(c, notes.BuildRequest{Kind: "task", TaskID: b.TaskID, TaskDay: cmp.Or(b.TaskDay, a.tlDayKey)})
			})
		}
	})
}

func (a *App) renderTimeForm(c *ui.Context, p Palette) {
	f := &a.tlForm
	first := f.fresh
	f.fresh = false
	field := func(el ui.Element) ui.Element {
		if first {
			el.AutoFocus()
			first = false
		}
		if el.Submitted() {
			a.saveTimeForm(c)
		}
		return el
	}
	ui.Column(c.Key("tl-form")).FillWidth().Padding(10, 12).Radius(12).Background(p.Paper).Border(1, p.Line).
		Shadow(0, 4, 14, 0, ui.RGBA(0, 46, 88, 0.06)).Gap(8).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			if f.kind == formTimes {
				ui.Text(c, "调整时段："+f.title).FontSize(12.5).FontWeight(600).TextColor(p.Navy).Grow(1).SingleLine()
			} else {
				field(ui.TextInput(c.Key("tl-title"), &f.title).Placeholder("做了什么（必填）").Grow(1).Label("时段名称"))
			}
			field(ui.TextInput(c.Key("tl-st"), &f.start).Font(FontMono).Width(74).Placeholder("09:00").Label("开始时间"))
			ui.Text(c, "–").TextColor(p.Ink3)
			field(ui.TextInput(c.Key("tl-en"), &f.end).Font(FontMono).Width(74).Placeholder("10:00").Label("结束时间"))
			if ui.PrimaryButton(c, "保存").Padding(5, 14).FontSize(12.5).Clicked() {
				a.saveTimeForm(c)
			}
			if ui.Button(c, "取消").Padding(5, 14).FontSize(12.5).Clicked() {
				a.closeTimeForm()
			}
		})
		a.renderMistake(c, f.typed(), p)
	})
}

func (a *App) renderDayActions(c *ui.Context, blocks []stats.TimelineBlock, hidden []string, p Palette) {
	var unbound []store.HistoryEntry
	for _, b := range blocks {
		if b.TaskID == "" && b.Result != "manual" {
			unbound = append(unbound, b.Records...)
		}
	}
	plain := func(label string) ui.Element {
		return ui.Button(c.Key("day-"+label), label).Height(34).Padding(0, 12).Radius(9).FontSize(12)
	}
	ui.Row(c.Key("tl-actions")).FillWidth().Padding(12, 0, 0, 0).BorderWidth(1, 0, 0, 0).BorderColor(p.Line).
		Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
		add := ui.PrimaryButton(c.Key("day-add"), "+ 补录时段").Height(34).Padding(0, 14).Radius(9).FontSize(12.5).
			Shadow(0, 4, 12, 0, p.Blue.Alpha(0.22)).Tooltip("记下没有用专注钟的时间")
		if a.tlFocusAdd {
			a.tlFocusAdd = false
			add.Focus()
		}
		if add.Clicked() {
			a.openTimeForm(timeForm{kind: formAdd, start: "09:00", end: "09:30"})
		}
		if len(unbound) > 0 {
			clear := ui.ButtonBase(c.Key("day-unbound")).Height(34).Padding(0, 12).Radius(9).
				Background(p.DangerSoft).Border(1, p.DangerLine).Transition(colorFadeFast).
				Label("清空当日未定任务").Tooltip("删除当日所有未定任务的专注记录（可撤销）")
			if clear.Hovered() {
				clear.Border(1, p.Danger)
			}
			clear.Children(func() {
				ui.Textf(c, "清空未定 (%d)", len(unbound)).FontSize(12).FontWeight(600).TextColor(p.Danger).SingleLine()
			})
			if clear.Clicked() {
				a.tlFocusAdd = clear.FocusVisible()
				a.deleteFocusHistory(c, unbound, "当日全部未定任务")
			}
		}
		if len(hidden) > 0 && ui.Button(c.Key("day-hidden"), fmt.Sprintf("恢复隐藏 (%d)", len(hidden))).
			Height(34).Padding(0, 12).Radius(9).FontSize(12).Clicked() {
			a.showHidden(c, hidden)
		}
		ui.Spacer(c)
		copyDaily := "复制今日复盘"
		if a.tlDayKey != a.Todo.TodayKey() {
			copyDaily = "复制当日复盘"
		}
		if plain(copyDaily).Clicked() {
			a.copyNote(c, notes.BuildRequest{Kind: "daily", Day: a.tlDayKey})
		}
		if plain("存为 .md").Clicked() {
			a.SaveNoteToFile(notes.BuildRequest{Kind: "daily", Day: a.tlDayKey})
		}
		if plain("复制周报").Tooltip("这一天所在的那一周").Clicked() {
			a.copyNote(c, notes.BuildRequest{Kind: "weekly", Day: a.tlDayKey})
		}
	})
}

// copyNote copies a note in Markdown to the clipboard.
func (a *App) copyNote(c *ui.Context, req notes.BuildRequest) {
	res := notes.BuildNote(a.Store, req, a.now())
	if !res.OK {
		c.Toast(res.Error)
		return
	}
	c.WriteClipboard(res.Text)
	c.Toast("已复制「" + res.Name + "」到剪贴板")
}
