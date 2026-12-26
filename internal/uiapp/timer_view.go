package uiapp

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Stars76/Xi/internal/dateutil"
	"github.com/Stars76/Xi/internal/store"
	"github.com/Stars76/Xi/internal/timer"
	"github.com/egoist/mygo/ui"
)

var (
	timerOverlayMotion = ui.ElementTransition{
		Duration:     160 * time.Millisecond,
		Ease:         ui.EaseOut,
		ExitDuration: 110 * time.Millisecond,
		Enter:        &ui.Motion{Y: -8, Opacity: 0, Scale: 0.98},
		Exit:         &ui.Motion{Y: -6, Opacity: 0, Scale: 0.98},
	}
	// The window is painted at the display's rate while digits roll, so they are quick about it.
	countdownRoll = ui.ContentTransition{
		Numeric:   true,
		Down:      true,
		Animation: &ui.Animation{Duration: 220 * time.Millisecond, Ease: ui.EaseOut},
	}
)

func timerBarBtn(c *ui.Context, icon *ui.SVG, label, tip string, active bool, isClose bool, p Palette) ui.Element {
	b := ui.ButtonBase(c).Size(30, 30).Radius(7).Center().Label(label).Tooltip(tip).
		Transition(colorFadeFast)
	hov := b.Hovered()
	if isClose && hov {
		b.Background(ui.Hex("#E81123"))
	} else if active {
		b.Background(p.AccentSoft)
	} else if hov {
		b.Background(p.HoverTint)
	}
	b.Children(func() {
		col := p.Ink2
		if isClose && hov {
			col = ui.Hex("#FFFFFF")
		} else if active {
			col = p.BlueDeep
		} else if hov {
			col = p.Navy
		}
		ui.Icon(c, icon).Size(15, 15).TextColor(col)
	})
	return b
}

func (a *App) TimerView(c *ui.Context) {
	th, p := a.paletteOf(c)
	c.SetTheme(th)

	snap := a.Timer.Snapshot()
	t := snap.Timer
	prefs := snap.Prefs
	if prefs.Motion == "off" {
		c.DisableAnimations()
	}
	if a.timerMiniPill {
		c.SetZoom(1)
	} else {
		fitText(c, cardMinWidth, cardMinHeight)
	}

	if c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
		a.primaryTimerAction(snap, false)
	}

	if a.timerMiniPill {
		a.renderTimerMiniPill(c, snap, p)
		return
	}

	if t.AwaitPlan && !a.timerShowSetup {
		a.openClockDialog(&a.timerShowSetup, true)
	}

	remainRatio := 1.0
	if t.TotalSec > 0 {
		remainRatio = float64(t.LeftMs) / float64(int64(t.TotalSec)*1000)
	}

	// Root card: one flat paper colour behind the sea
	root := ui.Box(c).Fill().Background(p.Paper).Border(1, p.BorderSubtle).Clip()
	px, py, pIn := root.PointerPosition()
	if root.Clicked() {
		a.handleOceanClick(root, px, py, true)
	}
	root.Children(func() {
		// Layer 0: Shared 1:1 interactive character sea canvas (synced with Focus Clock)
		sc := a.seaSceneSnapshot()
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
			MaxFPS:       frameCap(c, restPipFPS),
			Sky:          pipBar,
			Pip:          true,
			Dry:          &dry,
		})

		// Layer 2: Main foreground column (explicit Absolute + ZIndex(2) so it ALWAYS sits cleanly ABOVE the sea & veils)
		ui.Column(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(2).Children(func() {
			// Transparent draggable compact titlebar
			wbar := ui.Row(c).FillWidth().Padding(9, 10, 6, 16).Gap(3).AlignItems(ui.Center).DragWindow()
			wbar.Children(func() {
				ui.RichText(c,
					ui.Span{Text: "专注", Weight: 800, Size: 20, Color: p.Ink},
					ui.Span{Text: "钟", Weight: 800, Size: 20, Color: p.Blue},
				)
				ui.Spacer(c)

				homeBtn := timerBarBtn(c, IconList, "返回主窗", "打开主窗口", false, false, p)
				if homeBtn.Clicked() {
					a.OpenMainWindow()
				}

				if timerBarBtn(c, IconCompact, "收成细条", "收成一根细条", false, false, p).Clicked() {
					a.foldFloating(true)
				}

				if timerBarBtn(c, IconSettings, "专注钟设置", "设置", a.timerShowSet, false, p).Clicked() {
					a.openClockDialog(&a.timerShowSet, true)
				}

				pinned, pinTip := !a.appPrefsSnapshot().Unpinned, "置顶在其他窗口上方"
				if pinned {
					pinTip = "取消置顶"
				}
				if timerBarBtn(c, IconPin, "切换置顶", pinTip, pinned, false, p).Checked(pinned).Clicked() {
					a.pinFloating(!pinned)
				}

				clsBtn := timerBarBtn(c, IconClose, "关闭小窗", "关闭", false, true, p)
				if clsBtn.Clicked() && a.TimerWin != nil {
					a.TimerWin.Close()
				}
			})

			// Center countdown numeral floating directly over the character sea, rolling digits
			ui.Column(c).Grow(1).FillWidth().Center().Gap(10).Children(func() {
				if t.Task != nil && t.Task.Title != "" {
					ui.Row(c).Padding(3, 10).Radius(999).Background(p.TimerChipBg).Border(1, p.BorderSubtle).Children(func() {
						ui.Text(c, t.Task.Title).FontSize(12).FontWeight(600).TextColor(p.Navy).MaxWidth(210).SingleLine()
					})
				}
				a.renderCountdown(c, snap, true, &dry, p)
				a.renderRoundName(c, t, true, &dry, p)
				if a.clockJustJumped(c, snap) {
					dry.hold(ui.Text(c, "已校对系统时间跳变").FontSize(11).TextColor(p.WarnInk), p, wholeLine)
				}
			})

			// Bottom dock
			a.renderTimerDock(c, snap, p)
		})
	})
	a.renderTimerSetup(c, snap, p, true)
	a.renderTimerSettings(c, snap, p, true)
	a.renderTimerDone(c, snap, p, true)
	a.renderRoundAsk(c, true)
}

