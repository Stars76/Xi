package uiapp

import (
	"fmt"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// The round, as both windows show it: what the clock is set to, how to change that, and how a round ends.

// roundName says what the clock is set to: "单轮 25 分钟", "短休息 5 分钟", or where in its plan it is.
func roundName(t timer.TimerView) string {
	if t.Plan != nil {
		return fmt.Sprintf("%s · 第 %d / %d 段", t.Plan.Name, t.Plan.Index+1, t.Plan.Total)
	}
	name := "单轮"
	if t.Phase != "focus" {
		name = t.PhaseLabel
	}
	return fmt.Sprintf("%s %d 分钟", name, (t.TotalSec+30)/60)
}

// renderCountdown shows the digits in the sea, dry. They grow with the window, and are no less for a round
// that has begun. Before that, a single round is made longer or shorter beside them.
func (a *App) renderCountdown(c *ui.Context, snap timer.Snapshot, pip bool, dry *dryPlace, p Palette) {
	t, strong := snap.Timer, a.highContrast(c)
	text := dateutil.FmtDuration(t.LeftSec, snap.Prefs.ShowSeconds)
	w, h := c.Size()
	size, knob, gap := countdownFor(w*0.115, h*0.155, 92, 168), float32(34), float32(18)
	if pip {
		size, knob, gap = countdownFor(w*1.2/float32(len(text)), h*0.2, 52, 132), 28, 8
	}
	nudge := func(icon *ui.SVG, label string, by int) {
		now := (t.TotalSec + 30) / 60
		to := nudged(now, by)
		b := ui.ButtonBase(c.Key(label)).Size(knob, knob).Radius(999).Center().Shrink(0).Background(p.TimerChipBg).Border(1, p.Line).
			Transition(colorFadeFast).Label(label).Tooltip(fmt.Sprintf("改为 %d 分钟", to)).Disabled(to == now)
		if b.Hovered() {
			b.Border(1, p.Blue)
		}
		b.Children(func() { ui.Icon(c, icon).Size(knob*0.42, knob*0.42).TextColor(p.BlueDeep) })
		if b.Clicked() {
			a.Timer.Command("setDuration", timer.CmdPayload{Sec: to * 60})
		}
	}
	can := t.Idle && t.Phase == "focus" && t.Plan == nil
	ui.Row(c.Key("countdown")).AlignItems(ui.Center).Gap(gap).Children(func() {
		if can {
			nudge(IconMin, "缩短 5 分钟", -5)
		}
		// The line of the digits is higher than they are, by what other text may reach above and below.
		box, weight := ui.Column(c.Key("digits")).Height(float32(size)).Center().Shrink(0), 600
		if strong {
			box.Height(float32(size)+16).Padding(0, 26).Radius(20).Background(p.TimerHCBack).Border(1, p.Line)
			weight = 800
		}
		box.Children(func() {
			digits := rollDigits(c, ui.Text(c, text).Font(FontNum).FontSize(float32(size)).FontWeight(weight).
				FontFeatures("tnum").TextColor(p.Navy).SingleLine().Shrink(0).Top(size.drop()), snap.Prefs.Motion)
			if !strong {
				dry.holdDigits(digits, text, size, p)
			}
		})
		if can {
			nudge(IconAdd, "延长 5 分钟", 5)
		}
	})
}

// nudged is a length of mins minutes, made longer or shorter to the next multiple of by.
func nudged(mins, by int) int {
	if by > 0 {
		return min(store.MaxPhaseMin, (mins/by+1)*by)
	}
	return max(-by, (mins-1)/by*by)
}

// renderRoundName shows roundName below the digits in the floating window. At rest it opens the choice of another length or plan.
func (a *App) renderRoundName(c *ui.Context, t timer.TimerView, dry *dryPlace, p Palette) {
	const height = 28 // for both, so that nothing moves as the round begins
	name := roundName(t)
	text := func() ui.Element {
		return ui.Text(c, name).FontSize(13).FontWeight(700).TextColor(p.BlueDeep).SingleLine()
	}
	if !t.Idle {
		line := ui.Row(c.Key("round-name")).Height(height).AlignItems(ui.Center)
		if a.highContrast(c) {
			line.Padding(0, 12).Radius(999).Background(p.TimerHCBack).Border(1, p.Line)
			line.Children(func() { text() })
		} else {
			line.Children(func() { dry.hold(text(), p) })
		}
		return
	}
	b := ui.ButtonBase(c.Key("round-pick")).Height(height).Padding(0, 10, 0, 12).Radius(999).Background(p.TimerChipBg).Border(1, p.Line).
		Transition(colorFadeFast).Label("选择计划 " + name).Tooltip("换一个时长，或多轮计划")
	if b.Hovered() {
		b.Border(1, p.Blue)
	}
	b.Children(func() {
		ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
			text()
			ui.Icon(c, IconDown).Size(10, 10).TextColor(p.BlueDeep)
		})
	})
	if b.Clicked() {
		a.openClockDialog(&a.timerShowSetup, true)
	}
}

// workedMin is how many minutes the round of focus in progress has to its credit, 0 before the first is over.
func workedMin(t timer.TimerView) int {
	worked := int64(t.TotalSec)*1000 - t.LeftMs
	if t.Idle || t.Phase != "focus" || worked < timer.MinRound.Milliseconds() {
		return 0
	}
	return int((worked + 30_000) / 60_000)
}

