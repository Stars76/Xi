package uiapp

import (
	"fmt"
	"math"
	"slices"
	"strconv"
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
	timerDoneCardMotion = ui.ElementTransition{
		Animation: &ui.Snappy,
		Enter:     &ui.Motion{Scale: 0.92, Opacity: 0},
		Exit:      &ui.Motion{Scale: 0.95, Opacity: 0},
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

	if c.Shortcut(0, ui.KeyEscape) {
		if a.askingRound(true) {
			a.roundAsk.open = false
		} else if a.timerShowSet {
			a.timerShowSet = false
		} else if a.planEdit != nil {
			a.planEdit = nil
		} else if a.timerShowSetup {
			a.timerShowSetup = false
			a.Timer.ClearAwaitPlan()
		} else if a.timerDoneVisible {
			a.timerDoneVisible = false
		}
	}

	snap := a.Timer.Snapshot()
	t := snap.Timer
	prefs := snap.Prefs

	// The pill has none of the overlays, which the main window may be showing meanwhile.
	busy := !a.timerMiniPill && (a.askingRound(true) || a.timerShowSet || a.timerShowSetup || a.timerDoneVisible)
	if !busy && c.Shortcut(0, ui.KeySpace) && !c.ShortcutRepeated() {
		a.primaryTimerAction(snap, false)
	}

	if a.timerMiniPill {
		a.renderTimerMiniPill(c, snap, p)
		return
	}

	if t.AwaitPlan && !a.timerShowSetup {
		a.timerShowSetup = true
	}
	if !a.timerShowSetup {
		a.planEdit = nil
	}

	remainRatio := 1.0
	if t.TotalSec > 0 {
		remainRatio = float64(t.LeftMs) / float64(int64(t.TotalSec)*1000)
	}

	// Root card: one flat paper colour behind the sea
	root := ui.Box(c).Fill().Background(p.Paper).Border(1, p.BorderSubtle).Clip()
	px, py, pIn := root.PointerPosition()
	if root.Clicked() && !a.timerShowSetup && !a.timerShowSet && !a.timerDoneVisible {
		a.handleOceanClick(px, py)
	}
	root.Children(func() {
		// Layer 0: Shared 1:1 interactive character sea canvas (synced with Focus Clock)
		sc := a.seaSceneSnapshot()
		seaBox := ui.Box(c).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(0).PassThrough()
		var dry ui.Element // the countdown, built further down
		a.stageSea.Draw(c, seaBox, SeaView{
			RemainRatio:  remainRatio,
			RemainSec:    t.LeftSec,
			Running:      t.Running,
			Paused:       t.Paused,
			Idle:         t.Idle,
			Motion:       prefs.Motion,
			HighContrast: prefs.HighContrast,
			Dark:         p.Dark,
			ReduceMotion: c.Preferences().ReduceMotion,
			PointerX:     px,
			PointerY:     py,
			PointerIn:    pIn && !a.timerShowSetup && !a.timerShowSet && !a.timerDoneVisible,
			Weather:      a.effectiveWeather(),
			TimeLighting: sc.TimeLighting,
			EncountersOn: sc.EncountersOn,
			TodayMinutes: snap.Stats.Minutes,
			TodayRounds:  snap.Stats.Rounds,
			Now:          a.liveNow(),
			OnEncounter:  a.recordNaturalEncounter,
			MaxFPS:       frameCap(c, restPipFPS),
			Dry:          dryPlace{Box: func() ui.Rect { return dry.LayoutBounds() }, Radius: 32, Reach: 40},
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

				pillBtn := timerBarBtn(c, IconCompact, "切换灵动条", "折叠为悬浮灵动条", false, false, p)
				if pillBtn.Clicked() {
					a.SetTimerMiniPill(true)
				}

				setBtn := timerBarBtn(c, IconSettings, "专注钟设置", "设置", a.timerShowSet, false, p)
				if setBtn.Clicked() {
					a.timerShowSet = !a.timerShowSet
					a.timerShowSetup = false
				}

				pinned := a.TimerWin != nil && a.TimerWin.IsAlwaysOnTop()
				pinBtn := timerBarBtn(c, IconPin, "切换置顶", "置顶", pinned, false, p)
				if pinBtn.Clicked() && a.TimerWin != nil {
					a.TimerWin.SetAlwaysOnTop(!pinned)
				}

				clsBtn := timerBarBtn(c, IconClose, "关闭小窗", "关闭", false, true, p)
				if clsBtn.Clicked() && a.TimerWin != nil {
					a.TimerWin.Close()
				}
			})

			// Center countdown numeral floating directly over the character sea, rolling digits
			ui.Box(c).Grow(1).FillWidth().Center().Children(func() {
				timeStr := dateutil.FmtDuration(t.LeftSec, prefs.ShowSeconds)
				numWrap := ui.Column(c).Center().Gap(6).Padding(12, 22)
				if prefs.HighContrast {
					numWrap.Radius(16).Background(p.TimerHCBack).Border(1, p.Line)
				} else {
					dry = numWrap
					overScene(numWrap, p)
				}
				numWrap.Children(func() {
					if t.Task != nil && t.Task.Title != "" {
						ui.Row(c).Padding(3, 10).Radius(999).Background(p.TimerChipBg).Border(1, p.BorderSubtle).Children(func() {
							ui.Text(c, t.Task.Title).FontSize(12).FontWeight(600).TextColor(p.Navy).MaxWidth(210).SingleLine()
						})
					}
					weight := 600
					if prefs.HighContrast {
						weight = 800
					}
					rollDigits(c, ui.Text(c, timeStr).Font(FontNum).FontSize(68).FontWeight(weight).
						FontFeatures("tnum").TextColor(p.Navy).SingleLine(), prefs.Motion)
					if t.Plan != nil {
						ui.Textf(c, "%s · %d/%d", t.Plan.Name, t.Plan.Index+1, t.Plan.Total).
							FontSize(12).FontWeight(700).TextColor(p.BlueDeep)
					}
					if snap.ClockJumpAt > 0 {
						ui.Text(c, "已校对系统时间跳变").FontSize(11).TextColor(p.WarnInk)
					}
				})
			})

			// Bottom dock
			a.renderTimerDock(c, snap, p)
		})

		// Layer 10: Overlays: Plan selector / Settings / Done screen
		if a.timerShowSetup {
			a.renderTimerSetupOverlay(c, snap, p, false)
		}
		if a.timerShowSet {
			a.renderTimerSettingsOverlay(c, snap, p, false)
		}
		if a.timerDoneVisible && a.timerDoneEv != nil {
			a.renderTimerDoneOverlay(c, p, true)
		}
	})
	a.renderRoundAsk(c, true)
}