// clockJustJumped reports whether the computer's clock was found to have been changed a moment ago.
func (a *App) clockJustJumped(c *ui.Context, snap timer.Snapshot) bool {
	const shown = 8 * time.Second
	since := time.Duration(a.now().UnixMilli()-snap.ClockJumpAt) * time.Millisecond
	if snap.ClockJumpAt == 0 || since < 0 || since >= shown {
		return false
	}
	c.After(shown - since)
	return true
}

// renderTimerMiniPill renders the sleek compact 264x50 floating capsule mode.
func (a *App) renderTimerMiniPill(c *ui.Context, snap timer.Snapshot, p Palette) {
	t := snap.Timer
	prefs := snap.Prefs
	dotCol, _, _, _ := clockLook(t, p)
	timeStr := dateutil.FmtDuration(t.LeftSec, prefs.ShowSeconds)
	elapsedRatio := 0.0
	if t.TotalSec > 0 && !t.Idle {
		rem := float64(t.LeftMs) / float64(int64(t.TotalSec)*1000)
		elapsedRatio = math.Max(0, math.Min(1, 1.0-rem))
	}
	pillTip := clockState(t)
	if t.Task != nil && t.Task.Title != "" {
		pillTip += " · " + t.Task.Title
	}
	over, overTitle := a.roundOver(), ""
	if over {
		overTitle, pillTip = a.doneWords(a.timerDoneEv)
		dotCol = p.Run
	}

	bar := ui.Box(c).Fill().
		LinearGradient(ui.LinearGradient{From: p.Paper, To: p.Surface, Angle: 180, Oklab: true}).
		Border(1, p.Line).Tooltip(pillTip).DragWindow().Clip()
	bar.Children(func() {
		// Foreground compact capsule row
		ui.Row(c).Fill().Padding(0, 8, 2, 13).Gap(6).AlignItems(ui.Center).Children(func() {
			statusDot(c, 7.5, dotCol, t.Running, prefs.Motion)
			if over {
				ui.Text(c, overTitle).FontSize(14).FontWeight(700).TextColor(p.Navy).SingleLine()
			} else {
				rollDigits(c, ui.Text(c, timeStr).Font(FontNum).FontSize(22).FontWeight(700).FontFeatures("tnum").
					TextColor(p.Navy).SingleLine(), prefs.Motion)
			}

			ui.Spacer(c)

			playIcon := IconPlay
			playLabel := "开始计时"
			if t.Running {
				playIcon = IconPause
				playLabel = "暂停计时"
			} else if over {
				playLabel = "再来一轮"
			}
			ppBtn := primaryFill(ui.ButtonBase(c).Size(30, 30).Radius(999).Center(), p).
				Label(playLabel).Tooltip(playLabel)
			ppBtn.Children(func() {
				ui.Icon(c, playIcon).Size(13, 13).TextColor(ui.Hex("#FFFFFF"))
			})
			if ppBtn.Clicked() {
				if t.Running {
					a.Timer.Command("pause")
				} else {
					a.Timer.Command("start")
				}
			}

			expTip := "展开"
			if over {
				expTip = "展开，选接下来做什么"
			}
			expBtn := timerBarBtn(c, IconExpand, "展开小窗", expTip, over, false, p).Size(28, 28)
			if expBtn.Clicked() {
				a.foldFloating(false)
			}

			clsBtn := timerBarBtn(c, IconClose, "关闭小窗", "关闭", false, true, p).Size(28, 28)
			if clsBtn.Clicked() && a.TimerWin != nil {
				a.TimerWin.Close()
			}
		})

		// Crisp 2.5px bottom ocean-blue progress hairline
		ui.Box(c).Absolute().Left(0).Right(0).Bottom(0).Height(2.5).ZIndex(2).PassThrough().
			Draw(func(pt *ui.Painter, r ui.Rect) {
				pt.Fill(r, p.LineSoft.Alpha(0.65), 0)
				if elapsedRatio > 0 {
					fillW := float32(math.Max(3, float64(r.W)*elapsedRatio))
					fill := ui.Rect{X: r.X, Y: r.Y, W: fillW, H: r.H}
					pt.FillGradient(fill, ui.LinearGradient{
						From:  p.Blue,
						To:    p.BlueDeep,
						Angle: 90,
					}, 0)
				}
			})
	})
}

