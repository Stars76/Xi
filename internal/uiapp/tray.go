package uiapp

import (
	"fmt"
	"runtime"
	"slices"
	"sync"
	"time"

	"github.com/Stars76/Xi/internal/assets"
	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo"
)

type TrayController struct {
	mu          sync.Mutex
	app         *App
	tray        *mygo.Tray
	lastTitle   string
	lastMenuSig string
	rebuild     *time.Timer
}

func NewTray(app *App) *TrayController {
	return &TrayController{app: app}
}

func (tc *TrayController) Exists() bool {
	tc.mu.Lock()
	defer tc.mu.Unlock()
	return tc.tray != nil
}

func (tc *TrayController) Create() {
	tc.mu.Lock()
	if tc.tray != nil {
		tc.mu.Unlock()
		return
	}
	isMac := runtime.GOOS == "darwin"
	iconBytes := assets.AppIconPNG
	if isMac {
		iconBytes = assets.TrayTemplatePNG
	}
	tr, err := mygo.NewTray(mygo.TrayOptions{
		ID:              "xi-tray",
		Icon:            iconBytes,
		IconIsTemplate:  isMac,
		MonospacedTitle: isMac,
		ToolTip:         "汐",
	})
	if err != nil {
		tc.mu.Unlock()
		tc.app.Log.Warn("托盘创建失败", err)
		return
	}
	tc.tray = tr
	tc.mu.Unlock()

	if isMac {
		tr.OnClick(func() { tc.app.OpenMainWindow() })
		tr.OnRightClick(func() {
			tr.SetMenu(tc.buildMenu(tc.app.Timer.Snapshot()))
			defer tr.SetMenu(nil)
			tr.PopUpMenu()
		})
	} else {
		tr.SetMenu(tc.buildMenu(tc.app.Timer.Snapshot()))
		// Windows says so before it shows the menu, whose first line has the time left.
		tr.OnRightClick(func() { tr.SetMenu(tc.buildMenu(tc.app.Timer.Snapshot())) })
		tr.OnClick(func() { tc.app.OpenMainWindow() })
	}
	tc.Refresh(tc.app.Timer.Snapshot())
	tc.app.Log.Info("托盘已就绪")
}

func (tc *TrayController) Destroy() {
	tc.mu.Lock()
	if tc.rebuild != nil {
		tc.rebuild.Stop()
		tc.rebuild = nil
	}
	tr := tc.tray
	tc.tray = nil
	tc.mu.Unlock()
	if tr != nil {
		tr.Destroy()
	}
}

func trayMenuSignature(snap timer.Snapshot) string {
	t := snap.Timer
	taskTitle := ""
	if t.Task != nil {
		taskTitle = t.Task.Title
	}
	planKey, planIdx := "", -1
	if t.Plan != nil {
		planKey = t.Plan.Key
		planIdx = t.Plan.Index
	}
	return fmt.Sprintf("%s|%d|%v|%v|%v|%s|%s|%d|%v",
		t.Phase, t.TotalSec, t.Running, t.Paused, t.Idle, taskTitle, planKey, planIdx, snap.Phases)
}

func (tc *TrayController) Refresh(snap timer.Snapshot) {
	tc.mu.Lock()
	tr := tc.tray
	if tr == nil {
		tc.mu.Unlock()
		return
	}
	ttl := trayTitle(snap)
	titleChanged := ttl != tc.lastTitle
	if titleChanged {
		tc.lastTitle = ttl
	}
	menuSig := trayMenuSignature(snap)
	menuChanged := menuSig != tc.lastMenuSig
	if menuChanged {
		tc.lastMenuSig = menuSig
	}
	tc.mu.Unlock()

	if titleChanged {
		tr.SetToolTip("汐 · " + ttl)
		if runtime.GOOS == "darwin" {
			t := snap.Timer
			if t.Running || t.Paused {
				tr.SetTitle(dateutil.FmtClock(t.LeftSec))
			} else {
				tr.SetTitle("")
			}
		}
	}
	if runtime.GOOS == "darwin" || !menuChanged {
		return
	}

	tc.mu.Lock()
	if tc.rebuild == nil {
		tc.rebuild = time.AfterFunc(250*time.Millisecond, func() {
			tc.mu.Lock()
			tc.rebuild = nil
			cur := tc.tray
			tc.mu.Unlock()
			if cur != nil {
				cur.SetMenu(tc.buildMenu(tc.app.Timer.Snapshot()))
			}
		})
	}
	tc.mu.Unlock()
}