// renderTimerMiniPill renders the sleek compact 264x50 floating capsule mode.
func (a *App) renderTimerMiniPill(c *ui.Context, snap timer.Snapshot, p Palette) {
	t := snap.Timer
	prefs := snap.Prefs
	dotCol := p.IdleDot
	if t.Phase != "focus" {
		dotCol = p.Run
	} else if t.Running {
		dotCol = p.Run
	} else if t.Paused {
		dotCol = p.Warn
	}
	timeStr := dateutil.FmtDuration(t.LeftSec, prefs.ShowSeconds)
	elapsedRatio := 0.0
	if t.TotalSec > 0 && !t.Idle {
		rem := float64(t.LeftMs) / float64(int64(t.TotalSec)*1000)
		elapsedRatio = math.Max(0, math.Min(1, 1.0-rem))
	}
	pillTip := "汐 灵动条"
	if t.Task != nil && t.Task.Title != "" {
		pillTip = fmt.Sprintf("%s · %s", t.PhaseLabel, t.Task.Title)
	}

	bar := ui.Box(c).Fill().
		LinearGradient(ui.LinearGradient{From: p.Paper, To: p.Surface, Angle: 180, Oklab: true}).
		Border(1, p.Line).Tooltip(pillTip).DragWindow().Clip()
	bar.Children(func() {
		// Foreground compact capsule row
		ui.Row(c).Fill().Padding(0, 8, 2, 13).Gap(6).AlignItems(ui.Center).Children(func() {
			statusDot(c, 7.5, dotCol, t.Running, prefs.Motion)
			rollDigits(c, ui.Text(c, timeStr).Font(FontNum).FontSize(22).FontWeight(700).FontFeatures("tnum").
				TextColor(p.Navy).SingleLine(), prefs.Motion)

			ui.Spacer(c)

			playIcon := IconPlay
			playLabel := "开始计时"
			if t.Running {
				playIcon = IconPause
				playLabel = "暂停计时"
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

			expBtn := timerBarBtn(c, IconExpand, "展开专注钟", "展开为字符海画中画", false, false, p).Size(28, 28)
			if expBtn.Clicked() {
				a.SetTimerMiniPill(false)
			}

			clsBtn := timerBarBtn(c, IconClose, "关闭灵动条", "关闭悬浮灵动条", false, true, p).Size(28, 28)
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
	dotCol := p.IdleDot
	chipBg := p.TimerChipBg
	chipBorder := p.BorderMid
	chipInk := p.Navy
	chipText := clockState(t)
	if t.Phase != "focus" {
		dotCol = p.Run
		chipBg = p.SuccessSoft
		chipBorder = p.SuccessLine
		chipInk = p.Success
	} else if t.Running {
		dotCol = p.Run
		if t.Recovered {
			chipBg = p.AccentSoft
			chipBorder = p.AccentVeil
			chipInk = p.BlueDeep
			chipText = "恢复中"
		}
	} else if t.Paused {
		dotCol = p.Warn
		chipBg = p.WarnBg
		chipBorder = p.WarnLine
		chipInk = p.WarnInk
	}

	setupText := fmt.Sprintf("%d 分钟", (t.TotalSec+30)/60)
	if t.Plan != nil {
		setupText = t.Plan.Name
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

			setupBtn := ui.Button(c, setupText).Height(32).Padding(0, 10).Radius(9).FontSize(13).Transition(colorFadeFast)
			if setupBtn.Clicked() {
				a.timerShowSetup = !a.timerShowSetup
				a.timerShowSet = false
			}

			primaryLabel := "开始"
			if t.Running {
				primaryLabel = "暂停"
			} else if t.Paused {
				primaryLabel = "继续"
			}
			mainBtn := primaryBtn(c, primaryLabel, 13, p)
			if mainBtn.Clicked() {
				a.timerShowSetup = false
				a.timerShowSet = false
				if t.Running {
					a.Timer.Command("pause")
				} else {
					a.Timer.Command("start")
				}
			}

			if !t.Idle {
				rstText := "重置"
				if a.resetArmed() {
					rstText = "确认放弃"
				}
				rstBtn := ui.Button(c, rstText).Height(32).Padding(0, 10).Radius(9).FontSize(13).Transition(colorFadeFast)
				if a.resetArmed() {
					rstBtn.TextColor(p.Danger)
				}
				if rstBtn.Clicked() {
					a.requestReset(snap)
				}
			}
		})
		if onBreak(t) {
			ui.Row(c).FillWidth().Gap(6).Children(func() {
				if ui.Button(c, "延长 5 分钟").Grow(1).Height(30).Padding(0, 8).Radius(9).FontSize(13).Clicked() {
					a.extendBreak()
				}
				if ui.Button(c, "跳过休息").Grow(1).Height(30).Padding(0, 8).Radius(9).FontSize(13).Clicked() {
					a.skipBreak()
				}
			})
		}
	})
}

func (a *App) renderTimerSetupOverlay(c *ui.Context, snap timer.Snapshot, p Palette, inStage bool) {
	t := snap.Timer
	wasAwaitPlan := t.AwaitPlan

	// pick closes the overlay and applies a choice. When a task was waiting for it, the focus starts.
	pick := func(cmd string, choice timer.CmdPayload) {
		a.timerShowSetup = false
		a.changeRound(!inStage, func() {
			a.Timer.Command(cmd, choice)
			if wasAwaitPlan && cmd != "setPhase" {
				a.Timer.Command("start")
			}
		})
	}

	renderBody := func(card ui.Element) {
		card.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				title := "选择专注计划"
				if a.planEdit != nil {
					title = "修改计划"
				}
				ui.Text(c, title).FontSize(16).FontWeight(700).TextColor(p.Navy)
				ui.Spacer(c)
				cls := timerBarBtn(c, IconClose, "关闭计划选择", "关闭", false, false, p).Size(26, 26)
				if cls.Clicked() {
					a.timerShowSetup = false
					a.Timer.ClearAwaitPlan()
				}
			})

			if a.planEdit != nil {
				a.renderPlanForm(c, p)
				return
			}

			ui.Scroll(c.Key("setup-scroll")).Grow(1).MinHeight(0).Gap(10).Children(func() {
				ui.Text(c, "多轮番茄计划：专注 → 短休 → … → 长休，全程自动推进").FontSize(12).TextColor(p.Ink3)
				ui.Grid(c).Columns(2).Gap(8).FillWidth().Children(func() {
					for _, pl := range snap.Prefs.Plans {
						ui.Box(c.Key("plan-" + pl.Key)).Children(func() {
							active := t.Plan != nil && t.Plan.Key == pl.Key
							pc := ui.ButtonBase(c).FillWidth().Padding(10, 11).Radius(10).
								Background(p.Surface).Border(1, p.Line).
								Transition(colorFadeFast).Label(pl.Name).Tooltip("全程 " + planLength(pl))
							if active {
								pc.Background(p.AccentSoft).Border(1.5, p.Blue)
							} else if pc.Hovered() {
								pc.Border(1, p.Blue)
							}
							pc.Children(func() {
								ui.Column(c).FillWidth().Gap(2).Children(func() {
									ui.Text(c, pl.Name).FontSize(13).FontWeight(700).TextColor(p.Navy).Margin(0, 20, 0, 0).SingleLine()
									sum := "%d 专注 + %d 短休 ×%d 轮"
									if !inStage {
										sum = "%d+%d 分钟 ×%d 轮"
									}
									ui.Textf(c, sum, pl.Focus, pl.Short, pl.Rounds).FontSize(11).TextColor(p.Ink3)
								})
							})
							if pc.Clicked() {
								pick("applyPlan", timer.CmdPayload{Plan: pl.Key})
							}
							ed := iconBtn(c, IconEdit, "修改计划 "+pl.Name, "修改这个计划", p).Size(26, 26).Absolute().Top(3).Right(3)
							if ed.Clicked() {
								a.planEdit = &pl
							}
						})
					}
				})

				ui.Text(c, "或选单段专注").FontSize(12).TextColor(p.Ink3)
				ui.Row(c).Gap(6).FillWidth().Children(func() {
					for _, mins := range []int{25, 45} {
						b := ui.Button(c.Key(fmt.Sprintf("pmin-%d", mins)), fmt.Sprintf("%d 分钟", mins)).Grow(1).Padding(7, 0).FontSize(13)
						if t.Phase == "focus" && t.Plan == nil && t.TotalSec == mins*60 {
							b.Background(p.AccentSoft).Border(1, p.Blue)
						}
						if b.Clicked() {
							pick("setDuration", timer.CmdPayload{Sec: mins * 60})
						}
					}
				})

				ui.Row(c).Gap(6).FillWidth().Children(func() {
					sBtn := ui.Button(c, fmt.Sprintf("短休 %d 分钟", (snap.Phases.Short+30)/60)).Grow(1).Padding(7, 0).FontSize(13)
					if sBtn.Clicked() {
						pick("setPhase", timer.CmdPayload{Phase: "short"})
					}
					lBtn := ui.Button(c, fmt.Sprintf("长休 %d 分钟", (snap.Phases.Long+30)/60)).Grow(1).Padding(7, 0).FontSize(13)
					if lBtn.Clicked() {
						pick("setPhase", timer.CmdPayload{Phase: "long"})
					}
				})

				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "自定义").FontSize(12).TextColor(p.Ink2)
					in := ui.TextInput(c.Key("custom-min-in"), &a.timerCustomMin).Font(FontMono).Width(74).Placeholder("1-180").Label("自定义分钟")
					appB := primaryBtn(c, "应用", 12, p).Padding(5, 12)
					if in.Submitted() || appB.Clicked() {
						m, err := strconv.Atoi(a.timerCustomMin)
						if err != nil || m < 1 || m > 180 {
							c.Toast("请输入 1–180 的整数分钟")
						} else {
							pick("setDuration", timer.CmdPayload{Sec: m * 60})
						}
					}
				})
			})
		})
	}

	if inStage {
		ui.Box(c.Key("stage-setup-backdrop")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(10).
			Background(p.ModalBackdrop).Center().Padding(24).Children(func() {
			card := ui.Column(c.Key("timer-setup-overlay")).Width(420).MaxWidthPercent(94).MaxHeight(460).
				Padding(18).Radius(16).Background(p.Paper).Border(1, p.Line).
				Shadow(0, 16, 40, 0, p.ElevatedShadow).Transition(timerOverlayMotion).Gap(10)
			if card.PressedOutside() {
				a.timerShowSetup = false
				a.Timer.ClearAwaitPlan()
			}
			renderBody(card)
		})
		return
	}

	card := ui.Column(c.Key("timer-setup-overlay")).Absolute().Top(46).Right(10).Bottom(56).Left(10).ZIndex(10).
		Padding(14).Radius(12).Background(p.Paper).Border(1, p.Line).
		Shadow(0, 8, 24, 0, p.ElevatedShadow).Transition(timerOverlayMotion).Gap(8)
	renderBody(card)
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

// numberRow is a labelled number the user types, or changes in steps. It reports a change.
func numberRow(c *ui.Context, label, unit string, v *int, lo, hi, step int, fs float32, p Palette) (changed bool) {
	ui.Row(c.Key("num-" + label)).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(fs).TextColor(p.Ink2).Grow(1).SingleLine()
		f := float64(*v)
		if ui.NumberInput(c, &f, float64(lo), float64(hi), float64(step)).Label(label + "（" + unit + "）").Changed() {
			*v, changed = int(f), true
		}
		ui.Text(c, unit).FontSize(fs).TextColor(p.Ink3).Width(28).SingleLine()
	})
	return changed
}