func (a *App) renderTimerDock(c *ui.Context, snap timer.Snapshot, p Palette) {
	t := snap.Timer
	dotCol, chipBg, chipBorder, chipInk := clockLook(t, p)
	chipText := clockState(t)

	side := func(text string) ui.Element {
		return ui.Button(c.Key(text), text).Height(32).Padding(0, 12).Radius(9).FontSize(13).Transition(colorFadeFast)
	}
	ui.Column(c).FillWidth().Padding(9, 12, 11, 12).Background(p.TimerDockBg).
		BorderWidth(1, 0, 0, 0).BorderColor(p.BorderSubtle).Gap(6).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Row(c).Height(32).Padding(0, 10).Radius(999).Background(chipBg).Border(1, chipBorder).
				Transition(colorFadeFast).Gap(6).AlignItems(ui.Center).Children(func() {
				statusDot(c, 6, dotCol, t.Running, snap.Prefs.Motion)
				ui.Text(c, chipText).FontSize(12).FontWeight(700).FontFeatures("tnum").TextColor(chipInk).SingleLine()
			})
			ui.Spacer(c)
			if primaryBtn(c, startLabel(t), 13, p).Padding(0, 16).Clicked() {
				a.startOrPause(t)
			}
			if endings(t) != nil {
				a.endsRound(side("结束"), t, true)
			}
		})
		if t.Phase != "focus" {
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				if onBreak(t) && side("延长 5 分钟").Grow(1).Height(30).Padding(0, 8).Clicked() {
					a.extendBreak()
				}
				if side("跳过休息").Grow(1).Height(30).Padding(0, 8).Clicked() {
					a.skipBreak()
				}
			})
		}
	})
}

// closeSetup puts the choice of a plan away. The clock no longer waits for one.
func (a *App) closeSetup() {
	a.timerShowSetup, a.planEdit = false, nil
	a.Timer.ClearAwaitPlan()
}

// renderTimerSetup is the dialog to choose a plan or a length in, and to change the plans.
func (a *App) renderTimerSetup(c *ui.Context, snap timer.Snapshot, p Palette, pip bool) {
	if !a.timerShowSetup || a.clockDialogPip != pip {
		return
	}
	open := true
	dialog(c, "时长与计划", &open, pip, p, func(ui.Element) {
		if d := a.planEdit; d != nil {
			dialogTitle(c, "修改计划", p, func() { a.planEdit = nil })
			a.renderPlanForm(c, d, p)
			return
		}
		dialogTitle(c, "时长与计划", p, a.closeSetup)
		a.renderPlanList(c, snap, p, pip)
	})
	if !open && a.planEdit != nil {
		a.planEdit = nil // back to the list
	} else if !open {
		a.closeSetup()
	}
}