func trayTitle(snap timer.Snapshot) string {
	t := snap.Timer
	if t.Idle {
		return t.PhaseLabel + " · 待开始"
	}
	return clockState(t) + " " + dateutil.FmtClock(t.LeftSec)
}

// changeRound runs a command that replaces the current round, after asking when that loses something. The
// question is a system dialog, since there may be no window open to ask it in.
func (tc *TrayController) changeRound(cmd string, p timer.CmdPayload) {
	round := tc.app.Timer.Snapshot().Timer
	loss, mins := roundLoss(round), workedMin(round)
	if loss == "" {
		tc.app.Timer.Command(cmd, p)
		return
	}
	const giveUp, count = 1, 2
	answers := []string{"继续本轮", "放弃并更换"}
	if mins > 0 {
		answers = append(answers, fmt.Sprintf("计入 %d 分钟并更换", mins))
	}
	go func() {
		res, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type:    mygo.MessageQuestion,
			Title:   "汐",
			Message: "先结束这一轮？",
			Detail:  loss,
			Buttons: answers,
		})
		// The round may have ended while the question was open.
		if err != nil || res.Button != giveUp && res.Button != count || tc.app.Timer.Snapshot().Timer.StartedAt != round.StartedAt {
			return
		}
		if res.Button == count {
			tc.app.Timer.Command("finishPlan", timer.CmdPayload{Quiet: true})
		}
		tc.app.Timer.Command(cmd, p)
	}()
}

func (tc *TrayController) buildMenu(snap timer.Snapshot) *mygo.Menu {
	t := snap.Timer
	toggleLabel := "继续"
	switch {
	case t.Running:
		toggleLabel = "暂停"
	case t.Idle:
		toggleLabel = "开始"
	}
	phase := func(name, id string, sec int) *mygo.MenuItem {
		return &mygo.MenuItem{
			Label:   fmt.Sprintf("%s %d 分钟", name, (sec+30)/60),
			Type:    mygo.MenuItemRadio,
			Checked: t.Phase == id,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				tc.changeRound("setPhase", timer.CmdPayload{Phase: id})
			},
		}
	}
	items := []*mygo.MenuItem{
		{
			Label:    fmt.Sprintf("%s（今日 %d 分钟 / %d 轮）", trayTitle(snap), snap.Stats.Minutes, snap.Stats.Rounds),
			Disabled: true,
		},
		mygo.Separator(),
		{
			Label: toggleLabel,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				if tc.app.Timer.Snapshot().Timer.Running {
					tc.app.Timer.Command("pause")
				} else {
					tc.app.Timer.Command("start")
				}
			},
		},
		mygo.Separator(),
		phase("专注", "focus", snap.Phases.Focus),
		phase("短休息", "short", snap.Phases.Short),
		phase("长休息", "long", snap.Phases.Long),
		mygo.Separator(),
		{
			Label: "记一件事",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				tc.app.openNewTask()
			},
		},
		{
			Label: "打开小窗",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				tc.app.OpenTimerWindow()
			},
		},
		{
			Label: "显示主窗口",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				tc.app.OpenMainWindow()
			},
		},
		mygo.Separator(),
		{
			Label: "退出",
			Click: func(*mygo.MenuItem, *mygo.Window) {
				tc.app.Quit()
			},
		},
	}
	do := func(label string, fn func()) *mygo.MenuItem {
		return &mygo.MenuItem{Label: label, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
	}
	var more []*mygo.MenuItem
	if onBreak(t) {
		more = append(more, do("跳过休息", tc.app.skipBreak), do("延长 5 分钟", tc.app.extendBreak))
	}
	for _, end := range endings(t) {
		more = append(more, do(end.text, func() { tc.app.Timer.Command(end.cmd) }))
	}
	const afterToggle = 3
	return mygo.NewMenu(slices.Insert(items, afterToggle, more...))
}