// roundLoss says what is lost when the round in progress is given up. It is empty when nothing is: it has
// only just begun, or it is just a break.
func roundLoss(t timer.TimerView) string {
	switch mins := workedMin(t); {
	case t.Idle:
	case t.Plan != nil && (mins > 0 || t.Plan.Index > 0):
		return fmt.Sprintf("「%s」正进行到第 %d/%d 段。换掉它，整个计划就到此为止。", t.Plan.Name, t.Plan.Index+1, t.Plan.Total)
	case mins > 0:
		return fmt.Sprintf("已经专注了 %d 分钟，可以照实计入，也可以放弃。", mins)
	}
	return ""
}

// ending is a way to end the round in progress.
type ending struct {
	text, cmd string
	loses     bool // its minutes don't count
}

// endings lists the ways there are. A break by itself has none, it is skipped instead.
func endings(t timer.TimerView) (list []ending) {
	add := func(cmd string, loses bool, text string, args ...any) {
		list = append(list, ending{fmt.Sprintf(text, args...), cmd, loses})
	}
	switch mins := workedMin(t); {
	case t.Idle || t.Phase != "focus" && t.Plan == nil:
	case t.Plan == nil && mins == 0:
		add("reset", false, "结束这一轮")
	case t.Plan == nil:
		add("finish", false, "提前完成，计入 %d 分钟", mins)
		add("reset", true, "放弃这一轮，不计入")
	case mins == 0:
		add("reset", false, "结束计划")
	default:
		if t.Plan.Index+1 < t.Plan.Total {
			add("finish", false, "计入 %d 分钟，进入下一段", mins)
		}
		add("finishPlan", false, "计入 %d 分钟，结束计划", mins)
		add("reset", true, "放弃这一段，结束计划")
	}
	return list
}

// endsRound has the button b end the round in progress: at once when that loses nothing, or else in the way
// chosen from a menu. up is for the floating window, where the button is at the bottom.
func (a *App) endsRound(b ui.Element, t timer.TimerView, up bool) {
	if roundLoss(t) == "" {
		if b.Clicked() && !a.doubleClick() {
			a.Timer.Command("reset")
		}
		return
	}
	options := ui.PopoverMenuButtonOptions{}
	if up {
		options.At, options.Self = ui.AnchorTopEnd, ui.AnchorBottomEnd
	}
	b.PopoverMenuButton(func(m *ui.Menu) {
		for _, end := range endings(t) {
			if end.loses {
				m.Separator()
			}
			if item := m.Item(end.text); end.loses && item.Danger().Chosen() || !end.loses && item.Chosen() {
				a.Timer.Command(end.cmd)
			}
		}
	}, options)
}

// Tests click faster than people.
var doubleClickTime = 500 * time.Millisecond

// doubleClick reports whether a click on one of the clock's buttons is the second one of a double click. The
// first has put another button in the place of the one it was meant for.
func (a *App) doubleClick() bool {
	last := a.clockClickedAt
	a.clockClickedAt = time.Now()
	return time.Since(last) < doubleClickTime
}

// startOrPause is what the main button of the clock does.
func (a *App) startOrPause(t timer.TimerView) {
	switch {
	case a.doubleClick():
	case t.Running:
		a.Timer.Command("pause")
	default:
		a.Timer.Command("start")
	}
}

// startLabel is what the main button of the clock says.
func startLabel(t timer.TimerView) string {
	switch {
	case t.Running:
		return "暂停"
	case t.Paused:
		return "继续"
	case t.Phase != "focus":
		return "开始休息"
	}
	return "开始专注"
}

// roundAsk is a change to the timer that waits for the user to say what becomes of the round in progress.
type roundAsk struct {
	open    bool
	pip     bool   // asked in the floating window instead of the main one
	started string // when the round asked about began
	apply   func()
}

// changeRound runs apply, which replaces the current round, after asking when that loses something.
func (a *App) changeRound(pip bool, apply func()) {
	round := a.Timer.Snapshot().Timer
	if roundLoss(round) == "" {
		apply()
		return
	}
	a.roundAsk = roundAsk{open: true, pip: pip, started: round.StartedAt, apply: apply}
}

// askingRound reports whether the question of changeRound is showing in the given window.
func (a *App) askingRound(pip bool) bool {
	return a.roundAsk.open && a.roundAsk.pip == pip
}

func (a *App) renderRoundAsk(c *ui.Context, pip bool) {
	if !a.askingRound(pip) {
		return
	}
	round := a.Timer.Snapshot().Timer
	if round.StartedAt != a.roundAsk.started {
		a.roundAsk.open = false // the round ended by itself, there is nothing left to give up
		return
	}
	const giveUp, count = 0, 2 // and 1 is to go on with the round, as Escape is
	mins, answers := workedMin(round), []string{"放弃并更换", "继续本轮"}
	if mins > 0 {
		answers = append(answers, fmt.Sprintf("计入 %d 分钟并更换", mins))
	}
	// The last button has the focus. It is one that loses nothing.
	switch ui.AlertDialog(c.Key("round-ask"), &a.roundAsk.open, "先结束这一轮？", roundLoss(round), answers...) {
	case count:
		a.Timer.Command("finishPlan", timer.CmdPayload{Quiet: true})
		a.roundAsk.apply()
	case giveUp:
		a.roundAsk.apply()
	}
}

// longBreakEvery is after how many rounds of a day a long break is due.
const longBreakEvery = 4

// breakAfter is the break that follows the round which was the day's number n.
func breakAfter(n int, ph timer.Phases) (phase, label string) {
	if n > 0 && n%longBreakEvery == 0 {
		return "long", fmt.Sprintf("长休息 %d 分钟", (ph.Long+30)/60)
	}
	return "short", fmt.Sprintf("休息 %d 分钟", (ph.Short+30)/60)
}