// renderPlanList is what the dialog of the plans offers: those, a single round of some length, or a break.
func (a *App) renderPlanList(c *ui.Context, snap timer.Snapshot, p Palette, pip bool) {
	t := snap.Timer
	// pick closes the dialog and applies a choice. When a task was waiting for it, the focus starts.
	pick := func(cmd string, choice timer.CmdPayload) {
		a.timerShowSetup = false
		a.changeRound(pip, func() {
			a.Timer.Command(cmd, choice)
			if t.AwaitPlan && cmd != "setPhase" {
				a.Timer.Command("start")
			}
		})
	}
	single := func(label, cmd string, choice timer.CmdPayload, on bool) {
		b := ui.Button(c.Key("pick-"+label), label).Grow(1).Padding(7, 0).FontSize(13)
		if on {
			b.Background(p.AccentSoft).Border(1, p.Blue)
		}
		if b.Clicked() {
			pick(cmd, choice)
		}
	}
	ui.Scroll(c.Key("setup-scroll")).Shrink(1).MinHeight(0).Gap(10).Padding(0, 8, 0, 0).Children(func() {
		head := func(text, more string) {
			ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, text).FontSize(13).FontWeight(700).TextColor(p.Navy).SingleLine()
				ui.Text(c, more).FontSize(12).TextColor(p.Ink3).Grow(1).SingleLine()
			})
		}
		head("单轮", "")
		ui.Row(c).Gap(6).FillWidth().Children(func() {
			for _, mins := range []int{15, 25, 45, 60} {
				single(fmt.Sprintf("%d 分钟", mins), "setDuration", timer.CmdPayload{Sec: mins * 60},
					t.Phase == "focus" && t.Plan == nil && t.TotalSec == mins*60)
			}
		})
		ui.Row(c.Key("custom-min")).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "别的时长").FontSize(12).TextColor(p.Ink2)
			in := ui.TextInput(c.Key("custom-min-in"), &a.timerCustomMin).Font(FontMono).Width(74).Placeholder("1-180").Label("自定义分钟")
			ui.Text(c, "分钟").FontSize(12).TextColor(p.Ink2)
			use := outlineBtn(c, "用这个", 12, p).Height(30).Padding(0, 12)
			if in.Submitted() || use.Clicked() {
				m, err := strconv.Atoi(strings.TrimSpace(a.timerCustomMin))
				if err != nil || m < 1 || m > store.MaxPhaseMin {
					a.mistake = mistake{a.timerCustomMin, fmt.Sprintf("请输入 1–%d 的整数", store.MaxPhaseMin)}
				} else {
					pick("setDuration", timer.CmdPayload{Sec: m * 60})
				}
			}
		})
		a.renderMistake(c, a.timerCustomMin, p)

		head("多轮计划", "专注和休息自动接上")
		ui.Grid(c).Columns(2).Gap(8).FillWidth().Children(func() {
			for _, plan := range snap.Prefs.Plans {
				ui.Box(c.Key("plan-" + plan.Key)).Children(func() {
					b := ui.ButtonBase(c).FillWidth().Padding(10, 11).Radius(10).Background(p.Surface).Border(1, p.Line).
						Transition(colorFadeFast).Label(plan.Name).Tooltip("全程 " + planLength(plan))
					if t.Plan != nil && t.Plan.Key == plan.Key {
						b.Background(p.AccentSoft).Border(1.5, p.Blue)
					} else if b.Hovered() {
						b.Border(1, p.Blue)
					}
					b.Children(func() {
						ui.Column(c).FillWidth().Gap(2).Children(func() {
							ui.Text(c, plan.Name).FontSize(13).FontWeight(700).TextColor(p.Navy).Margin(0, 20, 0, 0).SingleLine()
							sum := "%d 专注 + %d 短休 ×%d 轮"
							if pip {
								sum = "%d+%d 分钟 ×%d 轮"
							}
							ui.Textf(c, sum, plan.Focus, plan.Short, plan.Rounds).FontSize(11).TextColor(p.Ink3)
						})
					})
					if b.Clicked() {
						pick("applyPlan", timer.CmdPayload{Plan: plan.Key})
					}
					if iconBtn(c, IconEdit, "修改计划 "+plan.Name, "修改这个计划", p).Size(26, 26).Absolute().Top(3).Right(3).Clicked() {
						a.planEdit = &plan
					}
				})
			}
		})

		head("先休息一下", "")
		ui.Row(c.Key("breaks")).Gap(6).FillWidth().Children(func() {
			for _, brk := range []struct {
				name, phase string
				sec         int
			}{{"短休息", "short", snap.Phases.Short}, {"长休息", "long", snap.Phases.Long}} {
				single(fmt.Sprintf("%s %d 分钟", brk.name, (brk.sec+30)/60), "setPhase", timer.CmdPayload{Phase: brk.phase}, t.Phase == brk.phase && t.Plan == nil)
			}
		})
	})
}

