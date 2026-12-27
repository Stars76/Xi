package uiapp

import (
	"cmp"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/assets"
	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The little window to write a task down in, over whatever the user is doing. It is gone as soon as the task
// is, or they turn to something else.

const quickWidth, quickHeight = 580, 104

// quickSettles is how long after it opens the little window may lose the keyboard without the user having
// turned away: the app itself is still starting, or the menu they chose it from is still closing.
const quickSettles = 600 * time.Millisecond

// openNewTask has the user write a new task: in the main window if they are in it, or else in the little one.
func (a *App) openNewTask() {
	if w := a.MainWin; w != nil && !w.IsDestroyed() && w.IsFocused() {
		a.startNewTask()
		return
	}
	if w := a.quickWin; w != nil && !w.IsDestroyed() {
		w.Focus()
		return
	}
	on := mygo.Screen.DisplayNearestPoint(mygo.Screen.CursorScreenPoint()).WorkArea
	w := mygo.NewWindow(mygo.WindowOptions{
		Title:             "记一件事",
		X:                 on.X + (on.Width-quickWidth)/2,
		Y:                 on.Y + on.Height/4,
		Width:             quickWidth,
		Height:            quickHeight,
		Frameless:         true,
		CornerRadius:      14,
		AlwaysOnTop:       true,
		SkipTaskbar:       true,
		DisableResize:     true,
		DisableMaximize:   true,
		DisableMinimize:   true,
		DisableFullScreen: true,
		BackgroundColor:   a.windowBgCSS(),
		Content:           ui.View(a.QuickView),
	})
	_ = w.SetIcon(assets.AppIconPNG)
	opened := time.Now()
	w.OnBlur(func() {
		if time.Since(opened) > quickSettles {
			w.Close()
		}
	})
	time.AfterFunc(quickSettles, func() {
		mygo.RunOnMain(func() {
			if !w.IsDestroyed() && !w.IsFocused() {
				w.Focus()
			}
		})
	})
	w.OnClosed(func() { a.quickWin = nil })
	a.quickWin = w
	w.Focus()
}

func (a *App) closeQuick() {
	if a.quickWin != nil {
		a.quickWin.Close()
	}
}

// QuickView is the little window: a field, and below it what becomes of what is in it.
func (a *App) QuickView(c *ui.Context) {
	th, p := a.paletteOf(c)
	c.SetTheme(th)
	fitText(c, quickWidth, quickHeight)
	if c.Shortcut(0, ui.KeyEscape) {
		a.quickDraft = ""
		a.closeQuick()
	}
	ui.Column(c).Fill().Background(p.Paper).Border(1, p.Line).DragWindow().Children(func() {
		in := ui.TextInputBase(c.Key("quick-in"), &a.quickDraft).FillWidth().Grow(1).Padding(0, 20).FontSize(18).
			Placeholder("记一件事，可以带上时间：明天下午3点交周报").Label("记一件事").AutoFocus()
		today := a.Todo.TodayKey()
		ph := a.readTask(a.quickDraft, today) // after the field, which puts into it what has just been typed
		hairline(c, p.LineSoft).FillWidth()
		ui.Row(c).FillWidth().Height(38).Shrink(0).Padding(0, 20).Gap(7).AlignItems(ui.Center).Children(func() {
			icon, to := IconList, "加到今天"
			switch {
			case ph.Day == dateutil.Someday:
				icon, to = IconLater, "放到“以后再说”"
			case ph.Words():
				icon, to = IconCalendar, a.whenLabel(ph)
			}
			ui.Icon(c, icon).Size(14, 14).TextColor(p.BlueDeep)
			ui.Text(c, to).FontSize(13).FontWeight(600).TextColor(p.BlueDeep).Grow(1).SingleLine()
			ui.Text(c, "Enter 添加 · Esc 关闭").FontSize(12).TextColor(p.Ink3).SingleLine()
		})
		if !in.Submitted() || strings.TrimSpace(a.quickDraft) == "" {
			return
		}
		if ph.Repeat == nil {
			ph.Day = cmp.Or(ph.Day, today)
		}
		if _, _, undo := a.putTask(ph); undo != nil {
			a.quickDraft = ""
			a.markStatsDirty()
			a.InvalidateAll()
			a.closeQuick()
		}
	})
}
