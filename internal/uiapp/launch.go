package uiapp

import (
	"fmt"
	"strings"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo"
)

// Launch is what a start of the app asks for by its command line. A start while the app is running
// already reaches the running app, so everything here works either way.
type Launch struct {
	Compact  bool   // open just the floating Focus Clock
	Hidden   bool   // stay in the tray
	Toggle   bool   // start, pause or resume the round
	NewTask  bool   // write a new task
	UserData string // keep the data in this folder
}

const (
	argCompact  = "--compact-timer"
	argHidden   = "--start-hidden"
	argToggle   = "--toggle-timer"
	argNewTask  = "--new-task"
	argUserData = "--user-data"
)

// ParseLaunch reads a command line, the program's name left out.
func ParseLaunch(args []string) Launch {
	var l Launch
	for i := 0; i < len(args); i++ {
		name, value, hasValue := strings.Cut(args[i], "=")
		switch name {
		case argCompact:
			l.Compact = true
		case argHidden:
			l.Hidden = true
		case argToggle:
			l.Toggle = true
		case argNewTask:
			l.NewTask = true
		case argUserData:
			if hasValue {
				l.UserData = value
			} else if i+1 < len(args) {
				i++
				l.UserData = args[i]
			}
		}
	}
	return l
}

// Relaunch does what a second start of the app asks for.
func (a *App) Relaunch(l Launch) {
	switch {
	case l.Toggle:
		a.toggleFromOutside()
	case l.NewTask:
		a.openNewTask()
	case l.Compact:
		a.OpenTimerWindow()
	case l.Hidden:
		// The computer has just started and the app was quicker than its own autostart entry: nobody
		// asked for a window.
	default:
		a.OpenMainWindow()
	}
}

// startNewTask has the user write a new task into the list in view, or else into today's.
func (a *App) startNewTask() {
	inView := a.activeOverlay == "" || a.activeOverlay == "calendar" && a.dayWidth() > 0
	if !inView || a.Todo.ViewDay() < a.Todo.TodayKey() {
		a.navigate("")
	}
	a.focusNewTask = true
	a.InvalidateAll()
}

// toggleFromOutside starts, pauses or resumes the round for someone who may not see the app: from a
// global shortcut or the taskbar. With no window in sight, a notification says what happened.
func (a *App) toggleFromOutside() {
	if a.askingRound(false) || a.askingRound(true) {
		return // the round's fate is being decided in a window
	}
	a.primaryTimerAction(a.Timer.Snapshot(), false)
	if a.anyWindowShowing() || !a.Timer.Prefs().Notify {
		return
	}
	a.SendNotification(toggleNotice(a.Timer.Snapshot().Timer), "点这里打开汐。", a.OpenMainWindow)
}

func toggleNotice(t timer.TimerView) string {
	if t.Running && t.LeftSec == t.TotalSec {
		return fmt.Sprintf("%s开始，%d 分钟", t.PhaseLabel, (t.TotalSec+30)/60)
	}
	return clockState(t) + "，剩 " + dateutil.FmtClock(t.LeftSec)
}

func (a *App) anyWindowShowing() bool { return showing(a.MainWin) || showing(a.TimerWin) }

// showing reports whether a window is there to be seen.
func showing(w *mygo.Window) bool {
	return w != nil && !w.IsDestroyed() && w.IsVisible() && !w.IsMinimized()
}

// setJumpList puts the everyday commands into the menu of the taskbar button. Windows runs them as new
// starts of the app, and shows them even while it is closed.
func (a *App) setJumpList() {
	with := func(arg string) []string {
		if a.launch.UserData != "" {
			return []string{arg, argUserData, a.launch.UserData}
		}
		return []string{arg}
	}
	err := mygo.App.JumpList.SetTasks([]mygo.JumpListTask{
		{Title: "记一件事", Description: "写下一条新任务", Args: with(argNewTask)},
		{Title: "开始 / 暂停专注", Description: "开始、暂停或继续这一轮", Args: with(argToggle)},
		{Title: "专注钟小窗", Description: "打开置顶的专注钟小窗", Args: with(argCompact)},
	})
	if err != nil {
		a.Log.Warn("任务栏菜单设置失败", err)
	}
}