// planLength is how long a plan takes from beginning to end.
func planLength(d timer.PlanPreset) string {
	sec := 0
	for _, s := range timer.ExpandPlan(d) {
		sec += s.Sec
	}
	h, m := sec/3600, sec/60%60
	switch {
	case h == 0:
		return fmt.Sprintf("%d 分钟", m)
	case m == 0:
		return fmt.Sprintf("%d 小时", h)
	}
	return fmt.Sprintf("%d 小时 %d 分钟", h, m)
}

// numberRow is a labelled number from lo to hi that the user types, or changes in steps. It reports a change.
// What is typed counts as soon as it is such a number, and else gives way to the one before.
func numberRow(c *ui.Context, label, unit string, v *int, lo, hi, step int, fs float32, p Palette) (changed bool) {
	row := ui.Row(c.Key("num-" + label)).FillWidth().Gap(6).AlignItems(ui.Center)
	text := ui.Local(row, "text", func() string { return strconv.Itoa(*v) })
	set := func(n int) {
		if n = max(lo, min(n, hi)); n != *v {
			*v, changed = n, true
		}
		*text = strconv.Itoa(*v)
	}
	more, less := func() { set((*v/step + 1) * step) }, func() { set((*v - 1) / step * step) }
	row.Children(func() {
		ui.Text(c, label).FontSize(fs).TextColor(p.Ink2).Grow(1).SingleLine()
		ui.Row(c).Gap(4).Shrink(0).AlignItems(ui.Center).Children(func() {
			in := ui.TextInput(c, text).Width(80).Label(label+"（"+unit+"）").Range(float64(lo), float64(hi), float64(*v))
			switch n, err := strconv.Atoi(strings.TrimSpace(*text)); {
			case in.Shortcut(0, ui.KeyUp):
				more()
			case in.Shortcut(0, ui.KeyDown):
				less()
			case !in.Focused():
				*text = strconv.Itoa(*v)
			case in.Changed() && err == nil && n >= lo && n <= hi:
				*v, changed = n, true
			}
			if ui.Button(c, "−").Padding(4, 8).Label("减少" + label).Disabled(*v <= lo).Clicked() {
				less()
			}
			if ui.Button(c, "+").Padding(4, 8).Label("增加" + label).Disabled(*v >= hi).Clicked() {
				more()
			}
		})
		ui.Text(c, unit).FontSize(fs).TextColor(p.Ink3).Width(28).SingleLine()
	})
	return changed
}