// renderPlanForm edits a.planEdit, one of the plans, in the place of their list.
func (a *App) renderPlanForm(c *ui.Context, p Palette) {
	d := a.planEdit
	ui.Scroll(c.Key("plan-form")).Grow(1).MinHeight(0).Gap(9).Children(func() {
		ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "名称").FontSize(13).TextColor(p.Ink2).Grow(1).SingleLine()
			ui.TextInput(c.Key("plan-name"), &d.Name).Width(176).FontSize(13).Label("计划名称")
		})
		numberRow(c, "专注", "分钟", &d.Focus, 1, store.MaxPhaseMin, 5, 13, p)
		numberRow(c, "短休息", "分钟", &d.Short, 1, store.MaxPhaseMin, 1, 13, p)
		numberRow(c, "轮数", "轮", &d.Rounds, 1, store.MaxPlanRounds, 1, 13, p)
		numberRow(c, "最后的长休息", "分钟", &d.Long, 0, store.MaxPhaseMin, 5, 13, p)
		ui.Text(c, "全程 "+planLength(*d)+"；长休息填 0 就没有。").FontSize(12).TextColor(p.Ink3)
		ui.Row(c).FillWidth().Gap(6).Children(func() {
			if primaryBtn(c, "保存", 13, p).Height(30).Clicked() {
				if a.Timer.SetPlan(*d) {
					a.planEdit = nil
				} else {
					c.Toast("请给计划起个名字")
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

func (a *App) renderTimerSettingsOverlay(c *ui.Context, snap timer.Snapshot, p Palette, inStage bool) {
	renderBody := func(card ui.Element) {
		card.Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Children(func() {
				ui.Text(c, "专注钟设置").FontSize(16).FontWeight(700).TextColor(p.Navy)
				ui.Spacer(c)
				cls := timerBarBtn(c, IconClose, "关闭专注钟设置", "关闭", false, false, p).Size(26, 26)
				if cls.Clicked() {
					a.timerShowSet = false
				}
			})

			ui.Scroll(c.Key("tset-scroll")).Grow(1).MinHeight(0).Gap(10).Children(func() {
				a.renderTimerPrefRows(c, snap, p, 12.5, true)
			})
		})
	}

	if inStage {
		ui.Box(c.Key("stage-set-backdrop")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(10).
			Background(p.ModalBackdrop).Center().Padding(24).Children(func() {
			card := ui.Column(c.Key("timer-settings-overlay")).Width(420).MaxWidthPercent(94).MaxHeight(480).
				Padding(18).Radius(16).Background(p.Paper).Border(1, p.Line).
				Shadow(0, 16, 40, 0, p.ElevatedShadow).Transition(timerOverlayMotion).Gap(10)
			if card.PressedOutside() {
				a.timerShowSet = false
			}
			renderBody(card)
		})
		return
	}

	card := ui.Column(c.Key("timer-settings-overlay")).Absolute().Top(46).Right(10).Bottom(56).Left(10).ZIndex(10).
		Padding(14).Radius(12).Background(p.Paper).Border(1, p.Line).
		Shadow(0, 14, 34, 0, p.ElevatedShadow).Transition(timerOverlayMotion).Gap(8)
	renderBody(card)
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
		if a.Tray != nil {
			if v {
				a.Tray.Create()
			} else {
				a.Tray.Destroy()
			}
		}
	})
	boolRow("关闭主窗时留在托盘", prefs.CloseToTray, func(v bool) { a.Timer.SetPrefs(timer.PrefsPatch{CloseToTray: &v}) })
}

func (a *App) renderTimerDoneOverlay(c *ui.Context, p Palette, pip bool) {
	backdrop := ui.Column(c.Key("timer-done-backdrop")).Absolute().Top(0).Right(0).Bottom(0).Left(0).ZIndex(10).
		Background(p.TimerDoneBg).Center().Padding(16)

	// Same-palette GPU confetti celebration burst for 1.3s upon completion (sampled live per paint frame!)
	if !a.confettiAt.IsZero() && !c.Preferences().ReduceMotion {
		startAt := a.confettiAt
		if time.Since(startAt) < 1300*time.Millisecond {
			confettiCols := []ui.Color{p.Blue, p.Blue2, p.BlueSoft, p.Run, p.BlueDeep}
			backdrop.DrawOver(func(pt *ui.Painter, r ui.Rect) {
				elapsed := time.Since(startAt)
				if elapsed < 0 || elapsed >= 1300*time.Millisecond {
					return
				}
				t := float64(elapsed.Seconds())
				alpha := float32(math.Max(0, 1.0-t/1.3))
				ox := float64(r.X + r.W/2)
				oy := float64(r.Y + r.H*0.36)
				for i := 0; i < 28; i++ {
					ang := (float64(i)/28.0)*math.Pi*2 + float64(i%3)*0.17
					spd := 70.0 + float64((i*37)%95)
					px := ox + math.Cos(ang)*spd*t
					py := oy + math.Sin(ang)*spd*t + 160.0*t*t
					sz := float32(4.5 + float64(i%3)*1.6)
					col := confettiCols[i%len(confettiCols)].Alpha(alpha)
					rot := float32(t * float64(180+(i%5)*70))
					pt.Transform(ui.Rotation(rot), float32(px), float32(py), func() {
						pt.Fill(ui.Rect{X: float32(px) - sz/2, Y: float32(py) - sz/2, W: sz, H: sz * 0.65}, col, 1.5)
					})
				}
				pt.AnimationFrameRate(60)
			})
		}
	}

	backdrop.Children(func() {
		ui.Column(c.Key("timer-done-card")).FillWidth().MaxWidth(290).Padding(20, 18).Radius(16).Background(p.Paper).
			Border(1, p.Line).Shadow(0, 12, 28, 0, p.ElevatedShadow).
			Transition(timerDoneCardMotion).Center().Gap(10).Children(func() {
			a.renderTimerDoneBody(c, p, "返回专注钟", pip)
		})
	})
}

// renderTimerDoneBody renders the round-finished summary and next-step actions. It is shared by the
// Focus Clock / PiP overlay and by the main-window modal shown on every other page.
func (a *App) renderTimerDoneBody(c *ui.Context, p Palette, closeLabel string, pip bool) {
	ev := a.timerDoneEv
	if ev == nil {
		return
	}
	emoji := "🎉"
	title := "专注完成！"
	sub := fmt.Sprintf("本轮 %d 分钟 · 今日第 %d 轮", ev.PlannedMinutes, ev.Round)
	if ev.Day != "" && ev.Day != a.Todo.TodayKey() {
		sub = fmt.Sprintf("本轮 %d 分钟 · 计入%s", ev.PlannedMinutes, dateutil.DayLabel(ev.Day, a.now().Year()))
	}
	if ev.Phase != "focus" {
		emoji = "☕"
		title = "休息结束"
		sub = fmt.Sprintf("今日已专注 %d 分钟，准备好再来一轮了吗", ev.MinutesToday)
	}
	ui.Text(c, emoji).FontSize(34)
	ui.Text(c, title).FontSize(18).FontWeight(800).TextColor(p.Navy)
	ui.Text(c, sub).FontSize(13).TextColor(p.Ink3)

	// Close-loop: allow checking off bound todo task directly upon finishing focus!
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
				c.Toast("已勾选完成任务")
			}
		}
	}

	detailBtn := ui.Button(c, "查看本轮记录").Padding(4, 10).FontSize(12)
	if detailBtn.Clicked() {
		a.timerDoneDetail = !a.timerDoneDetail
	}
	if a.timerDoneDetail {
		pauseDesc := "中途没有暂停"
		if ev.PauseCount > 0 {
			pauseDesc = fmt.Sprintf("暂停 %d 次 · 共 %d 分钟", ev.PauseCount, (ev.PausedMs+30000)/60000)
		}
		ui.Column(c).FillWidth().Padding(8, 10).Radius(8).Background(p.TimerDoneDetail).Border(1, p.BorderSubtle).Gap(2).Children(func() {
			ui.Textf(c, "实际用时 %d 分钟 · %s", ev.ActualMinutes, pauseDesc).FontSize(12).TextColor(p.Ink3)
		})
	}

	start := func(phase string) {
		a.timerDoneVisible = false
		a.changeRound(pip, func() {
			a.Timer.Command("setPhase", timer.CmdPayload{Phase: phase})
			a.Timer.Command("start")
		})
	}
	ui.Column(c).FillWidth().Gap(6).Children(func() {
		again := primaryBtn(c, "再来一轮", 13, p).FillWidth().Height(34).Radius(999)
		if again.Clicked() {
			start("focus")
		}
		if ev.Phase == "focus" {
			brk := ui.Button(c, fmt.Sprintf("休息 %d 分钟", (a.Timer.Prefs().Phases.Short+30)/60)).FillWidth().Height(34).Radius(999)
			if brk.Clicked() {
				start("short")
			}
		}
		ret := ui.Button(c, closeLabel).FillWidth().Height(34).Radius(999)
		if ret.Clicked() {
			a.timerDoneVisible = false
		}
	})
}
