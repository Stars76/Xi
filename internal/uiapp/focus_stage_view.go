package uiapp

import (
	"strings"

	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

// renderFocusStage is the Focus Clock in the main window: the sea, the time in it, and the buttons to start, pause
// and end a round. There is nothing else to look at or to play with, on purpose. What can be set about it is on
// the Settings page, and what to work on is chosen on Today.
func (a *App) renderFocusStage(c *ui.Context, snap timer.Snapshot, p Palette) {
	t := snap.Timer
	prefs := snap.Prefs

	if t.AwaitPlan && !a.timerShowSetup {
		a.openClockDialog(&a.timerShowSetup, false)
	}

	remainRatio := 1.0
	if t.TotalSec > 0 {
		remainRatio = float64(t.LeftMs) / float64(int64(t.TotalSec)*1000)
	}

	// Layer 0: Full-bleed interactive character ocean (with synchronized weather, lighting & encounters)
	sc := a.seaSceneSnapshot()

	// One flat paper colour behind the sea: the water is made of glyphs alone.
	root := ui.Box(c).Fill().Background(p.Paper).Clip()
	px, py, pIn := root.PointerPosition()
	if root.Clicked() {
		a.handleOceanClick(root, px, py, false)
	}
	root.Children(func() {
		seaBox := ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(0).PassThrough()
		var dry dryPlace // for the countdown, built further down
		a.stageSea.Draw(c, seaBox, SeaView{
			RemainRatio:  remainRatio,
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
			PointerIn:    pIn,
			Weather:      a.effectiveWeather(),
			TimeLighting: sc.TimeLighting,
			EncountersOn: sc.EncountersOn,
			TodayMinutes: snap.Stats.Minutes,
			TodayRounds:  snap.Stats.Rounds,
			Now:          a.liveNow(),
			OnEncounter:  a.recordNaturalEncounter,
			MaxFPS:       frameCap(c, restFPS),
			Dry:          &dry,
		})

		ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(2).Padding(PagePadTop, PagePadX).Center().Gap(14).Children(func() {
			a.renderCountdown(c, snap, false, &dry, p)
			above := float32(4)
			if !a.renderStageCaption(c, t, &dry, p) {
				above = 20
			}
			ui.Row(c.Key("round-do")).Margin(above, 0, 0, 0).Gap(10).AlignItems(ui.Center).Children(func() {
				mainBtn := primaryBtn(c, startLabel(t), 14.5, p).Height(42).Padding(0, 30).Radius(11).Tooltip("空格")
				if mainBtn.Clicked() {
					a.startOrPause(t)
				}
				beside := func(text string) ui.Element {
					b := ui.ButtonBase(c.Key(text)).Height(42).Padding(0, 18).Radius(11).
						Background(p.TimerChipBg).Border(1, p.Line).Transition(colorFadeFast).Label(text)
					if b.Hovered() {
						b.Border(1, p.Blue)
					}
					b.Children(func() {
						ui.Text(c, text).FontSize(14).FontWeight(600).TextColor(p.Ink2).SingleLine()
					})
					return b
				}
				if onBreak(t) && beside("延长 5 分钟").Clicked() {
					a.extendBreak()
				}
				if t.Phase != "focus" && beside("跳过休息").Clicked() {
					a.skipBreak()
				}
				if endings(t) != nil {
					a.endsRound(beside("结束"), t, false)
				}
			})
		})
	})
	a.renderTimerSetup(c, snap, p, false)
	a.renderSeaSceneModal(c, p)
}

// stageCaption says what the digits don't: which part of a plan this is, that it is a break, and the task.
func (a *App) stageCaption(t timer.TimerView) string {
	var parts []string
	if t.Plan != nil && t.Phase != "focus" {
		parts = append(parts, t.PhaseLabel)
	}
	if t.Plan != nil || t.Phase != "focus" {
		parts = append(parts, roundName(t))
	}
	if t.Phase == "focus" && t.Task != nil {
		title := t.Task.Title
		if _, task, ok := a.Todo.Find(t.Task.ID); ok {
			title = task.Title // it may have been changed since
		}
		if title != "" {
			parts = append(parts, title)
		}
	}
	return strings.Join(parts, " · ")
}

// renderStageCaption shows stageCaption below the digits, if there is something to say. Between rounds the next one
// can be taken off its task there, which would stay for good otherwise.
func (a *App) renderStageCaption(c *ui.Context, t timer.TimerView, dry *dryPlace, p Palette) bool {
	text := a.stageCaption(t)
	if text == "" {
		return false
	}
	line := ui.Row(c.Key("stage-caption")).Height(28).MaxWidthPercent(100).Gap(4).AlignItems(ui.Center)
	strong := a.highContrast(c)
	if strong {
		line.Padding(0, 12).Radius(999).Background(p.TimerHCBack).Border(1, p.Line)
	}
	line.Children(func() {
		el := ui.Text(c, text).FontSize(14).FontWeight(600).TextColor(p.BlueDeep).MaxWidth(420).MinWidth(0).Shrink(1).SingleLine()
		if !strong {
			dry.hold(el, p)
		}
		if t.Idle && t.Phase == "focus" && t.Task != nil {
			if timerBarBtn(c, IconClose, "不记在这项任务上", "下一轮不记在这项任务上", false, false, p).Size(24, 24).Shrink(0).
				Background(p.TimerChipBg).Clicked() {
				a.Timer.Command("unbindTask")
			}
		}
	})
	return true
}