// renderPlanForm edits d, a copy of one of the plans, in the place of their list.
func (a *App) renderPlanForm(c *ui.Context, d *timer.PlanPreset, p Palette) {
	ui.Scroll(c.Key("plan-form")).Grow(1).MinHeight(0).Gap(9).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "名称").FontSize(13).TextColor(p.Ink2).Grow(1).SingleLine()
			ui.TextInput(c.Key("plan-name"), &d.Name).Width(176).FontSize(13).Label("计划名称")
		})
		a.renderMistake(c, "name "+d.Name, p)
		numberRow(c, "专注", "分钟", &d.Focus, 1, store.MaxPhaseMin, 5, 13, p)
		numberRow(c, "短休息", "分钟", &d.Short, 1, store.MaxPhaseMin, 1, 13, p)
		numberRow(c, "轮数", "轮", &d.Rounds, 1, store.MaxPlanRounds, 1, 13, p)
		numberRow(c, "最后的长休息", "分钟", &d.Long, 0, store.MaxPhaseMin, 5, 13, p)
		ui.Text(c, "全程 "+planLength(*d)+"；长休息填 0 就没有。").FontSize(12).TextColor(p.Ink3)
		ui.Row(c.Key("plan-do")).FillWidth().Gap(6).Children(func() {
			if primaryBtn(c, "保存", 13, p).Height(30).Clicked() {
				if a.Timer.SetPlan(*d) {
					a.planEdit = nil
				} else {
					a.mistake = mistake{"name " + d.Name, "请给计划起个名字"}
				}
			}
			i := slices.IndexFunc(timer.DefaultPlans, func(def timer.PlanPreset) bool { return def.Key == d.Key })
			if *d != timer.DefaultPlans[i] && ui.Button(c, "恢复默认").Height(30).Padding(0, 12).FontSize(13).Clicked() {
				*d = timer.DefaultPlans[i]
			}
			if ui.Button(c, "取消").Height(30).Padding(0, 12).FontSize(13).Clicked() {
				a.planEdit = nil
			}
		})
	})
}

// renderTimerSettings is the dialog with the settings of the clock, which the Settings page has too.
func (a *App) renderTimerSettings(c *ui.Context, snap timer.Snapshot, p Palette, pip bool) {
	if a.clockDialogPip != pip {
		return
	}
	dialog(c, "专注钟设置", &a.timerShowSet, pip, p, func(ui.Element) {
		dialogTitle(c, "专注钟设置", p, func() { a.timerShowSet = false })
		ui.Scroll(c.Key("tset-scroll")).Shrink(1).MinHeight(0).Gap(10).Padding(0, 10, 0, 0).Children(func() {
			a.renderTimerPrefRows(c, snap, p, 13, true)
		})
	})
}

// renderTimerPrefRows renders the focus-clock preference rows. The quick overlay in the Focus Clock
// and the Settings page share it, so every preference is reachable from the one Settings page.
func (a *App) renderTimerPrefRows(c *ui.Context, snap timer.Snapshot, p Palette, fs float32, withTheme bool) {
	prefs := snap.Prefs
	boolRow := func(label string, val bool, apply func(bool)) {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(fs).TextColor(p.Ink2).Grow(1)
			v := val
			if ui.Switch(c.Key("tsw-"+label), &v).Label(label).Changed() {
				apply(v)
			}
		})
	}
	mins := timer.Phases{Focus: (prefs.Phases.Focus + 30) / 60, Short: (prefs.Phases.Short + 30) / 60, Long: (prefs.Phases.Long + 30) / 60}
	if numberRow(c, "专注", "分钟", &mins.Focus, 1, store.MaxPhaseMin, 5, fs, p) {
		sec := mins.Focus * 60
		a.Timer.SetPrefs(timer.PrefsPatch{FocusSec: &sec})
	}
	if numberRow(c, "短休息", "分钟", &mins.Short, 1, store.MaxPhaseMin, 1, fs, p) {
		sec := mins.Short * 60
		a.Timer.SetPrefs(timer.PrefsPatch{ShortSec: &sec})
	}
	if numberRow(c, "长休息", "分钟", &mins.Long, 1, store.MaxPhaseMin, 5, fs, p) {
		sec := mins.Long * 60
		a.Timer.SetPrefs(timer.PrefsPatch{LongSec: &sec})
	}

	boolRow("提示音", prefs.Sound, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{Sound: &v}) })
	boolRow("系统通知", prefs.Notify, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{Notify: &v}) })

	ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
		ui.Text(c, "动画").FontSize(fs).TextColor(p.Ink2).Grow(1)
		mIdx := 0
		if prefs.Motion == "calm" {
			mIdx = 1
		} else if prefs.Motion == "off" {
			mIdx = 2
		}
		if ui.Segmented(c, &mIdx, "流畅", "舒缓", "关闭").Label("动画档位").Changed() {
			m := []string{"full", "calm", "off"}[mIdx]
			a.Timer.SetPrefs(timer.PrefsPatch{Motion: &m})
		}
	})

	if withTheme {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "外观").FontSize(fs).TextColor(p.Ink2).Grow(1)
			tIdx := 0
			if prefs.Theme == "dark" {
				tIdx = 1
			} else if prefs.Theme == "system" {
				tIdx = 2
			}
			if ui.Segmented(c, &tIdx, "浅色", "深色", "系统").Label("小窗外观").Changed() {
				m := []string{"light", "dark", "system"}[tIdx]
				a.Timer.SetPrefs(timer.PrefsPatch{Theme: &m})
			}
		})
	}

	boolRow("高对比度", prefs.HighContrast, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{HighContrast: &v}) })
	boolRow("显示秒", prefs.ShowSeconds, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{ShowSeconds: &v}) })
	boolRow("托盘常驻", prefs.Tray, func(v bool) {
		a.Timer.SetPrefs(timer.PrefsPatch{Tray: &v})
		a.showTray(v)
	})
	if prefs.Tray {
		boolRow("关闭主窗时留在托盘", prefs.CloseToTray, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{CloseToTray: &v}) })
	}
}

// confettiTime is how long the confetti of a finished round flies.
const confettiTime = 1300 * time.Millisecond

// drawConfetti has it fly from the middle of the card el.
func (a *App) drawConfetti(c *ui.Context, el ui.Element, p Palette) {
	start := a.confettiAt
	if time.Since(start) >= confettiTime || a.Timer.Prefs().Motion == "off" || c.Preferences().ReduceMotion {
		return
	}
	cols := []ui.Color{p.Blue, p.Blue2, p.BlueSoft, p.Run, p.BlueDeep}
	el.DrawOver(func(pt *ui.Painter, r ui.Rect) {
		elapsed := time.Since(start)
		if elapsed < 0 || elapsed >= confettiTime {
			return
		}
		t := elapsed.Seconds()
		alpha := float32(1 - t/confettiTime.Seconds())
		ox, oy := float64(r.X+r.W/2), float64(r.Y+r.H*0.3)
		for i := range 28 {
			ang := (float64(i)/28.0)*math.Pi*2 + float64(i%3)*0.17
			spd := 70.0 + float64((i*37)%95)
			px := float32(ox + math.Cos(ang)*spd*t)
			py := float32(oy + math.Sin(ang)*spd*t + 160.0*t*t)
			sz := 4.5 + float32(i%3)*1.6
			pt.Transform(ui.Rotation(float32(t*float64(180+(i%5)*70))), px, py, func() {
				pt.Fill(ui.Rect{X: px - sz/2, Y: py - sz/2, W: sz, H: sz * 0.65}, cols[i%len(cols)].Alpha(alpha), 1.5)
			})
		}
		pt.AnimationFrameRate(livelyFPS)
	})
}

// doneWords is what the card of a finished round says.
func (a *App) doneWords(ev *timer.Event) (title, detail string) {
	switch {
	case ev.PlanDone != "":
		return "计划走完了！", fmt.Sprintf("「%s」全部完成 · 今天共专注 %d 分钟", ev.PlanDone, ev.MinutesToday)
	case ev.Phase != "focus":
		return "休息结束", fmt.Sprintf("今天已专注 %d 分钟，准备好再来一轮了吗", ev.MinutesToday)
	case ev.Day != "" && ev.Day != a.Todo.TodayKey():
		return "专注完成！", fmt.Sprintf("本轮 %d 分钟 · 计入%s", ev.PlannedMinutes, dateutil.DayLabel(ev.Day, a.now().Year()))
	}
	return "专注完成！", fmt.Sprintf("本轮 %d 分钟 · 今天第 %d 轮", ev.PlannedMinutes, ev.Round)
}

// roundOver reports whether a finished round waits for the user to say what comes next. Starting the clock,
// wherever, says it.
func (a *App) roundOver() bool {
	// Asked anew: the round may have been ended while this frame was built.
	if a.timerDoneVisible && (a.timerDoneEv == nil || !a.Timer.Snapshot().Timer.Idle) {
		a.timerDoneVisible = false
	}
	return a.timerDoneVisible
}

// renderTimerDone is the card of a finished round, with what may come next. It shows in every window, on
// whichever page, so that a round never ends unnoticed.
func (a *App) renderTimerDone(c *ui.Context, snap timer.Snapshot, p Palette, pip bool) {
	if !a.roundOver() {
		return
	}
	dialog(c, "这一轮结束了", &a.timerDoneVisible, pip, p, func(panel ui.Element) {
		panel.Padding(18, 18).AlignItems(ui.Center)
		if !pip {
			panel.Width(290)
		}
		a.drawConfetti(c, panel, p)
		a.renderTimerDoneBody(c, a.timerDoneEv, p, pip)
	})
}

func (a *App) renderTimerDoneBody(c *ui.Context, ev *timer.Event, p Palette, pip bool) {
	title, sub := a.doneWords(ev)
	icon, ink, bg := IconCheck, p.Success, p.SuccessSoft
	if ev.Phase != "focus" && ev.PlanDone == "" {
		icon, ink, bg = IconTimer, p.BlueDeep, p.AccentSoft
	}
	ui.Row(c).Size(44, 44).Radius(999).Center().Background(bg).Children(func() {
		ui.Icon(c, icon).Size(20, 20).TextColor(ink)
	})
	ui.Text(c, title).FontSize(18).FontWeight(800).TextColor(p.Navy)
	ui.Text(c, sub).FontSize(13).TextColor(p.Ink3).TextAlign(ui.Center)
	if ev.PauseCount > 0 {
		ui.Textf(c, "中途暂停 %d 次，共 %d 分钟，不算在内", ev.PauseCount, (ev.PausedMs+30000)/60000).FontSize(12).TextColor(p.Ink3)
	}

	// The task the round was for can be checked off here.
	if ev.Phase == "focus" && ev.TaskID != "" {
		// The task is where it was during the round, or has moved on to today.
		taskDay, boundPending := "", false
		for _, day := range []string{a.Todo.TodayKey(), ev.TaskDay} {
			for _, tk := range a.Todo.TasksForDay(day) {
				if tk.ID == ev.TaskID {
					taskDay, boundPending = day, !tk.Done
				}
			}
		}
		if taskDay != "" && !boundPending {
			ui.Row(c).Height(34).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, IconCheck).Size(14, 14).TextColor(p.Success)
				ui.Text(c, "已完成："+cmp.Or(ev.TaskTitle, "这项任务")).FontSize(12).FontWeight(700).TextColor(p.Success).MaxWidth(230).SingleLine()
			})
		}
		if boundPending {
			doneTaskBtn := ui.ButtonBase(c).FillWidth().Height(34).Radius(999).Center().
				Background(p.SuccessSoft).Border(1, p.SuccessLine).Transition(colorFadeFast).
				Label("完成绑定任务")
			doneTaskBtn.Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, IconCheck).Size(14, 14).TextColor(p.Success)
					lbl := "完成此任务并打勾"
					if ev.TaskTitle != "" {
						lbl = "勾选完成：" + ev.TaskTitle
					}
					ui.Text(c, lbl).FontSize(12).FontWeight(700).TextColor(p.Success).MaxWidth(210).SingleLine()
				})
			})
			if doneTaskBtn.Clicked() {
				a.Todo.ToggleTaskInDay(taskDay, ev.TaskID)
				a.markStatsDirty()
				a.InvalidateAll()
			}
		}
	}

	start := func(phase string) {
		a.timerDoneVisible = false
		a.changeRound(pip, func() {
			a.Timer.Command("setPhase", timer.CmdPayload{Phase: phase})
			a.Timer.Command("start")
		})
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		answer := func(b ui.Element, do func()) {
			if b.FillWidth().Height(34).Radius(999).Clicked() {
				do()
			}
		}
		// What comes next by itself is the first answer.
		next := func(text string, do func()) { answer(primaryBtn(c, text, 13, p), do) }
		or := func(text string, do func()) { answer(ui.Button(c, text), do) }
		again := func() { start("focus") }
		shut := func() { a.timerDoneVisible = false }
		switch {
		case ev.PlanDone != "":
			next("知道了", shut)
			or("再来一轮", again)
			return
		case ev.Phase == "focus":
			phase, label := breakAfter(ev.Rounds, a.Timer.Prefs().Phases)
			next(label, func() { start(phase) })
			or("再来一轮", again)
		default:
			next("开始专注", again)
			or(fmt.Sprintf("再休息 %d 分钟", (a.Timer.Prefs().Phases.Short+30)/60), func() { start("short") })
		}
		or("知道了", shut)
	})
}
